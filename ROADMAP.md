# Spotter 迭代路线

> 状态：2026-12-30 按 Soma 业务领域地图重排，并确定产品形态为**单实例云端单体 + 薄客户端**：
> 业务数据与 RAG 知识库同在一台 PostgreSQL 服务端，Capacitor App 只做 UI 与 SSE；SQLite +
> mock 仅用于本地开发与测试。原 9 周 RAG 交付线改为并行工作流 K（K1–K4），挂靠「教练对话与
> Agent 运行时」。最小用户系统（用户名+密码 + 服务端会话 + HTTPS）前置到 R0，K4 保留预置 demo
> 用户、限流、配额、预算与分发。
>
> 参考：[`docs/soma-business-domains.md`](soma-business-domains.md)（Soma 领域与需求梳理，表格中的
> “Soma”均指该文档）；KB 读取契约见 [`docs/kb-contract.md`](kb-contract.md)。
> 技术栈、分层规则与命令见 [`AGENTS.md`](../AGENTS.md)。

## 0. 定位与原则

Spotter 是**云端多用户的 AI 健身教练**（单实例部署，每个用户持有自己的数据空间）：身体档案 →
Eino 生成结构化训练计划 → 记录训练 → Agent 结合档案/计划/日志复盘 → 生成下一版计划。后端
Go 1.27 + Kratos v3 + Eino ADK + Ent，前端 React 19 + Vite + Tailwind + Capacitor。**产品形态是
单实例云端单体**：生产环境所有业务数据与 RAG 知识库位于同一台服务器上的 PostgreSQL
（`app` 与 `kb` 两个 schema），App 是薄客户端，不持有业务数据库；SQLite + 确定性 mock 仅用于
本地开发与单测。

与 Soma（SwiftUI + SwiftData 本地优先 iOS 应用）相比，Spotter 的区别在于：后端是独立的 Go 服务、
Agent 与数据都在云端，设备上没有业务事实来源。因此从 Soma 继承的是**产品原则与领域模型**，
不搬 SwiftData 实现细节与 iOS 专属交互（Widget、Live Activity、后台录像等，见第 5 节）。

### 0.1 从 Soma 继承的原则

| 原则 | Spotter 落地含义 |
| --- | --- |
| Chat first | 文字、照片、语音统一进入教练对话；训练、饮食、身体等事实不由传统表单创建，而是由教练对话经固定工具写入。计划/课程编排由专用 GUI 承担，但与对话共用同一数据与校验规则。 |
| Reviewable by design | AI 写入的训练、饮食、身体、动作库记录都能回看、编辑、删除；每条回复可原位反馈。 |
| Cloud multi-user, thin client | 业务数据与知识库都在云端 Go 服务端；App 只做 UI、SSE 与输入草稿，不持有业务库、不做离线编辑。用户用最简单的用户名 + 密码注册/登录，同一账号可多端登录（各自一个会话）。本地 SQLite + mock 只服务开发与测试。 |
| Truth over completeness | 未提供的字段保持 `nil`/NULL，不补常见值；推算值（如热量推算时长）必须带推算标记，未知不能与 0 混淆。 |
| Deterministic where possible | 容量、热量、营养缩放、能量收支、去重、分页、日期归类、状态机由 Go 代码计算；模型只提议，服务端校验后落库。 |
| Non-diagnostic | 动作、体态、饮食、升糖、能量建议均为非医疗的一般建议；伤病问答标注非医疗诊断。 |
| Scope discipline | 只做当前阶段契约内的能力；账户、云同步、厂商健康写入、thinking 展示等明确不做（第 5 节）。 |

### 0.2 通用数据规则

- **业务身份**：新增领域实体（动作、课程、计划槽位、训练会话、饮食、身体、常吃标品等）使用
  用户空间内稳定正 `Int64` 业务 ID（`exercise_id`、`program_id`、`session_id` 等）；
  `UUID` 只用于对话 Session、Turn、Job、Trace、Event 媒体与既有四表的记录 ID。既有
  `user_profile` / `training_plans` / `workout_logs` / `chat_messages` 维持 UUID，不做一次性迁移。
- **用户归属**：所有业务表带 `user_id`（`user_profile` 从全局单行变成每用户一行）；`user_id`
  只从服务端会话解析，绝不接受客户端传参；Repo 层所有读写带 `WHERE user_id = ?`，跨用户访问
  返回 404 而非 403，不泄露资源存在性。
- **业务日期与时区**：记录时间以 `occurred_at` 为准；按服务端配置的业务时区归入自然日；
  对话 Session 按业务时区自然日解析。
- **AI 写入路径**：所有 Agent 写入必须经固定 Tool Schema 与服务端校验完成；Service 层不解释
  Tool Call、不拼接模型请求；数据库客户端只出现在 `internal/data`。客户端不是可信边界：
  确认、权限与校验都以服务端为准。
- **AI 提议，规则校验，用户确认后才落库**。确认方式见 R0 的受控写入与 R1 的记录卡。
- **数据兼容与生成文件**：新增列优先可空/带默认值；schema 变更与生成代码同提交；
  提交使用 Conventional Commits（见 AGENTS.md）。

### 0.3 关键决策

