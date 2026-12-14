<!-- --8<-- [start:coffee-manual] -->
## Coffee MVC 与 AOP 集成

Coffee 是 `examples/coffee` 下的可执行 MVC 应用。它组合 Nemo 启动绑定、IoC
生成的对象图和 AOP 代理、Gin 原生入口适配器以及 SQLite Repository。现有订单
状态机和提交后事件仍是业务核心；鉴权、授权和访问日志包围该核心。

```mermaid
flowchart TD
    Y[application.yml 或 -config] --> N[Nemo Environment]
    N --> B[生成的 Settings.BindProperties]
    B --> V[Verifier 与角色策略]
    V --> E[生成的 Gin 原生入口]
    E --> AL[请求日志与 Basic 鉴权切面]
    AL --> C[Controller]
    C --> P[暴露的 Orders 接口代理]
    P --> AZ[权限与状态转移授权]
    AZ --> S[订单 Service]
    S --> T[SQLite 事务]
    T --> EV[提交后 OrderChanged]
    EV --> AU[审计与可选取餐单]
```

IoC 在计算条件 Bean 前准备 Nemo Environment。构造阶段，生成的 Settings
绑定器读取启动快照，之后依赖方才使用配置；Verifier 在路由对外开放前校验账户。
生成的原生入口从 Gosr `web.Exchange` 获取请求上下文；切面不依赖 Gin 私有类型。
Controller 调用暴露的 `model.Orders` 接口，IoC 提供生成的代理，因此 HTTP
调用和通过该接口发起的直接调用都会经过 Service 授权。直接构造
`*service.Service` 会绕过代理切面；应用应通过 IoC 解析 `model.Orders`，使用
受管理的业务边界。

## 结构化安全配置与启动

使用 `examples/coffee/go.mod` 声明的 Go 版本。Coffee 是嵌套模块，应从
`examples/coffee` 执行命令；仓库根目录的 `go test ./...` 不会进入该模块。需要
本地生态源码时可向 Make 传入 `WORKSPACE`。默认情况下 Make 设置 `GOWORK=off`
和 `GOTOOLCHAIN=local`，按模块依赖选择生成器版本，不要求相邻仓库或 `replace`：

```sh
cd examples/coffee
make setup
make generate
```

通过 stdin 生成哈希。下面的 Bash 命令避免明文进入 shell 历史或进程参数：

```sh
read -r -s -p 'Password: ' coffee_password
printf '\n'
printf '%s' "$coffee_password" | GOWORK=off go run ./cmd/passwordhash
unset coffee_password
```

`cmd/passwordhash` 只读取一行非空输入，最多接受 72 字节（bcrypt 输入上限），
stdout 只输出哈希，不输出用户名、密码、配置或诊断。应从可信终端或秘密管理
工具读取输入，不要把明文作为命令行参数；哈希本身也应放在私有配置中。

把生成的哈希放入私有结构化 YAML，替换下面所有不可用的占位符。示例没有内置
用户，也没有默认凭证：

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

`cafe.security.users` 是记录列表。每条记录需要唯一 `name`、合法 bcrypt
`password-hash` 和一个或多个已知角色。启动会拒绝空账户列表、重复用户名、
格式错误的哈希和未知角色。Verifier 复制哈希并将角色解析为不可变 Principal；
之后修改绑定的 Settings 不会改变运行中的策略。

CLI 的 `-config` 使用 Nemo YAML 解码器挂载必需的文件 Provider，然后创建
ApplicationContext；显式文件不存在或格式错误会导致启动失败。不传时保留可选
`application.yml` 发现。`cafe.security.users` 必须是结构化列表，不能用
`cafe.security.users.0.name` 一类数字路径拼接。仓库 YAML 没有账户，默认 Verifier
需要先提供私有配置。

```sh
make run ARGS='-config /absolute/path/cafe.yml -db /tmp/coffee.db -address 127.0.0.1:8082'
```

地址/数据库 flag 进入显式属性源；`-profile dev` 选择详细事件审计。优先级从高
到低是显式 CLI 属性、`-config` Provider、进程变量、自动发现的文件。
显式文件尚未提供取餐单属性时，`CAFE_FEATURES_RECEIPT_ENABLED=true` 可启用它。
绑定标签默认值不会插入 Environment，也不能独立使属性条件成立。条件、Settings
和 Verifier 账户使用启动快照；刷新不会重新选择 Bean、重新绑定账户或重开存储。

