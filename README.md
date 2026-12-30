# Spotter · AI 健身教练

Spotter 是一个移动端优先的 AI 健身闭环应用：

**身体档案 → Eino 生成结构化训练计划 → 记录训练数据 → Agent 结合档案/计划/日志复盘 → 生成下一版计划**

技术栈：

- 后端：**Go 1.27 + Kratos + Eino ADK + Ent**
- 前端：**React 19 + Vite 8 + Tailwind CSS 4 + Capacitor 8**
- 本地存储：默认 **SQLite**，可通过环境变量切换 MySQL

## 初版四张核心表

| 表 | 字段 | 说明 |
| --- | --- | --- |
| `user_profile` | `id`, `height_cm`, `weight_kg`, `goal`, `equipment`, `days_per_week` | 单用户身体档案，注入每次 Agent 对话和计划生成 |
| `training_plans` | `id`, `name`, `status`, `plan_json`, `created_at` | Eino 结构化输出生成的周计划；新计划生成时旧计划自动归档 |
| `workout_logs` | `id`, `plan_id`, `exercise`, `weight_kg`, `reps`, `rpe`, `logged_at` | 实际训练记录，进入 Agent 复盘上下文 |
| `chat_messages` | `id`, `session_id`, `role`, `content`, `created_at` | 用户/教练对话历史 |

初版按**单用户本地应用**实现：不引入 `users`、鉴权或会话表；`user_profile.id` 保留，为后续接入账号体系留出位置。

## 项目结构

```text
api/fitness/v1/              Fitness protobuf API（HTTP/SSE + gRPC）
cmd/server/                  Kratos 入口与 Wire 注入
configs/config.yaml          SQLite + AI Provider 配置
internal/biz/                DO、Repo 接口、Usecase、Eino Agent 编排
internal/data/               Ent PO、SQLite/MySQL Repo 实现
internal/service/            DTO ↔ DO、SSE 流式适配
internal/server/             HTTP/gRPC、CORS、健康检查
web/                         React + Vite + Tailwind 移动端
web/android/                 Capacitor Android 工程
```

## 核心闭环

1. 首次打开填写身体档案：身高、体重、目标、器械、每周训练天数。
2. 点击「生成训练计划」调用 `GenerateTrainingPlan`，Eino 使用 JSON Schema 结构化输出并保存到 `training_plans`。
3. 训练后在「记录」页写入动作、重量、次数、RPE，保存到 `workout_logs`。
4. 「教练」页对话时，Usecase 读取档案、当前计划、最近 30 条训练记录和近 50 条消息，通过 Eino ADK `ChatModelAgent` 注入 System Prompt。
5. 对话通过 HTTP SSE 增量返回并持久化。
6. 再次生成计划时，最新训练日志与 RPE 会参与负荷决策，旧 active 计划自动归档。

## 本地启动

### 1. 后端

默认配置使用 SQLite、无需额外数据库；未配置 AI Key 时自动使用确定性的本地演示模型，完整闭环仍可运行。

```bash
go run ./cmd/server -conf ./configs
```

- HTTP: `http://localhost:8000`
- gRPC: `localhost:9000`
- 健康检查: `GET /healthz`

接入 DeepSeek：

```bash
KRATOS_AI_PROVIDER=deepseek \
KRATOS_AI_API_KEY=sk-... \
go run ./cmd/server -conf ./configs
```

DeepSeek 默认使用 `https://api.deepseek.com` 和 `deepseek-flash`。如需覆盖，可继续设置 `KRATOS_AI_BASE_URL`、`KRATOS_AI_CHAT_MODEL`、`KRATOS_AI_PLAN_MODEL`。

`KRATOS_AI_PROVIDER` 支持：

- `auto`：有 `KRATOS_AI_API_KEY` 用 DeepSeek，否则用本地演示模型
- `deepseek`：使用 DeepSeek，默认 `deepseek-flash`
- `mock`：强制使用确定性的本地演示模型

切换 MySQL：

```bash
KRATOS_DATABASE_DRIVER=mysql \
KRATOS_DATABASE_SOURCE='user:password@tcp(127.0.0.1:3306)/spotter?parseTime=True&charset=utf8mb4&loc=Local' \
go run ./cmd/server -conf ./configs
```

> `configs/config.yaml` 不包含真实密钥。生产环境应关闭 `auto_migrate` 并使用独立迁移流程。

### 2. 前端浏览器开发

```bash
cd web
npm install
npm run dev
```

打开 `http://localhost:5173`。Vite 会将 `/v1` 和 `/healthz` 代理到 `http://127.0.0.1:8000`。

### 3. 测试与构建

```bash
make verify
```

`make verify` 串联 `go test ./...`、`go build ./...`（输出到 `bin/`）和前端 `npm run build`。

- 默认 SQLite 上运行 repo 契约测试（`internal/data/contract_test.go`）；设置 `SPOTTER_TEST_PG_DSN` 后，同一套用例也会对 PostgreSQL 运行（切 PG 前需先在 `internal/data` 注册 PG 驱动）。
- `internal/service` 测试用 fake usecase 覆盖 DTO↔DO 转换、非法输入和 SSE `delta` / `final` 帧；`internal/biz` 测试用 fake repo 覆盖档案 → 计划 → 训练记录 → 对话 → 再生成计划闭环及各类校验错误。
- 前端 `ChatView` 在断流、缺少 `done` 帧或用户停止生成时回滚乐观消息并重新拉取服务端历史。