| 决策 | 采用方案 | 约束 |
| --- | --- | --- |
| 知识库仓库 | 独立 Python 仓库 `rag-pipline` | PyMuPDF / python-docx / RapidOCR / RapidTable + 自研层级切片 + psycopg3 + Pydantic；早期 `spotter-kb` 骨架废弃 |
| 在线存储 | 生产 PostgreSQL + pgvector 单一实例：`app` schema（Ent）与 `kb` schema（rag-pipline） | Python 写 KB 表，Go 只读 `active_chunks` 视图；不复制迁移 SQL；业务记录经 Ent，`internal/data` 注册 pgx 驱动并复用同一套 repo 契约测试。SQLite 仅本地开发与单测 |
| 媒体存储 | 服务端持久卷（由 Go 提供鉴权后读取），DB 只存引用与元数据 | 对象存储（S3/OSS）与 CDN 列为触发项；媒体不进入 KB，不返回未鉴权的公开直链 |
| 传输与访问控制 | R0 起 HTTPS + 用户名密码 + 服务端会话（不透明 token，库中只存哈希）；K4 补齐限流与预算 | 登录页可一键进 `demo` 用户；客户端不持有模型 Key；Web 用 `HttpOnly; Secure; SameSite=Lax` Cookie，Capacitor 用 Bearer + 系统安全存储 |
| Embedding | `BAAI/bge-m3`，1024 维，L2 归一化，cosine | 写入端与 Go 查询端固定同一模型名、维度与向量版本（默认 `v1`），查询向量同样 L2 归一化 |
| 关键词检索 | PostgreSQL `tsvector` + GIN（partial `is_active`） | 生成列 `search_vector = to_tsvector('simple', rag_search_tokens(...))`；查询侧用同一函数拼 OR `tsquery` |
| 元数据过滤 | `chunks.metadata JSONB` + `@>` 预过滤 | 词表 `fitness-tags-v2`（`metadata.tags` 下 6 类）；当前未建 GIN 索引，语料变大后再补 |
| 版本切换 | `docs.active_version_id` + `doc_versions`（`active`/`superseded`） | 单文档版本原子切换、旧版本物理保留；全局 `kb_version` / canary 延后 |
| Reranker | 硅基流动 BGE-Reranker（K2 在线启用） | 离线 M6 首版不启用；在线失败降级 RRF Top-K 并在 trace/debug 标记 |
| 在线模型 | DeepSeek Chat + Eino；确定性 mock 双路径 | mock 路径必须覆盖路由、工具错误和降级 |
| 部署 | Docker Compose：Go + PostgreSQL(pgvector) + Nginx | 2C2G 可起步，2C4G 推荐；线上不本地加载 BGE 模型 |
| 鉴权 | 用户名 + 密码 + 服务端会话（R0 起步；限流、配额、预算 K4 补全） | 密码 Argon2id 加盐哈希；会话 32 字节随机 token 只存 SHA-256 哈希，可随时吊销；不做邮箱验证、找回密码、OAuth、角色权限 |
| 写入确认 | `pending_actions` 表 + 前端确认后调用普通 REST | 工具只创建 pending action；无确认绝不落业务表 |

## 1. 当前基线

已具备：

- **四张表**：`user_profile`、`training_plans`、`workout_logs`、`chat_messages`
  （`internal/data` 有断言 schema 只有这四张表的测试）
- **闭环 API**：档案、生成/查询计划、训练记录增删查、对话历史、SSE 流式对话；
  `POST /v1/fitness/plans/generate` 触发 AI 生成计划并归档旧计划
- **AI**：Eino ADK 单个 `ChatModelAgent`（对话，无工具）+ 独立 `planModel.Generate`（计划生成）；
  DeepSeek 与确定性 mock 双路径
- **前端**：React 19 + Vite + Tailwind + Capacitor，四页：教练 / 计划 / 记录 / 我的
- **测试**：`internal/data` repo 契约测试（SQLite 默认，`SPOTTER_TEST_PG_DSN` 门控 PG）、
  `internal/agent` 单测；前端仅构建检查
- **离线知识库（Python `rag-pipline`）**：M0–M6 完成——解析、层级切片、幂等增量、批量向量化、
  单文档事务发布、离线混合检索评测；`active_chunks` 视图可作为 Go 的只读契约
- **离线评测基线**：`fitness-eval-v1` 36 题（Markdown 语料）Recall@5 1.0000 / MRR 0.9861；
  `fitness-real-v1` 36 题（真实指南）Recall@5 0.75 / MRR 0.55、9 个 Bad Case

当前不足（按领域）：

- **教练与 Agent 运行时**：对话 Agent 没有工具，不能读写业务数据，只是“带上下文的问答”；
  无记录卡、无反馈、无上下文快照与分页机制
- **动作库**：计划动作是模型生成的名字，没有动作库和稳定 ID
- **课程与计划**：计划只能整体重新生成，不能编辑、切换或恢复历史版本；无课程处方与排期
- **训练记录与带练**：训练记录是扁平条目，没有训练会话、组数、侧别、确定性容量计算
- **饮食 / 身体 / 能量**：完全没有
- **进展**：没有确定性聚合与趋势
- **数据主权**：无导出/导入，无受控写入生命周期；tests 覆盖存在缺口（`internal/biz`
  的 `usecase_test.go` 已删除，`internal/service` 无测试）
- **知识库（K）**：Go 侧尚未接入：没有 `KBRepo`、混合检索、Rerank、按需读全文和 SSE 引用溯源；
  Python 侧黄金集仍是首版、真实语料只有 20 篇 smoke 样本，没有 50–100 篇精选语料与版权 manifest；
  离线评测只有 Recall@5/MRR，没有 Faithfulness 对照与 CI 阈值
- **远程分发**：没有公网鉴权、限流、预算保护、Compose 部署和 APK 分发链路

## 2. 业务领域地图

| 领域 | Spotter 核心对象（规划） | Spotter 目标 | 阶段 |
| --- | --- | --- | --- |
| 教练对话与 Agent 运行时 | `chat_messages`、Tool、`pending_actions`、Job/Trace | 流式对话 + 固定工具 + 受控写入 + 记录卡 + 反馈 + 检索证据 | R1 + K |
| 动作库 | `exercises` | 动作身份、内容与搜索、复用与改名守卫、归档/删除/合并 | R2 |
| 训练课程与计划 | `training_programs`、`training_schedules`、`template_*` | 课程处方、周期排期与休息、草稿确认、就绪检查、开始时快照 | R3 |
| 训练记录与带练 | `workout_sessions`、`exercise_performances`、`workout_sets`、`workout_efforts` | 逐组真值、带练状态机、热量、训练分享 | R4 |
| 动作评估 | `movement_assessments` | 视频复盘、独立异步轨道、历史评估 | R9（按需） |
| 饮食与常吃标品 | `meal_entries`、`meal_items`、`food_profiles` | 饮食记录与明细、营养派生、标品确定性缩放 | R5 |
| 身体记录 | `body_entries` | 手动记录、单位规则、大幅变动确认、双轴趋势 | R6 |
| 日常活动与能量 | `energy_context_entries`、`energy_evidence_entries`、日活动读数 | 能量总量、目标缺口、校准与预测 | R6（外部导入按需） |
| 健身房 | `gym_profiles`、`gym_equipment` | 多场馆、当前场馆唯一、器械 | R10（按需） |
| 进展与洞察 | 无独立写入口（派生投影） | 日/周/月/年周期、训练/身体趋势、最近记录、资源入口 | R7 |
| 设置、数据主权与系统能力 | `user_profile` 扩展、导出/备份 DTO、模型配置 | 身体档案、模型服务、导出/恢复/清除、隐私说明 | R8 |

## 3. 阶段路线 R0–R8

阶段编号不是房线性依赖：R1 依赖 R0；K 与 R 并行；R2–R8 可在 R1 稳定后按需取任一纵切。
每阶段的“退出标准”替代旧的“接下来 4 个具体迭代”表，以实际测试与验收为准。

### R0 安全网与受控写入（前置）

