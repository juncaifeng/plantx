# 声明式配置 + 代码生成 重构设计与实施计划

> 日期：2026-07-14
> 状态：待实施

## 一、现状与问题

### 1.1 当前代码样板化严重

以 [order-service/cmd/main.go](file:///e:/git/plantx/services/order/cmd/main.go) 为例，163 行中只有约 20 行是真正的业务逻辑，其余 140+ 行是所有服务都在复制粘贴的样板：

- 认证 authenticator 初始化（~15行）
- 鉴权 authorizer + resolver 初始化（~25行）
- 数据库连接 + migration（~20行）
- 事件总线初始化（~15行）
- 健康检查函数（~8行）
- 网关注册 Application/MicroApp/Menu（~30行）
- server.Options 组装（~25行）

iam-service、registry-service、gateway-service、tenant-service、audit-service、auth-service、demo-service 都复制了类似代码。改一处要改 8 处。

### 1.2 注册信息散落在 Go 代码中

- 应用名/图标/排序：`gateway.WithApplication(...)` 写在 Go 代码里
- 微前端路由/Bundle URL：`gateway.WithMicroApp(...)` 写在 Go 代码里
- 菜单结构：`gateway.WithMenu(...)` 写在 Go 代码里
- 改个菜单图标/路径需要改 Go 代码、重新编译、重新部署

### 1.3 权限点定义不统一

- 一部分在 proto 注解 `(plantx.kit.authz.action)` 里
- 一部分在 service.yaml 的 permissions 里（demo-service 已迁移）
- 前端用字符串 `"order:read"`，后端也用字符串，拼写错误编译期无法发现
- OPA Rego 策略手写，与权限定义可能脱节

### 1.4 MaxKey 对接代码存在关键缺陷

（详见之前的 Code Review）：Token Exchange 后 JWKS 不匹配、环境变量缺失、nginx-sync 无法认证、SCIM 路径缺失等。

---

## 二、目标架构

### 2.1 开发者最终体验

**业务开发者只需要写：**

1. `service.yaml` — 声明式配置（服务元信息、基础设施、权限、菜单、微前端）
2. `*.proto` — RPC 契约
3. `internal/domain/` — 领域模型
4. `internal/app/` — 应用用例
5. `internal/infra/repo/` — 仓库实现
6. `internal/interfaces/grpc/handler.go` — 参数转换
7. `cmd/main.go` — ~15 行启动入口

**不需要写：**

- ❌ 认证/鉴权组件初始化
- ❌ 数据库连接 + migration 执行
- ❌ 事件总线连接
- ❌ 网关（Application/MicroApp/Menu）注册代码
- ❌ 权限点字符串常量（自动生成）
- ❌ OPA Rego 策略（自动生成）
- ❌ 前端权限常量（自动生成）
- ❌ 前端菜单类型定义（自动生成）

### 2.2 main.go 最终形态

```go
package main

import (
    "context"
    "github.com/plantx/kit/kit-go/server"
    "github.com/plantx/services/order/api"
    "github.com/plantx/services/order/internal/app"
    "github.com/plantx/services/order/internal/interfaces/grpc"
)

func main() {
    server.MustStart("config/service.yaml", server.StartOptions{
        NewApp: func(deps server.AppDeps) (*app.OrderService, error) {
            return app.NewOrderService(deps.Repository(), deps.EventBus())
        },
        Register: func(s *server.Server, orderApp *app.OrderService) error {
            h := grpc.NewHandler(orderApp)
            api.RegisterOrderServiceServer(s.GRPC(), h)
            return s.RegisterGateway(context.Background(), api.RegisterOrderServiceHandler)
        },
    })
}
```

### 2.3 service.yaml 完整 schema

```yaml
service:
  name: order-service
  version: v1
  grpc_port: 8080
  http_port: 8081
  rest_prefix: /api/order/v1

application:
  key: order
  name: Order Management
  label_key: nav.orders
  icon: ShoppingCartOutlined
  sort_order: 10

infrastructure:
  database:
    enabled: true
    driver: postgres
    migrations_dir: ./migrations
  event_bus:
    enabled: true
    driver: nats

auth:
  public_rpcs:
    - /plantx.order.v1.OrderService/Health

permissions:
  - name: order:create
    resource: order
    operation: create
    label_key: permission.order.create
  - name: order:read
    resource: order
    operation: read
    label_key: permission.order.read
  - name: order:list
    resource: order
    operation: list
    label_key: permission.order.list
  - name: order:cancel
    resource: order
    operation: cancel
    label_key: permission.order.cancel

default_roles:
  - name: order_viewer
    permissions: [order:read, order:list]
  - name: order_manager
    permissions: [order:create, order:read, order:list, order:cancel]

micro_apps:
  - name: order-ui
    route: /order
    bundle_url: /apps/order-ui/order-ui.js
    require_permission: order:list

menus:
  - key: /order
    label_key: nav.orders
    icon: ShoppingCartOutlined
    sort_order: 10
    require_permission: order:list
    children:
      - key: /order/list
        label_key: nav.order_list
        route: /order
        micro_app_name: order-ui
        require_permission: order:list
```

---

## 三、分阶段实施计划

### Phase 0：修复 MaxKey 对接阻断性问题（优先级 P0）

**目标**：让现有代码在 MaxKey 模式下能跑通。

**文件改动**：

| # | 文件 | 改动 |
|---|---|---|
| 0.1 | `deployments/docker-compose/docker-compose.maxkey.yml` | 补全所有缺失环境变量：`MAXKEY_INTROSPECTION_URL`、`JWT_SIGNING_KEY_PATH`、`JWT_SIGNING_KID`、`JWT_ISSUER`、`JWT_AUDIENCE`、`IAM_SERVICE_TOKEN`、`AUTH_IAM_URL`；所有服务 `MAXKEY_JWKS_URL` 改为指向 auth-service JWKS（而非 MaxKey JWKS） |
| 0.2 | `platform/auth-service/cmd/main.go` | 添加 JWKS HTTP endpoint（`/.well-known/jwks.json`）暴露签名公钥；Signer 初始化时同时提供公钥给 JWKS handler |
| 0.3 | `platform/auth-service/internal/infra/jwt/signer.go` | 添加 `公钥()` 方法和 `JWKSHandler()` 方法，返回与 mock-auth 相同格式的 JWKS JSON |
| 0.4 | `deployments/docker-compose/maxkey/nginx/default.conf` | 添加 `/api/idm/` SCIM 代理 location 指向 maxkey-mgt |
| 0.5 | `kit/kit-go/auth/maxkey/introspection.go` | 扩展 `introspectResponse` 结构体，解析 `tenant_id`/`org_id`、`roles`、`email`、`name` 字段 |
| 0.6 | `deployments/docker-compose/nginx-sync.sh` | 静态 location 中 `/auth/` 和 `/oauth/token` 改为指向 auth-service；使用 `IAM_SERVICE_TOKEN` 或 servicetoken 调用 registry |
| 0.7 | `deployments/docker-compose/docker-compose.yml` | 给 maxkey-mysql 添加 healthcheck；maxkey/maxkey-mgt 添加 `condition: service_healthy` |
| 0.8 | `platform/auth-service/internal/infra/idp/idp.go` | SCIM create user payload 添加 `"schemas": ["urn:ietf:params:scim:schemas:core:2.0:User"]`；refreshKeys 添加 HTTP 状态码检查 |
| 0.9 | `platform/auth-service/cmd/main.go` | 将 `ChangePassword` 从 `AuthExcludedMethods` 中移除 |
| 0.10 | 生成 RSA 密钥对 | 在 `deployments/docker-compose/auth/` 下放置开发用 JWT 签名私钥/公钥 PEM 文件，docker-compose 挂载给 auth-service |

**验证**：
- `docker compose --profile maxkey up -d` 全部服务启动
- admin 用户通过 Portal 登录，获得 PlantX JWT
- 调用 order-service 的 ListOrders 接口返回数据（权限验证通过）
- 创建订单成功

---

### Phase 1：完善 service.yaml schema 和 AutoRegisterFromConfig（优先级 P1）

**目标**：把所有服务的网关注册（Application/MicroApp/Menu/Permissions）从 Go 代码迁移到 service.yaml。

**文件改动**：

| # | 文件 | 改动 |
|---|---|---|
| 1.1 | `kit/kit-go/gateway/config.go` | 扩展 Config 结构体：添加 `Infrastructure`、`Auth`、`Authz`、`DefaultRoles`、`RPCPermissions` 字段；添加 schema 校验（Validate 方法）；添加 `InfraConfig`、`AuthConfig`、`AuthzConfig` 类型 |
| 1.2 | 各服务 `config/service.yaml` | 为 order/iam/registry/gateway/tenant/audit/auth 各服务创建 service.yaml（demo-service 已有） |
| 1.3 | 各服务 `cmd/main.go` | 将 `gateway.AutoRegister(...)` 替换为 `gateway.AutoRegisterFromConfig("config/service.yaml")` |
| 1.4 | `kit/kit-go/gateway/config.go` | 在 `AutoRegisterFromConfig` 中支持读取 `AuthExcludedMethods`/`AuthzExcludedMethods`/`DefaultRoles` 并同步到 IAM |
| 1.5 | `kit/kit-go/server/server.go` | 添加 `ConfigPath string` 到 Options；在 server.New 中如果 ConfigPath 有值，自动加载配置 |

**迁移完成后**：各服务 main.go 中不再有 `gateway.WithApplication`、`gateway.WithMicroApp`、`gateway.WithMenu` 调用。

---

### Phase 2：实现 server.MustStart 运行时组装（优先级 P1）

**目标**：main.go 从 ~160 行缩减到 ~20 行。

**文件改动**：

| # | 文件 | 改动 |
|---|---|---|
| 2.1 | `kit/kit-go/server/start.go`（新文件） | 实现 `MustStart(configPath string, opts StartOptions)` 和 `StartOptions`、`AppDeps` 类型；内部完成：config 加载→logger→DB+migration→event bus→authenticator→authorizer+resolver→tenant resolver→gateway registrar→NewApp→Register→Run |
| 2.2 | `kit/kit-go/server/deps.go`（新文件） | 定义 `AppDeps` 接口：`Repository()`, `EventBus()`, `DB()`, `Config()`, `Logger()` 等，提供给 NewApp 使用 |
| 2.3 | `kit/kit-go/auth/maxkey/authenticator.go` | 支持从 config 自动初始化 authenticator（已有 EnvOptions，需支持 service.yaml 的 auth 配置） |
| 2.4 | `kit/kit-go/authz/opa/authorizer.go` | 支持从 config 自动初始化 authorizer + iamresolver |
| 2.5 | `kit/kit-go/db/postgres/postgres.go` | 支持从 infrastructure.database 配置自动初始化并运行 migration |
| 2.6 | `kit/kit-go/event/nats/nats.go` | 支持从 infrastructure.event_bus 配置自动初始化 |
| 2.7 | 各服务 `cmd/main.go` | 迁移到 `server.MustStart` 写法，删除样板代码 |

**StartOptions 设计**：

```go
type StartOptions struct {
    // NewApp 创建应用层服务，deps 提供基础设施依赖
    NewApp func(deps AppDeps) (any, error)
    // Register 注册 gRPC handler 和 gateway
    Register func(s *Server, app any) error
    // 可选：自定义 DB 构造（覆盖默认 postgres）
    NewDB func(cfg DBConfig) (db.DB, error)
    // 可选：自定义 EventBus 构造
    NewEventBus func(cfg EventBusConfig) (event.Bus, error)
}
```

**迁移完成后**：各服务 main.go 统一为 ~15-20 行。

---

### Phase 3：实现 kit generate 代码生成（优先级 P1）

**目标**：从 service.yaml + proto 自动生成类型安全的常量和 SDK。

#### 3.1 kit generate 增强

| # | 文件 | 改动 |
|---|---|---|
| 3.1.1 | `kit/kit-cli/cmd/generate.go` | 在现有 proto/sqlc 生成后，增加"kit 配置生成"步骤：遍历所有服务目录，找到 service.yaml，调用代码生成器 |
| 3.1.2 | `kit/kit-cli/internal/gen/`（新目录） | 创建代码生成包：读取 service.yaml，生成 Go/TS/Rego |
| 3.1.3 | `kit/kit-cli/internal/gen/go_perms.go` | 生成 Go 权限常量文件 `permissions.gen.go`（同目录下，package main 或独立包） |
| 3.1.4 | `kit/kit-cli/internal/gen/ts_perms.go` | 生成 TypeScript 权限常量到 `kit/kit-sdk-api/<svc>/permissions.ts` |
| 3.1.5 | `kit/kit-cli/internal/gen/ts_menus.go` | 生成 TypeScript 菜单路径常量到 `kit/kit-sdk-api/<svc>/menus.ts` |
| 3.1.6 | `kit/kit-cli/internal/gen/rego.go` | 生成 OPA Rego 策略文件到 `deployments/docker-compose/opa/policies/<svc>.gen.rego` |
| 3.1.7 | `kit/kit-cli/internal/gen/go_rpc_perms.go` | 生成 gRPC interceptor 权限映射（RPC 全名 → 权限点） |

#### 3.2 生成产物示例

**Go 权限常量** (`permissions.gen.go`)：

```go
// Code generated by kit generate. DO NOT EDIT.
package permissions

const (
    OrderCreate = "order:create"
    OrderRead   = "order:read"
    OrderList   = "order:list"
    OrderCancel = "order:cancel"
)

func All() []string {
    return []string{OrderCreate, OrderRead, OrderList, OrderCancel}
}
```

**TS 权限常量 + Hook** (`@plantx/kit-sdk-api/order`)：

```typescript
// Code generated by kit generate. DO NOT EDIT.
export const OrderPermissions = {
  CREATE: 'order:create',
  READ: 'order:read',
  LIST: 'order:list',
  CANCEL: 'order:cancel',
} as const;

export type OrderPermission = typeof OrderPermissions[keyof typeof OrderPermissions];
```

**Rego 策略** (`order.gen.rego`)：

```rego
package plantx.authz.order

# Auto-generated from order-service/service.yaml
allow if {
    input.action.service == "order"
    perm := sprintf("%s:%s", [input.action.resource, input.action.operation])
    perm in input.user.permissions
}
```

**验证**：
- 运行 `kit generate` 后所有生成文件更新
- Go 常量在 handler 中替换字符串使用
- TS 常量在前端替换字符串使用
- OPA 加载生成的 rego 文件，权限判断正确

---

### Phase 4：权限校验从 proto 注解迁移到 RPC 映射配置（优先级 P2）

**目标**：权限点唯一权威来源是 service.yaml 的 permissions 段，proto 注解不再需要。

| # | 文件 | 改动 |
|---|---|---|
| 4.1 | `kit/kit-go/gateway/config.go` | 支持 `rpc_permissions` 字段映射 RPC 全名到权限点；自动从 RPC 命名约定推导默认映射（CreateXxx→xxx:create, GetXxx→xxx:read, ListXxx→xxx:list 等） |
| 4.2 | `kit/kit-go/server/server.go` | gRPC unary interceptor 中：如果方法不在 AuthExcludedMethods 中，从 rpc_permissions 映射查找所需权限，调用 authorizer.Authorize；不需要从 proto 注解读取 |
| 4.3 | 所有 proto 文件 | 移除 `(plantx.kit.authz.action)` 注解（保持向后兼容：如果 service.yaml 没配置 rpc_permissions，仍回退读 proto 注解） |
| 4.4 | `scripts/generate.sh` | 生成时校验：proto 中所有 RPC 在 service.yaml 中都有对应的权限映射 |

**RPC 命名约定映射规则**：

```
CreateOrder      → order:create
GetOrder         → order:read
ListOrders       → order:list
UpdateOrder      → order:update
DeleteOrder      → order:delete
CancelOrder      → order:cancel          # 非标准动词，需要在 rpc_permissions 显式声明
BatchCancelOrder → order:cancel          # 同上
```

不符合约定的 RPC 在 service.yaml 中显式声明：

```yaml
rpc_permissions:
  CancelOrder: order:cancel
  BatchCancelOrders: order:cancel
```

---

### Phase 5：角色体系与默认角色同步（优先级 P2）

**目标**：服务可以在 service.yaml 中声明 default_roles，启动时自动同步到 IAM。

| # | 文件 | 改动 |
|---|---|---|
| 5.1 | `kit/kit-go/gateway/config.go` | 支持 `default_roles` 字段解析（name, description, permissions 列表） |
| 5.2 | `kit/kit-go/gateway/iam_client.go`（已有） | 添加 `SyncRoles` 方法，服务启动时把 default_roles 同步到 IAM（幂等创建/更新） |
| 5.3 | `platform/iam-service/api/iam.proto` | （如果需要）添加 `UpsertRole` RPC 用于幂等创建角色 |
| 5.4 | `kit/kit-go/gateway/config.go` | AutoRegisterFromConfig 中调用 SyncRoles |
| 5.5 | 平台级角色 | 创建 `platform/config/roles.yaml` 定义平台级角色（platform_admin、service_viewer 等），platform 启动时同步 |

---

### Phase 6：OPA 策略自动生成与加载（优先级 P2）

**目标**：不再手写 authz.rego，所有策略由 kit generate 生成。

| # | 文件 | 改动 |
|---|---|---|
| 6.1 | `kit/kit-cli/internal/gen/rego.go` | 生成每个服务的 `<svc>.gen.rego`；生成总入口 `all.gen.rego` 聚合所有服务策略 |
| 6.2 | `deployments/docker-compose/opa/` | Dockerfile 或启动脚本中复制所有 *.gen.rego 到 OPA 策略目录；保留手写策略（如 ABAC）在 `custom/` 子目录 |
| 6.3 | `deployments/docker-compose/docker-compose.yml` | OPA 挂载 `./opa/policies:/policies` 目录 |
| 6.4 | iamresolver 缓存优化 | `kit/kit-go/authz/iamresolver/permission_resolver.go` 添加带 TTL 的内存缓存（如 5 分钟），避免每次授权都发 3 个 HTTP 请求 |

---

### Phase 7：kit new service 脚手架升级（优先级 P2）

**目标**：`kit new service <name>` 生成的服务直接使用声明式配置。

| # | 文件 | 改动 |
|---|---|---|
| 7.1 | `kit/kit-cli/internal/scaffold/service.go` | 更新脚手架模板：生成 config/service.yaml（带示例 permissions/menus/micro_apps）；cmd/main.go 使用 server.MustStart 写法；生成完整的 DDD 目录结构 |
| 7.2 | `kit/kit-cli/internal/scaffold/` 模板 | 添加 service.yaml 模板、permissions 模板、menus 模板 |
| 7.3 | `kit/kit-cli/cmd/new.go` | 添加 `--with-db`、`--with-events` 等 flag，自动在 service.yaml 的 infrastructure 段开启对应配置 |

生成的新服务目录结构：

```
services/<name>/
├── config/
│   └── service.yaml          # 从模板生成
├── api/
│   └── <name>.proto          # 带示例 RPC
├── migrations/
│   ├── 001_init.up.sql
│   └── 001_init.down.sql
├── internal/
│   ├── domain/
│   │   └── <name>.go
│   ├── app/
│   │   └── service.go
│   ├── infra/
│   │   ├── sqlc/
│   │   │   ├── queries.sql
│   │   │   └── (sqlc 生成)
│   │   └── repo/
│   │       └── <name>_repo.go
│   └── interfaces/
│       └── grpc/
│           └── handler.go
├── cmd/
│   └── main.go               # MustStart 写法，~15 行
├── Dockerfile
├── sqlc.yaml
└── go.mod
```

---

### Phase 8：配置校验与 kit doctor（优先级 P3）

| # | 文件 | 改动 |
|---|---|---|
| 8.1 | `kit/kit-cli/cmd/doctor.go`（新文件） | 实现 `kit doctor` 命令：检查 service.yaml schema 合法性、权限引用完整性（menu.require_permission 是否在 permissions 中定义）、micro_app_name 引用是否存在、RPC 权限映射是否覆盖所有 RPC、环境变量是否设置等 |
| 8.2 | `kit/kit-cli/internal/gen/validate.go`（新文件） | 配置校验逻辑，在 generate 和 doctor 中复用 |
| 8.3 | CI 集成 | 在 generate-check.yml 中增加 `kit doctor` 步骤，PR 中发现配置错误时阻断 |

校验规则示例：

- ✅ permissions 中 name 格式必须是 `<resource>:<operation>`
- ✅ menus 中 require_permission 必须引用已定义的 permission
- ✅ micro_apps 中 name 必须唯一
- ✅ menus 中 micro_app_name 必须引用已定义的 micro_app
- ✅ menus 中 parent_label_key 引用的父菜单必须存在
- ✅ rpc_permissions 中的权限名必须在 permissions 中定义
- ✅ 所有 RPC 方法必须有对应的权限映射（或在 public_rpcs 中）

---

### Phase 9：前端类型安全增强（优先级 P3）

| # | 文件 | 改动 |
|---|---|---|
| 9.1 | `kit/kit-sdk-kit/src/` | 增强 `useHasPermission` Hook 支持类型参数（传入生成的 Permission 类型） |
| 9.2 | `kit/kit-cli/internal/gen/ts_perms.go` | 为每个服务生成 `use<Service>Permission` Hook，参数是该服务的权限类型 |
| 9.3 | 前端菜单 | 从 service.yaml 生成菜单配置，前端运行时从 registry-service 获取菜单时用生成的类型做类型检查 |
| 9.4 | Portal 登录页 | 不需要改动（继续走 /api/auth/v1/login） |

---

## 四、文件改动总览

### 新建文件

```
kit/kit-go/server/
  start.go              # MustStart 实现
  deps.go               # AppDeps 接口

kit/kit-cli/internal/gen/
  gen.go                # 生成器入口
  go_perms.go           # Go 权限常量生成
  ts_perms.go           # TS 权限常量生成
  ts_menus.go           # TS 菜单常量生成
  rego.go               # OPA Rego 生成
  rpc_perms.go          # RPC 权限映射生成
  validate.go           # 配置校验

kit/kit-cli/cmd/
  doctor.go             # kit doctor 命令

platform/config/
  roles.yaml            # 平台级角色定义

deployments/docker-compose/auth/
  jwt-private.pem       # 开发用 JWT 签名私钥
  jwt-public.pem        # 开发用 JWT 签名公钥（不需要，auth-service 暴露 JWKS）

各服务 config/service.yaml（共 8 个服务）
```

### 修改文件

```
kit/kit-go/gateway/config.go            # 扩展 schema、添加 roles 同步、校验
kit/kit-go/server/server.go             # 支持从 ConfigPath 自动配置
kit/kit-go/auth/maxkey/authenticator.go # JWKS 状态码检查等小修
kit/kit-go/auth/maxkey/introspection.go # 扩展 claims 解析
kit/kit-go/authz/opa/authorizer.go      # 支持从 config 初始化
kit/kit-go/authz/iamresolver/*.go       # 添加缓存
kit/kit-cli/cmd/generate.go             # 增加 kit 配置生成步骤
kit/kit-cli/internal/scaffold/service.go # 更新模板

各服务 cmd/main.go（8 个）             # 迁移到 MustStart 写法
所有 proto 文件（可选）                 # 移除 authz.action 注解

deployments/docker-compose/
  docker-compose.yml                   # MaxKey healthcheck、auth 密钥挂载
  docker-compose.maxkey.yml            # 补全环境变量、JWKS 指向 auth-service
  nginx-sync.sh                        # 修复静态 location、servicetoken
  maxkey/nginx/default.conf            # 添加 SCIM 代理
  opa/ (目录)                          # 策略目录结构调整
```

### 删除文件（迁移完成后）

```
deployments/docker-compose/mock-auth/  # 保留但加 profile:mock，maxkey 模式不启动
（各服务 main.go 中删除的样板代码）
```

---

## 五、实施顺序与依赖关系

```
Phase 0 (MaxKey修复)
    ↓
Phase 1 (service.yaml 扩展 + 所有服务迁移到 AutoRegisterFromConfig)
    ↓
Phase 2 (server.MustStart + 所有服务迁移)
    ↓
Phase 3 (kit generate 代码生成) ──→ Phase 4 (RPC权限映射)
    ↓                                      ↓
Phase 5 (角色体系)                   Phase 6 (OPA自动生成)
    ↓                                      ↓
Phase 7 (kit new 脚手架) ─────────→ Phase 8 (kit doctor/校验)
    ↓
Phase 9 (前端类型安全增强)
```

**建议每个 Phase 完成后单独提交**，确保每个阶段都是可运行状态。

---

## 六、向后兼容策略

- **server.New** 保留不删除，现有代码继续工作
- **gateway.AutoRegister(...)** 函数式选项保留不删除
- **proto 注解** `(plantx.kit.authz.action)` 继续支持，作为 service.yaml 未配置时的 fallback
- **mock-auth** 保留在 `profile: [mock]` 中作为默认开发模式，不做 MaxKey 开发的开发者不受影响
- 环境变量配置优先级高于 service.yaml（service.yaml 中 `${VAR:-default}` 已支持）

---

## 七、工作量估算

| Phase | 预估工作量 | 风险 |
|---|---|---|
| Phase 0: MaxKey P0 修复 | 1-2 天 | 中（需要实际部署 MaxKey 验证） |
| Phase 1: service.yaml 扩展 + 迁移 | 1-2 天 | 低 |
| Phase 2: MustStart + 迁移 | 2-3 天 | 中（需要仔细测试每个服务启动） |
| Phase 3: kit generate 代码生成 | 2-3 天 | 低 |
| Phase 4: RPC 权限映射 | 1-2 天 | 低 |
| Phase 5: 角色体系 | 1-2 天 | 低 |
| Phase 6: OPA 自动生成 | 1 天 | 低 |
| Phase 7: kit new 脚手架 | 1 天 | 低 |
| Phase 8: kit doctor 校验 | 1 天 | 低 |
| Phase 9: 前端类型安全 | 1-2 天 | 低 |
| **总计** | **11-18 个工作日** | |

---

*文档版本：1.0*
