# 生成式 AOP

```mermaid
sequenceDiagram
    participant Caller as 调用方
    participant Proxy as 生成代理
    participant Host as 容器所有者
    participant Interceptor as FunctionInterceptor
    participant Target as 目标方法
    Caller->>Proxy: Orders.Get(ctx, id)
    Proxy->>Host: 获取实际目标的调用许可
    Proxy->>Interceptor: Invoke(FunctionInvocation)
    Interceptor->>Proxy: ProceedWith(ctx, replacement arguments)
    Proxy->>Target: Get(effectiveContext, replacementID)
    Target-->>Interceptor: InvocationResult
    Interceptor-->>Proxy: 原始或映射后的 InvocationResult
    Proxy->>Host: 节点清理完成后释放许可
    Proxy-->>Caller: 完整返回元组
```

IoC 将 Aspect 声明与 Pointcut 编译为类型化 Go 代理。运行时装配选择已激活的
Advice Bean 并固定顺序，业务分发不使用反射。可执行的 [AOP 示例](examples/aop.md)
展示注解查询、参数替换、观测和有界重试。默认 `success` 场景调用目标一次并
观测一次返回；`denied` 不进入目标及其内层观测节点；显式 `retry` 调用并观测
三次。每次运行拥有独立的应用对象图。示例中的 `Authorize` 使用确定的场景策略，
[Coffee 应用](examples/coffee.md) 实现 HTTP 认证和服务授权。

## 注解参考

以下 Gosr Schema 使用内置 `aop` 命名空间。完整包路径／类型引用和显式别名解析为
相同定义，所有注解均不可重复。

| 注解 | 目标 | 属性与行为 |
| --- | --- | --- |
| `+at:aop:Aspect` | 结构体 | 可选 `group`；声明 Advice 来源，不自动注册 Bean |
| `+at:aop:Pointcut` | 无参数、无返回值且方法体为空的接收者方法 | 必填 `value`；定义具名选择器 |
| `+at:aop:Around` | 接收者方法 | 必填 `value`，可选整数 `order` |
| `+at:aop:Observe` | 接收者方法 | 可选的观测绑定；必填 `value`，可选整数 `order`；签名为 `func(aop.Observation) aop.ObservationExitFunc` |
| `+at:aop:Proxy` | 结构体或工厂 | `enabled=true`、`metadata=full`，可选 `implementations` 类型引用列表 |

Aspect 通过 `Component` 或 Bean 工厂注册，条件与 Scope 作用于该注册。
`group` 是链装配元数据，不是请求 Scope，也不是 HTTP 执行开关。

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

所有 Around 绑定使用同一个 `FunctionInterceptor.Invoke` 签名，与被拦截方法的 Go
签名无关。生成桥接把声明的参数和非 error 返回值放入 `aop.Value` 槽，并在目标
方法边界生成普通的静态 Go 赋值。需要修改参数时，拦截器使用 `aop.ValueAs[T]`
读取参数，以 `argument.WithValue(aop.ValueOf(value))` 替换槽位，再将生效的
Context 和参数快照传给 `ProceedWith`。调用方原有的值参数不会被修改。

`InvocationResult.Values` 保存完整的非 error 返回元组，`Err` 对应方法必需的末尾
`error` 返回值。非 nil `Err` 且 `Values` 为空会短路剩余调用链，并为其他返回值提供
零值。成功短路必须提供所有声明的非 error 返回值。返回元组形状不兼容时，分发器会
以 `aop:invalid_result` 拒绝。

## 观测通知 {#observation}

`+at:aop:Observe` 将方法声明为入口／退出观测通知，用于日志、耗时统计或追踪。
该绑定可选，Pointcut 与 Around 不依赖 Observe。方法名不限，但签名必须为
`func(aop.Observation) aop.ObservationExitFunc`。