**目标**：给当前最小原型补安全网，并建立统一的写入契约，供 R1 工具化使用。

**核心交付**：

- `Makefile verify` 串联 `go test ./...`、`go build`、前端构建；补 `internal/biz` 用例测试
  （fake repo 覆盖 档案 → 生成计划 → 记一条训练 → 对话 → 再生成计划）与 `internal/service`
  测试（SSE `delta`/`final`/`error` 帧、DTO ↔ DO、非法输入）
- repo 契约测试按 driver 参数化（SQLite 默认、PG 通过 `SPOTTER_TEST_PG_DSN` 开启），修改 repo
  时保持通过
- 守住 storage 边界：`biz` 只依赖 Repo 接口与 DO；避免 SQLite 专有语法
- `ChatView` 加 `AbortController`；断流或缺少 `done` 时回滚乐观消息并重载历史
- 真实 DeepSeek 对话/计划生成冒烟并写入 README 验证清单
- **受控写入契约**：新增 `pending_actions`（`id`、`session_id`、`action_type`、`payload_json`、
  `status`、`created_at`、`expires_at`）；待确认动作的 REST 查询/确认/拒绝接口复用同一领域校验；
  无确认绝不落业务表。改造四表断言测试并同步 schema 文档
- **最小用户系统**（产品形态为云端多用户，放在写入真实数据之前）：`users`（`id`、`username`
  唯一、`password_hash` Argon2id、`created_at`）与 `sessions`（`token_hash` SHA-256、
  `user_id`、`created_at`、`expires_at`、`ua`）；`POST /v1/auth/register`、`/login`、`/logout`、
  `GET /v1/auth/me`；登录页支持一键进入预置 `demo` 用户；所有业务表加 `user_id`，Repo、
  `ContextLoader`、工具调用、导出导入按会话里的 `user_id` 隔离；登录/注册按 IP 限流、失败退避、
  统一错误文案（防用户名枚举）、用户不存在时也跑一次假哈希；Nginx 终止 HTTPS、CORS 白名单、
  Go/PostgreSQL 不对公网暴露；`internal/data` 注册 pgx 驱动，PostgreSQL 通过 `SPOTTER_TEST_PG_DSN`
  跑通既有 repo 契约测试，`app` schema 由 Ent 管理、与 `kb` schema 同库不同 schema；生产关闭
  `auto_migrate`，迁移显式执行；现有 `spotter.db` 数据迁移到默认用户

**退出标准**：`make verify` 通过；mock 闭环可走通；真实模型冒烟通过；错误不留下假 assistant
消息；repo 契约测试在 SQLite 与 PostgreSQL 上均通过且用例不依赖具体 driver；`pending_actions`
有确认与过期测试；未登录的业务请求一律 401，HTTPS 之外不可访问；用户 A 的会话无法读/改/删
用户 B 的任何记录（跨用户测试）；登出或改密码后旧会话立即失效。

### R1 教练对话与 Agent 运行时

**目标**：把对话从“带上下文的问答”升级为可读写业务数据、可审查、可追溯的 Agent。

**核心交付**：

- 固定 Tool 集第一批（按领域分组，Schema 系统所有、`additionalProperties: false`）：
  - 读：`get_user_profile`、`get_recent_workout_logs`、`list_plans`、`get_active_plan`、
    `calculate_nutrition`（服务端按明确公式计算，模型不心算）
  - 写（只创建 `pending_actions`）：`create_workout_log`、`update_workout_log`、`delete_workout_log`、
    `propose_plan_update`
- 记录卡：AI 回复附在产生它的 Tool 步骤之后；最近一条回复的训练/计划卡可直接编辑或删除，
  保存后显示已保存态；历史卡只读或使用当时快照
- 写入真值规则：`create` 每次新增、纠正走 `update` 精确 ID；缺失值 `nil`；无成功写入时禁止
  回复“已记下”（服务端在展示前核对，无则改写为“尚未写入”，回顾类问题不改写）
- 工具错误以 `role: tool` 带 `code/field/expected/retryable` 返回；删除/外发需当前消息明确授权；
  结果统一 `{ok, code, message, data, record_refs, page, error}`
- 上下文：系统 Prompt 固定，动态用户上下文通过模板注入；上下文快照按业务日注入真实、无截断的
  边界态；历史通过 `list_*`（cursor 分页、筛选）按需读取；历史消息条数上限可配置
- 每条已完成 AI 回复底部：时间、执行日志入口、逐回复反馈入口（1–5 星、文字，仅用户主动发送时
  出网且脱敏）
- 会话按业务时区自然日解析；默认标题确定性生成（`MM月dd日 - 周X`），可改名、可删除单个会话的
  聊天记录（不删业务记录）；历史抽屉每批 30 条游标分页；离开最新消息后出现“回到最新”按钮
- 流式执行失败不丢消息：失败保留输入与草稿；同一响应气泡原位呈现等待/失败/重试。
  网络中断/服务不可达时客户端显示可重试状态，不做离线写入与离线排版

**沿用 Soma 规则**：Tool 参数归一化不猜；`ask_user_questions` 交互（R1 后半段按需）；
诊断日志脱敏、不写媒体或密钥。

**明确不做**：远程执行后端、持久 Job 队列与 APNs（列为第 5 节触发项）；Skill 快捷入口与自定义
Skill（工具超过 10 个后再做）；图片/视频/语音多模态输入（触发项）。

**退出标准**：三类问题分别命中读工具、计算工具、知识检索（与 K2 联调）并给出可解析引用；
构造非法工具参数、循环调用、超时、工具错误四类测试均能收敛；mock 与真实 DeepSeek 均可复现。

### R2 动作库

**目标**：训练数据有稳定动作身份，计划与日志引用 ID 而非模型生成的名字。

**核心交付**：

- `exercises` 表：稳定 `business_id`、规范名（同空间唯一）、主要/辅助肌群、动作模式、
  教练提示、侧别（双侧同时/左右交替/左右各做/仅左/仅右，空为未配置）、目标类型
  （次数/时长，空为按次数）、图片/视频引用（可选）、归档标记与 `merged_into_id`
- 种子目录 30–50 个动作（幂等写入，只读 App/内置资源）；**fill-only 激活**：只给已存在动作
  补全缺失内容，不按目录创建动作，不覆盖用户内容
- 搜索与浏览：名称搜索、肌群/动作类型过滤，空结果可重置；`search_exercises` 唯一已有候选时复用
  原 ID，多候选返回歧义要求先问，确无匹配才创建
- 教练新建动作必须显式指定主要/辅助肌群与目标类型/侧别
- 改名守卫：已有训练历史的动作，只有当前消息明确提到动作库/改名时才允许改名；否则纠正单次训练
  应改绑记录
