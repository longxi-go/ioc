# ioc

[English](README.md) | [简体中文](README.zh_CN.md) | [Online manual](https://longxi-go.github.io/ioc/)

ioc generates dependency injection and lifecycle calls from annotations in Go
comments. The `ioctl` compiler analyzes Go types and generates construction,
private field injection and typed lookup code. Runtime wiring uses neither
reflection nor unsafe. Shared contracts are defined by
[gosr](https://github.com/longxi-go/gosr).

```mermaid
flowchart TD
    S[Go types and annotations] --> G[ioctl: analyze and generate]
    G --> B[Go build: compile adapters and application plan]
    B --> I[init: register definitions]
    I --> E[Context construction: prepare Environment]
    E --> C[Start: select and bind the active graph]
    C --> R[Construct, initialize and start instances]
```

Use **Go 1.27.0 or later**. See [go.mod](go.mod) for pinned dependencies.
Build the CLI and run the complete examples from a checkout:

```sh
make build
make generate
go run ./examples/hello
go run ./examples/events
make check-generated
```

The hello program prints `hello from static IoC (request-1)`; the event program
prints `audit order-42`, then `notify order-42`. They demonstrate startup and
cleanup, private injected interfaces, caller-scoped providers and typed events.

Source annotations use `+at:<namespace>:<Definition>`. Gosr's portable IoC
and HTTP definitions support builtin shorthand,
including `+at:ioc:Bean` and `+at:http:Controller`. Explicit file-local aliases
and full package/type references remain valid. The [annotation reference](docs/design/docs/annotations.md) lists every
definition, attribute, target and repetition rule.

```go
// +at:ioc:Component
// +at:ioc:Expose=contracts.Greeter
type Greeting struct {
    // +at:ioc:Inject
    repository contracts.Repository
    // +at:ioc:Inject
    request gs.Provider[*Request]
}
```

Imports and complete declarations are in [examples/hello](examples/hello).
Generated `init` functions register definitions and application plans without
creating instances. Each application context manages its own instances; call
`Start` and close the context on every exit path. Constructors, Init and Start
receive the current operation's Context. Stop and Destroy use the container's
cleanup Context. Do not retain callback contexts; Context fields cannot be injected.

Custom Schema owners can generate `annotation.Annotation` identity methods with
`atctl`. See [runtime Schema methods](docs/design/docs/annotations.md#runtime-schema-methods) for generation order and ownership.

## Application examples

| Example | Coverage | Guide |
| --- | --- | --- |
| [Gin integration](examples/gin/) | Generated HTTP routing, request Provider and scope cleanup | [Gin request scopes](examples/gin/README.md) |
| [Coffee MVC](examples/coffee/) | Nemo binding, SQLite, HTML/REST, generated authentication and authorization, conditional Beans and events | [Coffee application integration](examples/coffee/docs/integration.md) |

Both are independent modules; run `make check` in each directory. Gin runs with
`make run`. Coffee requires the accounts described in its guide, then starts with
`make run ARGS='-config cafe.local.yml'`. The
[example index](docs/design/docs/examples/index.md) lists all applications.

## Container capabilities

The [quick start](docs/design/docs/quick-start.md) builds a complete application.
The [annotation reference](docs/design/docs/annotations.md) covers all annotations,
including targets, defaults, repeatability and invalid combinations.

| Capability | Supported behavior |
| --- | --- |
| Selection | Explicit contracts, names/aliases, qualifiers, unique primary; Bean conditions and selection reports |
| Dependency access | T, Optional[T], []T, and Provider wrapping each; other operator nesting is rejected |
| Scope | Per-application singleton, explicit request/custom scopes, prototype leases |
| Lifecycle | Typed Init/Start/Stop/Destroy hooks, startup rollback and repeatable close |
| Initialization prerequisites | Named/alias depends-on targets finish Init before dependent construction, including lazy targets |
| Events | Typed synchronous listeners, instance ordering and lifecycle barriers |
| Configuration | Built-in Nemo Environment, Gosr interface injection, startup snapshot conditions and profiles |
| HTTP | Controller and route annotations, typed Gin bridges and request scope integration in a separate adapter module |
| AOP | Static method Pointcuts, a common FunctionInterceptor chain, typed argument slots, observation and owner-controlled replay |
| Composition | Library-owned adapters/metadata, application-owned entry plan and query dispatch |

[Generated AOP](docs/design/docs/aop.md) covers Aspect, Pointcut, Around,
`FunctionInvocation`, `ProceedWith`, observation and HTTP entry behavior. The [AOP application](docs/design/docs/examples/aop.md)
contains an executable annotation-driven chain.

Conditional registrations use explicit attributes:

```go
// +at:ioc:Bean
// +at:ioc:ConditionalOnMissingBean:type=ordercontracts.Repository
func DefaultRepository() ordercontracts.Repository {
    return &MemoryRepository{}
}
```

`ConditionalOnMissingBean` keeps this definition only when no accepted definition
exposes `ordercontracts.Repository`; with no `type` or `name`, the declared
result type is inferred. `ConditionalOnBean` requires each specified type or name to exist.
`ConditionalOnProperty` evaluates structured property predicates on the startup
Environment snapshot. `Profile` selects definitions using bootstrap-selected
profiles. Nemo prepares the default Environment before ordinary Bean creation.
Property sources, precedence, injection and refresh rules are described in the
[Environment guide](docs/design/docs/environment.md). These conditions select definitions before construction;
they do not test instance readiness. `app.ConditionReport()` inspects selection
without constructing Beans. The [condition reference](docs/design/docs/annotations.md)
defines annotation effects, value matching, ordering and diagnostics.

Use `+at:ioc:DependsOn=databaseMigration` when another Bean must finish construction
and Init before this factory runs, without injecting that Bean. Targets use
names or aliases; repeat the annotation for multiple targets. See the runnable
[prerequisites example](examples/prerequisites) and
[scope and lifecycle rules](docs/design/docs/annotations.md#initialization-prerequisites).
`Primary` resolves single-valued dependency ambiguity; it does not arbitrate
condition cycles. `BeanDefinition.Order` sorts collections. Event ordering uses
listener instances and method-level `+at:ioc:Order`; neither controls conditional registration.

Libraries run `ioctl generate --library` and publish their generated adapters,
`ioc/module.json` and importable index with module source. Applications compose
them without a handwritten runtime module list:

```sh
.tmp/bin/ioctl generate --entry ./cmd/server --roots ./app/...
.tmp/bin/ioctl check --entry ./cmd/server --roots ./app/...
.tmp/bin/ioctl explain --entry ./cmd/server --roots ./app/...
.tmp/bin/ioctl graph --entry ./cmd/server --roots ./app/...
```

These commands use `cmd/server` as the entry and `app/...` as the generation roots.
`check`, `explain` and `graph` do not write source. Dependency caches, vendor and
foreign replacement modules remain read-only. Consumer source/type compatibility
is checked; compatible portable libraries may be reused across build environments.
Each library publication is checked against the consumer's build environment;
incompatible variants require regeneration. See
[architecture](docs/design/docs/architecture.md) for generation, concurrency,
ownership and compatibility rules, and [events](docs/design/docs/events.md) for
delivery and ordering.

Dynamic graph refresh, automatic configuration rebinding, early-exposed circular objects and arbitrary method interception are outside the
current container. Public APIs use the module version. Generated Bean registrations
use a separately checked schema/ABI. Upgrade the CLI and runtime together and
regenerate application/library output when that ABI changes. Version 0.x may introduce API
changes between minor versions; pin versions and review changes when upgrading.
The [roadmap](docs/roadmap.md) separates current capabilities from future work.

## HTTP and Gin

Declare Controllers and HTTP routes in source comments. The adapter-enabled
`ginctl` generates typed route registration:

```go

// +at:http:Controller:name=healthController
// +at:http:Request:path=/api/v1/
type HealthController struct{}

// +at:http:Get=/healthz
func (*HealthController) health(ctx *gin.Context) {
    ctx.Status(http.StatusOK)
}
```

This declaration maps `GET /api/v1/healthz` and requires imports for `net/http`
and Gin. The adapter is a separate module,
`github.com/longxi-go/ioc/adaptors/gin`; the root module does not depend on Gin.
See the [HTTP and Gin guide](docs/design/docs/http.md), the
[Gin integration](examples/gin/README.md) and the
[Coffee MVC application](examples/coffee/docs/integration.md).

## Development and verification

```sh
make setup
make format
make check-format
make check
make check-adapters
make docs-build
```

`make check` includes module consistency, source/license/format gates, vet,
coverage tests, shuffled race tests, golangci-lint and generated-output freshness.
Formatting delegates to pinned [golayout](https://github.com/longxi-go/golayout);
generators use its `pkg/format` API. Install the linter version configured in
[Quality](.github/workflows/quality.yml). See the
[development guide](docs/design/docs/development.md) for prerequisites and checks.

The [bilingual manual](docs/design/README.md) supports local preview with
`make docs-serve`. The hosted manual is
[ioc Guide](https://longxi-go.github.io/ioc/).
