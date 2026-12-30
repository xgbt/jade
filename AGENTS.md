# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# Repository Guidelines

Spotter 是一个移动端优先的 AI 健身教练应用：身体档案 → Eino 生成结构化训练计划 →
记录训练 → Agent 结合档案/计划/日志复盘 → 生成下一版计划。后端是 Go 1.27 + Kratos v3 +
Eino ADK + Ent，前端是 React 19 + Vite + Tailwind + Capacitor；本地开发默认 SQLite，
生产目标 PostgreSQL（pgx 驱动已接入 `internal/data`）。
**产品形态以 `ROADMAP.md` 为准**：目标是单实例云端多用户（PostgreSQL + 鉴权 + 用户隔离）；
当前代码仍处于 R0 之前的**单用户本地原型**阶段（SQLite、无鉴权），CLAUDE.md/README 中的“本地”
仅描述现状。代码与文档冲突时以 `ROADMAP.md` 为准。

`AGENTS.md` 是本文件的真实内容，`CLAUDE.md` 是指向它的符号链接；编辑时改 `AGENTS.md`（通过
`CLAUDE.md` 写入会落到同一文件）。

## Commands

### 后端

```bash
go run ./cmd/server -conf ./configs   # HTTP :8000 / gRPC :9000 / GET /healthz
go test ./...                         # 全部 Go 测试
go test ./internal/agent -run TestMockAgent -v  # 单个测试
SPOTTER_TEST_PG_DSN='postgres://...' go test ./internal/data -run TestFitnessRepoContractPostgres -v
make verify                           # go test + go build(→bin/) + 前端 npm run build
make build
```

- 配置来源 `configs/config.yaml`，环境变量通过 Kratos env source 以 `KRATOS_` 前缀覆盖
  （如 `KRATOS_AI_PROVIDER`、`KRATOS_AI_API_KEY`、`KRATOS_DATABASE_DRIVER`、`KRATOS_DATABASE_SOURCE`、
  `KRATOS_DATA_AUTO_MIGRATE`、`KRATOS_HTTP_ALLOWED_ORIGINS`）。
- 数据库 driver：`sqlite`（默认，本地开发）或 `postgres`（pgx）。
- HTTP 跨域由 `server.http.allowed_origins` 白名单控制（逗号分隔，默认 `*` 仅用于本地开发）；
  SSE 流式 RPC（`/v1/chat/stream`）不受 HTTP 总超时限制。
- `Makefile verify` 串联 `go test ./...`、`go build`、前端构建；CI 与本地都应在提交前跑通。
- AI provider 解析：`auto`（默认）在 `api_key` 非空时用 DeepSeek，否则用确定性本地 mock 模型；
  也可显式设 `deepseek` / `mock`。mock 路径能完整走通闭环，无需外部 Key。

### 代码生成

- `make api`：`buf generate` 生成 `api/fitness/v1/*.pb.go`、`*_grpc.pb.go`、`*_http.pb.go` 与 `openapi.yaml`。
- `make config`：生成 `internal/conf/conf.pb.go`。
- `make generate`：`go generate ./...`（Ent schema → `internal/data/ent/`，Wire → `wire_gen.go`）并 `go mod tidy`。
- `make all` = api + config + generate。

### 前端（web/）

```bash
cd web
npm install && npm run dev     # Vite :5173，代理 /v1 与 /healthz 到 127.0.0.1:8000
npm run build                  # tsc --noEmit && vite build
make web-dev / web-build / web-install
make android-sync / android-build   # Capacitor Android（需 JDK + Android SDK）
```

- 非浏览器环境通过 `VITE_API_BASE` 指定后端地址；Capacitor Android 默认 `http://10.0.2.2:8000`。
- `vite.config.ts` 代理仅用于本地开发；Android 调试的 `cleartext: true` 上线前必须改为 HTTPS。

## Project structure

```
api/fitness/v1/           Proto 源与生成桩：fitness.proto、error_reason.proto（HTTP/SSE + gRPC 公共契约）
cmd/server/               main.go + Wire 注入（wire.go / wire_gen.go）
configs/                  config.yaml。无真实密钥。
internal/conf/            conf.proto 与生成代码（Server / Data / AI）
internal/server/          HTTP/gRPC server、中间件、CORS、/healthz
internal/service/         FitnessService / ChatService：DTO ↔ DO，ChatService 负责 SSE 流式适配
internal/biz/             按领域拆分的 DO、Repo 接口、Usecase、Agent 端口与领域校验
internal/agent/           biz.PlanGenerator / biz.Coach 实现：Eino ADK Runner + DeepSeek 适配与确定性 mock
internal/data/            Ent PO、SQLite/PostgreSQL Repo 实现、共享 *Data 客户端
internal/data/ent/schema/ 四张核心表的 Ent schema
web/                      React + Vite + Tailwind 移动端；web/android 为 Capacitor 工程
docs/soma-business-domains.md  Soma 业务领域梳理（ROADMAP 的领域参考）
ROADMAP.md                迭代路线与关键决策（产品形态与阶段目标的唯一准绳）
openapi.yaml              make api 生成的 OpenAPI
```