Basic 鉴权在部署时必须使用 TLS。上面的 loopback HTTP 仅适合本地开发，不要在
共享或生产明文连接上传输密码。Verifier 不包含会话存储、JWT 签发、OAuth、
注册或密码找回流程。替换为自定义 `security.Verifier` Bean 不需要改变
Controller 或 `model.Orders` 接口。默认 Bean 使用
`ConditionalOnMissingBean:type=Verifier`；替代实现负责自己的配置校验，不必提供
无用的本地 bcrypt 账户。Verifier 是共享单例：须支持并发、遵守取消语义，nil 错误
必须携带经过验证的非零 Principal，并且不能保存或记录密码。

返回接口的自定义 Verifier 工厂也需要显式退出代理。宽泛注解切点对返回不透明
接口的工厂采取保守检查，即使实现只属于凭证基础设施。下面是装配片段，假设
应用已经提供实现 `security.Verifier` 的 `companyVerifier`；它不是内置身份提供方：

```go
// +at:ioc:Bean
// +at:aop:Proxy:enabled=false
func NewCompanyVerifier() security.Verifier {
    return &companyVerifier{}
}
```

应在该实现的构造函数中配置并校验其提供方。它负责建立身份，不参加 Orders
业务 Advice 链；`ConditionalOnMissingBean` 会排除默认 Verifier。

## 角色、权限与 HTTP 失败

应用定义三个封闭角色：

| 角色 | 权限 |
| --- | --- |
| `cashier` | 读取、新建、编辑和取消订单 |
| `barista` | 开始制作、标记完成、完成取餐并读取订单 |
| `manager` | 所有操作，包括删除已取消订单 |

经验证的 `security.Principal` 只包含 actor ID 和不可变角色位。客户端提交的
角色或 actor 请求头不会被信任。鉴权从请求上下文派生新 Context；即使没有 HTTP
Exchange，Service 授权也要求存在 Principal。成功执行变更还需要应用所有的 Request
作用域和关联元数据，供 Service 的 Provider 使用；Background Context 不会提供它们。

订单页面和订单 API 需要 Basic 鉴权。菜单与静态资源公开：

- `GET /api/menu` 公开，返回服务端确定的价格。
- `GET /assets/style.css` 公开。
- `/`、`/orders/new`、`/orders/:id` 及全部 `/api/orders` 操作受保护。

缺失、格式错误或无效的 Basic 凭证返回 `401 Unauthorized`，并附带
`WWW-Authenticate: Basic realm="coffee", charset="UTF-8"`。已有身份但没有
所需权限返回 `403 Forbidden`。鉴权发生在受保护 Controller 解析请求体之前，
因此即使请求体错误，缺失凭证仍先得到 401。Service 授权发生在 Repository
和事件发布之前；拒绝不会改变数据库、版本或业务事件计数。

生成的边界沿用现有 API/HTML 错误策略：非法输入 400，订单不存在 404，状态或
版本冲突 409，不支持的内容类型 415，取消或超时 503，意外错误 500。API 错误
使用 JSON，页面错误使用经过转义的内嵌错误模板。错误体只含有限的公开消息，
不暴露 SQL、文件系统、密码或 Verifier 详情。

## 请求示例

生成测试哈希，写入 YAML，再启动应用：

```sh
make run ARGS='-config /absolute/path/cafe.yml'
```

浏览器会显示 Basic 鉴权对话框。REST 客户端使用同一协议，`curl --user alice`
会提示输入密码，避免凭证进入命令行；不要把凭证放进 URL 或日志：

```sh
curl http://127.0.0.1:8082/api/menu
curl --user alice -i \
  -H 'Content-Type: application/json' \
  -d '{"customer":"Ada","coffee":"latte","quantity":2}' \
  http://127.0.0.1:8082/api/orders
curl --user alice \
  http://127.0.0.1:8082/api/orders
```

创建响应提供订单 ID 和版本号，后续编辑或状态转移必须提交当前版本。cashier
可以编辑和取消，barista 可以开始、完成制作和取餐，manager 还可以删除已取消
订单。模型仍会校验状态机和乐观版本，因此角色权限不会让非法转移变合法。