观测方法接收逻辑方法的 Signature 与参数浅快照。方法返回后，框架推进下游链
一次；下游链段退出时，框架调用返回的结束回调一次。返回 nil 表示只观测入口。
观测方法不持有 Next 或 Replay，不能通过返回错误拒绝调用，也不能替换业务结果。
参数替换、短路、错误映射或显式重试使用 Around。参数快照中的引用值仍遵循 Go
的共享语义，观测接口不会使所引用的对象不可变。观测应选择不敏感的元数据，
避免序列化 `Args()`、凭据、请求头或请求体。可执行示例仅记录计数，不暴露参数快照。

| 退出状态 | 含义 |
| --- | --- |
| `aop.Returned` | 下游已返回，包括返回非 nil error 的情况。`Outcome.Error()` 读取传播的错误，Returned 本身不表示成功。 |
| `aop.Panicked` | 下游以未恢复的 panic 退出；`Outcome.Panic()` 保留其值。 |
| `aop.Aborted` | 下游既未返回，也没有传播 panic，例如调用 `runtime.Goexit` 终止 goroutine。 |

Observe 与 Around 按同一规则排序。位于 Retry 内层时，它观测每次实际进入的
尝试；位于外层时，它观测整个重试链的最终退出。外层短路后，未进入的观测节点
不执行。入口回调 panic 会阻止下游执行。下游已返回时，传播结束回调自身的
panic；下游以 panic 或 Aborted 退出时，回调的额外 panic 独立报告，保留原始
panic 或 goroutine 的终止行为。

## Pointcut 与有效元数据

| 形式 | 含义 |
| --- | --- |
| `@annotation(audit.Audited)` | 按 Schema 的规范身份匹配有效方法注解 |
| `execution(Orders.Get)` | 显式暴露接口上的指定方法 |
| `execution(Orders.*)` | 该接口的全部方法 |
| `reads()` | 同一 Aspect 上的具名 Pointcut |
| `!x`、`x && y`、`x || y`、`(x)` | 排除、与、或及分组 |

引用按声明文件中的 Go import 与注解 import 解析。未知引用、循环、非法分支和
不支持的语法都会报错，包括未使用或位于短路分支内的声明。这是静态元数据语言，
不等同于 Spring 的通用 execution 表达式或 SpEL。动态判断应写在 Advice 内部。

同一 Bean 的同名方法通过多个接口暴露时仍是一个逻辑方法，同一绑定只入链一次。
独立绑定分别保留，包括同一 Aspect 上的不同 Advice 方法。接口声明和实现方法的
注解共同构成有效元数据。等值注解折叠并保留来源位置，冲突属性导致生成失败；
可重复性不意味着跨声明自动求并集。

`aop.Lookup[audit.Audited](invocation.Signature())` 返回具体注解值。`Signature` 是
接口，Gosr 的 `FunctionSignature` 是其编译期描述实现。由于 Go 接口不能声明泛型方法，
查询采用包级函数。`invocation.Arguments()` 提供带有静态类型描述的浅快照。替换参数后，将参数快照
传给 `ProceedWith`；框架不提供全链可变参数表。指针、map 和 slice 的修改遵循 Go
的共享语义。

## 代理发布与生命周期 {#proxy-publication-and-lifecycle}

Pointcut 选中显式暴露的业务方法时，当前模块的具体 Bean 自动生成代理。调用方
获取暴露接口，原始具体指针不再作为绕过代理的查询契约。原始接收者上的内部调用、
构造函数、生命周期回调和事件回调不经过业务增强链。

第三方结果类型必须显式声明 `Proxy`，`enabled=false` 可关闭代理。不透明的接口
工厂在 full 模式下必须通过 `implementations={Memory,Remote}` 关联实现，或显式
使用 `metadata=interface`。full 模式分别校验允许的实现，并采用各自的元数据和
绑定；工厂返回未声明的实现时构造失败。interface 模式不补造实现注解。依赖源码
保持只读，生成的所属包桥接函数保留私有 Advice 的访问权限。跨模块目标的暴露
契约必须能从应用包合法访问。

