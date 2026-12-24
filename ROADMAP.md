# Jade 迭代路线（从最小原型到可用闭环）

> 状态：2026-12-24 整理。Jade 当前是可运行的最小纵切原型；本路线参考 Soma 的产品原则，
> 但不照搬它的 Swift/iOS 架构和完整功能面。

## 0. 当前基线

已具备：

- **四张表**：`user_profile`、`training_plans`、`workout_logs`、`chat_messages`
- **闭环 API**：档案、生成/查询计划、训练记录增删查、对话历史、SSE 流式对话
- **AI**：Eino ADK 单个 `ChatModelAgent`（对话） + 独立 `planModel.Generate`（计划生成）；
  DeepSeek 与确定性 mock 双路径
- **前端**：React 19 + Vite + Tailwind + Capacitor，四页：教练 / 计划 / 记录 / 我的
- **测试**：Go 3 个测试文件（agent / usecase / data），前端仅构建检查

当前不足：

- 对话 Agent 没有工具，不能读写业务数据，只是“带上下文的问答”
- 计划里的动作是模型生成的名字，没有动作库和稳定 ID
- 训练记录是扁平的动作条目，没有“一次训练”的会话概念，也没有组数
- 没有进展计算；所有判断都靠把最近 30 条日志塞进 Prompt
- 计划只能整体重新生成，不能编辑、切换或恢复历史版本
- 单用户、本地服务端 SQLite；尚无导出、备份、清理和远程部署保护

## 1. 迭代原则

1. **每次迭代必须是一个可验收的纵切**：Ent schema → biz DO/Repo → data → API/DTO → React UI → tests。
   不做“只加后端、不接 UI”的大改造。
2. **AI 只负责提议，确定性规则负责校验，用户确认后才落库**。类似 Soma 的
   “AI 结果不是黑盒”：任何 AI 写入都要能回看、纠正、删除。
3. **进展数字由服务端计算**，不交给模型。UI 和教练引用同一套计算结果，避免口径不一致。
4. **先保持单用户、单档案**。鉴权、多用户和云同步等部署形态确定后再做。
5. **Eino 先工具化，不急着上编排图**：继续用 ADK `ChatModelAgent`，通过 `ToolsConfig` 挂工具；
   只有出现真正的多节点、分支、重试流水线时才引入 `compose.Graph`。
6. 每个里程碑结束时必须同时满足：mock 模式可跑、真实 DeepSeek 可跑、`go test ./...` 通过、
   `cd web && npm run build` 通过。
7. **数据兼容**：新增列优先可空/带默认值；旧数据和旧计划可读；写操作再要求新字段。
8. 提交使用 Conventional Commits；schema 变更和生成代码放在同一个提交里。

## 2. 需要提前拍板的事

| 决策 | 现在怎么做 | 何时必须定 |
| --- | --- | --- |
| 部署形态 | 保持 Go 服务 + 本地 SQLite；移动端通过 HTTP 连接 | M6 之前：个人私有服务端，还是要把存储塞进手机做真正本地优先 |
| ID 方案 | 保留现有 UUIDv7，不跟 Soma 改成 int64 | 不改；除非以后要做跨端同步排序再评估 |
| 动作库来源 | 代码内维护一份内置种子，启动时幂等写入数据库；用户可加自定义动作 | M1 开始前 |
| 周/日边界 | 先以服务端时区计算，并在文档和接口注释中说明；需要精确时给档案加 `timezone` | M3 开始前 |
| 动作记录语义 | 一条训练记录 = 某个动作在一次训练中的完成情况：`sets` 组、每组 `reps` 次、`weight_kg`、`rpe` | M2 开始前 |

注意：`internal/data/fitness_test.go` 里有一个断言“只允许四张核心表”的测试。
每新增一张表都必须同步更新该测试，否则会被误判为回归。

## 3. 里程碑总览