## 注解与生成执行

应用自有的 `internal/policy` 包定义方法元数据：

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

每个使用注解别名的文件都在 `package` 前声明它：

```go
// +annotation:import:alias=policy,path="github.com/longxi-go/ioc/examples/coffee/internal/policy"
package controller
```

这是文件局部的注解别名，独立于 Go import 别名。`atctl` 为定义生成规范身份与
类型化读取器；普通方法注解把策略带入生成的入口/代理元数据：

```go
// +at:custom:policy.RequestLogged
// +at:custom:policy.Authenticated
// +at:http:Post=/orders
func (a *API) create(ctx *gin.Context) { /* ... */ }
```

`model.Orders` 接口的方法携带权限属性：

```go
type Orders interface {
    // +at:custom:policy.RequiresPermission="orders:create"
    Create(context.Context, Details) (Order, error)
    // Other use cases retain their existing typed signatures.
}
```

`RequiresPermission.Value` 对应注解的 `value` 属性，表示应用权限，不是针对
请求参数求值的表达式。三个元数据类型都属于应用策略，不属于 Gosr 内置 Schema。
别名解析和 Schema 校验见[注解参考][coffee-docs-design-docs-annotations-md]。

`service.New` 声明 `+at:ioc:Bean:name=orderService,aliases={orders}` 和
`+at:ioc:Expose=model.Orders`。API 用 `+at:ioc:Inject:name=orders` 注入
`model.Orders`；`orderService` 与 `orders` 选择同一个受管理实例。公开用例边界
只暴露接口。契约和 `model.TransitionFunc` 位于 `internal/model`：生成到 `service`
的代理可能导入 `aspect`，切面若再为契约导入 `service` 就会形成 import cycle。
两者因此都依赖独立的模型契约。

| 拦截器 | 切点 | Order | 调用行为 |
| --- | --- | --- | --- |
| `RequestLog.Invoke` | `@annotation(policy.RequestLogged)` | -300 | 使用 `Proceed()` 继续 |
| `Authentication.Invoke` | `@annotation(policy.Authenticated)` | -200 | 使用 `ProceedWith` 添加已验证的 Principal |
| `PermissionAuthorization.Invoke` | `@annotation(policy.RequiresPermission)` | -100 | 拒绝或使用 `Proceed()` 继续 |
| `TransitionAuthorization.Invoke` | `execution(orders.Orders.Transition)` | -100 | 从 `Arguments()` 读取 `model.Change`，再使用 `ProceedWith` |

`authorization.go` 的 `orders` 注解别名指向 `internal/model`。Order 较小的 Advice
先进入，因此 HTTP 操作归属包围鉴权，用例授权包围目标。`PermissionAuthorization.Invoke`
通过 `aop.Lookup[policy.RequiresPermission](invocation.Signature())` 读取类型化属性，不使用反射。

`TransitionAuthorization` 使用 `aop.ValueAs[model.Change]` 读取参数。它根据该类型
值选择 prepare、ready、collect 或 cancel 权限，再把参数快照传给 `ProceedWith`；
代码生成器不为每个方法生成独立续体，也不使用无结构参数表。`RequestLogged` 记录
生成的逻辑方法名。`Authenticated` 获取当前 Gosr `Exchange`、验证 Basic 凭证并在
继续前附加 Principal。`RequiresPermission` 读取生成的注解元数据；缺少要求或
Principal 时默认拒绝。授权拦截器在 Service 目标之前运行，因此拒绝不会写入
SQLite，也不会发布 `OrderChanged`。

HTTP 专属切面使用原生入口桥接：生成的 Gin 适配器把 Gin Handler 映射到 Gosr
Exchange/Request 契约，并在 Around 链展开后应用错误策略。HTTP 请求所有权仍在
Gin/应用边界。鉴权调用
`invocation.ProceedWith(security.WithPrincipal(ctx, principal), invocation.Arguments())`，
桥接把生效的 Context 传入 Controller 所使用的原生 Request。
`ginrouter.RegisterWithOptions` 把 `controller.NewErrorPolicy(renderer)` 注册为
边界策略；Around 链展开后，若响应尚未提交，它会把传播的错误写成 401/403。
切面只依赖 Gosr `web.Exchange`、security 和 model 契约，不导入 Gin。