- 归档（保留历史、候选默认隐藏）、删除（仅无引用时允许，有引用则阻止并说明数量）、合并
  （迁移日志/计划/媒体引用，事务内完成，可撤销最近一次无冲突合并）
- 计划动作带 `exercise_id` 并保留名称快照；训练日志增加可空 `exercise_id` 兼容旧数据；
  计划生成按器械过滤动作目录并由服务端校验 ID

**明确不做**：动作图片/视频生成、完整肌群图可视化、离线示意图资源包（后续按需）。

**退出标准**：同内容重复生成计划引用同一 `exercise_id`；改名守卫、归档、删除阻止、合并撤销均
有单测；旧日志可读且可回填。

### R3 训练课程、计划与排期

**目标**：计划从“一段 JSON”变为可编辑、可排期、确认后才落库的结构化课程。

**核心交付**：

- **课程**：`training_programs` 保存名称、概览、动作顺序与状态（active/archived）；每个动作由
  独立逻辑组（`template_set_prescriptions`）组成，组有类型（热身/正式等）、目标类型（次数或时间，
  互斥）、目标值、重量（左右各做可左右不同）、备注；动作级保存组间歇与换侧间歇；编辑直接更新
  当前处方，不维护版本链
- **计划/排期**：从锚定日期起按天循环的有序槽位，槽位可包含动作处方、课程引用、嵌套计划引用
  （展开保留休息日）或休息日；最多 14 天；拒绝空周期、循环引用、缺失内容；当前计划唯一 active，
  新计划生成时旧计划归档
- 教练可先 `propose_training_schedule` 起草（多轮提问 + 草稿，不落库），用户在编辑器确认后才
  保存；取消不落库
- **就绪检查（确定性）**：至少一个动作、动作 ID 存在、顺序无重复、每动作至少一条有效独立组、
  目标类型合法、左右各做间歇合法、数值范围；不阻塞于容量合理性；用户主动点“优化本次训练”
  才产生推荐快照
- 计划总览保留动作库的主要/辅助肌群身份（累计组数不改变主要/辅助归属）
- 修改课程/计划不影响已开始的 Session

**明确不做**：复杂拖拽、多套并行计划、周期化模板、`kb_version` 级别的计划版本库。

**退出标准**：课程/排期的校验与循环引用测试；草稿确认才落库；AI 生成仍走 `PlanSpec.Validate`
且产出可被排期模型消费；旧 `plan_json` 数据兼容读取或一次性迁移。

### R4 训练记录、带练与训练分享

**目标**：逐组记录训练事实，带练会话由确定性状态机推进，容量与热量由服务端规则计算。

**核心交付**：

- **训练事实**：`workout_sessions` 固定不可变处方快照；`exercise_performances` → `workout_sets`
  → `workout_efforts` 逐组证据（逻辑组索引、侧别、目标类型、次数或时长、外部重量、组休息、
  录像引用）；能力完整仅包含完成组
- **真值规则**：缺失值 `nil`；用户未说明重量或非最后组间歇写 `0`（0kg 显示自重，0 秒表示无休息）；
  `create` 新增、纠正走 `update` 精确 ID
- **侧别与容量**：五种侧别（`none` 双侧同时、`alternating` 左右交替、`both` 左右各做）；
  **容量只统计完整有效的 completed 组中按次数记录的 `逻辑组 × 次数 × 外部重量`**；
  按时长、跳过、失败、计划值不计；左右各做按逻辑组计组数不翻倍；拆侧纠错时每侧次数未知先确认
- **热量**：统一 `WorkoutCalorieCalculator`，服务端 MET 公式；可用真实时长优先，否则次数证据按
  每次约 4 秒 + 已记录休息并标记推算；体重取发生时间之前最近有效 `body_entries`（R6 接入前可
  读档案体重，R6 后切到 `body_entries`），缺体重返回 `nil` 而非 0 kcal；支持
  `calorie_scope: active|gross|unknown`
- **带练状态机**：`ready → exerciseIntroduction → preSetCountdown → setInProgress →
  resting | setConfirmation → nextSet / nextExercise → sessionReview → completed`；
  持久 `transitionRevision` 与 `phaseDeadlineAt` 防重复推进；中断/重建/前后台不丢已完成实际值；
  准备页只允许未开始且无实际数据的动作调整或替换，只改本次快照
- **投影与抑制**：至少一组完成才物化 `WorkoutEntry`；全跳过不建空记录；用户删除投影记录后设置
  suppression，禁止启动回填复活；删除带练 Session 清理关联但不删除用户原记录
- **训练分享**：海报（完成组数 + 预计消耗 + 可审查合并组次，不展示总耗时）；支持单日全部训练与
  带练 Session；单动作趋势：最近一次、容量趋势、全部历史

**沿用 Soma 规则**：训练事实字段与来源（聊天 / 带练投影 / 日常活动分离，日常活动不进训练列表与
分享、不计入训练消耗）；自动录像策略与语音播报本轮不做。

**明确不做**：逐组计时器以外的自动录像/相机流程、Live Activity/系统通知、离线队列、
训练中视频（见第 5 节 Trigger 项）。

**退出标准**：侧别/容量/热量公式单测覆盖边界（0kg、0 秒、缺失体重、时长组、失败组）；
状态机中断恢复测试；重复确认不重复落组。

### R5 饮食与常吃标品

**目标**：饮食记录与营养派生走确定性规则，未知值不补 0。

**核心交付**：

- `meal_entries`：发生日期、餐次、标题、总热量与三大营养素、`items`（菜品名称/份量描述/热量/
  蛋白/碳水/脂肪，每项可带稳定 ID）、升糖速度与依据、建议食用顺序、备注、媒体、来源 Turn/Session；
  `meal_items` 逐项存储
- **餐次规则**：仅当用户原文明确说餐次时才覆盖；否则按发生时刻推断（05–11 早餐、11–14 午餐、
  14–17 下午点心、17–22 晚餐、其余加餐）；`defaultOccurredAt` 冻结发送时刻，排队/重试/跨午夜
  不漂移
- **营养真值**：整餐总热量/宏量由菜品派生；所有项有值显示精确总计，部分有值显示“≥ 已知小计”，
  全部未知显示未估算/破折号，未知不能与 0 混淆；每项大卡必填（0 是有效值，留空不能保存并指出
  菜名）
- **编辑规则**：仅修改相同单位的正数份数时按比例缩放已有营养；改其他字段互不联动；
  增删改菜品后旧的升糖评估与建议顺序清空；不保存总糖
