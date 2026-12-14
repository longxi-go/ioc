<!-- --8<-- [start:coffee-manual] -->
## Coffee MVC and AOP integration

Coffee is an executable MVC application in `examples/coffee`. It combines Nemo's
startup binding, IoC's generated graph and AOP proxies, the Gin native-entry
adapter, and a SQLite repository. The existing order workflow and post-commit
events remain the business core; authentication, authorization and access
logging wrap that core.

```mermaid
flowchart TD
    Y[application.yml or -config] --> N[Nemo Environment]
    N --> B[Generated Settings.BindProperties]
    B --> V[Verifier and role policy]
    V --> E[Generated Gin native entry]
    E --> AL[Request log + Basic auth aspects]
    AL --> C[Controller]
    C --> P[Exposed Orders interface proxy]
    P --> AZ[Permission / transition authorization]
    AZ --> S[Order Service]
    S --> T[SQLite transaction]
    T --> EV[OrderChanged after commit]
    EV --> AU[Audit and optional receipt]
```

IoC prepares the Nemo Environment before evaluating conditional Beans. During
construction, the generated Settings binder reads its startup snapshot before
consumers use the settings. The Verifier validates accounts before routes are
exposed. The generated native entry obtains a request context from
Gosr's `web.Exchange`; it does not require a Gin-specific type in an aspect.
Controllers call the exposed `model.Orders` interface. IoC supplies its
generated proxy, so service authorization runs for HTTP calls and direct calls
made through that interface. A raw `*service.Service` call skips proxy advice;
resolve `model.Orders` through IoC for the managed business boundary.

## Run with structured security configuration

Use the Go version in `go.mod`. Coffee is a nested module, so run commands from
`examples/coffee`; the root `go test ./...` does not enter it. The Makefile's
`WORKSPACE` argument is optional for local ecosystem development. By default,
Make sets `GOWORK=off` and `GOTOOLCHAIN=local`, selects generator versions from
the module requirements, and needs no sibling checkouts or `replace` directives:

```sh
cd examples/coffee
make setup
make generate
```

Generate a hash through stdin. This Bash example avoids putting plaintext in shell
history or process arguments:

```sh
read -r -s -p 'Password: ' coffee_password
printf '\n'
printf '%s' "$coffee_password" | GOWORK=off go run ./cmd/passwordhash
unset coffee_password
```