返回不透明接口的基础设施工厂显式声明 `+at:aop:Proxy:enabled=false`：
`NewVerifier`、`NewConciseSink`、`NewVerboseSink` 和 `NewConsolePrinter`。这些
Verifier、审计和取餐适配器是普通 IoC Bean，不是业务 Service 代理。宽泛注解
切点对未知实现采取保守检查；显式退出保留了这一职责边界。公开的业务边界是通过
IoC 暴露和解析的 `model.Orders`。

## 访问日志与事件

两个层次共享一个由请求持有的归属记录。`RequestLog` 切面在鉴权之前记录选择出的
操作，因此拒绝请求仍可见。外层 HTTP 完成中间件包围恢复、响应策略和请求作用域清理，最后记录
一条包含实际状态的 `http.request`。它不从方法返回值推断状态：Controller 可以正常返回但写出 400，恢复的
panic 或未匹配路由也会得到一条最终记录。

访问记录只包含 HTTP 方法、匹配路由模式（未匹配时使用固定 `unmatched`）、最终
状态、耗时、请求 ID、操作名、经验证的 actor ID（如有）和失败类别。它不包含
`Authorization`、Cookie、密码、请求体、原始查询字符串或原始错误文本，因此能
记录鉴权失败而不泄露凭证。中间件按 `AccessLog`、`Recovery`、`RequestScope`、
浏览器跨源保护的顺序注册。恢复处理丢弃 panic 内容和请求转储；跨源拒绝也位于
该边界之内，因此会得到最终 403 访问记录。

Service 写操作只执行一次。`Create`、`Update`、`Transition` 和 `Delete` 在
SQLite 事务提交后发布 `model.OrderChanged`。审计和可选取餐监听器是同步的提交后
观察者。监听失败会记录日志，但不会回滚已提交订单。提交后的取消可能阻止监听
投递，也不能撤销事务。默认事件审计记录动作、订单 ID 和关联 ID；`dev` Sink
记录完整订单，包括客户信息。这些业务事件日志与有限字段的访问日志不同。审计
投递顺序为 100，可选的新建取餐单为 200。

Coffee 不会自动重试写入、重放事务或在提交前发布事件；可靠 outbox 不在本示例范围。独立的 `examples/aop`
只为分类的示例失败演示显式重试，不代表 Coffee 写方法的行为。

```mermaid
sequenceDiagram
    participant Client as 客户端
    participant HTTP as HTTP / 原生入口
    participant Proxy as Orders / 角色
    participant Store as Service / SQLite
    participant Events as 事件
    Client->>HTTP: 受保护请求
    HTTP->>HTTP: 请求 ID 与操作归属
    HTTP->>HTTP: 通过 Verifier 校验 Basic
    alt 凭证缺失或无效
        HTTP->>HTTP: 策略写出 401 与 challenge
    else 已验证 Principal
        HTTP->>Proxy: Controller 携带 Principal 调用
        alt 权限拒绝
            Proxy-->>HTTP: 目标前返回 403
        else 权限允许
            Proxy->>Store: 调用目标一次
            Store->>Store: 校验版本、状态并提交
            alt 变更拒绝
                Store-->>HTTP: Controller 映射 400 / 404 / 409
            else 已提交
                Store->>Events: 发布 OrderChanged
                Events-->>Store: 尽力投递
                Store-->>HTTP: Controller 成功响应
            end
        end
    end
    HTTP->>HTTP: 必要时恢复并关闭 Request 作用域
    HTTP->>HTTP: 记录一次实际最终状态
    HTTP-->>Client: 最终响应
```

## 既有 MVC 边界与检查

`internal/model` 负责状态转移、价格、版本和 Repository 契约；`internal/repository`
负责 SQL 与立即 SQLite 事务；`internal/service` 负责用例和提交后发布；
`internal/controller` 解析 JSON/表单并映射错误；`internal/view` 启动时解析经过
转义的内嵌 HTML；`internal/infrastructure` 负责连接池、迁移和请求元数据；
`internal/observation` 负责审计和取餐集成。业务方法不查找 Bean。

