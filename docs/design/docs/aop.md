# Generated AOP

```mermaid
sequenceDiagram
    participant Caller
    participant Proxy as Generated proxy
    participant Host as Container owner
    participant Interceptor as FunctionInterceptor
    participant Target
    Caller->>Proxy: Orders.Get(ctx, id)
    Proxy->>Host: Admit actual target owner
    Proxy->>Interceptor: Invoke(FunctionInvocation)
    Interceptor->>Proxy: ProceedWith(ctx, replacement arguments)
    Proxy->>Target: Get(effectiveContext, replacementID)
    Target-->>Interceptor: InvocationResult
    Interceptor-->>Proxy: mapped or original InvocationResult
    Proxy->>Host: Release after node cleanup
    Proxy-->>Caller: complete return tuple
```

IoC compiles Aspect declarations and Pointcuts into typed Go proxies. Runtime
assembly selects active Advice Beans and freezes their order; business dispatch
does not use reflection. The executable [AOP example](examples/aop.md) combines
annotation lookup, parameter replacement, observation and bounded retry. The
default `success` scenario calls the target once and observes one return. `denied` calls neither the target nor its inner
observer; explicit `retry` calls and observes the target three times. Each run
owns a fresh application graph. The example's `Authorize` policy is deterministic;
the [Coffee application](examples/coffee.md) provides HTTP authentication and
service authorization.

## Annotation reference

These Gosr schemas use the builtin `aop` namespace. Full package/type references
and explicit aliases identify the same definitions. None is repeatable.

| Annotation | Target | Attributes and behavior |
| --- | --- | --- |
| `+at:aop:Aspect` | Struct | Optional `group`; declares a source of Advice, does not register a Bean |
| `+at:aop:Pointcut` | Receiver method with no parameters or results and an empty body | Required `value`; names a validated selector |
| `+at:aop:Around` | Receiver method | Required `value`; optional integer `order` |
| `+at:aop:Observe` | Receiver method | Optional observation binding; required `value`, optional integer `order`; signature `func(aop.Observation) aop.ObservationExitFunc` |
| `+at:aop:Proxy` | Struct or factory | `enabled=true`, `metadata=full`, optional `implementations` type references |

Register an Aspect using `Component` or a Bean factory. Conditions and Scope apply
to that registration. `group` is descriptive assembly metadata, not a request
Scope or an HTTP execution switch.

```go
// +at:ioc:Component
// +at:aop:Aspect:group=orders
type Audit struct{}

// +at:aop:Pointcut="execution(Orders.Get)"
func (*Audit) reads() {}

// +at:aop:Around:value="reads()",order=100
func (*Audit) Invoke(invocation aop.FunctionInvocation) aop.InvocationResult {
	return invocation.Proceed()
}
```

Every Around binding uses the same `FunctionInterceptor.Invoke` signature,
independent of the intercepted method's Go signature. Generated bridges pack
declared arguments and non-error results into `aop.Value` slots and emit ordinary
typed Go assignments at the target boundary. An interceptor that changes an
argument reads it with `aop.ValueAs[T]`, replaces the slot with
`argument.WithValue(aop.ValueOf(value))`, and calls `ProceedWith` with the
effective Context and argument snapshot. The caller's original value arguments
are not modified.

`InvocationResult.Values` contains the full non-error result tuple. `Err` is the
method's required final `error` result. Returning a non-nil `Err` with no Values
short-circuits the remaining chain and supplies zero values for the other
results. A successful short circuit must provide every declared non-error result.
An incompatible result shape is rejected as `aop:invalid_result`.

## Observation

`+at:aop:Observe` selects a method for entry/exit observation, such as logging,
latency measurement or tracing. It is optional: Pointcuts and Around Advice do
not require an Observe binding. The annotated method's name is unrestricted;
its signature must be `func(aop.Observation) aop.ObservationExitFunc`.

The method receives the logical method's Signature and shallow argument
snapshots. After it returns, the framework advances the downstream chain once.
Its returned callback runs once when that chain segment exits; returning nil
omits exit observation. The observer receives no Next or Replay capability and
cannot return a rejection error or replace business results. Use Around for
argument replacement, short-circuiting, error mapping or explicit retry. Reference
values in argument snapshots retain Go's shared-data semantics; observation does
not make the referenced objects immutable. Observers should select non-sensitive
metadata rather than serialize `Args()`, credentials, request headers or bodies.
The executable example records counters without exposing argument snapshots.

| Exit state | Meaning |
| --- | --- |
| `aop.Returned` | Downstream returned, including a non-nil error. `Outcome.Error()` reads the propagated error; Returned alone does not indicate success. |
| `aop.Panicked` | Downstream exited with an unrecovered panic; `Outcome.Panic()` retains its value. |
| `aop.Aborted` | Downstream terminated without returning or propagating a panic, such as through `runtime.Goexit`. |

Observe shares the ordered chain with Around. An observer inside Retry observes
each entered attempt; outside Retry it observes the aggregate exit. An outer
short-circuit skips observers it never enters. An entry callback panic prevents
downstream execution. After a downstream return, an exit callback panic propagates.
During a downstream panic or Aborted exit, an additional callback panic is reported
independently, preserving the original panic or goroutine termination.

## Pointcuts and effective metadata

| Form | Meaning |
| --- | --- |
| `@annotation(audit.Audited)` | Effective method annotation with canonical Schema identity |
| `execution(Orders.Get)` | Method on an explicitly exposed interface |
| `execution(Orders.*)` | All methods on that interface |
| `reads()` | Named Pointcut on the same Aspect |
| `!x`, `x && y`, `x || y`, `(x)` | Exclusion, conjunction, disjunction and grouping |

