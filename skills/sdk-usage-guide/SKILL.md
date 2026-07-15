---
name: sdk-usage-guide
description: >
  Guides business developers on using PlantX SDKs and integrating services into the platform.
  Covers frontend usage of @plantx/kit-sdk-api, @plantx/kit-sdk-kit, and @plantx/kit-ui,
  backend usage of kit-go, service registration via registry-service, micro-frontend registration,
  permission declarations, and frontend-backend integration. Use when developers need to build
  business services or micro-frontends on PlantX.
metadata:
  author: PlantX Platform Team
  version: "1.5"
  updated: "2026-07-02"
---

# PlantX SDK Usage Guide

This skill guides business developers through building on the PlantX platform.

## 1. Platform Architecture

PlantX is a multi-tenant micro-frontend + microservices platform:

- **Platform services**
  - `iam-service`: users, roles, permissions, and ABAC (attributes, conditions, policies)
  - `tenant-service`: tenant management
  - `registry-service`: service, application, micro-app, and menu registration
  - `gateway-service`: legacy/management registry API (not the request proxy)
  - `audit-service`: audit logs
  - `notification-service`: notifications
- **Business services**: e.g. `services/order`, exposed via gRPC + grpc-gateway
- **Frontend SDKs**: `@plantx/kit-sdk-api`, `@plantx/kit-sdk-kit`, `@plantx/kit-ui`
- **Backend SDK**: `github.com/plantx/kit/kit-go`
- **API entry point**: nginx / apisix (deployed via `deployments/nginx/`)

## 2. SDK Packages

| Package | Language/Framework | Purpose |
|---------|-------------------|---------|
| `@plantx/kit-sdk-api` | TypeScript | HTTP clients for platform services (registry, iam with ABAC, tenant, gateway, audit) |
| `@plantx/kit-sdk-kit` | React | React context and hooks built on `kit-sdk-api`, including `useKitUser`, `useKitTenant`, `useKitPermission`, `useApplications`, `useMenus`, `useMicroApps`. `useMenus`/`useMicroApps` filter online resources by default |
| `@plantx/kit-ui` | React | Minimal placeholder UI components (`KitLayout`, `UserMenu`). Depends on antd but does not yet use antd components internally |
| `github.com/plantx/kit/kit-go` | Go | Server framework with auth, authz, db, events, and gateway registration. `gateway.AutoRegister` supports `WithApplication`, `WithMicroApp`, and `WithMenu` |

## 3. Frontend Development

### 3.1 Install

```bash
npm install @plantx/kit-sdk-api @plantx/kit-sdk-kit @plantx/kit-ui
# or
pnpm add @plantx/kit-sdk-api @plantx/kit-sdk-kit @plantx/kit-ui
```

### 3.2 Initialize API Client

```typescript
import { createClient } from '@plantx/kit-sdk-api';
import { RegistryServiceClient, IAMServiceClient } from '@plantx/kit-sdk-api/registry';

const apiClient = createClient({
  baseURL: 'https://api.plantx.example.com',
  getToken: () => localStorage.getItem('access_token'),
  onUnauthorized: () => {
    localStorage.removeItem('access_token');
    window.location.href = '/login';
  },
});

const registry = new RegistryServiceClient(apiClient);
const iam = new IAMServiceClient(apiClient);
```

`baseURL` points to the platform API gateway (nginx/apisix). All platform and business endpoints are exposed under `/api/<service>/v1/...`.

### 3.3 Call Platform APIs

```typescript
import { TenantServiceClient } from '@plantx/kit-sdk-api/tenant';
import { AuditServiceClient } from '@plantx/kit-sdk-api/audit';

const tenantClient = new TenantServiceClient(apiClient);
const { tenants } = await tenantClient.listTenants();

const auditClient = new AuditServiceClient(apiClient);
const { logs } = await auditClient.listAuditLogs({
  tenant_id: currentTenantId,
  limit: 20,
});
```

### 3.4 React Kit Context