| 里程碑 | 目标 | 主要交付 | 规模 |
| --- | --- | --- | --- |
| M0 基线验收 | 现有闭环可重复验证 | 测试补齐、`make verify`、SSE 收敛、真实 DeepSeek 冒烟清单 | S |
| M1 动作库 | 计划动作可校验、有稳定 ID | `exercises` 表、种子动作、动作查询 API、计划生成校验、旧数据兼容 | M |
| M2 训练会话 | 从“计划”走到“这次训练” | `workout_sessions` 表、记录组数、按训练日开始的 UI、会话历史 | M |
| M3 确定性进展 | 用规则回答“我最近练得怎样” | 进展查询 API、容量/出勤/连续训练/动作最佳成绩、进展页 | M |
| M4 Eino 工具化 | 教练能查数据、受控写数据 | 只读工具 → 待确认写入动作、工具日志、mock 工具调用测试 | M-L |
| M5 计划可控 | 计划不再只能整体重生成 | 计划历史/切换、编辑计划、对话提议改计划并确认 | L |
| M6 身体与数据所有权 | 体重趋势与数据可带走 | `body_entries`、体重趋势、导出/导入、备份/清理、远程部署保护 | M |
| M7 按需扩展 | 只在需要时扩到 Soma 的能力面 | 饮食、多模态、健康平台、账号同步、后台任务、多 Agent | 视情况 |

## 4. 各里程碑明细

### M0 基线验收（S）

目标：给当前最小原型加一层安全网，后面每次改功能都能快速确认没坏。

任务：

- `Makefile` 增加 `verify`：`go test ./... && go build ./... && cd web && npm run build`。
- 增加 `internal/service/fitness_test.go`：覆盖 DTO ↔ DO 转换、UUID 解析、SSE `SendChatMessage` 的
  delta/final 帧行为。
- 增加一个 usecase 级 SQLite 集成测试：档案 → 生成计划 → 记一条训练 → 对话 → 再生成计划。
- `web/src/views/ChatView.tsx` 给流式请求加 `AbortController`：离开页面/取消发送时中止请求；
  `done` 帧缺失或流中断时回滚乐观消息并重新加载历史。
- 跑一次真实 DeepSeek 冒烟：对话（流式）与计划生成（JSON）各一次，记录到 README 的本地验证清单。
- 在 README 里补“当前状态 / 已知限制”指向本文件。

验收：

- `make verify` 通过。
- mock 模式完整走通四页闭环。
- 真实 DeepSeek 下一次对话、一次计划生成成功。
- 断网或 API Key 错误时前端有明确错误，不留下假的 assistant 消息。

明确不做：新功能、UI 重构、数据库表变更。

### M1 动作库与计划校验（M）

目标：动作从“模型随便生成的字符串”变成“可校验、可检索、可长期统计的实体”。

数据模型：

- 新增 `exercises` 表：`id`、`name`（唯一）、`muscle_group`、`equipment`、`instructions`、
  `is_custom`、`created_at`、`updated_at`。
- `training_plans.plan_json` 中每个动作增加 `exercise_id`；保留 `name` 作为生成时的名称快照。
- `workout_logs` 增加可空的 `exercise_id`；旧记录仍按名称读取，新记录必须带 `exercise_id`。

业务与 API：

- `GET /v1/fitness/exercises?q=&equipment=`：按名称/器械查询动作。
- `POST /v1/fitness/exercises`：创建自定义动作，校验重名与长度。
- 计划生成时把当前可用器械过滤后的动作目录注入提示词；服务端校验生成的每个
  `exercise_id` 都存在且符合器械约束。
- mock 计划也改用种子动作 ID，不再返回硬编码自由文本名称。

Agent：

- 计划生成提示词从“自己编动作名”改为“只能从给出的动作 ID 中选择”。
- 对模型返回的不存在 ID、重复动作、空动作给出明确校验错误；暂时直接失败，不做修复重试
  （修复重试放到 M4 的编排话题里）。

前端：

- 计划页展示动作库名称和自定义动作标记。
- 记录页动作输入改为动作库搜索 + 允许新建自定义动作。

验收：

