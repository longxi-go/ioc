# AOP 场景示例

[English](README.md) | [简体中文](README.zh_CN.md)

<!-- --8<-- [start:aop-manual] -->

`examples/aop` 是根模块中的可执行应用，暴露 `Orders`，声明方法注解 `Audited`，
并注册一个 `OrderAspect`。三个场景分别展示普通调用、策略拒绝和显式临时错误重试。

```mermaid
flowchart TB
    C[Orders.Get] --> A[Authorize · order -200]
    A -->|拒绝| D[errDenied · 不调用目标]
    A -->|允许| N[Normalize · order -100]
    N --> R[Retry 策略 · order 0]
    R --> O[Observe · order 100]
    O --> M[Memory.Get]
```

## 运行

在仓库根目录执行：

```sh
go run ./examples/aop
go run ./examples/aop -scenario denied
go run ./examples/aop -scenario retry
```

三个命令依次输出：

```text
scenario=success value="order:42" target_calls=1 observations=1 result=success
scenario=denied value="" target_calls=0 observations=0 result=denied
scenario=retry value="order:42" target_calls=3 observations=3 result=success
```

`-scenario success` 与省略参数等价。每次运行都创建、启动并关闭独立的应用对象图，
目标计数和观测计数不延续到下次运行。场景通过当前调用的 Context 传递，不修改
singleton 的策略状态。

| 场景 | 行为 | 目标调用次数 | 已观测返回次数 |
| --- | --- | --- | --- |
| `success` | 将空 ID 补为 `42`，随后成功返回 | 1 | 1 |
| `denied` | Authorize 返回 `errDenied`，不调用 Proceed | 0 | 0 |
| `retry` | 前两次返回 `errUnavailable`，第三次成功；总共尝试三次 | 3 | 3 |

拒绝是 `denied` 场景的预期结果，因此该命令正常退出。无效参数或场景、非预期的
业务或框架错误、输出失败及清理失败会使命令失败。此处的策略由确定的场景值驱动；
[Coffee 应用][aop-example-coffee] 实现 HTTP 凭据校验和服务权限控制。

## 声明与生成

| 源码 | 职责 |
| --- | --- |
| [metadata.go][aop-example-metadata] | 定义 `Audited` Schema 及其 `value` 属性 |
| [orders.go][aop-example-orders] | 声明暴露接口 `Orders`、方法注解和 `Memory` 目标 |
| [aspects.go][aop-example-aspects] | 注册 Aspect，声明 Pointcut，执行策略校验与类型化参数规范化 |
| [replay.go][aop-example-replay] | 实现显式 Replay 与临时错误分类 |
| [observation.go][aop-example-observation] | 读取有效元数据并返回可选的结束回调 |
| [counts.go][aop-example-counts] | 持有属于当前应用的原子诊断计数器 |
| [main.go][aop-example-main] | 选择场景，管理应用生命周期，获取暴露接口 |

`orders.go` 使用 `+at:custom:Audited` 引用同一 Go 包中的 Schema，无须注释导入。
以下具名 Pointcut 使用独立的表达式语法，仍显式声明文件内的 `self` 别名：

```go
// +annotation:import:alias=self,path="github.com/longxi-go/ioc/examples/aop"
package main

// +at:aop:Pointcut="@annotation(self.Audited)"
func (*OrderAspect) audited() {}
```

注解 import 在 `aspects.go` 的 package 声明之前，作用域限于该文件。各 Advice
绑定均使用 `value="audited()"`。
`Memory` 通过 `+at:ioc:Expose=Orders` 暴露接口，调用方从 ApplicationContext 获取
该接口，并经生成代理调用。目标不调用 Advice 或分发器。

修改声明后，在仓库根目录重新生成：

```sh
atctl generate --roots ./examples/aop
ioctl generate --entry ./examples/aop --roots ./examples/aop/...
```

先执行 `atctl`，为自定义 Schema 生成身份和 reader，再执行 `ioctl` 生成应用对象图
及类型化代理。生成文件与源码一并提交。根 Makefile 包含生成与新鲜度检查。
示例测试命令为 `go test -race ./examples/aop`。