`cmd/passwordhash` reads exactly one nonempty line from stdin, accepts at most 72
bytes (bcrypt's input limit), and writes only the hash. It does not print a user
name, password, configuration or diagnostic on stdout. Read input from a trusted
terminal or secret-management tool; do not pass the plaintext as a command-line argument. The hash itself belongs in private
configuration.

Put the resulting hashes in a private structured YAML file. Replace every
placeholder below; they are deliberately unusable. There are no built-in users
or default credentials:

```yaml
cafe:
  server:
    address: 127.0.0.1:8082
  database:
    path: coffee.db
  security:
    users:
      - name: alice
        password-hash: 'PASTE_BCRYPT_HASH_FOR_THIS_ACCOUNT'
        roles: [cashier]
      - name: barista-1
        password-hash: 'PASTE_ANOTHER_BCRYPT_HASH'
        roles: [barista]
      - name: manager-1
        password-hash: 'PASTE_ANOTHER_BCRYPT_HASH'
        roles: [manager]
  features:
    receipt:
      enabled: false
```

The `cafe.security.users` value is a list of records. Each record needs a unique
`name`, a valid bcrypt `password-hash`, and one or more known roles. Startup
rejects an empty account list, duplicate names, malformed hashes and unknown
roles. The verifier copies hashes and resolves roles into immutable Principals;
editing the bound settings object later cannot change the running policy.

The CLI's `-config` flag attaches a required file Provider with Nemo's YAML decoder
before ApplicationContext creation. An absent or invalid explicit file fails
startup. Without `-config`, optional `application.yml` discovery remains active.
`cafe.security.users` must be a structured list, not synthesized numeric path keys
such as `cafe.security.users.0.name`. The tracked YAML has no accounts; populate a
private configuration before starting the default verifier.

```sh
make run ARGS='-config /absolute/path/cafe.yml -db /tmp/coffee.db -address 127.0.0.1:8082'
```

The address/database flags enter the explicit property source; `-profile dev`
selects the detailed event audit implementation. Highest-first precedence is
explicit CLI properties, the `-config` Provider, process variables, then discovered
files. `CAFE_FEATURES_RECEIPT_ENABLED=true` can enable receipt logging when the
explicit file does not already supply that property. Binding-tag defaults do not
insert properties into Environment and cannot independently make a property condition true. Conditions,
Settings and verifier accounts use startup snapshots; refresh does not reselect
Beans, rebind accounts or reopen storage.

Basic authentication must be deployed behind TLS. The loopback HTTP command above
is suitable for local development only; do not send passwords over a shared or
production clear-text connection. The verifier has no session store, JWT issuer,
OAuth flow, registration endpoint or password recovery mechanism. A custom
`security.Verifier` Bean can replace the local bcrypt verifier without changing
Controller or `model.Orders` interfaces. The default Bean uses
`ConditionalOnMissingBean:type=Verifier`; a replacement validates its own
configuration and need not supply unused local bcrypt accounts. Verifiers are
shared singletons: support concurrent calls, honor cancellation, return a verified
nonzero Principal with nil error, and do not retain or log the password.

An interface-returning custom verifier factory also needs an explicit proxy
opt-out. A broad annotation pointcut conservatively checks opaque interface
factories even when their implementations are credential infrastructure. The
following wiring fragment assumes your application supplies `companyVerifier`
implementing `security.Verifier`; it is not a built-in identity provider:

```go
// +at:ioc:Bean
// +at:aop:Proxy:enabled=false
func NewCompanyVerifier() security.Verifier {
    return &companyVerifier{}
}
```

Configure and validate that implementation's provider in its constructor. It
establishes identities but does not participate in the Orders business advice
chain. `ConditionalOnMissingBean` then excludes the default verifier.

## Roles, permissions and HTTP failures

The application uses three closed roles:

| Role | Permissions |
| --- | --- |
| `cashier` | read, create, edit and cancel orders |
| `barista` | read, start preparation, mark ready and complete pickup |
| `manager` | every operation, including deleting cancelled orders |

A verified `security.Principal` contains an actor ID and immutable role bits. Role
or actor headers supplied by a client are never trusted. Authentication derives a
new context from the request context; service authorization requires that
principal even when no HTTP exchange exists. Successful mutations additionally
need the application-owned Request scope and correlation metadata used by the
Service's Provider; a background context alone does not provide them.

Order pages and order API endpoints require Basic authentication. The menu and
static assets are public:

- `GET /api/menu` is public and returns server-owned prices.
- `GET /assets/style.css` is public.
- `/`, `/orders/new`, `/orders/:id`, and all `/api/orders` operations are protected.

Missing, malformed or invalid Basic credentials return `401 Unauthorized` and
`WWW-Authenticate: Basic realm="coffee", charset="UTF-8"`. An authenticated
principal without the required permission returns `403 Forbidden`. Authentication
runs before a protected Controller decodes its body, so a missing credential is
rejected even when the request body is malformed. Service authorization runs
before the repository and event publisher; denied calls leave the database,
version and business-event count unchanged.

The generated boundary maps domain errors to the existing API/HTML policy:
invalid input is 400, an unknown order is 404, a state or version conflict is
409, unsupported content type is 415, cancellation/deadline is 503, and unexpected
failures are 500. API errors are JSON; page errors use the escaped embedded error
template. Error bodies contain bounded public messages rather than SQL, filesystem,
password or verifier details.

## Requests

Generate a test hash, insert it into the YAML file, then start the application:

```sh
make run ARGS='-config /absolute/path/cafe.yml'
```

A browser will show the Basic authentication prompt. A REST client sends the same
header. `curl --user alice` prompts for the password, keeping it out of the command
line; do not put credentials in URLs or logs:

```sh
curl http://127.0.0.1:8082/api/menu
curl --user alice -i \
  -H 'Content-Type: application/json' \
  -d '{"customer":"Ada","coffee":"latte","quantity":2}' \
  http://127.0.0.1:8082/api/orders
curl --user alice \
  http://127.0.0.1:8082/api/orders
```

The create response supplies the order ID and version. Use the current version in
subsequent edit or transition requests. A cashier can edit or cancel; a barista
can prepare, mark ready and collect; a manager can also delete a cancelled order.
The model still enforces the state machine and optimistic version check, so a role
permission does not make an illegal transition valid.

## Annotation and generated execution

The application-owned `internal/policy` package defines method metadata:

```go
// +at:annotation:Definition
// +at:annotation:Target={method}
type Authenticated struct{}

// +at:annotation:Definition
// +at:annotation:Target={method}
type RequestLogged struct{}

// +at:annotation:Definition
// +at:annotation:Target={method}
type RequiresPermission struct {
    // +at:annotation:Attribute:name=value
    Value string
}
```

An annotation alias is declared before `package` in each file that uses it:

```go
// +annotation:import:alias=policy,path="github.com/longxi-go/ioc/examples/coffee/internal/policy"
package controller
```

This is a file-local annotation alias, distinct from a Go import alias. `atctl`
generates canonical identities and typed readers for the definitions. Ordinary
method annotations carry the policy into generated entry/proxy metadata:

```go
// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders
func (a *API) create(ctx *gin.Context) { /* ... */ }
```

The `model.Orders` interface carries permission attributes on its methods:

```go
type Orders interface {
    // +at:custom:policy.RequiresPermission="orders:create"
    Create(context.Context, Details) (Order, error)
    // Other use cases retain their existing typed signatures.
}
```

`RequiresPermission.Value` is the annotation's `value` attribute; it names an
application permission, not an expression evaluated against request arguments.
The three metadata types are application policy, outside Gosr's builtin schemas.
The [annotation reference][coffee-docs-design-docs-annotations-md] describes alias
resolution and schema validation.

`service.New` declares `+at:ioc:Bean:name=orderService,aliases={orders}` and
`+at:ioc:Expose=model.Orders`. The API injects `model.Orders` with
`+at:ioc:Inject:name=orders`; `orderService` and `orders` select the same managed
instance. Only the interface is the published use-case boundary. Its contract and
`model.TransitionFunc` live in `internal/model`: the generated proxy in `service`
may import `aspect`, so an Aspect importing `service` for its contract would form
an import cycle. Both depend on the independent model contract instead.

| Interceptor | Pointcut | Order | Invocation behavior |
| --- | --- | --- | --- |
| `RequestLog.Invoke` | `@annotation(policy.RequestLogged)` | -300 | Continue with `Proceed()` |
| `Authentication.Invoke` | `@annotation(policy.Authenticated)` | -200 | Add the verified Principal with `ProceedWith` |
| `PermissionAuthorization.Invoke` | `@annotation(policy.RequiresPermission)` | -100 | Reject or continue with `Proceed()` |
| `TransitionAuthorization.Invoke` | `execution(orders.Orders.Transition)` | -100 | Read `model.Change` from `Arguments()` and continue with `ProceedWith` |

The `orders` annotation alias in `authorization.go` resolves to `internal/model`.
Lower order enters first: HTTP attribution surrounds authentication; use-case
authorization surrounds its target. `PermissionAuthorization.Invoke` reads the
typed attribute with `aop.Lookup[policy.RequiresPermission](invocation.Signature())`,
without reflection.

`TransitionAuthorization` reads `model.Change` with `aop.ValueAs[model.Change]`.
It uses that typed value to select `prepare`, `ready`, `collect` or `cancel`, then
passes the argument snapshot to `ProceedWith`; no per-method continuation or
unstructured argument map is generated. `RequestLogged` records the generated
logical method name. `Authenticated` obtains the current Gosr `Exchange`, verifies
Basic credentials, and attaches a Principal before proceeding.
`RequiresPermission` reads generated annotation metadata and fails closed when no
requirement or no Principal exists. The authorization interceptors run before
the Service target, so a rejected request does not write SQLite or publish
`OrderChanged`.

Use the native-entry bridge for HTTP-only advice: the generated Gin adapter maps
the effective `*http.Request` and Gin writer to Gosr's Request/Response contracts,
then binds the Exchange for the synchronous entry. HTTP request ownership remains
at the Gin/application boundary. Authentication calls
`invocation.ProceedWith(security.WithPrincipal(ctx, principal), invocation.Arguments())`;
the bridge forwards that effective Context into the native request used by the
Controller.
`ginrouter.RegisterWithOptions` installs `controller.NewErrorPolicy(renderer)` as
the boundary policy. It writes propagated 401/403 after the Around chain unwinds,
provided no response was already committed. A policy failure before commitment
is reported and receives a generic 500 response; a failure after commitment is
reported without a second write. The aspects depend on Gosr
`web.Exchange`, security and model contracts, without importing Gin.

Opaque interface-returning infrastructure factories explicitly declare
`+at:aop:Proxy:enabled=false`: `NewVerifier`, `NewConciseSink`, `NewVerboseSink`
and `NewConsolePrinter`. These verifier/audit/receipt adapters are ordinary IoC
Beans, not business service proxies. A broad annotation pointcut is conservative
about unknown implementations; explicit opt-out preserves that intended boundary.
The public business boundary is `model.Orders`, exposed and resolved through IoC.

## Access logs and events

Two layers share one request-owned attribution record. The `RequestLog` aspect
records the selected operation before authentication, so rejected requests remain
visible.
The outer HTTP completion middleware runs around recovery, response policy and
request-scope cleanup, then emits one `http.request` with the actual status. It does not infer status from
a nil method error: a Controller may write 400 while returning normally, and a
recovered panic or unmatched route still receives one final record.

The access record has a fixed field set: HTTP method, matched route pattern (or
the fixed `unmatched` category), final status, elapsed duration, request ID, selected
operation, verified actor ID when present, and a bounded failure category. It excludes
`Authorization`, cookies, passwords, request bodies, raw query strings and raw
error text. Authentication failures are therefore visible without exposing
credentials. `AccessLog`, `Recovery`, `RequestScope`, then browser cross-origin
protection are registered in that order. Recovery discards panic payloads and
request dumps. Cross-origin rejection stays inside this boundary, so it also
receives a final 403 access record.

Service writes run exactly once. `Create`, `Update`, `Transition` and `Delete`
perform one repository mutation, then publish `model.OrderChanged` after the
SQLite transaction commits. Audit and optional receipt listeners are synchronous
post-commit observers. Listener errors are logged and cannot roll back a committed
order. Cancellation after commit can prevent listener delivery; it cannot undo
the transaction. The default event audit logs action, order ID and correlation
ID; the `dev` sink logs the full order including customer details. These business
event records are separate from the access record. Audit delivery has
order 100; optional creation receipts have order 200.

Coffee does not automatically retry writes, replay transactions or publish
before commit; a durable outbox is outside this example. The standalone
`examples/aop` program demonstrates explicit retry only for its classified sample
failures, not for Coffee operations.

```mermaid
sequenceDiagram
    participant Client
    participant HTTP as HTTP / native entry
    participant Proxy as Orders / roles
    participant Store as Service / SQLite
    participant Events
    Client->>HTTP: Protected request
    HTTP->>HTTP: Request ID and operation
    HTTP->>HTTP: Verify Basic with Verifier
    alt Missing or invalid credentials
        HTTP->>HTTP: Policy writes 401 + challenge
    else Verified Principal
        HTTP->>Proxy: Controller invokes with Principal
        alt Permission denied
            Proxy-->>HTTP: 403 before target
        else Permission granted
            Proxy->>Store: Invoke target once
            Store->>Store: Check version / state and commit
            alt Mutation rejected
                Store-->>HTTP: Controller maps 400 / 404 / 409
            else Committed
                Store->>Events: Publish OrderChanged
                Events-->>Store: Best-effort delivery
                Store-->>HTTP: Controller success
            end
        end
    end
    HTTP->>HTTP: Recover and close Request scope
    HTTP->>HTTP: Log actual final status once
    HTTP-->>Client: Final response
```

## Existing MVC boundaries and checks

`internal/model` owns status transitions, prices, versions and the Repository
contract. `internal/repository` owns SQL and immediate SQLite transactions.
`internal/service` owns use cases and post-commit publication. `internal/controller`
parses JSON/forms and maps errors. `internal/view` parses embedded escaped HTML at
startup. `internal/infrastructure` owns the pool, migration and request metadata.
`internal/observation` owns audit and receipt integrations. Business methods do not
look up Beans.

`Database.Init` opens the pool; `Migration.Init` creates the schema. The repository
factory's `DependsOn=databaseMigration` requires initialization to complete,
including its Init callback, before the repository is constructed. It differs
from merely injecting the migration object. Failed startup closes already-owned
resources. Repository operations return detached order snapshots and use immediate
SQLite transactions to check state and version before writing.

Singletons do not retain request contexts. A `gs.Provider[*model.Operation]`
resolves from the invocation's open Request scope. `RequestScope` generates a
server-owned `X-Request-ID` using `rand.Text`, adds it to the standard context and
response header, then opens the scope. The scoped `Operation` contains that ID,
never `*gin.Context`. Middleware owns one close per request; cleanup uses a
detached context with its own five-second deadline. Application shutdown first
drains HTTP with a five-second bound, then closes the graph and database with a
separate cleanup budget.

Selection rules preserve replaceable integrations:

| Declaration | Result |
| --- | --- |
| `applicationLogger`, alias `defaultLogger`, Primary | unqualified logger injection selects this Bean |
| `auditLogger`, qualifier `audit` | audit injection explicitly selects the audit channel |
| `NewVerboseSink`, Profile `dev` | development audit replaces the missing-Bean fallback |
| `NewConciseSink`, `ConditionalOnMissingBean:type=AuditSink` | supplies audit only when no eligible replacement exists |
| receipt property `true` | enables the printer; `ConditionalOnBean:type=ReceiptPrinter` then admits its listener |
| receipt property absent or `false` | excludes the default printer; without a custom printer, its listener is also excluded |

Primary chooses among candidates remaining after name/type/qualifier filtering;
it does not override an explicit qualifier. To replace an integration, contribute
its contract Bean before startup and make the selection unambiguous, preserving
concurrency and ownership rules. An alternative repository implements
`model.Repository`; another event audit implements `AuditSink`; another receipt destination implements `ReceiptPrinter`.

## Explicit retry in the standalone AOP example

Run from the IoC root module, not from Coffee:

```sh
GOWORK=off go run ./examples/aop -scenario success
GOWORK=off go run ./examples/aop -scenario denied
GOWORK=off go run ./examples/aop -scenario retry
```

| Scenario | Target calls | Observation exits | Result |
| --- | --- | --- | --- |
| `success` (default) | 1 | 1 | `success` |
| `denied` | 0 | 0 | `denied` |
| `retry` | 3 | 3 | `success` |

The expected denial is a printed outcome, not a CLI failure. Authorization order
-200 surrounds typed normalization at -100, explicit Replay/Retry at 0, and
Observe at 100. Only the retry scenario classifies the simulated transient error
as retryable; an ordinary call invokes its target once. Replay re-enters inner
observation and target, preserving the complete last attempt's return tuple.
Observe counts each attempt because it is inside Retry; placing it outside would
observe the whole operation. `aop.Observation` grants no Proceed/Next capability,
and returning a nil exit callback still allows downstream execution. An
`Outcome` in the `Returned` state may contain a non-nil error. This mechanism
example does not authorize repeating Coffee writes.

## Generation and checks

Use the nested module's checks after generation:

```sh
make check-generated
make check-format
make test
make race
make lint
make check
```

For local development against sibling source modules, pass the workspace explicitly:

```sh
make generate WORKSPACE=../../../go.work
make check WORKSPACE=../../../go.work
```

`make generate` runs `atctl` for `internal/policy`, `nemoctl` for
`internal/configuration`, then `ginctl` for `cmd/coffee` and `internal/...`.
This order makes annotation schemas and Settings binders available to generated
IoC construction, native entries, proxies and event subscriptions.

The generated files are compiler-owned. Change source annotations, settings or
beans, then regenerate; do not edit `zz_*.gen.go` by hand. The generated IoC
composition contributes definitions in `init`; it does not open SQLite, start an
HTTP listener or construct application instances during package initialization.

<!-- --8<-- [end:coffee-manual] -->

[coffee-examples-coffee-internal-configuration-settings-go]: ../internal/configuration/settings.go
[coffee-examples-coffee-application-yml]: ../application.yml
[coffee-examples-coffee-internal-configuration-zz-nemo-gen-go]: ../internal/configuration/zz_nemo.gen.go
[coffee-examples-coffee-cmd-coffee-main-go]: ../cmd/coffee/main.go
[coffee-examples-coffee-internal-repository-sqlite-go]: ../internal/repository/sqlite.go
[coffee-examples-coffee-internal-infrastructure-database-go]: ../internal/infrastructure/database.go
[coffee-examples-coffee-internal-infrastructure-migration-go]: ../internal/infrastructure/migration.go
[coffee-examples-coffee-internal-service-service-go]: ../internal/service/service.go
[coffee-examples-coffee-internal-observation-logging-go]: ../internal/observation/logging.go
[coffee-examples-coffee-internal-observation-audit-go]: ../internal/observation/audit.go
[coffee-examples-coffee-internal-controller-api-go]: ../internal/controller/api.go
[coffee-examples-coffee-internal-controller-pages-go]: ../internal/controller/pages.go
[coffee-examples-coffee-makefile]: ../Makefile
[coffee-examples-coffee-cmd-coffee-zz-ioc-gen-go]: ../cmd/coffee/zz_ioc.gen.go
[coffee-examples-coffee-internal-application-application-go]: ../internal/application/application.go
[coffee-examples-coffee-internal-infrastructure-request-go]: ../internal/infrastructure/request.go
[coffee-examples-coffee-internal-application-scope-go]: ../internal/application/scope.go
[coffee-docs-design-docs-annotations-md]: ../../../docs/design/docs/annotations.md