```tsx
import { KitProvider } from '@plantx/kit-sdk-kit';
import type { KitContextValue } from '@plantx/kit-sdk-kit';

const value: KitContextValue = {
  user: {
    id: 'u-123',
    username: 'alice',
    displayName: 'Alice',
    roles: ['admin'],
    permissions: ['order:read', 'order:write'],
  },
  tenant: { id: 't-1', name: 'Default' },
  apiClient,
};

function App() {
  return (
    <KitProvider value={value}>
      <Router />
    </KitProvider>
  );
}
```

### 3.5 Permission Hook

```tsx
import { useKitPermission } from '@plantx/kit-sdk-kit';

function OrderPage() {
  const canWrite = useKitPermission('order:write');
  return (
    <div>
      <h1>Order Management</h1>
      {canWrite && <button>Create Order</button>}
    </div>
  );
}
```

### 3.6 UI Components

```tsx
import { KitLayout, UserMenu } from '@plantx/kit-ui';

function Layout({ children }: { children: React.ReactNode }) {
  return (
    <KitLayout title="Order Center" user={{ displayName: 'Alice' }}>
      <UserMenu onLogout={() => { /* ... */ }} />
      {children}
    </KitLayout>
  );
}
```

`@plantx/kit-ui` currently provides minimal placeholder components. antd is available as a dependency for future enhancement.

### 3.7 Data-Fetching Hooks

`@plantx/kit-sdk-kit` also provides hooks that load platform registry data. By default `useMenus` and `useMicroApps` only return `RESOURCE_STATUS_ONLINE` resources so the UI hides menus and micro-apps whose backend service is offline. Pass `includeOffline: true` when you need to show or manage offline resources (e.g. in an admin console).

```tsx
import {
  useApplications,
  useMenus,
  useMicroApps,
  useRegistryClient,
} from '@plantx/kit-sdk-kit';

function Navigation() {
  const { activeApplications, loading } = useApplications();
  const { menus } = useMenus();
  const { microApps } = useMicroApps({ applicationId: 'demo' });

  // Admin view that also lists offline resources
  const { menus: allMenus } = useMenus({ includeOffline: true });

  if (loading) return <div>Loading...</div>;

  return (
    <nav>
      <h3>Applications</h3>
      <ul>
        {activeApplications.map((app) => (
          <li key={app.key}>{app.name}</li>
        ))}
      </ul>

      <h3>Menus</h3>
      <ul>
        {menus.map((menu) => (
          <li key={menu.id}>{menu.labelKey}</li>
        ))}
      </ul>

      <h3>Micro Apps</h3>
      <ul>
        {microApps.map((app) => (
          <li key={app.name}>{app.name}</li>
        ))}
      </ul>
    </nav>
  );
}
```

These hooks use the `apiClient` from `KitContext` automatically. You can also pass a custom `RegistryServiceClient` as the second argument if you do not want to use context.

### 3.8 Micro-Frontend Registration

A business frontend is usually a qiankun micro-app. The metadata is registered by the backend on startup:

- `name`: unique micro-app name
- `route`: mount route, e.g. `/order`
- `bundleUrl`: JS bundle URL
- `menuLabelKey`: i18n key for the menu label
- `requirePermission`: permission required to access the app

The frontend only needs to build and deploy static assets to the configured `bundleUrl`.

### 3.9 Calling Business Service Endpoints

`@plantx/kit-sdk-api` currently exports clients only for `iam`, `tenant`, `gateway`, `audit`, and `registry`. There is no generated `order` client yet. To call a business service endpoint, use the generic client:

```typescript
const orders = await apiClient.get<{ orders: any[] }>('/api/order/v1/orders');
```

**Generated SDK basePath**: if you generate a TypeScript SDK from the service's OpenAPI spec, the generated methods usually already include `/v1/...`. Set `basePath` to `/api/order` only, not `/api/order/v1`, to avoid double-prefixing (`/api/order/v1/v1/...`).

### 3.10 ABAC (Attribute-Based Access Control)

`iam-service` now supports ABAC policies in addition to RBAC. An ABAC policy contains:

- **Attribute**: a named attribute such as `department` with a value type (e.g. `string`).
- **Condition**: a rule that compares an attribute value against an expected value using operators `eq`, `ne`, `in`, or `not_in`.
- **Policy**: binds permissions to a set of conditions with an `allow` or `deny` effect and a priority.