原始目标完成 Init 后才发布代理，Start、Stop 和 Destroy 仍操作原始目标。启动期
业务调用必须携带有效启动 Context，但这不表示全部依赖均已完成 Start。关闭时
拒绝新调用，并等待已接纳调用与清理退出。请求代理必须使用其实际请求所有者，
不能借用另一个同种 Scope 的身份。具名 Scope 的代理方法必须以
`context.Context` 为首参数；无法携带调用方所有者身份的方法会在生成期报错。
原生 HTTP 入口从路由边界接收该 Context。singleton 和 prototype 方法在 Advice
签名兼容且 Advice 不要求具名 Scope 时可以不声明 Context。

PriorityOrdered 绑定先于普通组，之后按 Order 升序及稳定绑定 ID 排序。显式
`order=0` 属于普通组，不继承 Advice 实例的 PriorityOrdered。没有显式顺序时，
生命周期兼容的直接 singleton 实例提供排序值；request 与 prototype Advice 不会
为了排序提前实例化。实例复用和清理由注册 Scope 决定，prototype Advice 在节点
退出时释放，request Advice 保留到请求结束。

singleton `BeforeAssemblyProcessor` 与 `AfterAssemblyProcessor` 分别在排序前和
固定顺序后接收隔离的方法、group 和绑定元数据。处理器通过常规分配图解析，循环
或处理失败会阻止发布。处理器不参与每次业务调用。

## 失败与重放 {#failure-and-replay}

普通 Proceed 只能调用一次，拦截器退出后失效。并发、重复、外部 Context 或过期
调用通过 `InvocationResult.Err` 返回 `aop:protocol_misuse` 类型化错误；框架不以
panic 表示协议误用。目标方法或 Advice 主动触发的 panic 仍按 Go 的传播语义处理。
允许派生 Context 添加数据，但必需的取消、deadline 与所有者约束始终保留，
`context.WithoutCancel` 也不能移除这些控制。

没有显式映射时保留业务部分结果和 error。框架释放资源后继续传播原始 panic。
观测结束回调接收稳定的 Returned、Panicked 或 Aborted Outcome；已有 panic 展开
期间的第二个回调 panic 独立报告。清理回调逐个隔离，某项失败不阻止其余清理。
默认诊断使用 slog；托管 context 选项的 `context.WithAOPReporter` 可以替换报告器，
诊断不进入 Advice 或业务事件。

Replay 使用可选的 `aop.ReplayFunctionInvocation`，仅支持首位 Context／末位 error 方法。
`Replay(ctx, arguments)` 每次重建下游节点。`pkg/aop.RetryInvocation` 要求正数总尝试
上限与显式错误谓词，仅重试符合条件的非 nil error，不恢复 panic，也不重试
Aborted。嵌套预算相互独立。退避可取消，下次尝试前重新检查所有者和清理门禁。
正常耗尽返回最后元组与原 error，实际中断才增加停止原因。尝试清理失败会禁止
活动祖先继续重放，错误映射不能解除该标记。

## HTTP 入口 {#http-entry}

Gin 适配器将有效的 `*http.Request` 和 Gin 响应 writer 映射为 Gosr 的
`web.Request`、`web.Response` 接口。Controller 或下游 Service 的 Advice 均可通过
`web.Lookup(ctx)` 查询；绑定沿用请求 Context，并在同步入口返回时失效。Gosr 不向
Advice 暴露 Gin 或 `net/http` 类型。

Gin 原生方法保持 `func(*gin.Context)`。生成的路由桥接使用独立的 Context/error
入口，让通用 Around 能在调用 Controller 之前拒绝请求。此类原生入口使用方法
注解 Pointcut。直接响应提交且 AOP 调用链展开后，适配器会中止后续 Gin handler。
Advice 可以暂存状态码，并写入或提交直接响应；当声明的返回类型允许短路时，不调用
`Proceed`/`Next`。单独设置状态码不会提交响应。提交前传播的错误交由
`router.BoundaryOptions.Policy` 映射，默认返回 HTTP 500。策略在提交前失败时，框架
会报告错误并使用通用 500 响应；提交后发生错误时只报告，不覆盖已有响应。Service
error 被忽略时不会自动变成入口拒绝，Controller 的错误处理仍须显式编写。