- **升糖速度**：`slow|moderate|fast` 必须与文字依据成对出现，描述餐食组成而非个体血糖预测，
  非诊断
- **常吃标品**：`food_profiles`（规范名、规格/口味变体、别名、基准量/单位、单份克重、每基准
  热量与三大宏量、条码、封面媒体、备注；唯一键 `(canonicalName, variantSpec, referenceAmount,
  referenceUnit)`）；Agent 只能 `propose_food_profile`，聊天内确认卡用户点确认才保存；服务端
  `FoodProfileNutritionScaler` 按“实际用量 / 基准”确定性计算营养并覆盖模型给的数值；省略用量按
  1 份；缺单份克重返回 `amount_required`，单位不可换算返回 `unit_not_convertible`；档案缺失项
  保持未知不补 0；菜品不持久保存标品 ID，餐食保留营养快照
- 检索：名称、规格、别名、条码；中文支持有序子序列、空格分词和简称
- **补餐与没吃**：未记录的早餐/午餐/晚餐到期后（10:30 / 15:00 / 20:30）提示补记或标记没吃；
  标记没吃写入能量上下文（R6 表），聊天时间线插入持久化事件卡，可撤回一次，重复点击/重启幂等；
  事件卡不进 LLM 上下文
- 历史记录卡保存当时快照；更正后新卡显示当前值，旧卡保持当时值；饮食历史按天分组，支持按日期/
  餐次/关键词/明细检索

**明确不做**：包装营养表 OCR/拍照自动识别（触发项）、附近外卖/菜品推荐、外部图片搜索。

**退出标准**：营养派生与缩放边界测试（未知、0、部分有值、单位不可换算）；餐次推断与跨午夜
`defaultOccurredAt` 测试；标品确认才建档、更正不回写历史餐食。

### R6 身体记录、日常活动与能量

**目标**：身体记录与能量收支由确定性公式计算，缺项保留未知。

**核心交付**：

- `body_entries`：日期、体重 kg、体脂率 %、备注、照片、来源（手动 / 外部导入及原始来源名）、
  每日健康指标证据；手动与导入可同日并存，导入行只读
- **单位规则**：存储 kg；用户未写单位时结合最近体重/身高/对话判断斤或 kg（禁止默认按磅），
  明确写磅/斤/公斤则换算一次
- **大幅变动确认**：候选值与最近有效体重相差 ≥10kg 或 ≥15% 时，保存前展示历史值/候选值/单位
  并获明确确认；未确认或取消不改原记录
- 展示：列表按区间倒序；体重+体脂双轴趋势图共享一周/一月/三月/一年时间窗（默认一月锚定今天），
  缺测留空；同日多来源如实标示
- **能量总量**：预估总消耗 = 当日静息 × 残差系数（默认 1.4）+ 所选日活动能量 + 已记录训练消耗；
  静息由服务端公式从身体资料估算；训练消耗 = 进展训练列表中合法估算之和；缺少活动读数时保留未知，
  缺少全天必要资料时不显示人体消耗为 0
- **目标缺口**：仅减脂与增肌减脂有效，默认 400 kcal，可设 0/小数/清空恢复默认（>800 仅非阻塞
  提醒）；推荐摄入 = max(0, 预估总消耗 − 目标缺口)；仍可摄入 = max(0, 推荐摄入 − 已记录摄入)
- **热量缺口**：日 = 预估总消耗 − 已记录摄入（可为负）；周/月仅累计已结束且同日同时有已记录
  摄入和可估算消耗的日期；无有效日期显示“待估算”而不是 0；周/月用逐日配对求和；年不新增缺口
- `energy_context_entries`：保存用户明确提供的工作姿态/时长/通勤/家务等生活事实、完整性确认、
  是否担心体液变化、暂停学习、没吃餐次；未知保持 `nil`；`record_energy_context` 工具只接收显式
  事实与最多 31 日完整性确认
- 校准与预测的接口留出（`energy_evidence_entries` 私有保存证据与校准依据，28 个连续结束日窗口），
  预测只基于已确认计划与证据，不预测个体未来减重速度

**沿用 Soma 规则**：来源白名单（仅 Keep 与 Apple 健康）、健康数据不进入备份/导出/模型批量历史；
云端形态下设备读取健康数据后经用户明示同意上传，只上传白名单字段，不上传原始样本库；
Apple 健康 / Health Connect 导入适配列为触发项（移动端平台确定后接入）。

**明确不做**：读取静息能量、心率、睡眠或路线；获取外部天气；厂商健康数据写入；iOS 健康导入。

**退出标准**：能量公式与缺口累计规则单测（缺项、显式 0、未来日期、负缺口）；单位换算与大幅
变动确认测试；身体趋势与 UI 共用同一计算函数。

### R7 进展与洞察

**目标**：日/周/月/年进展全部是确定性派生投影，UI、API 与 Agent 同源。

**核心交付**：

- 周期：日、周、月、年；首次进入默认“日”今天；切换 Tab 保留周期与日期；点图表不改周期；
  “回到今天/本周/本月/今年”
- 日视图：饮食与能量事实卡（已记录摄入/预估总消耗）→ 营养环（主热量环心写已摄入／推荐摄入，
  下排蛋白/碳水/脂肪克数）→ 明细；底部热量缺口与仍可摄入；下方记录分组与日常活动；
  **只有日视图展示营养环**
- 周：训练频率（训练天数/次数、容量）、周均体重变化；月：容量、月内体重变化、训练天分布；
  年：按月训练天数/容量积累、月均体重变化
- 最近记录最多 6 行（训练、饮食、身体、日常活动），行进入对应记录详情；资源网格（健身、饮食、
  身体、常吃标品、动作库等，按已交付领域渐进启用）
- 每项数值可追溯到原始记录、来源或公式；能量依据用紧凑数值列表，公式/来源/诊断在计算明细
- 异步快照：明确加载/成功/失败状态；失败可重试，刷新失败保留旧内容；旧请求不覆盖新 revision
- 历史列表：按月筛选芯片、按天分组；训练/饮食/身体列表支持删除并进入详情编辑
- 计算放 `biz` 纯函数/calculator，data 只做聚合查询；UI 与 Agent 共用同一结果

**退出标准**：四个周期的聚合测试；同日多来源、缺失、跨时区边界；Agent 工具与界面数值一致。

### R8 设置与数据主权

**目标**：当前用户的数据可导出、可恢复、可清除，模型与隐私边界清晰。

**核心交付**：

- 身体档案扩展：显示名、生理性别、出生日期（动态计算年龄）、身高、健身目标（增肌/减脂/
  增肌减脂）、健康备注、每日目标缺口、有效日期化的生活方式参考；体重始终读取最新身体记录而不是
  档案字段
