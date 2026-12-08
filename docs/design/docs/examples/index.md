# Application examples

Examples cover container composition, HTTP request scopes and MVC application
assembly. Each directory contains executable source and generation commands.
Coffee requires a private account configuration before startup.

```mermaid
flowchart LR
    Core[Hello: construction and lifecycle] --> Gin[Gin: HTTP request scopes]
    Gin --> Coffee[Coffee: secured MVC]
    AOP[AOP: success / denied / retry] --> Coffee
    Events[Events: typed subscriptions] --> Coffee
    Env[Environment: configuration] --> Coffee
```

| Example | Capabilities | Module / execution |
| --- | --- | --- |
| [AOP](aop.md) | Typed normalization, policy rejection, optional observation and explicit retry; target counts 1 / 0 / 3 | Root module: `GOWORK=off go run ./examples/aop -scenario success` (`denied`, `retry` also available) |
| [Hello](https://github.com/longxi-go/ioc/tree/main/examples/hello) | Constructor/field injection, request Provider, startup and cleanup | Root module: `go run ./examples/hello` |
| [Events](https://github.com/longxi-go/ioc/tree/main/examples/events) | Typed subscriptions and listener ordering | Root module: `go run ./examples/events` |
| [Environment](https://github.com/longxi-go/ioc/tree/main/examples/environment) | Prepared Environment and typed configuration access | Root module: `go run ./examples/environment` |
| [Prerequisites](https://github.com/longxi-go/ioc/tree/main/examples/prerequisites) | Named initialization prerequisites | Root module: `go run ./examples/prerequisites` |
| [Gin integration](gin.md) | Generated HTTP routing, singleton Provider, per-request identity and cleanup | Independent module: `cd examples/gin && make run` |
| [Coffee MVC and AOP](coffee.md) | Nemo account binding, replaceable Basic/bcrypt verifier, role advice, final request logs, SQLite, HTML/REST and typed events | Independent module: configure accounts, then `cd examples/coffee && make run ARGS='-config cafe.local.yml'` |

[Gin](gin.md) manages Request scopes around handler execution. [Coffee](coffee.md)
adds protected native entries and a generated `model.Orders` proxy to Nemo
configuration, repositories, views, conditional listeners and HTTP server shutdown.
`GET /api/menu` and static CSS remain public. Deploy Basic authentication behind
TLS; the loopback HTTP endpoint is for local execution.

Gin and Coffee declare their own dependencies in `go.mod`. Run generation and
checks from their respective directories; root `go test ./...` does not enter
nested modules. Their Makefiles default to `GOWORK=off` and select the compilers matching their module
requirements. No sibling checkout or local `replace` directive is required.

The [quick start](../quick-start.md) introduces the generation workflow; the
[annotation reference](../annotations.md) defines annotation attributes and constraints.