Use `IAMServiceClient` to manage them:

```typescript
import { IAMServiceClient } from '@plantx/kit-sdk-api/iam';

const iam = new IAMServiceClient(apiClient);

// Attributes
const attr = await iam.createAttribute({
  key: 'department',
  valueType: 'string',
  description: 'User department',
});
const { attributes } = await iam.listAttributes();

// Conditions
const cond = await iam.createCondition({
  name: 'sales-dept',
  attributeKey: 'department',
  operator: 'eq',
  value: 'sales',
});
const { conditions } = await iam.listConditions();

// Policies
const policy = await iam.createPolicy({
  name: 'sales-can-list-items',
  description: 'Allow sales users to list items',
  effect: 'allow',
  priority: 10,
  permissions: ['item:list'],
  conditionIds: [cond.id],
});
const { policies } = await iam.listPolicies();

// Evaluate a policy manually
const decision = await iam.evaluatePolicy({
  permission: 'item:list',
  userAttributes: { department: 'sales' },
});
```

The `kit-go` authz interceptor evaluates ABAC automatically after OPA/RBAC when the backend is configured with `IAM_URL` (see section 4.9).

## 4. Backend Development

### 4.1 Service Structure

Reference `services/order/`:

```text
services/<service>/
├── api/                  # Generated gRPC/gateway code
├── cmd/main.go           # Entry point
├── internal/
│   ├── app/              # Use cases
│   ├── domain/           # Domain models/interfaces
│   ├── infra/            # Infrastructure (db, events, repos, sqlc)
│   └── interfaces/       # gRPC handlers
├── migrations/           # DB migrations (optional)
├── Dockerfile
├── go.mod
└── go.sum
```

sqlc queries live in `internal/infra/sqlc/`.

### 4.2 Start a Service with kit-go

```go
package main

import (
    "context"
    "log"

    "github.com/plantx/kit/kit-go/config/env"
    "github.com/plantx/kit/kit-go/gateway"
    "github.com/plantx/kit/kit-go/server"
    "github.com/plantx/services/order/api"
    "github.com/plantx/services/order/internal/app"
    "github.com/plantx/services/order/internal/infra/repo"
    grpcsrv "github.com/plantx/services/order/internal/interfaces/grpc"
    "google.golang.org/grpc/reflection"
)

func main() {
    cfg := env.New("ORDER")
    logger, _ := zaplog.New()
    repository := repo.NewInMemoryRepo()
    orderApp := app.NewOrderService(repository)

    srv := server.New(server.Options{
        ServiceName: "order-service",
        GRPCPort:    8080,
        HTTPPort:    8081,
        Logger:      logger,
        GatewayRegistrar: gateway.AutoRegister("order-service"),
    })

    handler := grpcsrv.NewHandler(orderApp)
    api.RegisterOrderServiceServer(srv.GRPC(), handler)
    reflection.Register(srv.GRPC())

    if err := srv.RegisterGateway(context.Background(), api.RegisterOrderServiceHandler); err != nil {
        log.Fatal(err)
    }
    if err := srv.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
}
```

### 4.3 Register Service with Platform

Use `gateway.AutoRegister` to register with `registry-service` on startup. A service can declare its application, micro-frontend manifest, and portal menus in one place:

```go
gateway.AutoRegister("order-service",
    gateway.WithApplication(gateway.Application{
        Key:       "order",
        Name:      "Order",
        LabelKey:  "nav.orders",
        Icon:      "ShoppingCartOutlined",
        SortOrder: 10,
        // Status defaults to ACTIVE if omitted
    }),
    gateway.WithMicroApp(gateway.MicroApp{
        Name:              "order-ui",
        Route:             "/order",
        BundleURL:         "/apps/order-ui/order-ui.js",
        MenuLabelKey:      "nav.orders",
        RequirePermission: "order:read",
    }),
    gateway.WithMenu(gateway.Menu{
        LabelKey:          "nav.orders.list",
        Route:             "/order",
        Icon:              "ShoppingCartOutlined",
        SortOrder:         10,
        MicroAppName:      "order-ui",
        RequirePermission: "order:read",
    }),
    gateway.WithMenu(gateway.Menu{
        LabelKey:          "nav.orders.settings",
        Route:             "/order/settings",
        Icon:              "SettingOutlined",
        SortOrder:         20,
        MicroAppName:      "order-ui",
        RequirePermission: "order:admin",
        // Reference a parent menu registered earlier by its label key
        ParentLabelKey:    "nav.orders",
    }),
    gateway.WithGRPCHost("order-service:8080"),
    gateway.WithRESTPrefix("/api/order/v1"),
    gateway.WithRESTHost("order-service:8081"),
    gateway.WithRegistryAddr("registry-service:8080"),
)
```

**Defaults**:

- Registry address: env `REGISTRY_SERVICE_GRPC_ADDR`, default `registry-service:8080`
- gRPC host: env `<SERVICE_UPPER>_GRPC_HOST`, default `<service-name>:8080`
- REST prefix: env `<SERVICE_UPPER>_REST_PREFIX`, default `/api/<base>/v1` (strips `-service`)
- REST host: env `<SERVICE_UPPER>_REST_HOST`, default empty (the gateway falls back to `<service-name>:8081`)

For `order-service`, the default REST prefix is `/api/order/v1`.

**Nested menus**: declare a parent menu first, then set `ParentLabelKey` on child menus to the parent's `LabelKey`. `kit-go` resolves the parent's registry ID at registration time and stores it as `parent_id`. You can also pass a raw registry UUID in `ParentID` when you already know it.

**Idempotency**: menu registration is upserted by `(application_id, label_key, route)`. Restarting a service updates existing menus instead of creating duplicates. The service lifecycle state machine sets menus and micro-apps `OFFLINE` when the service stops and back to `ONLINE` when it starts.

### 4.4 Declarative Registration via YAML

For better developer experience, a service can declare its registration in a YAML file and load it at startup. This keeps boilerplate out of Go code and makes cross-machine addresses easier to configure through environment variables.

Create `config/service.yaml`:

```yaml
service:
  name: order-service
  # grpc_host is used for service-to-service gRPC calls.
  grpc_host: ${ORDER_SERVICE_GRPC_HOST:-order-service:8080}
  # rest_host is the HTTP upstream used by the platform nginx gateway.
  # Set it when the service runs on a non-standard port or outside the
  # default Docker network (e.g. 192.168.70.28:8080). Leave empty to use
  # the default <service-name>:8081.
  rest_host: ${ORDER_SERVICE_REST_HOST:-}
  rest_prefix: /api/order/v1
  registry_addr: ${REGISTRY_SERVICE_GRPC_ADDR:-registry-service:8080}

application:
  key: order
  name: Order
  label_key: nav.orders
  icon: ShoppingCartOutlined
  sort_order: 10
  status: ACTIVE

micro_apps:
  - name: order-ui
    route: /order
    bundle_url: /apps/order-ui/order-ui.js
    menu_label_key: nav.orders
    require_permission: order:read
    upstream: ${ORDER_UI_UPSTREAM:-order-ui:80}

permissions:
  - name: order:read
    resource: order
    operation: read
    description: Read orders

  - name: order:admin
    resource: order
    operation: admin
    description: Administer orders

menus:
  - label_key: nav.orders
    icon: ShoppingCartOutlined
    sort_order: 0
    require_permission: order:read

  - label_key: nav.orders.list
    route: /order
    icon: ShoppingCartOutlined
    sort_order: 10
    micro_app_name: order-ui
    require_permission: order:read
    parent_label_key: nav.orders

  - label_key: nav.orders.settings
    route: /order/settings
    icon: SettingOutlined
    sort_order: 20
    micro_app_name: order-ui
    require_permission: order:admin
    parent_label_key: nav.orders
```

Then load it in `main.go`:

```go
configPath := os.Getenv("ORDER_SERVICE_CONFIG")
if configPath == "" {
    configPath = "config/service.yaml"
}
registrar, err := gateway.AutoRegisterFromConfig(configPath)
if err != nil {
    log.Fatalf("load gateway config: %v", err)
}
```