- 空库启动时自动写入种子动作；重复启动不重复插入。
- mock 与 DeepSeek 生成的计划中每个动作都有有效 `exercise_id`。
- 旧计划、旧训练记录仍能正常显示。
- 同步更新 `TestSchemaHasOnlyFourCoreTables` 为新的预期表集合。

明确不做：动作图片/视频、肌群图、动作别名合并、完整动作 CRUD。

### M2 训练会话闭环（M）

目标：用户可以“按今天的计划开始训练”，记录本次完成情况并形成一次完整训练。

数据模型：

- 新增 `workout_sessions` 表：`id`、`plan_id`、`plan_day_index`、`day_label`、`started_at`、
  `finished_at`、`notes`。
- `workout_logs` 增加：`session_id`（先可空）、`exercise_id`、`sets`（完成组数，默认 1 兼容旧数据）、
  `reps`（每组次数）、`weight_kg`、`rpe`、`logged_at`。

业务规则：

- 同一用户同一时间只允许一个未结束的 session；重新开始前提示先完成或放弃旧 session。
- 完成 session 时，把本次日志与 session 绑定，并写入 `finished_at`。
- 允许记录计划外动作，但标记为额外动作，不参与计划完成率。
- `ListWorkoutLogs` 保留给兼容调用；新增按 session 查询的接口。

API：

- `POST /v1/fitness/workout-sessions`：从当前计划某一天开始一次训练。
- `GET /v1/fitness/workout-sessions?limit=20`：最近训练会话列表。
- `GET /v1/fitness/workout-sessions/{id}`：会话详情及日志。
- `POST /v1/fitness/workout-sessions/{id}/logs`：批量提交本次各动作完成情况。
- `POST /v1/fitness/workout-sessions/{id}/complete`：完成训练。
- 现有 `POST /v1/fitness/workouts` 保留为手动补录入口。

前端：

- 计划页每个训练日增加「开始今天训练」按钮。
- 新增训练会话页面：列出计划动作和目标任务（组数/次数/重量），填写实际完成情况。
- 记录页拆为「本次训练」和「历史训练」；历史按 session 展示，不再是一串扁平日志。

Agent 上下文：

- 不再把最近 30 条日志原样塞入 Prompt；改为注入最近 2-3 次训练会话摘要。

验收：

- 从当前计划某天开始训练 → 记录 3 个动作 → 完成 → 历史中出现该 session 及其日志。
- app 刷新或服务重启后，未完成 session 可以继续。
- 旧训练日志仍显示，并按 `sets=1` 兼容。
- 手算 `sets × reps × weight_kg` 与数据库聚合一致。

明确不做：逐组计时/休息计时器、训练中视频、离线缓存队列。

### M3 确定性进展（M）

目标：把“我最近练得怎样”变成服务端可测试的计算结果，UI 和教练共用。

新增 `GET /v1/fitness/progress?weeks=4`：

- 本周/近 N 周完成训练次数 vs `days_per_week` 目标
- 连续训练周数/当前连续天数（明确定义周起止）
- 总训练容量：`sets × reps × weight_kg`（自重动作单列为次数/组数，避免 0 重量导致误读）
- 每个动作的最佳组、最近一次成绩、近几周变化
- 计划完成率：已记录的计划内动作数 / 计划内总动作数

实现位置：

- 计算逻辑放 `internal/biz` 纯函数或独立 calculator，便于表驱动测试。
- data 层只提供聚合查询；不允许把公式写进 SQL 散落各处。
- `GET /v1/fitness/progress/exercises/{id}` 返回单动作趋势。

前端：

- 增加进展视图：本周完成/目标、容量趋势、最近训练、动作进步列表。
- 先用 CSS/SVG 做简单条形/折线，不引入图表库。

Agent：

- 教练 Prompt 中的数字摘要改为来自同一 progress 计算函数。

验收：

- 构造固定训练数据，断言周次数、容量、最佳组、完成率与手算一致。
- UI 与教练回答使用同一数字来源。
- 无训练数据时显示空状态，不显示 0 填充的假趋势。