References resolve in their source file, using actual Go imports and explicit
annotation imports. Unknown references, cycles, invalid branches and unsupported
syntax are diagnosed even when unused or hidden behind a logical short circuit.
This is a static metadata language, not Spring's general execution expression or
SpEL language. Dynamic conditions belong inside Advice.

One Bean and method name identify one logical method across its exposed
interfaces. A binding matching several memberships appears once. Distinct
bindings remain distinct, including two Advice methods on the same Aspect.
Interface and implementation annotations form the effective metadata. Equivalent
occurrences fold with retained source positions; conflicting values fail
generation. Repeatability does not imply union across declarations.

`aop.Lookup[audit.Audited](invocation.Signature())` retrieves a concrete
annotation value. `Signature` is an interface and Gosr's `FunctionSignature` is
its compiler-described implementation. The query is a package function because
Go interfaces cannot declare generic methods. `invocation.Arguments()` returns shallow snapshots with static type
descriptors. Replace an argument by updating its `Argument` value and pass the
snapshot to `ProceedWith`; there is no global mutable argument list. Pointer,
map and slice mutations retain Go's normal visibility.

## Proxy publication and lifecycle {#proxy-publication-and-lifecycle}

Own concrete Beans are automatically proxied when a Pointcut selects an exposed
business method. Callers retrieve the exposed interfaces. Raw concrete pointers
are not published as alternate routes around the proxy. Self-invocation on the
raw receiver, constructors, lifecycle callbacks and event callbacks do not pass
through the business chain.

Third-party result types require explicit `Proxy`; `enabled=false` opts out.
An opaque interface factory requires `implementations={Memory,Remote}` for full
metadata, or explicit `metadata=interface`. Full mode checks each permitted
implementation and selects its own metadata and bindings; an undeclared returned
type fails construction. Interface-only mode does not invent implementation
annotations. Dependency sources stay read-only; generated owner bridges preserve
private Advice access. Cross-module target contracts must be accessible from the
application package.

Raw Init completes before proxy publication. Start, Stop and Destroy still own
the raw target. Startup business calls require the active startup Context; this
does not imply every dependency has completed Start. Closing rejects new calls
and waits for admitted work and cleanup. Request proxies require their actual
request owner, not merely another Scope of the same kind. Proxied methods on a
named Scope require a leading `context.Context`; generation rejects methods
that cannot carry the caller's owner identity. Native HTTP entries receive that
Context from the route boundary. Singleton and prototype methods may retain
Context-free signatures when the selected Advice is compatible and does not
require a named Scope.

PriorityOrdered bindings precede ordinary bindings, then Order increases, then a
stable binding ID breaks ties. Explicit `order=0` selects ordinary ordering and
does not inherit PriorityOrdered from the Advice instance. Without explicit
order, a compatible direct singleton supplies ordering; deferred request and
prototype Advice are not instantiated for sorting. Instance reuse and cleanup
follow their registered Scope. Prototype Advice is released at node exit;
request Advice remains owned by the request.

Singleton `BeforeAssemblyProcessor` and `AfterAssemblyProcessor` implementations
receive detached method/group/binding metadata before sorting and after freezing.
They are resolved through the ordinary allocation graph; cycles and failures
prevent publication. They do not intercept individual calls.

## Failure and replay {#failure-and-replay}

Ordinary Proceed is single-use and expires when the interceptor exits. Concurrent,
repeated, foreign-Context or late use returns a typed `aop:protocol_misuse` error
through `InvocationResult.Err`; framework protocol violations do not use panic.
Panics from target methods and Advice retain their normal Go propagation
semantics. Derived Context values are allowed, but required cancellation,
deadline and owner constraints remain active, including when
`context.WithoutCancel` is supplied.

Business partial results and errors remain intact unless an Advice maps them.
Panic identity is preserved while framework resources are released. Observation
exit callbacks see a stable Returned, Panicked or Aborted Outcome. A second
callback panic during an existing panic is reported independently. Cleanup
callbacks are isolated; remaining cleanup still runs. The default diagnostic sink
uses slog; `context.WithAOPReporter` on managed context options replaces it without
entering Advice or business events.

Replay requires the optional `aop.ReplayFunctionInvocation` capability and a leading
Context/trailing error method. Call `Replay(ctx, arguments)` for fresh downstream
nodes. `pkg/aop.RetryInvocation`
requires a positive total attempt limit and an explicit error predicate. It retries
eligible non-nil errors only; it neither recovers panic nor retries Aborted.
Nested retry budgets are independent. Backoff is cancellable and rechecks owner
and cleanup gates before the next attempt. Normal exhaustion returns the last
tuple and original error; an actual interruption adds its cause. Attempt cleanup
failure prevents further replay along active ancestors, even after error mapping.

## HTTP entry {#http-entry}

The Gin adapter maps the effective `*http.Request` and Gin response writer to
Gosr's `web.Request` and `web.Response` interfaces. Advice on a Controller or a
downstream Service can use `web.Lookup(ctx)`; the binding follows the request
Context and expires when the synchronous entry returns. Gosr does not expose Gin
or `net/http` types to Advice.

Native Gin methods keep `func(*gin.Context)`. The generated route bridge uses a
separate Context/error entry, allowing common Around to reject before calling the
Controller. Use a method annotation Pointcut for these native entries. The
adapter aborts later Gin handlers after a direct response is committed and the
AOP chain unwinds. An Advice may stage a status and write or commit a direct
response, then omit `Proceed`/`Next` when its declared result permits short
circuiting. Staging a status alone does not commit the response. A propagated
error before commitment is mapped through `router.BoundaryOptions.Policy`; the
default is HTTP 500. A policy failure before commitment is reported and receives
a generic 500 fallback. Errors after commitment are reported without rewriting
the response. An ignored Service error is not automatically an entry rejection;
Controller error handling remains explicit.
