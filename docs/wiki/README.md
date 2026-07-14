# PlantX 平台 Code Wiki

欢迎来到 PlantX 平台代码知识库。PlantX 是一个遵循契约优先（Contract-First）、领域驱动设计（DDD）和微前端架构的企业级微服务开发平台。

## 文档导航

### 核心架构
- [01-项目架构概览](./01-项目架构概览.md) - 整体技术栈、架构图、设计原则
- [02-后端模块说明](./02-后端模块说明.md) - Go 服务框架、平台服务、业务服务
- [03-前端模块说明](./03-前端模块说明.md) - Portal 主应用、微前端架构、SDK 体系
- [04-契约与代码生成](./04-契约与代码生成.md) - Proto 规范、buf 配置、SDK/OpenAPI 生成

### 开发与部署
- [05-部署与运行](./05-部署与运行.md) - Docker Compose、K8s、本地开发环境
- [06-开发指南](./06-开发指南.md) - 开发流程、新增服务、代码规范

### 实施指南
- [07-MaxKey对接实施指南](./07-MaxKey对接实施指南.md) - 从 mock-auth 切换到真实 MaxKey 认证的完整改造方案

## 技术栈速览

| 层级 | 技术选型 |
|---|---|
| **后端语言** | Go 1.24+ |
| **API 契约** | Protocol Buffers (buf) + gRPC + grpc-gateway |
| **数据持久化** | PostgreSQL + sqlc |
| **微服务框架** | kit-go (自研) |
| **认证** | MaxKey (OIDC/JWT) |
| **鉴权** | Open Policy Agent (OPA) |
| **事件总线** | NATS JetStream |
| **前端框架** | React 18 + TypeScript + Vite |
| **微前端** | qiankun |
| **UI 组件库** | Ant Design |
| **容器化** | Docker + Docker Compose |
| **编排** | Kubernetes (Helm Charts) |
| **工作流** | Temporal (可选) |

## 快速开始

```bash
# 1. 克隆项目
git clone https://github.com/plantx/plantx.git
cd plantx

# 2. 安装依赖
pnpm install

# 3. 生成所有代码
bash scripts/generate.sh

# 4. 使用 Docker Compose 启动完整环境
cd deployments/docker-compose
docker-compose up -d

# 5. 访问 Portal
# http://localhost
```

更多详细内容请参考 [05-部署与运行](./05-部署与运行.md)。

## 目录结构总览

```
plantx/
├── kit/                      # 平台框架层
│   ├── kit-go/              # Go 运行时框架
│   ├── kit-cli/             # 脚手架 CLI
│   ├── kit-sdk-api/         # 前端 API SDK
│   ├── kit-sdk-kit/         # 前端业务 Hooks
│   └── kit-ui/              # 前端 UI 组件库
├── platform/                # 平台公共服务
│   ├── registry-service/    # 注册中心
│   ├── gateway-service/     # 网关服务
│   ├── iam-service/         # 身份与权限服务
│   ├── auth-service/        # 认证服务
│   ├── tenant-service/      # 租户服务
│   ├── audit-service/       # 审计服务
│   └── temporal-worker/     # 工作流 Worker
├── services/                # 业务服务（示例）
│   └── order/               # 订单服务
├── apps/                    # 前端主应用
│   └── portal/              # Portal 门户
├── proto/                   # 公共 Proto 定义
├── openapi/                 # 生成的 OpenAPI 规范
├── deployments/             # 部署配置
│   ├── docker-compose/
│   └── k8s/
└── scripts/                 # 构建脚本
```

## 关键设计原则

1. **契约优先（Contract-First）**：一切从 Proto 开始，先定义接口契约，再生成代码、实现业务
2. **DDD 分层架构**：domain → app → infra → interfaces，依赖方向严格单向
3. **基础设施可替换**：认证、鉴权、事件总线、日志等均通过抽象接口接入，不绑定具体实现
4. **前端只做展示**：UI 不直接调用 API，通过生成的 SDK 调用，菜单/微前端动态加载
5. **业务零感知基础设施**：业务开发者只关注 proto + 领域模型 + UI，认证、鉴权、租户等由 Kit 自动处理
