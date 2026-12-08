# Coffee MVC and AOP

[English](README.md) | [简体中文](README.zh_CN.md)

A Gin application for placing, preparing and collecting coffee orders. SQLite
persists orders; HTML forms and a JSON API share the generated `model.Orders`
interface proxy. Nemo binds startup configuration; IoC generates construction,
request-entry authentication, service authorization, lifecycle and event wiring.

```mermaid
flowchart TD
    Config[Structured YAML] --> Binder[Nemo binder]
    Binder --> Verifier[Replaceable bcrypt Verifier]
    Browser[Browser / REST client] --> Entry[HTTP log + Basic authentication]
    Verifier --> Entry
    Entry --> Controller[HTML / JSON Controller]
    Controller --> Proxy[model.Orders proxy]
    Proxy --> Role[Role / transition authorization]
    Role --> Service[Service]
    Service --> DB[SQLite commit]
    DB --> Events[Audit + optional receipt]
```

## Configure and run

Use the Go version in [go.mod](go.mod); no C compiler or external database server
is required. Run from `examples/coffee`. Make disables the ambient workspace by
default, and accepts `WORKSPACE=../../../go.work` when developing against local
ecosystem source.

No account or password is built in. Generate your own bcrypt hash from stdin;
this Bash example keeps the plaintext out of shell history and process arguments:

```sh
read -r -s -p 'Password: ' coffee_password
printf '\n'
printf '%s' "$coffee_password" | GOWORK=off go run ./cmd/passwordhash
unset coffee_password
```

The utility accepts one nonempty line of at most 72 bytes and prints only its hash.
Create `cafe.local.yml` from this structure, replacing every hash placeholder with
the output for that account:

```yaml
cafe:
  server:
    address: 127.0.0.1:8082
  database:
    path: coffee.db
  security:
    users:
      - name: cashier-local
        password-hash: 'PASTE_BCRYPT_HASH_FOR_THIS_ACCOUNT'
        roles: [cashier]
      - name: barista-local
        password-hash: 'PASTE_ANOTHER_BCRYPT_HASH'
        roles: [barista]
      - name: manager-local
        password-hash: 'PASTE_ANOTHER_BCRYPT_HASH'
        roles: [manager]
  features:
    receipt:
      enabled: false
```

These are configuration placeholders, not usable credentials. The default
Verifier rejects empty users, duplicate or invalid names, invalid bcrypt hashes,
missing roles and unknown roles before routes are exposed. `cafe.security.users`
requires a structured list; flat environment variables such as `USERS_0_NAME` do
not construct it. A custom `security.Verifier` Bean can supply identities through
another provider and owns its corresponding configuration validation.
An interface-returning replacement factory also declares
`+at:aop:Proxy:enabled=false`, keeping identity infrastructure outside business
advice; the integration guide shows this wiring.

```sh
make run ARGS='-config cafe.local.yml'
# Open http://127.0.0.1:8082/ and enter a configured account.
```

Basic authentication **requires TLS in deployment**. Loopback HTTP is for local
execution. The example does not implement sessions, tokens, registration, password
recovery, payments, inventory or durable event delivery.

`-config` loads a required YAML file. Without it, Nemo discovers optional
`application.yml` relative to the working directory; the checked-in file contains
no users, so the default verifier requires you to add valid accounts. `-db` and
`-address` override their bound properties; `-profile dev` selects verbose event
audit. Highest-first precedence is explicit `-db`/`-address` properties, the
`-config` file, process environment, then discovered files. For example:

```sh
make run ARGS='-config cafe.local.yml -profile dev -db /tmp/coffee.db -address 127.0.0.1:8082'
```

Enable `cafe.features.receipt.enabled` in YAML to log a pickup slip after creation.
`CAFE_FEATURES_RECEIPT_ENABLED=true` also works when the explicit `-config` file
does not already supply that property.
Conditions and account verification use startup snapshots; editing configuration
does not reselect Beans, replace accounts or reopen SQLite in a running process.

The [integration guide](docs/integration.md) explains the exact configuration,
annotation, generated proxy, error-policy, request-scope and lifecycle boundaries.

## Authentication and roles

`GET /api/menu` and `/assets/style.css` are public. Order pages (`/`,
`/orders/new`, `/orders/:id`) and all order mutations/API operations require Basic
authentication. Missing, malformed, ambiguous or incorrect credentials return
401 with `WWW-Authenticate: Basic realm="coffee", charset="UTF-8"`. A verified
account without the operation's permission receives 403.

| Operation | cashier | barista | manager |
| --- | --- | --- | --- |
| Read orders | Yes | Yes | Yes |
| Create / edit / cancel | Yes | No | Yes |
| Prepare / ready / collect | No | Yes | Yes |
| Delete cancelled orders | No | No | Yes |

Roles are assigned by the verifier, never by client role/actor headers. The
authentication aspect runs before Controller body parsing. Permission checks run
in the `model.Orders` proxy before the Service target, SQLite or event publication.
A direct IoC interface call still needs a trusted Principal; a successful mutation
also needs its request scope and correlation context. Constructing a raw Service
bypasses advice. HTML buttons reflect workflow state; server authorization remains
authoritative when a displayed action is not allowed for the current role.

## Orders and requests

```mermaid
stateDiagram-v2
    [*] --> Placed
    Placed --> Preparing: prepare
    Preparing --> Ready: ready
    Ready --> Collected: collect
    Placed --> Cancelled: cancel
    Preparing --> Cancelled: cancel
    Ready --> Cancelled: cancel
    Cancelled --> [*]: delete
```

