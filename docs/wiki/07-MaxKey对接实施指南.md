# MaxKey 真实对接实施指南

本文档详细说明将 PlantX 平台从 mock-auth 切换到真实 MaxKey 身份认证需要完成的全部工作。

---

## 一、现状分析

### 1.1 当前认证链路

```
Portal → Nginx Gateway → auth-service → IDP (mock-auth/maxkey)
                                    → IAM (SyncUserFromJWT)
       → 各后端服务 → kit-go/auth/maxkey (校验 JWT)
                    → kit-go/authz/opa (授权决策)
```

### 1.2 需要改造的模块

| 模块 | 文件 | 问题 |
|---|---|---|
| Docker Compose | [docker-compose.yml](file:///e:/git/plantx/deployments/docker-compose/docker-compose.yml) | 缺少 MaxKey 和 MySQL；所有服务硬编码 mock-auth 地址 |
| Nginx 同步脚本 | [nginx-sync.sh](file:///e:/git/plantx/deployments/docker-compose/nginx-sync.sh) | 硬编码 mock-auth 获取 client_credentials token；静态 location 指向 mock-auth |
| Auth Service IDP | [idp.go](file:///e:/git/plantx/platform/auth-service/internal/infra/idp/idp.go) | MaxKey API 路径需要验证和修正 |
| Auth Service 应用层 | [auth_service.go](file:///e:/git/plantx/platform/auth-service/internal/app/auth_service.go) | 缺少 Token Exchange（MaxKey JWT → PlantX JWT） |
| Kit Auth MaxKey | [authenticator.go](file:///e:/git/plantx/kit/kit-go/auth/maxkey/authenticator.go) | Claims 映射需适配 MaxKey 实际字段 |
| Kit Authz OPA | [authorizer.go](file:///e:/git/plantx/kit/kit-go/authz/opa/authorizer.go) | OPA 依赖 JWT 中的 permissions，需支持从 IAM 动态拉取 |
| OPA 策略 | [authz.rego](file:///e:/git/plantx/deployments/docker-compose/opa/authz.rego) | 当前只看 JWT 中的 permissions，需支持 IAM 权限聚合 |
| Mock Auth | [main.go](file:///e:/git/plantx/deployments/docker-compose/mock-auth/main.go) | 对接后可保留为开发模式，但生产环境应移除 |

---

## 二、分阶段实施计划

### Phase 0：前置准备（MaxKey 部署与配置）

**目标**：部署 MaxKey 并完成基础配置，确保能签发 JWT。

#### 任务 0.1：部署 MaxKey

MaxKey 官方依赖 MySQL，需要同时部署。在 [docker-compose.yml](file:///e:/git/plantx/deployments/docker-compose/docker-compose.yml) 中添加：

```yaml
mysql-maxkey:
  image: mysql:8.0
  environment:
    MYSQL_ROOT_PASSWORD: maxkey
    MYSQL_DATABASE: maxkey
  command: --default-authentication-plugin=mysql_native_password --character-set-server=utf8mb4 --collation-server=utf8mb4_general_ci
  volumes:
    - mysql_maxkey_data:/var/lib/mysql
  networks:
    - plantx
  healthcheck:
    test: ["CMD", "mysqladmin", "ping", "-h", "localhost", "-u", "root", "-pmaxkey"]
    interval: 5s
    timeout: 5s
    retries: 10

maxkey:
  image: maxkeydotnet/maxkey:latest
  environment:
    MAXKEY_HOST: maxkey
    MAXKEY_PORT: 80
    SPRING_DATASOURCE_URL: jdbc:mysql://mysql-maxkey:3306/maxkey?useUnicode=true&characterEncoding=utf-8&useSSL=false&serverTimezone=Asia/Shanghai
    SPRING_DATASOURCE_USERNAME: root
    SPRING_DATASOURCE_PASSWORD: maxkey
  depends_on:
    mysql-maxkey:
      condition: service_healthy
  ports:
    - "8090:80"
  networks:
    - plantx
```

#### 任务 0.2：在 MaxKey 中配置 OAuth 应用

登录 MaxKey 管理后台（默认 `http://localhost:8090/maxkey`，用户名/密码：`admin`/`maxkey`），需要创建：

1. **OAuth2 应用（用于 Portal 登录，密码模式）**
   - 应用名称：`plantx-portal`
   - 授权类型：勾选 `password`、`refresh_token`、`client_credentials`
   - 回调地址：`http://localhost/api/auth/v1/callback`（如使用授权码模式）
   - 保存 Client ID 和 Client Secret
   - **重要**：在 Token 增强配置中添加自定义 claims：`tenant_id`、`department`
   - 配置 JWKS 地址：`http://maxkey/sign/authz/oauth/v20/keys`（需验证实际路径）

2. **服务账号（用于 nginx-sync 和服务间调用）**
   - 创建一个服务账号用户，用于 client_credentials 模式获取 token
   - 或使用专门的 OAuth 应用，只开 `client_credentials` grant

3. **测试用户与角色**
   - 创建测试用户（如 `admin`、`demo`）
   - 创建角色并分配用户
   - 确认 MaxKey 可以签发包含用户信息的 JWT

#### 任务 0.3：验证 MaxKey OAuth 端点

先用 curl 手动验证 MaxKey 端点（部署后执行）：

```bash
# 1. 验证 token endpoint（密码模式）
curl -X POST "http://localhost:8090/sign/authz/oauth/v20/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=password&username=admin&password=maxkey&client_id=plantx-portal&client_secret=YOUR_SECRET"

# 2. 验证 JWKS endpoint
curl "http://localhost:8090/sign/authz/oauth/v20/keys"

# 3. 验证 client_credentials 模式（nginx-sync 用）
curl -X POST "http://localhost:8090/sign/authz/oauth/v20/token" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials&client_id=plantx-portal&client_secret=YOUR_SECRET"

# 4. 解析返回的 JWT，确认 claims 字段名
# 复制 access_token 到 https://jwt.io 查看 payload
```

> ⚠️ **注意**：不同版本 MaxKey 的 API 路径可能不同：
> - Token endpoint 可能是 `/maxkey/authz/oauth/token` 或 `/sign/authz/oauth/v20/token`
> - JWKS endpoint 可能是 `/sign/authz/oauth/v20/keys` 或 `/maxkey/.well-known/jwks.json`
> - SCIM endpoint 可能是 `/maxkey/api/idm/Users` 或 `/scim/v2/Users`
>
> 请根据实际部署验证后再进行后续代码修改。

---

### Phase 1：统一配置管理

**目标**：消除所有服务中硬编码的 mock-auth 地址，实现配置中心化。

#### 任务 1.1：创建 `.env` 配置文件

在 `deployments/docker-compose/` 下创建 `.env` 文件（不提交到 git）：

```bash
# .env.example - 提交到 git 作为模板
# MaxKey 配置
MAXKEY_BASE_URL=http://maxkey
MAXKEY_JWKS_URL=http://maxkey/sign/authz/oauth/v20/keys
MAXKEY_ISSUER=http://maxkey/sign/authz/oauth/v20
MAXKEY_CLIENT_ID=plantx-portal
MAXKEY_CLIENT_SECRET=your-client-secret
MAXKEY_ADMIN_USERNAME=admin
MAXKEY_ADMIN_PASSWORD=maxkey

# 公共配置
OPA_URL=http://opa:8181
IAM_URL=http://iam-service:8081
IAM_SERVICE_GRPC_ADDR=iam-service:8080
REGISTRY_SERVICE_GRPC_ADDR=registry-service:8080
GATEWAY_SERVICE_GRPC_ADDR=gateway-service:8080
```

#### 任务 1.2：重构 docker-compose.yml 使用 YAML anchors

在 [docker-compose.yml](file:///e:/git/plantx/deployments/docker-compose/docker-compose.yml) 中定义公共配置 anchor：

```yaml
x-common-env: &common-env
  MAXKEY_ISSUER: ${MAXKEY_ISSUER:-http://maxkey/sign/authz/oauth/v20}
  MAXKEY_JWKS_URL: ${MAXKEY_JWKS_URL:-http://maxkey/sign/authz/oauth/v20/keys}
  OPA_URL: ${OPA_URL:-http://opa:8181}
  IAM_URL: ${IAM_URL:-http://iam-service:8081}
  REGISTRY_SERVICE_GRPC_ADDR: ${REGISTRY_SERVICE_GRPC_ADDR:-registry-service:8080}
```

然后每个服务使用 `<<: *common-env` 引用，替换掉所有硬编码的 `MAXKEY_ISSUER: http://mock-auth:8080`。

#### 任务 1.3：各服务环境变量修改汇总

需要修改以下服务的环境变量：

| 服务 | 需修改/添加的变量 |
|---|---|
| `registry-service` | `MAXKEY_ISSUER`、`MAXKEY_JWKS_URL` 改为 MaxKey 地址 |
| `order-service` | 同上 |
| `test-service` | 同上 |
| `tenant-service` | 同上 |
| `iam-service` | 同上 |
| `gateway-service` | 同上 |
| `audit-service` | 同上 |
| `demo-service` | 同上 |
| `auth-service` | `AUTH_IDP_PROVIDER` 改为 `maxkey`；添加 `AUTH_MAXKEY_URL`、`AUTH_MAXKEY_CLIENT_ID`、`AUTH_MAXKEY_CLIENT_SECRET`、`AUTH_MAXKEY_ADMIN_USERNAME`、`AUTH_MAXKEY_ADMIN_PASSWORD` |
| `gateway` (nginx) | `TOKEN_URL` 改为 MaxKey token endpoint；添加 `CLIENT_ID`、`CLIENT_SECRET` |

---

### Phase 2：修正 MaxKey IDP 客户端

**目标**：修正 [idp.go](file:///e:/git/plantx/platform/auth-service/internal/infra/idp/idp.go) 中 MaxKeyClient 的 API 路径和参数。

#### 任务 2.1：根据实际验证的路径修正 API URL

根据 Phase 0.3 的验证结果，修正 `MaxKeyClient` 中的路径：

```go
func (c *MaxKeyClient) tokenURL() string {
    // 根据实际 MaxKey 版本修正，常见路径：
    // v3.x: /sign/authz/oauth/v20/token
    // v4.x: /maxkey/authz/oauth/token
    return strings.TrimRight(c.cfg.BaseURL, "/") + c.cfg.TokenPath
}
```

建议在 `MaxKeyConfig` 中增加可配置路径字段，避免硬编码：

```go
type MaxKeyConfig struct {
    BaseURL       string
    TokenPath     string        // 默认 "/sign/authz/oauth/v20/token"
    JWKSPath      string        // 默认 "/sign/authz/oauth/v20/keys"
    SCIMUsersPath string        // 默认 "/api/idm/Users" (需验证)
    UserInfoPath  string        // MaxKey UserInfo endpoint
    ClientID      string
    ClientSecret  string
    AdminUsername string
    AdminPassword string
    HTTPTimeout   time.Duration
}
```

#### 任务 2.2：添加 UserInfo 端点调用

MaxKey JWT 中可能不包含完整的用户信息（email、displayName、department 等），需要通过 UserInfo 端点获取：

```go
// GetUserInfo 调用 MaxKey UserInfo 端点获取完整用户信息
func (c *MaxKeyClient) GetUserInfo(ctx context.Context, accessToken string) (*UserInfo, error) {
    req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
        strings.TrimRight(c.cfg.BaseURL, "/")+"/sign/authz/oauth/v20/userinfo", nil)
    req.Header.Set("Authorization", "Bearer "+accessToken)
    // ... 解析返回的用户信息
}
```

> 注意：MaxKey UserInfo endpoint 路径需验证，常见为 `/sign/authz/oauth/v20/userinfo` 或 `/maxkey/oauth/userinfo`。

#### 任务 2.3：修正 SCIM 用户创建

MaxKey SCIM 接口的用户创建字段可能不同，需要确认：
- 密码字段是 `password` 还是其他字段
- 租户/组织字段如何传递
- 是否需要额外的 `schemas` 字段

标准 SCIM payload 格式：

```json
{
  "schemas": ["urn:ietf:params:scim:schemas:core:2.0:User"],
  "userName": "demo",
  "password": "password123",
  "displayName": "Demo User",
  "emails": [{"value": "d***@example.com", "primary": true}],
  "active": true,
  "groups": [],
  "extension": {
    "tenantId": "t_001"
  }
}
```

#### 任务 2.4：修正 MaxKeyClient 中 client_credentials 支持

nginx-sync.sh 使用 client_credentials 模式获取 token，需要确认 MaxKey 的 client_credentials 是否正常工作。在 MaxKeyClient 中添加：

```go
func (c *MaxKeyClient) ExchangeClientCredentials(ctx context.Context) (*TokenResponse, error) {
    form := url.Values{}
    form.Set("grant_type", "client_credentials")
    form.Set("client_id", c.cfg.ClientID)
    form.Set("client_secret", c.cfg.ClientSecret)
    // ... 调用 token endpoint
}
```

---

### Phase 3：实现 Token Exchange（核心改造）

**目标**：解决 MaxKey JWT 不包含 permissions/tenant_id 的问题，auth-service 作为 Token Service 将 MaxKey JWT 交换为 PlantX JWT。

这是最关键的改造。原因是：
- MaxKey 签发的 JWT 包含 `sub`、`preferred_username`、`roles`（MaxKey 的角色组）、`org_id` 等
- 但 **不会包含** PlantX 的 `permissions`（如 `order:create`），这些是在 IAM 中配置的
- OPA 策略 [authz.rego](file:///e:/git/plantx/deployments/docker-compose/opa/authz.rego) 依赖 `input.user.permissions`

#### 任务 3.1：在 kit-go 中添加 JWT 签发能力

需要在 kit-go 中添加一个 `TokenIssuer` 组件，用于签发 PlantX 自己的 JWT。

新建文件：`kit/kit-go/auth/token/issuer.go`

```go
package token

import (
    "crypto/rsa"
    "crypto/sha256"
    "encoding/base64"
    "github.com/golang-jwt/jwt/v5"
    "time"
)

type Issuer struct {
    privateKey *rsa.PrivateKey
    keyID      string
    issuer     string
    duration   time.Duration
}

type Options struct {
    PrivateKeyPEM string
    Issuer        string
    Duration      time.Duration
}

func NewIssuer(opts Options) (*Issuer, error) {
    // 解析 RSA 私钥（从配置/环境变量/文件加载）
    // 计算 kid
}

type PlantXClaims struct {
    jwt.RegisteredClaims
    TenantID    string            `json:"tenant_id"`
    Username    string            `json:"preferred_username"`
    Roles       []string          `json:"roles"`
    Permissions []string          `json:"permissions"`
    Attrs       map[string]string `json:"attrs,omitempty"`
}

func (i *Issuer) Issue(userID, tenantID, username string, roles, permissions []string, attrs map[string]string) (string, error) {
    // 签发包含完整权限信息的 PlantX JWT
}
```

> 私钥管理方案：
> - 开发环境：自动生成 RSA key 对，与 mock-auth 类似
> - 生产环境：通过环境变量 `PLANTX_SIGNING_KEY` 传入私钥 PEM，或从 K8s Secret 挂载

#### 任务 3.2：改造 auth-service Login/Register 流程

修改 [auth_service.go](file:///e:/git/plantx/platform/auth-service/internal/app/auth_service.go)：

**Login 流程改为**：

```
1. 用户提交 username + password
2. 调用 MaxKeyClient.ExchangeCredentials → 获得 MaxKey access_token
3. 用 MaxKey access_token 调 MaxKey UserInfo → 获得用户基本信息(sub, username, email等)
4. 调用 IAM SyncUserFromJWT → 把 MaxKey 用户同步到 IAM（创建/更新用户记录）
5. 调用 IAM 查用户的 roles 和 permissions（从 IAM 数据库）
6. 用 TokenIssuer 签发 PlantX JWT（包含 tenant_id, roles, permissions）
7. 返回 PlantX JWT 给前端
```

具体代码改动：

```go
// Login 改造后
func (s *AuthService) Login(ctx context.Context, username, password string) (*idp.TokenResponse, error) {
    // 1. 向 MaxKey 认证，获取 MaxKey JWT
    maxkeyToken, err := s.idp.ExchangeCredentials(ctx, username, password)
    if err != nil {
        return nil, status.Errorf(codes.Unauthenticated, "invalid credentials: %v", err)
    }

    // 2. 验证 MaxKey JWT，获取用户基础信息
    maxkeyUser, err := s.authenticator.Authenticate(ctx, maxkeyToken.AccessToken)
    if err != nil {
        return nil, status.Errorf(codes.Unauthenticated, "invalid maxkey token: %v", err)
    }

    // 3. 同步用户到 IAM
    iamUser, err := s.syncUserToIAM(ctx, maxkeyToken.AccessToken)
    if err != nil {
        return nil, status.Errorf(codes.Internal, "failed to sync user to IAM: %v", err)
    }

    // 4. 从 IAM 查询用户的有效 permissions（通过角色聚合）
    perms, err := s.iam.ListUserPermissions(ctx, &iamapi.ListUserPermissionsRequest{UserId: iamUser.Id})
    if err != nil {
        return nil, status.Errorf(codes.Internal, "failed to load permissions: %v", err)
    }

    // 5. 从 IAM 查询角色名称
    roles, err := s.resolveRoleNames(ctx, iamUser.RoleIds)
    if err != nil {
        return nil, err
    }

    // 6. 签发 PlantX JWT
    tenantID := iamUser.TenantId
    if tenantID == "" {
        tenantID = maxkeyUser.TenantID
    }
    plantxToken, err := s.tokenIssuer.Issue(
        iamUser.Id, tenantID, username, roles, perms.Permissions, maxkeyUser.Claims,
    )
    if err != nil {
        return nil, status.Errorf(codes.Internal, "failed to issue token: %v", err)
    }

    return &idp.TokenResponse{
        AccessToken: plantxToken,
        TokenType:   "Bearer",
        ExpiresIn:   int64(s.tokenIssuer.Duration().Seconds()),
    }, nil
}
```

**Register 流程同理改造**：

1. 调 MaxKey SCIM 创建用户
2. 自动登录（走 Login 流程）
3. 返回 PlantX JWT

#### 任务 3.3：在 IAM proto 中添加 ListUserPermissions RPC

需要在 [iam.proto](file:///e:/git/plantx/platform/iam-service/api/iam.proto) 添加：

```protobuf
rpc ListUserPermissions(ListUserPermissionsRequest) returns (ListUserPermissionsResponse) {
  option (google.api.http) = {
    get: "/api/iam/v1/users/{user_id}/permissions"
  };
  option (plantx.kit.authz.action) = {
    service: "iam"
    resource: "user"
    operation: "read"
  };
}

message ListUserPermissionsRequest {
  string user_id = 1;
}

message ListUserPermissionsResponse {
  repeated string permissions = 1;
}
```

同时在 IAM domain/app/repo/handler 层实现：
- 查询用户 → 角色 → 权限，聚合返回去重后的权限列表

#### 任务 3.4：调整 kit-go auth 配置，所有后端服务验证 PlantX JWT

所有后端服务的 MAXKEY_ISSUER 和 JWKS_URL 不再指向 MaxKey，而是指向 auth-service（或者如果 auth-service 使用非对称密钥签发，需要提供 JWKS endpoint）。

**方案选择**：

**方案 A：auth-service 提供 JWKS endpoint**
- auth-service 暴露 `/.well-known/jwks.json`（类似 mock-auth）
- 所有后端服务配置 `MAXKEY_JWKS_URL=http://auth-service:8081/.well-known/jwks.json`
- `MAXKEY_ISSUER=http://plantx/auth`
- 优点：改动小，沿用现有机制
- 缺点：所有服务启动时要能访问 auth-service

**方案 B：共享公钥配置**（推荐生产用）
- 公私钥对通过 K8s Secret / 环境变量配置
- auth-service 用私钥签发，所有服务用公钥验证
- 配置 `MAXKEY_PUBLIC_KEY_PEM` 环境变量（authenticator.go 已支持）
- 不需要在运行时从 JWKS endpoint 拉取
- 优点：不依赖 auth-service 可用性
- 缺点：密钥轮换需要重启服务

建议 **开发环境用方案 A，生产环境用方案 B**。当前 [authenticator.go](file:///e:/git/plantx/kit/kit-go/auth/maxkey/authenticator.go#L24-L30) 已支持 `PublicKeyPEM` 配置。

为 auth-service 添加 JWKS endpoint（类似 mock-auth 的实现），新建 `internal/interfaces/http/jwks.go`。

#### 任务 3.5：auth-service main.go 添加 TokenIssuer 和 JWKS endpoint

修改 [auth-service/cmd/main.go](file:///e:/git/plantx/platform/auth-service/cmd/main.go)：

```go
// 初始化 TokenIssuer
var tokenIssuer *token.Issuer
signingKeyPath := cfg.GetString("signing_key_path")
if signingKeyPath != "" {
    keyData, err := os.ReadFile(signingKeyPath)
    // 加载私钥
    tokenIssuer, err = token.NewIssuer(token.Options{
        PrivateKeyPEM: string(keyData),
        Issuer:        "plantx-auth",
        Duration:      time.Hour,
    })
} else {
    // 开发模式：自动生成 key
    tokenIssuer, _ = token.NewDevIssuer()
}

authApp, err := app.NewAuthService(idpClient, authenticator, tokenIssuer, iamAddr)

// 添加 JWKS HTTP handler
mux := http.NewServeMux()
mux.HandleFunc("/.well-known/jwks.json", tokenIssuer.JWKSHandler())
// ... 注册到 HTTP server
```

---

### Phase 4：改造 Nginx 同步脚本

**目标**：[nginx-sync.sh](file:///e:/git/plantx/deployments/docker-compose/nginx-sync.sh) 能正确从 MaxKey 获取 client_credentials token，且不再硬编码 mock-auth 的 proxy 规则。

#### 任务 4.1：修改 TOKEN_URL 和认证参数

```bash
# 修改默认值
TOKEN_URL="${TOKEN_URL:-http://maxkey/sign/authz/oauth/v20/token}"
CLIENT_ID="${CLIENT_ID:-plantx-portal}"
CLIENT_SECRET="${CLIENT_SECRET:-portal}"
```

client_credentials 调用 MaxKey 时可能不需要 username/password，当前脚本用的是 client_credentials grant（正确），但需要确认 MaxKey 对此 grant 的支持。

#### 任务 4.2：移除/修改硬编码的 mock-auth 静态 location

修改 `render_conf()` 中 `static-locations.conf` 部分：

```bash
cat > /etc/nginx/conf.d/static-locations.conf <<'EOF'
    # /auth/ 和 /oauth/token 转给 auth-service（不再需要 mock-auth）
    location /api/auth/ {
        set $target auth-service:8081;
        proxy_pass http://$target$request_uri;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }

    location /openapi/ {
        set $target portal:80;
        proxy_pass http://$target$request_uri;
        proxy_set_header Host $host;
    }

    location /.well-known/ {
        set $target auth-service:8081;
        proxy_pass http://$target$request_uri;
        proxy_set_header Host $host;
    }

    location / {
        set $target portal:80;
        proxy_pass http://$target$request_uri;
        proxy_set_header Host $host;
    }
EOF
```

> `/oauth/token` 不再需要直接对外暴露，因为前端调用 `/api/auth/v1/login` 由 auth-service 代理 MaxKey 认证。

#### 任务 4.3：（可选）Nginx 层 JWT 校验

生产环境建议在 Nginx 层加 JWT 校验（使用 `ngx_http_auth_jwt_module` 或 OpenResty + lua-resty-jwt），实现：
- 无效 token 在网关层直接拒绝
- 将 JWT claims 透传给后端（`X-User-ID`、`X-Tenant-ID` 等 header）
- auth 相关路径（`/api/auth/v1/login`、`/api/auth/v1/register`）跳过校验

这部分属于长期优化，初期可以先让各后端服务自己校验 JWT。

---

### Phase 5：JWT Claims 映射适配

**目标**：确保 [authenticator.go](file:///e:/git/plantx/kit/kit-go/auth/maxkey/authenticator.go#L84-L118) 能正确解析 MaxKey 签发的 JWT（以及 Phase 3 后由 auth-service 签发的 PlantX JWT）。

#### 任务 5.1：验证并修正 Claims 字段映射

MaxKey 默认 JWT claims 通常包含：

```json
{
  "sub": "uuid-of-user",
  "preferred_username": "admin",
  "name": "Administrator",
  "email": "a***@example.com",
  "iss": "http://maxkey/sign/authz/oauth/v20",
  "aud": "plantx-portal",
  "exp": 1700000000,
  "iat": 1700000000,
  "roles": ["admin", "user"],
  "org_id": "platform",
  "department": "platform"
}
```

需要在 [authenticator.go](file:///e:/git/plantx/kit/kit-go/auth/maxkey/authenticator.go) 的 `claimsToUser` 中适配：

```go
func claimsToUser(c jwt.MapClaims) (*auth.UserInfo, error) {
    sub, _ := c["sub"].(string)
    if sub == "" {
        sub, _ = c["id"].(string)
    }
    // MaxKey 租户字段可能是 org_id, organization, tenantId 等
    tenantID, _ := c["tenant_id"].(string)
    if tenantID == "" {
        tenantID, _ = c["org_id"].(string)
    }
    username, _ := c["preferred_username"].(string)
    if username == "" {
        username, _ = c["username"].(string)
    }
    if username == "" {
        username, _ = c["loginName"].(string) // MaxKey 可能的字段名
    }
    roles := stringSlice(c["roles"])
    // MaxKey 中 roles 可能是字符串而非数组
    perms := stringSlice(c["permissions"])
    // ...
}
```

> 对接时请先用 jwt.io 解析 MaxKey 实际签发的 JWT，根据实际字段名调整。

#### 任务 5.2：处理 roles 字段格式差异

MaxKey 的 `roles` claim 格式可能是：
- `["admin", "user"]`（字符串数组）
- `"admin,user"`（逗号分隔字符串）
- `[{"id": "xxx", "name": "admin"}]`（对象数组）

需要在 `stringSlice` 函数中兼容处理。

---

### Phase 6：权限聚合与 OPA 策略优化

**目标**：即使 JWT 中没有 permissions（或需要动态权限），授权也能正确工作。

#### 任务 6.1：IAM 中实现用户权限聚合查询

在 IAM 中添加 `ListUserPermissions` 方法，实现：
1. 查用户 → 获取 role_ids
2. 查角色 → 获取 permissions 列表
3. 去重返回

这部分在 Phase 3.3 添加 RPC 时一起实现。

#### 任务 6.2：（可选）OPA 调用 IAM 做权限兜底

当前 [authorizer.go](file:///e:/git/plantx/kit/kit-go/authz/opa/authorizer.go#L86-L96) 在 OPA 拒绝后会尝试 ABAC（通过 IAM），但不会重新查询 RBAC 权限。如果 JWT 中的 permissions 可能过期或不准确，可以让 OPA 侧在决策时从 IAM 拉取最新权限。

更简单的方式：**在 Phase 3 的 Token Exchange 中确保 PlantX JWT 始终包含最新 permissions**，这样就不需要 OPA 额外调用。在用户角色/权限变更时，可通过 token 刷新来获取最新权限。

如果需要实时权限（不重新登录就生效），则需要：
- 缩短 JWT 有效期（如 15 分钟）+ refresh_token 轮换
- 或在 OPA/authorizer 中加缓存层，定期从 IAM 同步用户权限

---

### Phase 7：前端适配

**目标**：确保前端 [LoginPage.tsx](file:///e:/git/plantx/apps/portal/src/LoginPage.tsx) 能正常工作。

当前前端调用 `/api/auth/v1/login` 并存储 access_token，这部分**不需要修改**，因为 Token Exchange 后 auth-service 返回的仍然是标准的 `{access_token, expires_in}` 格式。

需要确认的点：

1. **Token 存储**：前端当前如何存储 token？需要支持 refresh_token 轮换（如果 Phase 6.2 采用短 token）
2. **Token 过期处理**：需要添加 401 拦截器，自动跳转到登录页
3. **Logout**：需要确认是否需要调用 MaxKey 的 logout endpoint（SLO 单点登出）
4. **用户信息显示**：前端从 JWT payload 解码获取用户名/头像等，需确认 PlantX JWT 中包含必要字段

---

### Phase 8：测试与验证

#### 测试清单

1. **登录测试**
   - [ ] admin 用户能正常登录，获取 PlantX JWT
   - [ ] demo 用户能正常登录
   - [ ] 错误密码被拒绝
   - [ ] JWT 中包含正确的 tenant_id、roles、permissions

2. **认证测试**
   - [ ] 不带 token 访问受保护接口返回 401/403
   - [ ] 带有效 token 能正常访问
   - [ ] 带 admin 角色能访问所有接口
   - [ ] 带普通用户角色只能访问有权限的接口

3. **权限测试**
   - [ ] admin 用户能看到所有菜单
   - [ ] 普通用户只能看到有权限的菜单
   - [ ] 修改角色权限后，新签发的 JWT 有正确权限

4. **注册测试**
   - [ ] 新用户注册能在 MaxKey 中创建用户
   - [ ] 注册后自动登录成功
   - [ ] 注册用户在 IAM 中有记录

5. **Nginx 路由同步测试**
   - [ ] nginx-sync 能从 MaxKey 获取 client_credentials token
   - [ ] 路由和微前端能正常注册和代理

6. **服务间调用测试**
   - [ ] 各服务能正确验证 PlantX JWT
   - [ ] 服务启动不依赖 mock-auth

7. **Docker Compose 完整启动测试**
   - [ ] `docker-compose up -d` 所有服务正常启动
   - [ ] 没有对 mock-auth 的依赖
   - [ ] 健康检查通过

---

## 三、文件修改汇总

以下是所有需要修改/新建的文件清单：

### 修改文件

| 文件 | 修改内容 |
|---|---|
| [docker-compose.yml](file:///e:/git/plantx/deployments/docker-compose/docker-compose.yml) | 添加 MaxKey + MySQL；所有服务环境变量改为引用 MaxKey/PlantX JWT；auth-service 切换到 maxkey 模式 |
| [nginx-sync.sh](file:///e:/git/plantx/deployments/docker-compose/nginx-sync.sh) | TOKEN_URL 改为 MaxKey；静态 location 移除 mock-auth，添加 auth-service 和 JWKS 代理 |
| [auth-service/cmd/main.go](file:///e:/git/plantx/platform/auth-service/cmd/main.go) | 添加 TokenIssuer 初始化；添加 JWKS endpoint |
| [auth-service/internal/infra/idp/idp.go](file:///e:/git/plantx/platform/auth-service/internal/infra/idp/idp.go) | 修正 MaxKey API 路径；添加 UserInfo 调用；添加可配置路径 |
| [auth-service/internal/app/auth_service.go](file:///e:/git/plantx/platform/auth-service/internal/app/auth_service.go) | 重写 Login/Register 实现 Token Exchange；从 IAM 查询 permissions；签发 PlantX JWT |
| [kit/kit-go/auth/maxkey/authenticator.go](file:///e:/git/plantx/kit/kit-go/auth/maxkey/authenticator.go) | 适配 MaxKey claims 字段名；兼容多种 roles 格式 |
| [kit/kit-go/authz/opa/authorizer.go](file:///e:/git/plantx/kit/kit-go/authz/opa/authorizer.go) | （可选）添加权限缓存或 IAM 兜底查询 |

### 新建文件

| 文件 | 说明 |
|---|---|
| `deployments/docker-compose/.env.example` | 环境变量模板 |
| `kit/kit-go/auth/token/issuer.go` | JWT 签发组件 |
| `kit/kit-go/auth/token/jwks.go` | JWKS endpoint handler |
| `platform/auth-service/internal/interfaces/http/jwks.go` | auth-service JWKS HTTP handler |
| IAM 权限查询相关文件 | 在 iam-service 中添加 ListUserPermissions 的 domain/app/repo/handler 实现 |

### 保留但可降级使用的文件

| 文件 | 说明 |
|---|---|
| [deployments/docker-compose/mock-auth/main.go](file:///e:/git/plantx/deployments/docker-compose/mock-auth/main.go) | 保留作为本地开发模式（通过 `IDP_PROVIDER=mock` 切换），不用于生产 |

### 需要重新生成的文件

修改 iam.proto 后需要运行代码生成：

```bash
bash scripts/generate.sh
```

---

## 四、快速最小化接入方案（如果想快速验证）

如果只是想先跑通 MaxKey 认证（不做 Token Exchange，JWT 直接用 MaxKey 的），可以只做以下最小改动：

1. 部署 MaxKey（Phase 0）
2. 修改所有服务的 `MAXKEY_ISSUER` 和 `MAXKEY_JWKS_URL` 指向 MaxKey（Phase 1）
3. 修改 auth-service 的 `AUTH_IDP_PROVIDER=maxkey` 并配置 MaxKey 连接参数（Phase 1）
4. 修正 MaxKeyClient 的 API 路径（Phase 2）
5. 修改 nginx-sync.sh 的 TOKEN_URL（Phase 4）
6. 在 MaxKey 中配置自定义 claims，让 JWT 直接包含 `permissions` 和 `tenant_id`（如果 MaxKey 支持）

但这个方案的缺点是：
- MaxKey 很难直接签发 PlantX 的 `resource:operation` 格式 permissions
- 角色权限变更需要在 MaxKey 中维护，而不是在 IAM 中
- 与 PlantX IAM 权限管理重复

**因此强烈建议做 Phase 3 的 Token Exchange 改造**，这是架构上正确的做法。

---

## 五、开发/生产双模式设计

改造完成后，通过环境变量切换 IDP 模式：

```bash
# 本地开发模式（使用 mock-auth，不需要部署 MaxKey）
AUTH_IDP_PROVIDER=mock
MOCK_AUTH_URL=http://mock-auth:8080

# 生产模式（使用真实 MaxKey）
AUTH_IDP_PROVIDER=maxkey
AUTH_MAXKEY_URL=http://maxkey
AUTH_MAXKEY_CLIENT_ID=plantx-portal
AUTH_MAXKEY_CLIENT_SECRET=xxx
AUTH_MAXKEY_ADMIN_USERNAME=admin
AUTH_MAXKEY_ADMIN_PASSWORD=xxx
PLANTX_SIGNING_KEY_PATH=/secrets/jwt-private.pem
```

在 docker-compose 中可以保留两个 profile（或两个 override 文件）：
- `docker-compose.yml`：默认使用 mock-auth（开发模式）
- `docker-compose.maxkey.yml`：override 配置，切换到 MaxKey

---

*文档版本：1.0*
*最后更新：2026-07-13*
