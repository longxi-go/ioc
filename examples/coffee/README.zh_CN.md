# Coffee MVC 与 AOP

[English](README.md) | [简体中文](README.zh_CN.md)

使用 Gin 和 SQLite 实现咖啡订单的下单、制作和取餐。HTML 表单与 JSON API 共用
生成的 `model.Orders` 接口代理。Nemo 绑定启动配置，IoC 生成构造、请求入口
鉴权、Service 授权、生命周期和事件装配。

```mermaid
flowchart TD
    Config[结构化 YAML] --> Binder[Nemo 绑定器]
    Binder --> Verifier[可替换的 bcrypt Verifier]
    Browser[浏览器 / REST 客户端] --> Entry[HTTP 日志与 Basic 鉴权]
    Verifier --> Entry
    Entry --> Controller[HTML / JSON Controller]
    Controller --> Proxy[model.Orders 代理]
    Proxy --> Role[角色与状态转移授权]
    Role --> Service[Service]
    Service --> DB[SQLite 提交]
    DB --> Events[审计与可选取餐单]
```

## 配置与启动

使用 [go.mod](go.mod) 声明的 Go 版本，无需 C 编译器或独立数据库服务。从
`examples/coffee` 执行命令。Make 默认关闭环境中的 workspace；使用本地生态源码
开发时可显式传入 `WORKSPACE=../../../go.work`。

应用没有内置账户或密码。从 stdin 生成你自己的 bcrypt 哈希；下面的 Bash 命令
不会把明文写入 shell 历史或进程参数：

```sh
read -r -s -p 'Password: ' coffee_password
printf '\n'
printf '%s' "$coffee_password" | GOWORK=off go run ./cmd/passwordhash
unset coffee_password
```

工具接受一行非空输入，最多 72 字节，只输出哈希。按以下结构创建
`cafe.local.yml`，将每个哈希占位符替换为对应账户的输出：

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

这些是配置占位符，不是可用凭证。默认 Verifier 会在暴露路由前拒绝空用户列表、
重复或非法用户名、非法 bcrypt 哈希、空角色和未知角色。`cafe.security.users`
必须是结构化列表；`USERS_0_NAME` 一类扁平变量不能构造它。自定义
`security.Verifier` Bean 可从其他提供方获得身份，并负责其相应配置校验。
返回接口的替代工厂也要声明 `+at:aop:Proxy:enabled=false`，使身份基础设施保持在
业务切面之外；集成指南展示了这种装配方式。

```sh
make run ARGS='-config cafe.local.yml'
# 浏览器打开 http://127.0.0.1:8082/，输入已配置的账户。
```

Basic 鉴权**在部署时必须使用 TLS**，loopback HTTP 仅用于本地运行。示例不包含
会话、Token、注册、密码找回、支付、库存或可靠事件投递。

`-config` 加载必需的 YAML 文件。不传时，Nemo 从工作目录发现可选
`application.yml`；仓库文件不含账户，因此默认 Verifier 要求先配置合法用户。
`-db`、`-address` 覆盖对应绑定属性，`-profile dev` 选择详细事件审计。优先级从高
到低是显式 `-db`/`-address` 属性、`-config` 文件、进程环境、自动发现的文件。例如：

```sh
make run ARGS='-config cafe.local.yml -profile dev -db /tmp/coffee.db -address 127.0.0.1:8082'
```

在 YAML 中启用 `cafe.features.receipt.enabled`，即可在创建成功后记录取餐单。
显式 `-config` 文件尚未提供该属性时，也可用 `CAFE_FEATURES_RECEIPT_ENABLED=true`。
条件与账户验证使用启动快照；运行中编辑配置不会重新选择 Bean、替换账户或重开 SQLite。

[集成指南](docs/integration.zh_CN.md) 说明配置、注解、生成代理、错误策略、请求
作用域和生命周期的具体边界。

## 鉴权与角色

`GET /api/menu` 与 `/assets/style.css` 公开。订单页面（`/`、`/orders/new`、
`/orders/:id`）及全部订单变更/API 操作需要 Basic 鉴权。缺失、格式错误、有歧义
或不正确的凭证返回 401，并附带
`WWW-Authenticate: Basic realm="coffee", charset="UTF-8"`。已有合法身份但没有
操作权限返回 403。

| 操作 | cashier | barista | manager |
| --- | --- | --- | --- |
| 读取订单 | 允许 | 允许 | 允许 |
| 创建 / 编辑 / 取消 | 允许 | 拒绝 | 允许 |
| 开始制作 / 标记完成 / 取餐 | 拒绝 | 允许 | 允许 |
| 删除已取消订单 | 拒绝 | 拒绝 | 允许 |

角色由 Verifier 分配，客户端角色或 actor 请求头没有授权效力。鉴权切面先于
Controller 请求体解析；`model.Orders` 代理在 Service 目标、SQLite 和事件发布
之前检查权限。直接通过 IoC 接口调用也需要可信 Principal；成功执行变更还需要
请求作用域和关联上下文。直接构造原始 Service 会绕过切面。HTML 按钮反映状态机；
即使显示了当前角色无权执行的操作，服务端授权仍是最终依据。

## 订单与请求