Environment variable expansion supports `${VAR}` and `${VAR:-default}`. This lets the same image run in Docker Compose (using defaults) and in production (using real IPs/hostnames).

**Permissions**: the `permissions` section declares the RBAC permissions that this service exposes. On startup they are synced to `iam-service` so platform admins can compose roles in `registry-admin-ui`. Any `require_permission` referenced by menus or micro-apps must exist in the service's declared permissions or already in IAM.

**Windows Docker Desktop network note**: Docker Desktop for Windows binds published ports to the host's `localhost` by default. If you register `rest_host` as the LAN IP of the host (e.g. `192.168.70.28:8080`), the nginx container may not be able to reach it. Either expose the port on `0.0.0.0` (`0.0.0.0:8080:8080`) or route through a host-side proxy that forwards from a container-reachable address.

**Avoid duplicate registration**: do not run a manual registration script and `gateway.AutoRegister` at the same time for the same service. If duplicate or empty-name services appear in `registry-admin-ui`, delete them via the registry API and restart the service so it registers cleanly.

**Verify registration**:

```bash
export TOKEN=$(curl -s -X POST http://localhost:8080/oauth/token \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  -d 'grant_type=client_credentials&client_id=portal&client_secret=portal' | \
  python3 -c "import sys,json; print(json.load(sys.stdin).get('access_token',''))")

curl -s -H "Authorization: Bearer $TOKEN" http://localhost/api/registry/v1/services | \
  python3 -m json.tool
```

Check that the response contains the expected `restHost`, `restPrefix`, `microApps`, and `menus`.

### 4.5 Micro-App Routing Patterns

The PlantX portal uses React Router with wildcard matching for micro-app routes, so both of the following patterns are supported.

#### Pattern A: One micro-app handles a whole route prefix

Register a single micro-app at `/novaai`. The portal will route `/novaai/*` to that micro-app, and its internal router handles sub-pages like `/novaai/embedding-models` and `/novaai/vector-stores`.

**qiankun basename**: the micro-app receives its mount route in qiankun props (e.g. `props.route = '/novaai'`). Set the inner `BrowserRouter` `basename` to the same value so that sub-routes match and the micro-app does not unmount/remount when navigating between `/novaai/embedding-models` and `/novaai/vector-stores`:

```tsx
function App(props: { route?: string }) {
  return (
    <BrowserRouter basename={props.route || '/novaai'}>
      <Routes>{/* ... */}</Routes>
    </BrowserRouter>
  );
}
```

```yaml
micro_apps:
  - name: novaai-ui
    route: /novaai
    bundle_url: /apps/novaai-ui/novaai-ui.js
    upstream: novaai-ui:80

menus:
  - label_key: nav.novaai.embedding_models
    route: /novaai/embedding-models
    micro_app_name: novaai-ui

  - label_key: nav.novaai.vector_stores
    route: /novaai/vector-stores
    micro_app_name: novaai-ui
```

#### Pattern B: Multiple independent micro-apps under one application

Register separate micro-apps for each sub-feature. They can share the same `application.key` so they appear under the same product menu group.

```yaml
micro_apps:
  - name: novaai-embedding-models
    route: /novaai/embedding-models
    bundle_url: /apps/novaai-embedding-models/novaai-embedding-models.js
    upstream: novaai-embedding-models:80

  - name: novaai-vector-stores
    route: /novaai/vector-stores
    bundle_url: /apps/novaai-vector-stores/novaai-vector-stores.js
    upstream: novaai-vector-stores:80

menus:
  - label_key: nav.novaai.embedding_models
    route: /novaai/embedding-models
    micro_app_name: novaai-embedding-models

  - label_key: nav.novaai.vector_stores
    route: /novaai/vector-stores
    micro_app_name: novaai-vector-stores
```

Routes are sorted by depth so more specific paths are matched first (`/novaai/embedding-models` before `/novaai`).

### 4.6 Route Registration