`Database.Init` 打开连接池，`Migration.Init` 创建表结构。Repository 工厂的
`DependsOn=databaseMigration` 要求迁移初始化完成（包括 Init 回调），再构造
Repository；这不同于仅注入迁移对象。启动失败会关闭已由应用取得所有权的资源。
仓储返回脱离存储的订单快照，并在立即 SQLite 事务中校验状态和版本后写入。

单例不保存请求 Context。`gs.Provider[*model.Operation]` 从调用所处的已打开
Request 作用域解析实例。`RequestScope` 使用 `rand.Text` 生成服务端拥有的
`X-Request-ID`，写入标准 Context 和响应头，再打开作用域。作用域中的 `Operation`
只含该 ID，不含 `*gin.Context`。中间件负责每请求一次关闭；清理使用独立于请求
取消、限时五秒的 Context。应用关闭先在五秒内排空 HTTP，再以单独的清理预算
关闭对象图和数据库。

选择规则保留可替换的集成点：

| 声明 | 结果 |
| --- | --- |
| `applicationLogger`，别名 `defaultLogger`，Primary | 无限定 Logger 注入选择该 Bean |
| `auditLogger`，限定符 `audit` | 审计注入显式选择审计通道 |
| `NewVerboseSink`，Profile `dev` | 开发审计替代 missing-Bean 回退 |
| `NewConciseSink`，`ConditionalOnMissingBean:type=AuditSink` | 没有符合条件的替代实现时提供审计 |
| 取餐单属性为 `true` | 启用 Printer，`ConditionalOnBean:type=ReceiptPrinter` 随后接纳监听器 |
| 取餐单属性缺失或为 `false` | 排除默认 Printer；没有自定义 Printer 时也排除监听器 |

Primary 在名称、类型和限定符筛选后的候选中选择，不会覆盖显式限定符。替换集成
时应在启动前提供契约 Bean，并让候选选择无歧义，保留并发与所有权要求。替代
仓储实现 `model.Repository`，其他事件审计实现 `AuditSink`，其他取餐单目的地实现 `ReceiptPrinter`。

## 独立 AOP 示例中的显式重试

从 IoC 根模块执行，而不是从 Coffee 执行：

```sh
GOWORK=off go run ./examples/aop -scenario success
GOWORK=off go run ./examples/aop -scenario denied
GOWORK=off go run ./examples/aop -scenario retry
```

| 场景 | 目标调用数 | 观测退出数 | 结果 |
| --- | --- | --- | --- |
| `success`（默认） | 1 | 1 | `success` |
| `denied` | 0 | 0 | `denied` |
| `retry` | 3 | 3 | `success` |

预期拒绝会作为结果打印，不是 CLI 失败。授权 Order -200 包围 -100 的类型化参数
规范化、0 的显式 Replay/Retry 和 100 的 Observe。只有 retry 场景把模拟暂时故障
归为可重试；普通调用只进入目标一次。Replay 重新进入内层观测和目标，并保留
最后一次尝试的完整返回元组。Observe 位于 Retry 内部，因此逐次尝试计数；放在
外部则观测整个操作。`aop.Observation` 没有 Proceed/Next 权限，返回 nil 退出回调
仍允许下游执行。`Outcome` 的 `Returned` 状态也可能携带非 nil 错误。机制示例
不代表可以重复执行 Coffee 写操作。

## 生成与检查

生成后运行嵌套模块检查：

```sh
make check-generated
make check-format
make test
make race
make lint
make check
```

使用本地生态源码时显式传入 workspace：

```sh
make generate WORKSPACE=../../../go.work
make check WORKSPACE=../../../go.work
```

`make generate` 先为 `internal/policy` 运行 `atctl`，再为
`internal/configuration` 运行 `nemoctl`，最后为 `cmd/coffee` 和 `internal/...`
运行 `ginctl`。这个顺序让注解 Schema 和 Settings 绑定器先就绪，随后生成 IoC
构造、原生入口、代理和事件订阅。

生成文件由编译器所有。修改注解、Settings 或 Bean 后重新生成，不要手改 `zz_*.gen.go`。
IoC 生成的 `init` 只贡献定义，不会在包初始化阶段打开 SQLite、启动 HTTP 监听器或
构造应用实例。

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
[coffee-docs-design-docs-annotations-md]: ../../../docs/design/docs/annotations.zh.md