Only Placed orders can change customer, coffee or quantity. Every mutation after
creation needs the current version. SQLite checks version and source state in one
transaction; stale edits and duplicate pickups return 409. Only Cancelled orders
can be deleted. Collected orders remain queryable. The fixed menu uses integer
cents: Espresso $2.50, Americano $3.00 and Latte $3.50; quantity is 1–100.

| Method | Endpoint | Input/result |
| --- | --- | --- |
| GET | `/api/menu` | Public fixed menu |
| POST | `/api/orders` | `customer`, `coffee`, `quantity`; 201 and Location |
| GET | `/api/orders` | `status`, `limit` (1–100, default 20), nonnegative `offset` |
| GET | `/api/orders/:id` | Order snapshot and version |
| PUT | `/api/orders/:id` | Editable fields and `version` |
| POST | `/api/orders/:id/prepare`, `/ready`, `/collect`, `/cancel` | `version` |
| DELETE | `/api/orders/:id?version=N` | Delete Cancelled; 204 |

`curl --user account` prompts for the configured password, keeping it out of the
command line. These examples assume the account names above:

```sh
curl http://127.0.0.1:8082/api/menu
curl --user cashier-local -i http://127.0.0.1:8082/api/orders \
  -H 'Content-Type: application/json' \
  -d '{"customer":"Ada","coffee":"latte","quantity":2}'
curl --user cashier-local http://127.0.0.1:8082/api/orders/1
curl --user cashier-local -X PUT http://127.0.0.1:8082/api/orders/1 \
  -H 'Content-Type: application/json' \
  -d '{"customer":"Ada","coffee":"espresso","quantity":2,"version":1}'
curl --user barista-local http://127.0.0.1:8082/api/orders/1/prepare \
  -H 'Content-Type: application/json' -d '{"version":2}'
curl --user barista-local http://127.0.0.1:8082/api/orders/1/ready \
  -H 'Content-Type: application/json' -d '{"version":3}'
curl --user barista-local http://127.0.0.1:8082/api/orders/1/collect \
  -H 'Content-Type: application/json' -d '{"version":4}'
```

Replace the sample ID and versions with response values. API mutation bodies use
JSON except DELETE's version query. Unknown JSON fields, trailing values, invalid
bounds and bodies over 16 KiB are rejected. Authenticated input errors return 400,
missing orders 404, conflicts 409, unsupported media 415 and unexpected operational
errors 500 with bounded public messages. Go's `http.CrossOriginProtection` rejects
unsafe browser cross-origin writes. HTML mutations use POST/redirect/GET; templates
and CSS are embedded. SQLite data survives restart; no orders are seeded.

## Generated boundaries, logs and events

[Policy metadata](internal/policy/annotations.go) declares `Authenticated`,
`RequestLogged` and `RequiresPermission`. File-local annotation aliases resolve
those ordinary method annotations; they are not framework builtin security
policy. [Aspects](internal/aspect) match their canonical identities, inspect typed
permission attributes, and use a typed `model.Change` binding for workflow roles.
[Service](internal/service/service.go) explicitly exposes
[model.Orders](internal/model/orders.go); Controllers inject that interface. The
contract lives in `model` so the Aspect and generated Service proxy can depend on
it without an import cycle. The [guide](docs/integration.md) shows generation order,
pointcuts, Bean aliases, native handler bridging and replaceable integrations.

The request log aspect annotates one request-owned record before authentication.
Outer completion middleware emits one `http.request` record after response
handling, recovery and scope cleanup. It records method, matched route pattern,
actual final status, duration, server request ID, operation, verified actor and a
bounded failure category. Unmatched paths use `unmatched`. It never logs
Authorization, cookies, passwords, request bodies, raw queries or raw error text.
An Around return value is not used to guess HTTP status.

Service writes execute once and publish typed `OrderChanged` only after commit.
Event audit and receipt delivery are separate from access logging. Audit order is
100, optional receipt order 200. In the `dev` profile the event audit includes the
full order, including customer details; the fallback logs action, order ID and
correlation ID. Listener failures do not turn committed orders into failed writes.
Delivery is synchronous and best effort, with no outbox or automatic retry.

The smaller [standalone AOP example](../aop) demonstrates `success`, `denied` and
explicit `retry` scenarios: one, zero and three target calls respectively. Its
Observe binding counts exits per attempt because it is inside Retry; Observation
is optional and does not advance execution. Coffee does not retry writes.

## Lifecycle and verification

IoC prepares the Nemo Environment before evaluating conditions. The Settings
Bean binds that snapshot before consumers open resources. `Database.Init` opens
the pool, `Migration.Init` prepares tables, and `DependsOn=databaseMigration` delays
the repository factory until migration completes. A request Provider resolves
`model.Operation` from the caller's Request scope, without storing Gin context in
a Bean. HTTP drains before application/database cleanup; startup failure closes
already-owned resources.

```sh
make generate
make check
make build
# Explicit source workspace, when needed:
make check WORKSPACE=../../../go.work
```

`make generate` runs annotation schema generation, Nemo binding, then Gin/IoC
composition. Generated files stay with their source. `make check` covers format,
notices, module consistency, vet, unit/integration coverage, race, lint and generated
freshness. Use [examples/gin](../gin/README.md) for a smaller request-scope sample.