`registry-service` records the service's `rest_prefix` as a wildcard route (`{Path: svc.RestPrefix, Method: "*"}`). Individual REST paths are handled by each service's own grpc-gateway. The platform API gateway (nginx/apisix) uses registry data to route `/api/order/v1/...` to the backend.

**Important**: nginx forwards the full path (`/api/order/v1/orders`) to the upstream. The service's grpc-gateway must register the same complete path. Do **not** strip `/api/order` inside the service and then register only `/v1/orders`; the gateway already sends the full path. If you are using a custom HTTP mux in front of grpc-gateway, route `/api/order/v1/*` to the grpc-gateway handler unchanged, for example:

```go
mux := http.NewServeMux()
mux.Handle("/api/order/v1/", gatewayHandler) // gatewayHandler is the grpc-gateway mux
```

The gateway upstream is determined as follows:

1. If the service registered a non-empty `rest_host`, use it as the upstream (e.g. `192.168.70.28:8080`).
2. Otherwise fall back to `<service-name>:8081` for standard PlantX Docker deployments.

### 4.7 Declare Permissions

In the proto file:

```protobuf
import "plantx/kit/authz.proto";

rpc ListOrders(ListOrdersRequest) returns (OrderList) {
  option (google.api.http) = {
    get: "/api/order/v1/orders"
  };
  option (plantx.kit.authz.action) = {
    service: "order"
    resource: "order"
    operation: "list"
  };
}
```

The `kit-go` authz interceptor validates that the caller has the required permission.

### 4.8 Call Platform Services from Go

```go
import (
    "context"
    "github.com/plantx/kit/kit-go/gateway"
)

client, err := gateway.NewClient("registry-service:8080")
if err != nil {
    log.Fatal(err)
}
defer client.Close()

apps, err := client.ListApplications(context.Background())
```

### 4.9 ABAC Authorization

`kit-go` can evaluate ABAC policies hosted in `iam-service` as a fallback when OPA or RBAC denies a request. Enable it by setting the `IAM_URL` environment variable (or passing `IAMURL` to the OPA authorizer). ABAC evaluation depends on JWT authentication first, so also configure `MAXKEY_JWKS_URL` (or equivalent JWT verification) before ABAC can be reached:

```go
authorizer := authzopa.New(authzopa.Options{
    URL:          os.Getenv("OPA_URL"),
    DecisionPath: os.Getenv("OPA_DECISION_PATH"),
    IAMURL:       os.Getenv("IAM_URL"), // e.g. http://iam-service:8081
})
```

The authorizer sends the requested permission and JWT claims to `iam-service`'s `EvaluatePolicy` endpoint. If a matching ABAC policy allows the action, the request is permitted. This lets platform admins write fine-grained rules (e.g. "users in the sales department can list items") without redeploying services.

## 5. Permission Naming

Permissions are managed by `iam-service` in the form `<resource>:<operation>`, e.g.:

- `order:read`
- `order:write`
- `order:list`

Proto authz actions (`service=order, resource=order, operation=list`) map to the permission `order:list`. The `service` field is metadata, not part of the permission expression.

Frontend uses `useKitPermission('order:read')` for button-level control.

## 6. Application-Scoped Menus and Micro-Apps

`registry-service` provides APIs to fetch menus and micro-apps for a given application:

- `GET /api/registry/v1/applications/{application_id}/menus`
- `GET /api/registry/v1/applications/{application_id}/micro-apps`

The platform portal uses these endpoints to render navigation and load micro-frontends.

## 7. Frontend-Backend Integration Flow

1. Backend implements gRPC service and declares authz actions.
2. Backend starts with `gateway.AutoRegister`, registering service, application, micro-app, and menus with `registry-service`.
3. The platform API gateway (nginx/apisix) routes `/api/order/v1/...` to the order service based on registry data.
4. Frontend uses `@plantx/kit-sdk-api` to call `/api/order/v1/...` through the API gateway.
5. The portal uses `useMenus` / `useMicroApps` to load online resources and render navigation / load micro-frontends.
6. When the service stops, the Temporal lifecycle workflow marks related menus and micro-apps `OFFLINE`; they become visible again after the service restarts.

