# AOP scenarios

[English](README.md) | [简体中文](README.zh_CN.md)

<!-- --8<-- [start:aop-manual] -->

`examples/aop` is an executable in the root module. It exposes `Orders`, declares
an `Audited` method annotation and registers one `OrderAspect`. Three scenarios
separate ordinary execution, policy rejection and explicit transient retry.

```mermaid
flowchart TB
    C[Orders.Get] --> A[Authorize · order -200]
    A -->|denied| D[errDenied · no target call]
    A -->|allowed| N[Normalize · order -100]
    N --> R[Retry policy · order 0]
    R --> O[Observe · order 100]
    O --> M[Memory.Get]
```

## Run

From the repository root:

```sh
go run ./examples/aop
go run ./examples/aop -scenario denied
go run ./examples/aop -scenario retry
```

The commands produce these respective lines:

```text
scenario=success value="order:42" target_calls=1 observations=1 result=success
scenario=denied value="" target_calls=0 observations=0 result=denied
scenario=retry value="order:42" target_calls=3 observations=3 result=success
```

`-scenario success` is equivalent to omitting the flag. Each run creates, starts
and closes a fresh application graph; target and observation counts do not carry
over to another run. Scenario selection travels with the invocation Context and
does not mutate singleton policy state.

| Scenario | Behavior | Target calls | Observed returns |
| --- | --- | --- | --- |
| `success` | Normalize the empty ID to `42`, then return successfully | 1 | 1 |
| `denied` | Authorize returns `errDenied` without Proceed | 0 | 0 |
| `retry` | Two `errUnavailable` returns, then success; three total attempts | 3 | 3 |

The denied command exits successfully because denial is its expected outcome.
Invalid arguments or scenarios, unexpected business/framework failures, output
failures and cleanup failures fail the command. This policy uses a deterministic
scenario value; the [Coffee application][aop-example-coffee] implements HTTP
credential verification and service permissions.

## Declaration and generation

| Source | Responsibility |
| --- | --- |
| [metadata.go][aop-example-metadata] | Defines the `Audited` Schema and its `value` attribute |
| [orders.go][aop-example-orders] | Declares the exposed `Orders` interface, its method annotation and `Memory` target |
| [aspects.go][aop-example-aspects] | Registers the Aspect, declares the Pointcut, authorizes calls and normalizes typed input |
| [replay.go][aop-example-replay] | Implements explicit Replay and the transient-error classifier |
| [observation.go][aop-example-observation] | Reads effective metadata and returns an optional exit callback |
| [counts.go][aop-example-counts] | Owns application-local atomic diagnostic counters |
| [main.go][aop-example-main] | Selects the scenario, manages application lifetime and retrieves the exposed interface |

`orders.go` uses `+at:custom:Audited` to refer to the Schema in the same Go
package without an annotation import. The named Pointcut below uses a separate
expression grammar; its explicit `self` import remains file-scoped:

```go
// +annotation:import:alias=self,path="github.com/longxi-go/ioc/examples/aop"
package main

// +at:aop:Pointcut="@annotation(self.Audited)"
func (*OrderAspect) audited() {}
```

The import declaration is file-scoped and precedes the package declaration in
`aspects.go`. Every Advice binding uses `value="audited()"`. `Memory` exposes `Orders` with `+at:ioc:Expose=Orders`;
callers obtain that interface from ApplicationContext and invoke its generated
proxy. The target calls neither Advice nor a dispatcher.

Regenerate from the repository root after changing declarations:

```sh
atctl generate --roots ./examples/aop
ioctl generate --entry ./examples/aop --roots ./examples/aop/...
```

Run `atctl` first to generate the custom Schema's identity and readers, then
`ioctl` to generate the application graph and typed proxy. Commit generated files
with their sources. The root Makefile includes generation and freshness checks.
Run the sample tests with `go test -race ./examples/aop`.

