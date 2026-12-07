# AOP application

```mermaid
flowchart TB
    A[Orders.Get with empty ID] --> N[Normalize: ID 42]
    N --> R[Retry: at most 3 attempts]
    R --> O[Observe: one entry per attempt]
    O --> M[Memory.Get]
    M --> F[Two transient errors then success]
```

`examples/aop` is an executable application in the root module. It exposes
`Orders`, declares an `Audited` method annotation and registers one `OrderAspect`.
The generated proxy replaces the empty ID, retries the explicitly classified
storage error and records each downstream exit.

From the repository root:

```sh
go run ./examples/aop
# order:42 attempts=3 observations=3
go test -race ./examples/aop
```

## Declaration and generation

`orders.go` owns the business contract and the custom Schema. `aspects.go` owns
the Pointcut and three independent bindings. `main.go` starts the container and
retrieves `Orders` through its generated type query. The business target has no
dependency on Advice or a dispatcher.

```sh
atctl generate --roots ./examples/aop
ioctl generate --entry ./examples/aop --roots ./examples/aop/...
```

Run `atctl` first because the custom Schema needs its owner identity and reader
methods. Commit generated files with their sources. The root Makefile includes
both generation and freshness checks.

| Binding | Order | Behavior |
| --- | --- | --- |
| `Normalize` | -100 | Uses typed Next to replace an empty ID |
| `Retry` | 0 | Uses explicit typed Replay; three total attempts, including the first |
| `Observe` | 100 | Reads the `Audited` label and counts exits with `Outcome.State() == aop.Returned`, including returned errors |

Retry re-enters Observe on every attempt, but does not re-enter the outer
Normalize binding. The first two attempts return `errUnavailable` and the third
succeeds; all three have the Returned state, so `observations=3` counts returns,
not successes. The observer does not initiate the retries.

Observe is optional. It demonstrates Signature annotation lookup and an exit
callback. Without an Observe binding, the generated chain still contains
Normalize and Retry; no observation callback runs. An observer outside Retry
receives one exit for the complete operation instead of one per
attempt. See [Observation](../aop.md#observation) for the callback contract.

`atomic.Int32` protects shared singleton counters. Invocation
parameters, results and retry bookkeeping are local to each call. The simulated
target's first two failures are global to that target instance; this is not a
production retry policy.

The [AOP reference](../aop.md) defines selection, ordering, Scope, failure,
Context and HTTP-entry behavior. The [Gin](gin.md) and [Coffee](coffee.md)
applications demonstrate independent routing and request ownership integration.