- 模型服务：provider、Base URL、API Key、模型同屏配置；Key 只放服务端环境变量，不进日志、
  导出与客户端；客户端不持有模型 Key；缺 Key 时消息保留草稿；模型能力（图片/视频）只取供应商
  明确字段，不从模型名推断
- 开放导出：服务端生成按年/月/日组织的归档（文字、分析 JSON、媒体与清单 `formatVersion`），
  经鉴权下载，排除健康导入与派生私有数据
- 导入/恢复：上传归档，带 schema 版本和引用校验；恢复显式确认并替换当前用户数据，恢复前校验
  完整性；加密备份归档（AES-GCM，密码派生）按需
- 清除个人数据：删除当前用户全部业务模型、媒体与待确认动作，不影响其他用户与服务器侧导出
  归档；生产删除二次确认；数据库级备份由部署运维配置（K4 Compose 说明）
- 隐私与安全页：账号与登录说明、动作安全说明、健康数据仅经用户同意上传且不进入模型批量历史与导出、
  说明出网内容（DeepSeek / Embedding / Rerank）

**退出标准**：导出→清除→导入往返测试（含引用完整性）；Key 不出现在导出与日志；恢复失败不改
现有数据；schema 版本不匹配有明确错误；未鉴权的导出下载被拒绝。

### R9 动作评估（按需，触发后启动）

- 独立 `movement_assessments` 聚合与独立异步轨道，不阻塞主聊天；主会话只留一张原位刷新概览卡
- 两段式：提交前可拍前咨询机位、热身要点；用户选片/拍片并发送后才触发出网；完成后同页追问或
  补拍第二组对比，结论沉淀到动作详情“历史评估”
- 视频复盘绑定具体训练表现记录，保存证据、局限、非诊断建议，可编辑；模型只读业务数据，不写训练/
  饮食/身体；降级保留原件与已完成步骤
- 明确不做：自动装机位识别、视频关键帧自动回退（仅模型明确拒绝视频且尚未输出时按有限画面重试
  一次）

### R10 健身房（按需，触发后启动）

- `gym_profiles`（名称、备注、封面/照片、全空间唯一当前场馆、经纬度与匹配半径）、
  `gym_equipment`、`gym_media`
- 聊天通过照片/文字创建、更新、切换当前场馆；位置仅在发送消息时由客户端获取一次（可关闭），不持续/
  后台定位；删除级联设备与媒体，不留无效当前场馆
- 明确不做：外部天气、附近场馆推荐

## 4. 并行工作流 K：知识库 RAG

> 离线侧由独立 Python 仓库 `rag-pipline`（`/Users/xgbt/rag-pipline`）承载，M0–M6 已完成；
> Go 侧读取契约见 [`docs/kb-contract.md`](kb-contract.md)。早期 `spotter-kb` 不再作为 owner。

### K1 数据契约与离线 RAG（第 1–2 周；离线管线已完成，语料待补）

**核心交付**：

- 把高质量知识稳定写入 pgvector：`rag-pipline` M0–M6 + 20 篇 smoke 样本 + 36 题金标；
  Go 只读契约文档已就绪
- 真实语料扩到 **50–100 篇**并补来源/版权 manifest（当前 `rag_sources/manifest.json` 只有 20 篇
  smoke 样本的标题/格式/校验和，没有版权与 URL 字段；KB 表也还没有 `publisher` / `source_url` /
  `language` 字段）
- 首版黄金集复核（真实指南 9 个 Bad Case 的归因：金标标注 vs 切片粒度 vs RRF 权重），划出
  held-out 1/3，并把当前基线固化为 CI 门禁阈值
- 是否需要全局 `kb_version` / canary：若 Demo 需要整库原子切换再补；否则维持单文档版本，在在线
  trace 记录各引用切片的 `version_id`

**数据契约要点**（完整定义见 `docs/kb-contract.md`）：

- `docs` / `doc_versions` / `sections` / `chunks` 由 Python 独占写入；只读视图 `active_chunks`
  是 Go 的新常检索入口，只暴露 `docs.active_version_id` 对应版本中 `is_active = true` 的切片
- Embedding：`BAAI/bge-m3` 1024 维，HNSW + `vector_cosine_ops`，查询向量 L2 归一化，
  cosine `<=>`；模型/维度/版本固定
- 全文：`search_vector` 存储生成列 `to_tsvector('simple', rag_search_tokens(coalesce(context_prefix,'')
  || ' ' || raw_content))`，partial GIN；中文由 `rag_search_tokens` 做 CJK 二元切分 + ASCII
  小写词元；查询侧同一函数拼 OR `tsquery`
- 元数据：`chunks.metadata` JSONB + `@>` 预过滤，词表 `fitness-tags-v2`（6 类 + `dictionary_version`）
- 版本：单文档 `doc_versions_one_active_idx` 保证每文档唯一 active，旧版本物理保留；发布在
  单事务内完成，失败整体回滚；`chunk_id = chk-<16 hex>` 内容寻址，`section_id = sec-<12 hex>`，
  `version_id = ver-<sha256>`

**黄金测试集**（`rag-pipline/eval/`，JSONL，schema `0.1.0`）：`case_id`、`question`、
`expected_chunk_ids` / `expected_section_ids` 至少填一组、`metadata_filters` 可选、
`dataset_version`、`tags`、`question_type`、`notes`。检索指标 `Recall@K = 覆盖键数 / 期望键总数`；
`MRR` 为首个相关命中排名倒数，用例内无命中记 0。三套数据：`golden.jsonl`（36 题
`fitness-eval-v1`）、`golden.rag_sources.jsonl`（36 题 `fitness-real-v1`）、
`eval/diverse/golden.jsonl`（41 题 11 份多格式语料）。覆盖口语/同义/中英混合术语、器械约束、
伤病禁忌、表格/指南型、多跳问题；约 1/3 留作 held-out 不参与调参。

**离线评测现状**：`rag-pipeline eval` 同一切片视图做向量（cosine Top 20）与关键词
（`rag_search_tokens` OR tsquery Top 20）两路召回，RRF（k=60）融合取 Top 5；输出 Recall@K、
MRR、平均/p95 耗时、分组指标与 Bad Case。

**K1 退出标准**：真实语料扩到 50–100 篇并带版权 manifest；金标复核完成；向量/全文/JSONB 契约
测试通过；`rag_sources` 的 20 篇 smoke 入库结果可复现（20 docs、82 active chunks、重复导入 0
新增 0 次 Embedding、修改文档只重算变化切片）。

### K2 Go 在线 Agent 闭环（第 3–5 周）

