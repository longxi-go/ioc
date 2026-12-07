# AOP 应用

```mermaid
flowchart TB
    A[Orders.Get 传入空 ID] --> N[Normalize：补为 42]
    N --> R[Retry：最多尝试 3 次]
    R --> O[Observe：每次尝试进入一次]
    O --> M[Memory.Get]
    M --> F[前两次临时失败，第三次成功]
```

`examples/aop` 是根模块中的可执行应用，暴露 `Orders`，声明方法注解 `Audited`，
并注册一个 `OrderAspect`。生成代理补齐空 ID，重试显式分类的存储错误，并记录
每次下游退出。

在仓库根目录运行：

```sh
go run ./examples/aop
# order:42 attempts=3 observations=3
go test -race ./examples/aop
```

## 声明与生成

`orders.go` 声明业务契约和自定义 Schema，`aspects.go` 声明 Pointcut 与三个独立
绑定。`main.go` 启动容器，通过生成的类型查询获取 `Orders`。业务目标不依赖
Advice 或分发器。

```sh
atctl generate --roots ./examples/aop
ioctl generate --entry ./examples/aop --roots ./examples/aop/...
```

自定义 Schema 需要所属包的身份与 reader 方法，因此先执行 `atctl`。生成文件与
源码一并提交。根 Makefile 同时包含生成与新鲜度检查。

| 绑定 | Order | 行为 |
| --- | --- | --- |
| `Normalize` | -100 | 通过类型化 Next 替换空 ID |
| `Retry` | 0 | 显式使用类型化 Replay，总尝试次数包含首次 |
| `Observe` | 100 | 读取 `Audited` 标签，统计 `Outcome.State() == aop.Returned` 的退出次数，包括返回错误的情况 |

每次重试重新进入 Observe，不重新进入外层 Normalize。前两次尝试返回
`errUnavailable`，第三次成功，三次均属于 Returned，因此 `observations=3`
统计的是返回次数，不是成功次数。Observe 不发起重试。

Observe 可选，用于展示 Signature 注解查询与结束回调。没有 Observe 绑定时，
生成的调用链仍包含 Normalize 与 Retry，不执行观测回调。将观测节点置于 Retry
外层时，只观测整个操作的一次退出，而非每次尝试。
回调契约见[观测通知](../aop.md#observation)。

共享 singleton 计数器采用 `atomic.Int32`，参数、结果和重试状态属于当前调用。
模拟目标的前两次失败按目标实例累计，该行为不代表生产环境的重试策略。

[AOP 参考](../aop.md) 规定选择、排序、Scope、失败、Context 与 HTTP 入口行为。
[Gin](gin.md) 与 [Coffee](coffee.md) 应用分别展示路由和请求所有权的集成方式。