## Architecture

### 核心闭环与数据流

- 四张核心表：`user_profile`（单档案）、`training_plans`（`plan_json` 为结构化周计划，
  同一时间仅一个 `active`，新计划创建时旧计划归档）、`workout_logs`、`chat_messages`。
  `internal/data` 有测试断言 schema 仅有这四张表——新增表会打破它，需同步评估。
- 用例按领域对象/业务拆分（`internal/biz/` 单包多文件）：`profile.go`（`UserProfileUsecase`）、
  `plan.go`（`TrainingPlanUsecase`）、`workout.go`（`WorkoutLogUsecase`）、`chat.go`（`ChatUsecase`）；
  `agent.go` 的 `ContextLoader` 统一装配计划生成与对话共用的档案/生效计划/近期日志读模型。
- `TrainingPlanUsecase.GeneratePlan`：`ContextLoader.Load`（日志 30 条）→ `PlanGenerator.GeneratePlan` →
  `PlanSpec.Validate` → 包装为 `TrainingPlan` 保存为生效计划（旧计划归档）。
- `ChatUsecase.Chat`：`ContextLoader.Load` 组装档案/计划/训练记录上下文，调用 `Coach.Chat`，
  并持久化用户消息与助手回复（历史消息 50 条）。
- 业务错误为 `biz` 中基于 `errors.NotFound/BadRequest/Conflict/InternalServer` + `api/fitness/v1/error_reason.proto` 的
  `Err<Resource><Cause>` 变量（随各领域文件定义）；领域校验用 `fmt.Errorf("%w: 具体规则", Err...Invalid)`
  补充说明，底层模型/存储错误只通过 `.WithCause(err)` 记录，不拼进返回客户端的 message。
- `TrainingPlanUsecase.GeneratePlan` 用进程内原子标记防并发生成，后到的请求返回
  `ErrPlanConflict`；`training_plans` 另有 `status = 'active'` 的部分唯一索引兜底。
- `ChatUsecase.Chat` 在 Agent 失败/空回复/断流时回滚已写入的用户消息，不在历史中留下孤立提问。
- Agent 边界拆成两个消费方端口：`biz.PlanGenerator`（`GeneratePlan(ctx, AgentContext)`）与
  `biz.Coach`（`Chat(ctx, AgentChatInput, emit func(string) error)`），声明在 `internal/biz/agent.go`。
  实现位于 `internal/agent`：`einoFitnessAgent`（DeepSeek + Eino ADK）与确定性 `mockAgent`，
  由 `NewFitnessAgent` 按 `conf.AI` 选择，再由 `agent.ProviderSet` 经 Wire 分别绑定到两个端口；
  测试用 fake 替换。
- gRPC/HTTP 服务按资源分组：`FitnessService`（`/v1/fitness/*`，注入档案/计划/训练记录三个领域用例，
  含 `POST /v1/fitness/plans/generate` 触发的 AI 计划生成）、`ChatService`（`GET /v1/chat/messages`、
  `POST /v1/chat/stream`，注入 `ChatUsecase`）。
  `ChatService.SendChatMessage` 把 `Chat` 的增量通过 gRPC/HTTP SSE 发出（每帧 `delta`），结束后发一条
  带 `done: true` 的最终 `message` 帧；用户消息与助手最终回复都持久化。

### Eino 适配（`internal/agent/`）

- **对话**：单个 `adk.ChatModelAgent` + `adk.Runner(EnableStreaming)` 直接流式输出，
  通过 `adk.WithSessionValues` 把 `Profile` / `Plan` / `Logs` 注入 System Prompt（见 `coachInstruction`）。
  三路意图路由与工具编排按 `ROADMAP.md` 留到 P2 接入 RAG 时再引入 `compose.Graph`，避免空分支。
- **计划生成**：独立的 `planModel`（DeepSeek `response_format: json_object`），System Prompt 附带
  完整 JSON Schema，输出解析为 `PlanSpec`，再由 `TrainingPlanUsecase` 调用 `PlanSpec.Validate` 校验。
  模型配置：`plan_model` 为空时复用 `chat_model`，默认 `deepseek-flash`。
- **mock**：无 API Key 或显式 `provider=mock` 时使用确定性本地模型：对话按档案/计划/日志拼接可流式的
  中文建议，计划按 `DaysPerWeek` 生成固定动作模板，保证本地闭环可走通。
- 测试见 `internal/agent/agent_test.go`（provider 选择、mock 流式与计划生成、消息构造、JSON Schema 边界）。