**目标**：跑通有据可依的 SSE 对话；知识检索作为 R1 工具集的一个领域接入。

**核心交付**：

- **Eino 三路状态图**：在 `internal/biz` 用 `compose.Graph` 编排顶层分支，节点保持粗粒度：
  1. 输入校验/归一化 → 2. 意图路由：`chitchat`（直连 LLM，不检索）、`personal_data`（Tool
     Calling，复用 R1 工具）、`fitness_knowledge`（Agentic RAG 循环）；低置信度或混合意图默认偏向
     RAG 或“先数据、后知识”；路由结果写入 trace → 3. 各分支用 ADK `ChatModelAgent` 或确定性
     usecase → 4. 统一 `finalize` 做引用校验、SSE 输出与持久化
- **混合检索**：Query 改写（保留原问题，生成检索关键词；写入 Debug）→ 从显式条件构造 JSONB
  预过滤（部位、器械、伤病、禁忌）→ 并行取向量与全文各 Top 20（`candidate_limit`）→ 按
  `(source_uri, chunk_id)` 去重后 RRF（`k=60`，与 Python `reciprocal_rank_fusion` 同分值、
  同确定性排序：`-fused_score`、`vector_rank`、`keyword_rank`、`source_uri`、`chunk_id`）
  → 来源多样性裁剪 → 硅基流动 BGE-Reranker 对 RRF Top 20 重排，取 Top 3–5 作为上下文
- **上下文包**：`chunk_id`、`section_id`、`source_uri`、`version_id`、`document_title`、
  `section_title`、`section_level`、`page_start`/`page_end`、`context_prefix`、`raw_content`
  与分数（均来自 `active_chunks` 只读列）
- **降级**：Reranker 超时/失败 → RRF Top-K；向量查询失败 → 退到 `search_vector` 全文检索；
  全部失败 → 明说“证据不足”，不编造引用
- **按需读全文 `read_full_section`**：入参 `{section_id, source_uri?}`；返回完整章节
  （`sections.content`，join `docs.active_version_id` + `doc_versions.status='active'`）、标题、
  来源与章节路径；按 token 预算截断并标明截断位置；每次请求最多 1–2 次，读过 section 请求内
  缓存，不允许无界翻页；只读当前生效版本且与初次检索命中的 `(source_uri, version_id)` 一致
- **工具护栏**：入参 JSON Schema 校验必填/类型/长度/枚举；检索、Rerank、个人数据查询、
  `read_full_section` 各自超时，只对幂等网络错误重试一次；Agentic RAG 默认最多 5–6 轮工具调用，
  达上限或预算后基于已有证据收敛
- **引用约束**：答案只允许引用本轮检索结果中的编号；最终发送前校验 `[n]` 都在引用表中；
  伤病问答标注非医疗诊断，红旗症状建议线下就医
- **SSE 事件**：`delta` 携带正文与 `[1][2]` 标记；`citations` 帧携带 `index`、`chunk_id`、
  `section_id`、`source_uri`、`version_id`、`document_title`、`section_title`、
  `page_start`/`page_end`（当前 KB schema 没有 `source_url`/`publisher`，引用卡片先用
  `source_uri` + 标题）；`final` 固定本轮引用，`error` 表示失败并允许前端恢复；引用编号在一次
  回答内稳定且去重

**分层**：`biz.KBRepo` 声明检索契约，`internal/data` 用 pgx 实现与
`rag_pipeline.repository.postgres` 等价的 `VectorSearch` / `KeywordSearch` SQL；`biz` 负责 RRF、
业务编排与降级，`service` 只做 DTO/SSE 转换。

**K2 退出标准**：三类问题分别命中正确路由（mock 与真实 DeepSeek 均可复现）；专业问题返回
Top 3–5 证据与可解析引用，不能引用未检索到的编号；构造 Reranker 超时、向量查询失败、非法工具
参数、循环调用四类测试均能降级/收敛；`read_full_section` 能补足一个切片缺失的表格前提且受版本
与 token 上限约束。

### K3 可观测性与评测（第 6–7 周）

**目标**：用数据证明优化有效。

**核心交付**：

- **Tracing**：OpenTelemetry 作为 trace 标准，Langfuse 作为 LLM 可观测后端/查看面板（若接入
  成本过高至少保留 OTel exporter，业务代码不绑定单一厂商）。建议 Span：`chat.request`、
  `intent.route`、`llm.generate`、`tool.*`、`retrieval.vector`、`retrieval.fts`、`retrieval.rrf`、
  `rerank`、`tool.read_full_section`。属性：`trace_id`、脱敏 `session_id`、引用切片 `version_id`
  列表、Embedding 模型与向量版本、模型名、输入/输出 Token、TTFT、总耗时、Top-K、Rerank 变化、
  是否降级、错误类型；默认不记录完整敏感对话和 API Key，内容采样显式开启
- 能回答：TTFT p50/p95、工具失败率、Rerank 降级率、每轮 Token/成本、每日配额消耗
- **黄金集对照实验**：在 `rag-pipline/eval/` 跑两轮固定对照（同一黄金集 + 冻结 `active_chunks`
  快照）：基线纯向量 Top-5；优化后 Query 改写 + 混合检索 + RRF + Rerank Top-5；可选消融（混合
  不 Rerank、Rerank 不 Query 改写）（现状：M6 已完成“向量 + 全文 + RRF（无 Rerank）”基线）
- **Faithfulness**：固定 judge 模型、版本和 rubric 并抽检人工复核，不能只给无口径的模型自评分
- 报告绑定 `active_chunks` 版本快照（`version_id` 列表）、黄金集版本、commit、模型、Rerank 配置
  与运行时间，输出 Markdown/JSON；只把真实跑出的提升数字写进 README

**K3 退出标准**：一条命令可重跑实验；能复现两轮结果；报告里能解释优化前后每个指标的差值。

### K4 安全鉴权、低成本部署与 APK 分发（第 8–9 周）

**目标**：扫码即可体验且成本可控。

**核心交付**：

- **会话/配额/预算**：R0 已接入用户名密码 + 服务端会话与 HTTPS；K4 补**预置 `demo` 用户**
  对应演示档案（如“左肩弹响”伤病史）与训练记录，登录页一键登录，配额可单独限制，演示数据与
  真实数据隔离
- **双层限流**：第一层 IP 令牌桶（单实例内存，可配置）；第二层全局每日配额（PostgreSQL 原子
  计数/事务扣减，重启不丢），超限统一 429，不继续调用模型；可加每用户每日上限
- **输入与调用上限**：服务端截断问题长度、限制消息上下文和工具轮次；模型平台后台月度消费封顶
  + 应用层每日 Token/估算成本预算，达限 fail closed