明确不做：体重趋势（M6 做）、饮食/热量、估算 1RM（如要做必须明确标注公式和误差）。

### M4 Eino 工具化 Coach（M-L）

目标：让教练从“只读 Prompt 的问答”变成“能调用确定性工具、受控写入”的 Agent。

#### M4a：只读工具

在 `internal/biz/agent_tools.go` 中用 `utils.InferTool` 定义工具，交给
`adk.ChatModelAgentConfig.ToolsConfig`（`compose.ToolsNodeConfig{Tools: []tool.BaseTool{...}}`）。

第一版只挂只读工具：

- `get_active_plan`
- `get_recent_sessions`（最近训练会话与主要完成情况）
- `get_exercise_progress`（单动作最佳组/趋势）
- `get_weekly_progress`（本周完成、容量、完成率）

实现约束：

- 工具函数只调用 biz usecase/repo 接口，不直接碰 `data` 或 Ent。
- 输入输出用带 JSON tag 的 Go struct；工具描述写清楚单位、时间和默认值。
- 精简 System Prompt：只保留档案、当前计划摘要和近期训练摘要；明细交给工具查。
- 结构化日志记录工具名、耗时、错误、session id；不要记录完整用户对话内容。
- 注意：当前 `mockChatModel` 只实现了 `model.BaseChatModel`；挂工具后需要给它实现
  `WithTools`，或在 mock 模式下保留“无工具直答”，并增加一个脚本化 tool-call 测试模型。

#### M4b：受控写入

先做“提议 → 用户确认 → 服务端执行”：

- 新增 `pending_actions` 表：`id`、`session_id`、`action_type`、`payload_json`、`status`
  （pending/confirmed/rejected/expired）、`created_at`、`expires_at`。
- 教练工具只能创建 pending action，不能直接写业务表。
- 前端在对话中渲染确认卡片；用户点击确认后调用普通 REST 接口执行，并复用 UI 相同的校验规则。
- 第一批动作：`create_workout_log`、`update_workout_log`。

验收：

- 问“我最近练得怎样”，日志能看到工具调用，回答中的数字与 M3 API 一致。
- 工具参数错误或查询失败时，模型能收到错误并给出可读回复，SSE 不中断。
- 没有用户确认时数据库不会出现 AI 写入的新记录。
- 真实 DeepSeek 工具调用可用；mock 模式仍可完整跑通。

关于 `compose.Graph`：只有当计划生成升级为“生成 → 校验动作库 → 失败修复重试 → 落库/归档”
这种带分支和循环的流程时，再用 `compose.Graph` 实现；否则 usecase 里的顺序调用更直观、更好测。

明确不做：多 Agent 协作、工具注册表 UI、Skill 系统、权限策略系统（Soma 规模的功能等有足够工具后再做）。

### M5 计划可控与对话改计划（L）

目标：计划是用户可审查、可修改、可回退的对象，而不是一次性的黑盒输出。

API：

- `POST /v1/fitness/plans/{id}/activate`：事务内归档当前 active，并激活指定计划。
- `PUT /v1/fitness/plans/{id}`：编辑名称和动作（动作库 ID、组数、次数、重量、备注）。
- 可选：删除归档计划（仅非 active）。

前端：

- 计划页展示历史版本列表（当前 active / 已归档），支持切换与查看。
- 当前计划支持行内编辑动作、增删动作、调整组次重量。
- 「重新生成」前明确提示会归档当前计划。

对话：

- 新增 `propose_plan_update` pending action：模型给出结构化修改提议，确认卡片展示
  “原值 → 新值”，用户确认后才应用。

验收：

- 切换 active 计划是原子事务；任何时刻最多一个 active。
- 编辑计划不影响历史训练日志关联的旧计划。
- 非法动作、越界组次/重量被服务端拒绝。
- 对话提议必须经过确认才会改变计划。

明确不做：复杂拖拽编辑器、多套并行计划、周期化训练模板。

### M6 身体记录与数据所有权（M）

目标：补上体重趋势，并让用户能带走、备份和清理自己的数据。

数据模型：