| Binding | Order | Invocation behavior |
| --- | --- | --- |
| `Authorize` | -200 | `FunctionInterceptor`; returns `errDenied` without `Proceed` in the denied scenario |
| `Normalize` | -100 | Reads the ID with `ValueAs[string]`, replaces the argument slot and calls `ProceedWith` once |
| `Retry` | 0 | Uses `ReplayFunctionInvocation` only in the retry scenario; the policy allows three total attempts |
| `Observe` | 100 | Observation; reads `Audited` and counts exits whose state is `aop.Returned` |

All Around methods implement the same `aop.FunctionInterceptor` contract regardless
of the intercepted method signature. The generated proxy retains the declared
business signature and packs its arguments and non-error results into typed
`aop.Value` slots for the interceptor boundary. Normalize passes the updated
argument snapshot downstream rather than changing a shared argument list.
Context identity, cancellation and ownership remain governed by the
[AOP contract][aop-example-reference].

## Retry and result propagation

Only the `retry` scenario enables repeated attempts. Its classifier uses
`errors.Is(err, errUnavailable)`, and the limit includes the first attempt.
Replay re-enters Observe and the target, not the outer authorization or
normalization nodes. Generated proxies do not infer a retry policy.

The target returns `(value, targetCallCount, error)`. The second result counts
entries on the application's target, not an attempt-local ordinal. Normalize and
Retry preserve the complete last returned tuple, including partial values on
error. An invalid ID returns `errInvalidOrder` and a partial value such as `"order:invalid"`; it is not
classified as transient and therefore returns after one target call. On normal
exhaustion, Retry retains the original last error rather than replacing it with
an exhaustion wrapper. Actual cancellation, owner closure or cleanup failure can
add a framework stopping cause; [failure and replay][aop-example-failures] defines
those boundaries.

The simulated transient failures accumulate on the target instance. Fresh graph
ownership makes the CLI scenarios deterministic; this target is not a storage
client or a production failure policy.

## Optional observation

`+at:aop:Observe` is optional instrumentation. It does not initiate retries,
replace results or reject calls. Its callback receives no Next or Replay
capability; the framework advances downstream after the entry method returns.
Returning nil omits exit work and does not short-circuit the target.

This observer uses `aop.Lookup[Audited](observation.Signature())` and installs an exit callback
only when the annotation exists and has a non-empty label. Its counter includes
Returned errors as well as successful returns. The two transient failures and
final success therefore produce three observations. Panicked and Aborted exits
are distinct states and are not counted by this example's callback.

Because Observe is inside Retry, each entered attempt has its own exit. An
observer outside Retry sees one aggregate exit for the complete operation; an
observer inside an outer rejected path is never entered. Removing this binding
leaves authorization, typed normalization, retry and business results intact.
See the [observation contract][aop-example-observation-contract] for exit callback
panic and lifetime rules.

The observation callback records counters, not argument snapshots, raw error
messages or credentials. Production observers should select non-sensitive metadata
rather than serialize `Args()` or request headers and bodies. Argument snapshots are
shallow; reading them does not transfer ownership or make referenced objects
immutable.

The [Gin example][aop-example-gin] covers request ownership; [Coffee][aop-example-coffee]
combines generated entry interception, HTTP authentication and service authorization.

<!-- --8<-- [end:aop-manual] -->

[aop-example-reference]: https://longxi-go.github.io/ioc/aop/
[aop-example-failures]: https://longxi-go.github.io/ioc/aop/#failure-and-replay
[aop-example-observation-contract]: https://longxi-go.github.io/ioc/aop/#observation
[aop-example-coffee]: ../coffee/README.md
[aop-example-gin]: ../gin/README.md
[aop-example-metadata]: metadata.go
[aop-example-orders]: orders.go
[aop-example-aspects]: aspects.go
[aop-example-replay]: replay.go
[aop-example-observation]: observation.go
[aop-example-counts]: counts.go
[aop-example-main]: main.go