| 绑定 | Order | 调用行为 |
| --- | --- | --- |
| `Authorize` | -200 | `FunctionInterceptor`；拒绝场景返回 `errDenied`，不调用 `Proceed` |
| `Normalize` | -100 | 使用 `ValueAs[string]` 读取 ID、替换参数槽，再调用一次 `ProceedWith` |
| `Retry` | 0 | 仅重试场景使用 `ReplayFunctionInvocation`；总尝试次数上限为三次 |
| `Observe` | 100 | 观测通知；读取 `Audited`，统计状态为 `aop.Returned` 的退出 |

所有 Around 方法均实现相同的 `aop.FunctionInterceptor` 契约，与被拦截方法的签名
无关。生成代理保留业务方法声明的签名，并在拦截器边界把参数和非 error 返回值放入
带静态类型信息的 `aop.Value` 槽。Normalize 将更新后的参数快照传给下游，不修改
共享参数表。Context 身份、取消及所有者约束遵循 [AOP 契约][aop-example-reference]。

## 重试与结果传播

仅 `retry` 场景启用重复尝试，分类器使用 `errors.Is(err, errUnavailable)`，次数上限
包含首次执行。Replay 重新进入 Observe 和目标，不重新执行外层的策略校验与参数
规范化。生成代理不推断重试策略。

目标返回 `(value, targetCallCount, error)`，第二个返回值按当前应用的目标实例累计，
不表示某次调用内部的尝试序号。Normalize 与 Retry 保留最后一次完整的返回元组，
包括错误情况下的部分结果。无效 ID 返回 `errInvalidOrder` 以及类似
`"order:invalid"` 的部分值；该错误不属于临时错误，因此仅调用目标一次。正常
耗尽次数时，Retry 保留最后一次的原 error，不替换为重试耗尽包装。实际发生的
取消、所有者关闭或清理失败可以附加框架停止原因，边界见[失败与重放][aop-example-failures]。

模拟临时失败的次数按目标实例累计。每次运行独立的应用对象图，使 CLI 场景保持
确定性；该目标不承担存储客户端或生产故障策略的职责。

## 可选观测

`+at:aop:Observe` 是可选的观测绑定，不发起重试、不替换结果，也不拒绝调用。
回调没有 Next 或 Replay 能力，入口方法返回后由框架推进下游。返回 nil 仅省略
退出阶段的工作，不会短路目标。

此观测方法使用 `aop.Lookup[Audited](observation.Signature())` 查询注解，仅在注解存在且标签非空时
安装结束回调。计数既包含成功返回，也包含 Returned error，因此两次临时失败与
最后一次成功产生三次观测。Panicked 和 Aborted 是独立状态，此示例的回调不统计
这两种退出。

Observe 位于 Retry 内层，每次实际进入的尝试都有独立退出。放在 Retry 外层的
观测节点接收整个操作的一次退出；外层已拒绝的路径不会进入其内侧观测节点。
移除该绑定后，策略校验、类型化参数规范化、重试和业务结果保持不变。
结束回调的 panic 与生命周期规则见[观测契约][aop-example-observation-contract]。

观测回调仅记录计数，不记录参数快照、原始错误文本或凭据。生产观测应选择不敏感的
元数据，避免直接序列化 `Args()` 或请求头、请求体。参数快照是浅快照，读取快照
不转移所有权，也不会使引用对象变为不可变对象。

[Gin 示例][aop-example-gin] 展示请求所有权，[Coffee][aop-example-coffee] 将生成式
入口拦截、HTTP 认证和服务授权组合为应用。

<!-- --8<-- [end:aop-manual] -->

[aop-example-reference]: https://longxi-go.github.io/ioc/zh/aop/
[aop-example-failures]: https://longxi-go.github.io/ioc/zh/aop/#failure-and-replay
[aop-example-observation-contract]: https://longxi-go.github.io/ioc/zh/aop/#observation
[aop-example-coffee]: ../coffee/README.zh_CN.md
[aop-example-gin]: ../gin/README.zh_CN.md
[aop-example-metadata]: metadata.go
[aop-example-orders]: orders.go
[aop-example-aspects]: aspects.go
[aop-example-replay]: replay.go
[aop-example-observation]: observation.go
[aop-example-counts]: counts.go
[aop-example-main]: main.go