- 新增 `body_entries` 表：`id`、`weight_kg`、`body_fat_pct`（可选，未知保持为空）、
  `measured_at`、`notes`。
- 进展页增加体重趋势卡片（独立于训练容量）。

数据所有权：

- `GET /v1/fitness/export`：导出 JSON（带 schema 版本号，包含档案/计划/训练/对话/身体记录）。
- `POST /v1/fitness/import`：导入前校验版本与引用关系；支持 dry-run 或事务导入。
- 数据清理：先提供仅开发环境的重置命令；线上删除接口必须二次确认，并明确删除范围。
- 备份：至少提供 SQLite 文件备份说明；加密备份放到有真实移动端分发需求之后。

部署保护（如果要把服务暴露到公网）：

- 加单用户 Token 鉴权 + HTTPS + CORS 白名单 + 请求限流。
- 关闭 `auto_migrate`，改为显式迁移流程。

验收：

- 导出后再导入空库，核心数据与引用关系完整恢复。
- 体重未知时不显示 0 或假趋势。
- 远程部署前安全检查清单通过；本地开发仍可一键启动。

明确不做：云同步、多用户、加密云备份、跨设备冲突合并。

### M7 按需扩展（现在不要做）

| 能力 | 触发条件 |
| --- | --- |
| 饮食/营养记录 | M1-M5 训练闭环稳定且确实需要饮食建议时；它会新增食物档案、营养缩放和能量口径 |
| 照片/视频/语音多模态 | 文本闭环有真实使用量后；需要媒体存储、上传、隐私与视觉模型链路 |
| Apple Health / Health Connect | 确定移动端目标和平台优先级后 |
| 账号/云同步/多设备 | 确定部署形态且确实需要跨设备时；先做鉴权与冲突策略 |
| 后台任务/中断恢复/重试队列 | 出现耗时超过一次请求、需要离线续跑的任务时 |
| 多 Agent / 工具注册表 / Skill / 工具曝光策略 | 工具数量超过 5 个且出现真实路由/权限需求时 |
| 多模型供应商（OpenAI 兼容等） | 有明确切换需求时，先抽象 provider 接口和配置，不复制 Soma 的支持列表 |

## 5. 接下来 4 个具体迭代

| 迭代 | 内容 | 涉及文件 | 完成标准 |
| --- | --- | --- | --- |
| 1 | M0：service 测试 + `make verify` + ChatView 取消/错误处理 + DeepSeek 冒烟 | `internal/service/fitness_test.go`、`Makefile`、`web/src/views/ChatView.tsx`、README | 本地一条命令全绿；真实模型一次对话和一次计划生成成功 |
| 2 | M1a：`exercises` 表 + 30 个内置动作种子 + 查询/创建 API | `internal/data/ent/schema/exercise.go`、data/biz/service/proto、`web/src/api/client.ts` | 启动后能查到种子动作；schema 测试更新并通过 |
| 3 | M1b：计划生成接入动作库校验；mock 计划改用动作 ID | `internal/biz/fitness_agent.go`、`fitness_agent_mock.go`、`fitness_usecase.go` | mock 和 DeepSeek 生成的计划动作全部来自动作库 |
| 4 | M2a：`workout_sessions` 表 + 从计划某天开始训练 + 会话列表 API | schema/data/biz/service/proto、计划页 | 能从某天开始一次训练并在历史中看到会话 |

## 6. 每次迭代前的检查清单

- [ ] 这次改动解决的是哪个里程碑里的哪一条？是否只动必要的纵切？
- [ ] 是否新增/修改了表？是否更新了 `TestSchemaHasOnlyFourCoreTables` 和迁移兼容？
- [ ] 是否保持分层：`service` 不碰 PO，`biz` 不碰 DTO/PO，`data` 不碰 DTO？
- [ ] AI 相关改动是否有确定性校验和 mock 路径？失败时用户能看到什么？
- [ ] 进展/聚合数字是否有固定数据的手算测试？
- [ ] `go test ./...`、`make build`、`cd web && npm run build` 是否通过？