### 知识库（RAG）边界

- 知识库的 schema、迁移、摄取、发布与离线评测在独立 Python 仓库 `rag-pipline` 中；本仓库只读
  PostgreSQL 的 `active_chunks` 视图与生效版本的 `sections`，不得执行 KB 的 DDL/DML 或复制迁移 SQL。
- 知识库读取契约以 `ROADMAP.md` 的 K1/K2 数据要点与 `rag-pipline` 仓库的 `active_chunks`
  定义为准（暂不维护单独的契约文档）。
- 当前 `internal/biz` / `internal/data` 尚未实现 `KBRepo` 与在线检索；路线见 `ROADMAP.md`。
  接入时 pgx/SQL 只能留在 `internal/data`，`biz` 只持有 `KBRepo` 接口。

## Layering & dependency rules

三层模型流经三层。`biz` 拥有 DO，`data` 拥有 PO；`service` 是边界转换的透传层。

```
   client ──► DTO ──► service ──► DO ──► biz ──► DO ──► data ──► PO ──► storage
                                  ▲                ▲
                                  │ declares       │ implements
                                  └─── repo IF ────┘

   DTO  Data Transfer Object — proto request / response.
   DO   Domain Object        — pure biz model, no proto, no storage tags.
   PO   Persistent Object    — storage shape, owned by `data`.
```

| Layer   | Owns | Speaks at boundary | Never speaks            |
|---------|------|--------------------|-------------------------|
| service | —    | DTO ↔ DO           | PO, storage client      |
| biz     | DO   | DO                 | DTO, PO, storage client |
| data    | PO   | DO ↔ PO            | DTO                     |

- 禁止 `service` import `internal/data`、`internal/server`、`internal/conf`、`internal/agent`，
  或直接 import `github.com/cloudwego/eino`、`entgo.io/ent`。
- 禁止 `biz` import `internal/service`、`internal/data`、`internal/server`、`internal/conf`、`internal/agent`，
  或直接 import 模型 SDK、ORM、数据库驱动（`github.com/cloudwego/eino`、`entgo.io/ent`、
  `modernc.org/sqlite`、`github.com/jackc/pgx`）。
  `api/...` 不得用于错误 reason 枚举以外的用途。
- 禁止 `data` import `internal/service`、`internal/server`、`internal/agent`、`api/` 下的 DTO，
  或 `github.com/cloudwego/eino`。
- 禁止 `agent` import `internal/service`、`internal/data`、`internal/server`。
- 禁止在 `cmd` 之外装配跨层依赖。

以上为硬性禁止项，由代码评审与人工检查保证；不得以直接跨层 import 的方式绕过，
跨层调用一律通过 `biz` 声明的 repo / Agent 接口倒置。

### Layer responsibilities

**service (DTO ↔ DO)**（`internal/service/fitness.go`、`chat.go`）

- `to<Resource>DO` 把请求 proto 转为 DO；`to<Resource>DTO`（以及 `to<Resource><Part>DTO`）
  把 DO 映射回 proto 响应。按目标命名（`DO` / `DTO`）而非通用 `convert...`。
- 嵌入对应服务的 `Unimplemented*Server`。在边界校验输入
  （如 `parseUUID`），返回 `biz` 错误。
- SSE：Web 端走 `ChatService.SendChatMessage` 的流式 RPC（`fitness_http.pb.go` 由 Kratos 生成 SSE 编解码）。
- service 按资源分组并注入对应领域 usecase：`FitnessService` 依赖档案/计划/训练记录三个领域用例，
  `ChatService` 依赖 `ChatUsecase`。当前 `internal/service` 尚无测试文件（R0 计划补齐 DTO↔DO、
  非法输入与 SSE 分帧测试）。

**biz (DO only)**（`internal/biz/`）

- 拥有 DO（无 proto、无存储 tag）、按领域拆分的 usecase、repo 接口（`UserProfileRepo` / `TrainingPlanRepo` /
  `WorkoutLogRepo` / `ChatMessageRepo`）、领域对象校验（`Validate()`）与 Agent 端口。
- 不放跨层转换函数；DTO ↔ DO 在 `service`，PO ↔ DO 在 `data`。
- 每个 usecase 构造函数显式声明所需 repo / 端口；跨领域读模型由 `ContextLoader` 提供。
- `ProviderSet` 注册 `NewContextLoader` 与各领域用例构造函数；`PlanGenerator` / `Coach` 实现由
  `internal/agent` 的 `ProviderSet` 提供。
- 当前 `internal/biz` 尚无测试文件（R0 计划用内存 fake repo + fake Agent 补齐核心闭环、
  校验错误与上下文装配测试）。

**agent (Agent 接口实现)**（`internal/agent/`）