### 4. 验证清单

- `make verify` 通过（Go 测试、Go 构建、前端构建）。
- mock 闭环：不配置 `KRATOS_AI_API_KEY` 启动 `go run ./cmd/server -conf ./configs`，依次完成 保存档案 → 生成计划 → 记录训练 → 对话 → 再生成计划。
- 真实 DeepSeek 冒烟（需自备 Key）：

```bash
KRATOS_AI_PROVIDER=deepseek KRATOS_AI_API_KEY=sk-... go run ./cmd/server -conf ./configs
curl -N -X POST http://localhost:8000/v1/chat/stream \
  -H 'Content-Type: application/json' \
  -d '{"session_id":"default","content":"复盘我的最近训练，给出下周建议"}'
curl -X POST http://localhost:8000/v1/fitness/plans/generate \
  -H 'Content-Type: application/json' -d '{}'
```

通过标准：SSE 依次返回 `delta` 帧并以带 `"done":true` 的 `message` 帧结束；计划接口返回结构化计划且旧计划被归档。未配置 Key 时该项保持待验证。

## Android / Capacitor

项目已生成 `web/android` 工程。模拟器开发默认指向 `http://10.0.2.2:8000`（宿主机 Kratos）：

```bash
cd web
VITE_API_BASE=http://10.0.2.2:8000 npm run build
npx cap sync android
npm run android:build
```

也可以在 Android Studio 中打开：

```bash
npx cap open android
```

注意：

- `android:build` 需要本机已安装 Android SDK、JDK 和可用的 Gradle 环境。
- `capacitor.config.ts` 为本地调试开启 `cleartext: true`。正式发布前必须改为 HTTPS API，并移除明文流量配置。
- 真机调试需要在构建时把 `VITE_API_BASE` 指向电脑局域网地址，或在发布环境使用公网 HTTPS 域名。

## 主要 API

| Method | Path | 用途 |
| --- | --- | --- |
| `GET` | `/v1/fitness/profile` | 获取身体档案 |
| `PUT` | `/v1/fitness/profile` | 首次创建或更新身体档案 |
| `POST` | `/v1/fitness/plans/generate` | Eino 生成并激活新计划 |
| `GET` | `/v1/fitness/plans` | 计划历史 |
| `GET` | `/v1/fitness/plans/{id}` | 计划详情 |
| `POST` | `/v1/fitness/workouts` | 新增训练记录 |
| `GET` | `/v1/fitness/workouts` | 训练记录列表 |
| `DELETE` | `/v1/fitness/workouts/{id}` | 删除训练记录 |
| `GET` | `/v1/chat/messages` | 对话历史 |
| `POST` | `/v1/chat/stream` | SSE 流式教练对话 |

完整 OpenAPI 见 [`openapi.yaml`](./openapi.yaml)。

## Eino 编排说明

- 对话：单个 Eino ADK `ChatModelAgent` + `Runner(EnableStreaming: true)` 直接流式输出，使用 Session Values 将用户档案、当前计划、近期训练记录注入 System Prompt；三路意图路由与 `compose.Graph` 留到 P2 接入 RAG 时再引入。
- 计划生成：独立的 Eino ChatModel，通过 DeepSeek `response_format: json_object` 并在提示词中附带完整 JSON Schema，再校验、保存并归档旧计划。
- 未配置 `KRATOS_AI_API_KEY` 或显式 `provider=mock` 时使用确定性本地模型（`internal/agent`），可完整走通闭环。
- `biz` 只持有领域模型、Repo 接口和 Agent 边界；`internal/agent` 实现 Eino/DeepSeek 与 mock；`data` 负责 Ent PO 与数据库实现；`service` 只做 DTO/DO 转换与 SSE 适配。

## 知识库（RAG）分工

- 知识库的 schema、迁移、离线摄取/切片/向量化/发布与离线评测在独立 Python 仓库 `rag-pipline`
  （`/Users/xgbt/rag-pipline`）中，M0–M6 已完成；早期规划名 `spotter-kb` 的骨架已废弃。
- 本仓库（Go）只读 PostgreSQL 的 `active_chunks` 视图与当前生效版本的 `sections`，不执行
  KB 的 DDL/DML，也不复制迁移 SQL。
- Go 侧读取契约（`active_chunks` 列、`rag_search_tokens` 全文查询、RRF、`metadata` 词表、
  `read_full_section` 查询与契约测试清单）见 [`docs/kb-contract.md`](./docs/kb-contract.md)。
- 当前 Go 侧尚未接入 KB：`internal/biz` / `internal/data` 还没有 `KBRepo` 与 pgx 实现；
  路线见 [`ROADMAP.md`](./ROADMAP.md) 的 P1 / P2 与迭代 4。

## 当前边界

- 单用户本地闭环，尚未接入登录、多用户隔离和云同步。
- Go 侧尚未接入知识库 RAG：离线管线（`rag-pipline`）已完成，在线检索/引用待 P2 接入。
- 尚未接入 Apple Health / Google Health Connect、推送提醒、图片/视频动作识别。
- 生产发布前需要补充：鉴权、HTTPS、CORS 白名单、数据库迁移、可观测性、限流与隐私合规。