```mermaid
stateDiagram-v2
    [*] --> Placed
    state "已下单" as Placed
    state "制作中" as Preparing
    state "待取餐" as Ready
    state "已取餐" as Collected
    state "已取消" as Cancelled
    Placed --> Preparing: 开始制作
    Preparing --> Ready: 制作完成
    Ready --> Collected: 取餐
    Placed --> Cancelled: 取消
    Preparing --> Cancelled: 取消
    Ready --> Cancelled: 取消
    Cancelled --> [*]: 删除
```

只有 Placed 状态可以修改客户、咖啡或数量。创建后的每次变更都需要当前版本号。
SQLite 在同一事务中校验版本与原状态，过期编辑和重复取餐返回 409。只有 Cancelled
状态允许删除，Collected 订单保留查询。固定菜单使用整数美分：Espresso $2.50、
Americano $3.00、Latte $3.50；数量为 1–100。

| 方法 | 路径 | 输入或结果 |
| --- | --- | --- |
| GET | `/api/menu` | 公开固定菜单 |
| POST | `/api/orders` | `customer`、`coffee`、`quantity`；201 与 Location |
| GET | `/api/orders` | `status`、`limit`（1–100，默认 20）、非负 `offset` |
| GET | `/api/orders/:id` | 订单快照与版本 |
| PUT | `/api/orders/:id` | 可编辑字段与 `version` |
| POST | `/api/orders/:id/prepare`、`/ready`、`/collect`、`/cancel` | `version` |
| DELETE | `/api/orders/:id?version=N` | 删除 Cancelled；204 |

`curl --user account` 会提示输入配置的密码，避免凭证进入命令行。下面假设使用
上述账户名称：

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

示例 ID 和版本应替换为响应中的实际值。除 DELETE 查询版本外，API 变更请求体
使用 JSON。未知字段、尾随值、越界数据及超过 16 KiB 的请求体会被拒绝。通过
鉴权后的输入错误返回 400，订单不存在 404，冲突 409，不支持媒体类型 415，
意外运行错误 500，响应只含有限的公开消息。Go `http.CrossOriginProtection`
拒绝浏览器不安全跨源写请求。HTML 变更采用 POST/重定向/GET，模板与 CSS 内嵌。
SQLite 数据在重启后保留，应用不预填订单。

## 生成边界、日志与事件

[策略元数据](internal/policy/annotations.go) 定义 `Authenticated`、
`RequestLogged` 与 `RequiresPermission`。文件内注解别名解析这些普通方法注解；
它们不是框架内置安全策略。[切面](internal/aspect) 匹配其规范身份、读取类型化
权限属性，并通过类型化 `model.Change` 绑定选择状态转移权限。
[Service](internal/service/service.go) 显式暴露 [model.Orders](internal/model/orders.go)，
Controller 注入该接口。契约位于 `model`，使 Aspect 和生成到 Service 包的代理都
能依赖它，避免导入环。[指南](docs/integration.zh_CN.md) 说明生成顺序、切点、
Bean 别名、原生处理器桥接和可替换集成。

请求日志切面在鉴权前标记一个请求所有的记录。外层完成中间件在响应处理、恢复
和作用域清理后输出一条 `http.request`。字段包括方法、匹配路由模式、实际最终
状态、耗时、服务端请求 ID、操作、已验证 actor 和有限失败类别。未匹配路径使用
`unmatched`，不记录 Authorization、Cookie、密码、请求体、原始查询或原始错误
文本，也不根据 Around 返回值猜测 HTTP 状态。

Service 写入只执行一次，提交后才发布类型化 `OrderChanged`。事件审计、取餐单
与访问日志各自独立。审计顺序为 100，可选取餐单为 200。`dev` Profile 的事件
审计包含完整订单和客户详情；默认审计仅记录动作、订单 ID 和关联 ID。监听失败
不会让已提交订单变成失败写入。投递同步且尽力而为，没有 outbox 或自动重试。

较小的[独立 AOP 示例](../aop) 演示 `success`、`denied` 和显式 `retry`，目标
调用次数分别为 1、0、3。Observe 在 Retry 内侧，所以按尝试统计退出；Observation
可选，不能推进执行。Coffee 写方法没有重试。

## 生命周期与验证

IoC 先准备 Nemo Environment，再计算条件。Settings Bean 绑定该快照后，依赖方
才打开资源。`Database.Init` 打开连接池，`Migration.Init` 准备表，`DependsOn=databaseMigration` 让 Repository 工厂等待迁移完成。请求
Provider 从调用方 Request 作用域解析 `model.Operation`，Bean 不保存 Gin Context。
关闭时先排空 HTTP，再清理应用和数据库；启动失败关闭已由容器所有的资源。

```sh
make generate
make check
make build
# 需要本地源码 workspace 时显式指定：
make check WORKSPACE=../../../go.work
```

`make generate` 按注解 Schema、Nemo 绑定、Gin/IoC 装配的顺序生成。生成文件与
源码一起保留。`make check` 覆盖格式、文件头、模块一致性、vet、单元/集成覆盖率、
race、lint 和生成新鲜度。较小的请求作用域示例见 [examples/gin](../gin/README.zh_CN.md)。