## 8. Local Environment Variables

```bash
# Service
ORDER_GRPC_PORT=8080
ORDER_HTTP_PORT=8081
ORDER_DATABASE_DSN=postgres://user:pass@localhost:5432/order?sslmode=disable
ORDER_NATS_URL=nats://localhost:4222
ORDER_TRACING_ENABLED=true

# Auth (MaxKey)
MAXKEY_ISSUER=https://maxkey.example.com
MAXKEY_JWKS_URL=https://maxkey.example.com/.well-known/jwks.json

# Authorization (OPA)
OPA_URL=http://localhost:8181
OPA_DECISION_PATH=v1/data/plantx/authz/allow

# Registry
REGISTRY_SERVICE_GRPC_ADDR=localhost:8080

# Windows / external service example
# When a service runs outside the Docker network, set its REST host to an
# address reachable by the nginx container. On Windows Docker Desktop,
# expose the port on 0.0.0.0 so it is reachable from the container network.
# AGENT_SERVICE_REST_HOST=host.docker.internal:8080
# AGENT_SERVICE_GRPC_HOST=host.docker.internal:8080
```

Authentication and authorization are optional at runtime unless the corresponding environment variables are configured.

## 9. Troubleshooting

| Symptom | Cause / Fix |
|---------|-------------|
| 401 from frontend | Check `getToken` returns a valid access token; handle expiration |
| Backend fails to register | Verify `REGISTRY_SERVICE_GRPC_ADDR` and service name uniqueness |
| Micro-app missing from menu | Check `WithApplication` key, `RequirePermission`, and gateway route sync |
| Menu missing after service restart | Menus are upserted by `(application_id, label_key, route)`; verify the menu still has the same key/route and the service lifecycle workflow completed |
| Duplicate menus after restart | Should not happen with menu upsert; check migration `008_menus_upsert` has been applied |
| Permission denied | Verify proto authz action and IAM role assignment |
| Route not proxied / 502 from nginx | Verify `registry-service` has the service's `rest_prefix`; check that `rest_host` matches the service's real HTTP host:port (defaults to `<service-name>:8081`); confirm nginx-sync has reloaded routes |
| Nested menu not shown | Verify the parent menu is declared first, `parent_label_key` matches the parent's `label_key`, and both are in the same application |
| ABAC policy not enforced | Verify `IAM_URL` is set in the backend, the policy's permission/conditions match, and the user JWT contains the expected attributes |
| PlantX nginx 502 / 连不上后端 | `rest_host` 必须能被 nginx 容器访问；Windows Docker Desktop 默认把 `ports: - "8080:8080"` 绑到宿主机 localhost，局域网 IP 无法直接访问，需改成 `0.0.0.0:8080:8080` 或宿主机代理 |
| `/api/<service>/v1/...` 404 | 后端服务需要剥掉 `/api/<service>` 前缀再交给 grpc-gateway；不要在前缀和网关注册路径之间再拼一层 |
| 前端请求 `/api/<service>/v1/v1/...` 404 | SDK 生成的接口路径本身已带 `/v1/...`，`basePath` 只给到 `/api/<service>` 即可，不要重复加 `/v1` |
| 微应用加载后页面空白、子路由不渲染 | 检查 `BrowserRouter` 的 `basename` 是否与 qiankun 传入的 `props.route` 一致 |
| 集合/模型详情页点不开 | 检查详情页组件是否硬编码了错误的 basePath |
| 子菜单不显示 | 当前用户 JWT 中是否包含对应 `requirePermission` |
| 注册出现 name 为空的重复服务 | 手动注册脚本和 `gateway.AutoRegister` 不要同时跑；重复服务可通过 registry API 删除后重启服务重新注册 |

## 10. Related Files

- `kit/kit-sdk-api/src/`
- `kit/kit-sdk-kit/src/`
- `kit/kit-ui/src/`
- `kit/kit-go/gateway/`
- `kit/kit-go/server/`
- `platform/registry-service/api/registry.proto`
- `services/order/cmd/main.go`
- `deployments/nginx/nginx.conf`
- `deployments/nginx/apisix.yaml`