- 只实现 `biz.PlanGenerator` 与 `biz.Coach`（`agent.Agent` 组合两者），不做领域校验与持久化；
  `NewFitnessAgent` 按 `conf.AI` 解析 provider（`auto` / `deepseek` / `mock`）。
  `prompt.go` 负责提示词、上下文格式化与消息构造。

**data (DO ↔ PO)**（`internal/data/`）

- Repo 构造函数返回接口：`func New<Resource>Repo(data *Data) biz.<Resource>Repo`。
- PO 是 `internal/data/ent` 生成的 `*ent.UserProfile` 等实体，转换写成 `to<Resource>DO(po)` 等自由函数；
  需要 DO → PO 时用 `to<Resource>PO`。驱动/SQL 细节不出 `data`。
- `*Data`（`internal/data/data.go`）持有共享 `*ent.Client`：`sqlite` 分支显式用
  `modernc.org/sqlite` + `entsql.OpenDB(dialect.SQLite, sqlDB)`（无 CGO）；`postgres` 分支用
  `pgx/v5/stdlib` + `entsql.OpenDB(dialect.Postgres, sqlDB)`；其他 driver 直接报错。
  `auto_migrate` 仅用于本地开发，非 sqlite 开启时会打印警告。
- 把驱动错误映射为 `biz` 错误（如 `ent.IsNotFound` → `biz.ErrProfileNotFound`）。
- 仓储行为由驱动无关的契约测试锁定：`internal/data/contract_test.go` 的
  `runFitnessRepoContract`，SQLite 默认跑，PostgreSQL 通过 `SPOTTER_TEST_PG_DSN` 开启。
  修改 repo 时保持契约测试通过；不要用 SQLite mock 假测 PG 特性。

**server**（`internal/server/`）

- 构造 HTTP/gRPC server、恢复中间件、/healthz、CORS 白名单；HTTP 校验中间件调用
  `fieldbehavior.ValidateRequiredFields`，因此 proto 字段上的 `google.api.field_behavior = REQUIRED`
  即请求必填校验。不做翻译与业务逻辑。

### Add-a-resource checklist

1. **DTO**：在 `api/fitness/v1/` 定义请求/响应与 RPC，再 `make api`（同时更新 `openapi.yaml`）。
2. **DO + repo 接口 + usecase**：在 `biz` 按领域新增/扩展文件，声明 DO、repo 接口、`Validate()` 校验与
   usecase，在 `ProviderSet` 注册构造函数，并增加错误变量。
3. **Repo impl**：在 `data` 实现接口并返回 `biz.<Resource>Repo`；在 `data.ProviderSet` 注册；
   必要时更新 `internal/data/ent/schema` 并 `make generate`（注意四表断言测试）。
4. **Service + 注册**：在 `internal/service` 实现方法并注册到 `service.ProviderSet`；
   在 `internal/server` 注册 HTTP/gRPC。
5. **Wire**：`make generate` 刷新 `cmd/server/wire_gen.go`，运行 `make verify`。

## Generation & generated files

Regenerate via `make api`, `make config`, or `make all`; never hand-edit
`*.pb.go`, `*_grpc.pb.go`, `*_http.pb.go`, `wire_gen.go`，以及 `internal/data/ent/` 下除
`internal/data/ent/schema/` 外的生成文件。`openapi.yaml` 也由 `make api` 生成。

## Naming & error reasons

- Resource: `<Resource>`；collection RPC: `List<Resources>`。
- Types: repo `<Resource>Repo`, usecase `<Resource>Usecase`, service `<Resource>Service`。
- Error reasons: declared in `api/fitness/v1/error_reason.proto`, surfaced as
  `Err<Resource><Cause>` in `biz`. 错误消息文案为中文。

## 注释

- 手写代码（Go、Proto、Web TS/TSX 等）中的注释与 doc comment 一律使用中文；
  标识符、错误码、协议字段和日志字段保持英文。
- 只给业务逻辑、非显然约束、降级/边界与 why 加注释。`ProviderSet`、Wire、通用构造函数、
  简单 CRUD / 透传方法、自解释的类型与字段不加复述性注释。
- `*.pb.go`、`*_grpc.pb.go`、`*_http.pb.go`、`wire_gen.go` 和
  `internal/data/ent/` 下的生成文件不手改；修改 Proto 注释后通过 `make api` /
  `make config` 重新生成，并与源文件一起提交。
- 机器指令类注释（如 `//go:build`、`// eslint-disable-next-line`）与命令示例保持原样。

## Commits & security

- Conventional Commits: `feat:`, `fix:`, `refactor:`, `chore(deps):`,
  `docs:`, `test:`. Regenerated files belong in the same commit as
  their source.
- Never commit real credentials in `configs/config.yaml`（含 `KRATOS_AI_API_KEY` 等环境变量值）。