- **传输保护**：Nginx 终止 HTTPS，CORS 白名单，Go/PostgreSQL 不对公网暴露，密钥只放环境变量
- **Docker Compose**：Go + PostgreSQL(pgvector) + Nginx；2C2G 可起步，2C4G 推荐；线上 Embedding、
  Rerank 和 Chat 全部走外部 API；KB 表迁移与文档版本发布只由 `rag-pipline` 在发布前执行；生产
  关闭 `auto_migrate`，应用迁移显式执行；提供 `.env.example`、启动脚本、健康检查和最小备份步骤
- **前端**：可折叠引用卡片（`[1][2]` 可点击定位，展开显示标题、来源、章节路径与命中片段）；
  仅 Demo/Debug 权限可见的 Debug 面板（改写后 Query、向量/全文候选、RRF 分数、Rerank 排名变化、
  `version_id`、降级原因；不显示系统提示词和密钥）；Demo 故事线；正式 APK 关闭 cleartext、
  指向 HTTPS API，发布二维码与体验 Key

**K4 退出标准**：全新机器可 Compose 启动；重启后数据与配额计数仍在；扫码安装后可注册/登录（或
一键 `demo`）并完成一次带引用的 SSE 对话；引用卡片和 Debug 面板工作；无真实密钥入库、无明文
HTTP、无裸奔 Postgres。

### K 时间线

| 阶段 | 周期 | 目标 |
| --- | --- | --- |
| K1 | 第 1–2 周 | 把高质量知识稳定写入 pgvector（离线管线已完成，语料待补） |
| K2 | 第 3–5 周 | 跑通有据可依的 SSE 对话，与 R1 工具集对接 |
| K3 | 第 6–7 周 | OTel/Langfuse Tracing、TTFT/Token 记录、Python 对照实验 |
| K4 | 第 8–9 周 | demo 用户、双层限流、预算硬上限、Compose、引用 UI/Debug 面板、APK |

### K 明确不做

- 不做注册以外的扩展账户能力（邮箱验证、找回密码、OAuth、角色权限、共享）；不做云同步和多端冲突合并。
- 不在 2C2G/4G 服务器上部署本地 BGE-M3 或 Reranker 推理服务。
- 不把自研知识库做成通用文档平台；先服务健身/康复问答和可评测闭环。
- 不公开转载受限全文，不把真实凭证写进 `configs/config.yaml`。

## 5. 明确不做与触发条件

### 5.1 明确不做

- 账户扩展能力（邮箱验证、找回密码、OAuth/第三方登录、角色权限、家庭/团队共享）、云同步与
  跨设备冲突合并、离线写入/离线编辑。
- 厂商健康数据写入（不向 Apple 健康/Health Connect 写数据）；读取静息能量、心率、睡眠或路线；
  获取外部天气。
- 任意代码工具、模型 thinking 展示、模型注入任意 UI（HTML/代码块/组件）。
- 默认启用外部图片搜索；附近外卖/菜品推荐。
- 按模型标称窗口预裁切上下文（只有供应商明确报超限才减半）。
- 默认开启远程持续处理；未经明确授权的删除/外发。
- 对象存储/CDN 与多实例横向扩展（单实例 Compose 起步；媒体走服务端持久卷）。

### 5.2 触发条件（按需启动）

| 能力 | 触发条件 |
| --- | --- |
| Apple 健康 / Health Connect 日常活动、体重体脂导入 | 确定移动端平台优先级且具备 OAuth/健康权限、来源白名单与用户同意上传方案后 |
| 带练自动录像、Live Activity / 系统通知、语音播报 | 文本带练闭环有真实使用量且平台能力与隐私方案就绪后 |
| 照片/视频/语音多模态输入 | 文本闭环有真实使用量且具备媒体存储与隐私方案后 |
| 动作评估（R9） | 动作库与训练记录稳定，且需要视频复盘时 |
| 健身房（R10） | 需要多场馆与器械管理时 |
| Skill 快捷入口与自定义 Skill | 工具超过 10 个且出现真实路由/权限需求后 |
| 持久 Agent Job / 失败重试队列 | 出现超一次请求的耗时任务（如 R9 动作评估）或网络不稳定导致重试成本显著时 |
| 多模型供应商 | 有明确切换需求时，先抽象 provider 接口 |
| 包装营养表 OCR、图片生成 | 饮食记录有真实使用量且具备媒体与版权方案后 |
| 对象存储 / CDN、多实例部署 | 单机持久卷容量/备份或并发成为瓶颈时 |

## 6. 每次迭代前的检查清单

- [ ] 这次改动对应哪个 R 阶段（或 K 阶段）？是否只动必要的纵切？
- [ ] 是否保持分层：`service` 不碰 PO，`biz` 不碰 DTO/PO，`data` 不碰 DTO，`agent` 只实现
      `biz` 端口？
- [ ] 是否按云端边界设计：所有校验与权限在服务端，`user_id` 只从会话解析，跨用户访问返回 404，
      客户端只持有会话 token、不携带模型 Key，媒体读取不绕过鉴权？
- [ ] 是否通过固定 Tool Schema + `pending_actions` 写入，无确认不落业务表？
- [ ] 缺失值是否保持 `nil`，推算值是否带标记，未知是否没有与 0 混淆？
- [ ] 容量、热量、营养、能量等计算是否放在 `biz` 确定性函数中，UI 与 Agent 是否同源？
- [ ] KB 读写边界是否清晰：Python（`rag-pipline`）写，Go 只读 `active_chunks`，查询是否始终
      限定当前生效版本？
- [ ] `embedding` 是否为 1024 维 `BAAI/bge-m3`，L2 归一化、cosine `<=>` 与
      `rag_search_tokens` 分词是否和 Python 一致？
- [ ] 中文口语查询是否同时覆盖向量、全文和 JSONB 预过滤，而不是只测英文关键词？
- [ ] 工具参数是否有 JSON Schema、超时/重试、降级和最大迭代限制？
- [ ] SSE 引用是否能解析回真实 chunk，且不会出现未检索到的 `[n]`？
- [ ] 是否记录 trace、工具链、TTFT、Token、引用切片的 `version_id` 与降级原因？
- [ ] 评测是否使用冻结黄金集和固定配置，指标是否真实可复现？
- [ ] 鉴权/限流/配额/预算是否 fail closed，是否避免泄露 Key 和完整敏感对话？
- [ ] 资料版权、医疗安全提示和 Demo 数据隔离是否检查？
- [ ] mock 模式、真实模型、`go test ./...`、前端构建和 RAG 集成测试是否通过？
