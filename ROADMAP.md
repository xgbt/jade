# Jade 迭代路线（本地闭环 → 有据可依的远程 Demo）

> 状态：2026-12-25 整合。以 9 周交付线为主线：独立 Python 知识库仓库 →
> PostgreSQL + pgvector 数据契约 → Go 在线 RAG Agent → 评测与 Tracing → 安全远程体验。
> 原有 M0–M7 产品能力全部保留，但按“前置 / 并入 9 周主线 / 9 周后补齐”重新排期。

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
- 没有可版本化、可检索、可引用的专业知识库，也没有黄金测试集
- 没有混合检索、Rerank、按需读全文和 SSE 引用溯源
- 没有 Tracing、TTFT/Token 指标和可复现的离线评测
- 没有公网鉴权、限流、预算保护、Compose 部署和 APK 分发链路
- 计划动作是模型生成的名字，没有动作库和稳定 ID
- 训练记录是扁平条目，没有训练会话、组数、确定性进展计算
- 计划只能整体重新生成，不能编辑、切换或恢复历史版本

## 1. 整合原则与关键决策

1. **每次迭代必须可验收**：契约/迁移 → repo 接口 → 实现 → API/SSE → UI → tests。
   不做只停留在后端或只存在于报告里的“半成品”。
2. **AI 提议，规则校验，用户确认后才落库**。进展、热量、蛋白质等数字由确定性代码计算，
   不把算术交给模型。
3. **保持单用户领域模型**。P4 的 Access Key → JWT 是“免注册 Demo 访问控制”，
   不是多用户账号系统；账号、云同步仍不在 9 周范围内。
4. **Eino 先工具化，再编排**。普通对话继续使用 ADK `ChatModelAgent` + Tools；
   只有当“三路意图路由 + Agentic RAG 循环”成为真实需求时，才引入 `compose.Graph`。
   Graph 只承载顶层分支和循环，不把每个检索步骤拆成微节点。
5. **知识库有唯一 owner**：独立 Python 仓库拥有 `docs` / `sections` / `chunks` 的 schema、
   迁移和写入；Go 在线服务只读。二者使用同一 PostgreSQL 实例中的 `kb` 与 `app` schema，
   避免 2C 服务器再维护一套数据库。
6. **SQLite 与 PostgreSQL 分工明确**：SQLite 继续服务本地轻量开发和无需 RAG 的单元测试；
   RAG 集成测试、离线入库和远程 Demo 一律使用 PostgreSQL。不要用 SQLite mock 假测
   `vector`、`tsvector` 或 JSONB 查询。`internal/data` 的 repo 实现后续切换到 PostgreSQL：
   只改 data 层实现、迁移与配置，`biz` 的 Repo 接口与 DO 不动；repo 行为用 driver
   无关的契约测试锁定，SQLite 先行、PG 复用同一套用例。
7. **契约先于实现**：`BAAI/bge-m3`、向量维度、归一化方式、距离算子、chunker 版本、
   元数据词表和 `kb_version` 必须由 Python 写入端和 Go 查询端共同验证。
8. **不造指标**：Recall@5、MRR、Faithfulness 必须来自固定版本黄金集和可复现实验；
   没有提升就如实记录并分析，不写“预计提升”。
9. **证据边界与内容合规**：专业问答只基于检索到的证据回答，伤病内容明确非医疗诊断；
   50–100 篇资料注意版权，公开仓库只放代码、来源清单和可公开片段，不直接提交受限全文。
10. **数据兼容与生成文件**：新增列优先可空/带默认值；schema 变更与生成代码同提交；
    提交使用 Conventional Commits。

## 2. 关键决策表

| 决策 | 9 周主线采用方案 | 约束 |
| --- | --- | --- |
| 知识库仓库 | 独立 Python 仓库 `jade-kb` | 默认 `Docling + HybridChunker + psycopg3`；只有流程明显复杂化才评估 CocoIndex |
| 在线存储 | 本地 SQLite；RAG/部署 PostgreSQL + pgvector | Python 管 `kb` schema，Go 只读 KB，写入仍走 `app` schema |
| Embedding | `BAAI/bge-m3`，1024 维，L2 归一化，cosine | 写入端和在线查询端固定同一模型版本、provider 与预处理 |
| 关键词检索 | PostgreSQL `tsvector` + GIN | 中文查询不能只依赖默认 parser；入库生成分词后的 `search_text` |
| 元数据过滤 | `metadata JSONB` + GIN | 统一词表：部位、器械、伤病、禁忌、内容类型 |
| 版本切换 | `kb_versions` 控制表 + 内容表 `kb_version` | 已发布版本不可变；在线只查询 active/canary 版本，可回滚 |
| Reranker | 硅基流动 BGE-Reranker | 失败时降级到 RRF Top-K，并在 trace/debug 中标记 |
| 在线模型 | DeepSeek Chat + Eino | mock 路径必须覆盖路由、工具错误和降级 |
| 部署 | Docker Compose：Go + PostgreSQL(pgvector) + Nginx | 2C2G 可起步，2C4G 推荐；线上不本地加载 BGE 模型 |
| 鉴权 | Access Key 换短期 JWT | 免注册、可吊销、预置 Demo Key；不做账号体系 |

## 3. 路线总览

### 3.1 9 周交付主线

| 阶段 | 周期 | 目标 | 核心交付 | 退出标准 |
| --- | --- | --- | --- | --- |
| P1 数据契约与离线 RAG | 第 1–2 周 | 把高质量知识稳定写入 pgvector | 独立 Python 仓库、四张 KB 表、Docling 入库、50–100 篇资料、30–50 条黄金集 | 同一版本可重复幂等入库；向量/全文/JSONB 查询有契约测试 |
| P2 Go 在线 Agent 闭环 | 第 3–5 周 | 跑通有据可依的 SSE 对话 | Eino 三路路由、混合检索 + RRF + Rerank、`read_full_section`、引用与工具护栏 | 三路分流可测；答案带可解析引用；工具超时/重试/迭代上限可测 |
| P3 可观测性与评测 | 第 6–7 周 | 用数据证明优化有效 | OTel/Langfuse Tracing、TTFT/Token 记录、Python 对照实验 | 一条命令产出 Recall@5、MRR、Faithfulness 对比报告 |
| P4 安全与远程分发 | 第 8–9 周 | 扫码即可体验且成本可控 | Access Key/JWT、双层限流、预算硬上限、Compose、引用 UI/Debug 面板、APK 二维码 | 全新机器可 Compose 启动；APK 可下载；公网无裸奔接口与密钥 |

### 3.2 原 M0–M7 产品路线如何并入

| 原里程碑 | 在新路线中的位置 | 处理方式 |
| --- | --- | --- |
| M0 基线验收 | 第 1 周前置/并行 | 先补 `make verify`、SSE 取消与 DeepSeek 冒烟，防止后续重构失去安全网 |
| M1 动作库 | 9 周后 | Demo 先用现有 `workout_logs`，不阻塞 RAG 主线；之后补动作 ID 与计划校验 |
| M2 训练会话 | 9 周后 | 9 周内个人数据工具直接查询现有日志；会话模型下一阶段补 |
| M3 确定性进展 | 9 周后 | P2 只落“确定性营养/热量计算”工具切片；完整进展聚合后置 |
| M4a 只读工具 | 并入 P2 | 9 周内实现个人数据查询、计算和 RAG 检索工具；更丰富训练工具随 M2/M3 补 |
| M4b 受控写入 | 9 周后 | `pending_actions` 与确认写入不阻塞公开 Demo；安全规则继续有效 |
| M5 计划可控 | 9 周后 | 计划历史、编辑、激活与对话改计划后置 |
| M6 身体与数据所有权 | P4 只并入远程保护 | 鉴权/限流/备份基础随 P4 完成；体重趋势、导出导入后置 |
| M7 按需扩展 | 9 周后 | 仅按真实使用触发，不在 Demo 阶段铺开 |

### 3.3 9 周内明确不做

- 不做注册、多用户隔离、云同步和多端冲突合并。
- 不在 2C2G/4G 服务器上部署本地 BGE-M3 或 Reranker 推理服务。
- 不同时完成 M1–M5 的全部产品能力；Demo 依赖现有四张表即可运行。
- 不把自研知识库做成通用文档平台；先服务健身/康复问答和可评测闭环。
- 不公开转载受限全文，不把真实凭证写进 `configs/config.yaml`。

## 4. P1：数据契约与离线 RAG 流水线（第 1–2 周）

### 4.1 PostgreSQL 唯一数据契约

使用同一 PostgreSQL 实例，建议分 `kb` 与 `app` 两个 schema。`kb` schema 由 Python 仓库
独占迁移和写入，Go 只通过 data 层读取；Go 的 `biz` 不出现 pgvector 行类型或 SQL。

核心表：

- **`kb_versions`**：`version`（PK）、`status`（`building|active|canary|retired`）、
  `embedding_model`、`embedding_revision`、`chunker_version`、`created_at`、`activated_at`。
- **`docs`**：`id`（PK）、`source_key`、`title`、`publisher`、`source_url`、`source_type`、
  `language`、`metadata JSONB`、`content_hash`、`kb_version`、时间戳。
- **`sections`**：`id`（PK）、`doc_id`（FK）、`parent_id`（FK）、`ordinal`、`level`、
  `section_path`、`title`、`content`、`content_hash`、`kb_version`、时间戳。
- **`chunks`**：`id`（PK）、`doc_id`（FK）、`section_id`（FK）、`ordinal`、`content`、
  `search_text`、`tsv tsvector`、`embedding vector(1024) NOT NULL`、`metadata JSONB`、
  `content_hash`、`kb_version`、时间戳。

`metadata JSONB` 使用受控词表，至少包含：

```json
{
  "body_parts": ["shoulder"],
  "equipment": ["barbell", "bench"],
  "injury_tags": ["shoulder_impingement"],
  "contraindications": ["acute_pain"],
  "content_type": "guideline|exercise|rehab",
  "difficulty": "beginner|intermediate|advanced",
  "language": "zh|en"
}
```

约束与索引：

- 向量：`embedding vector(1024)`，HNSW + `vector_cosine_ops`；Python 入库和 Go 查询都做
  L2 归一化，统一使用 cosine 距离 `<=>`。
- 全文：`tsv` 使用 GIN 索引。中文场景由离线端生成分词后的 `search_text`，再用
  `to_tsvector('simple', search_text)` 生成 `tsv`；`zhparser`/`pg_jieba` 仅作为可选增强。
- 元数据：`metadata` 建 GIN 索引，使用 `@>` 做部位/器械/伤病禁忌预过滤。
- 关联与版本：`(kb_version, source_key)` 唯一；`(kb_version, doc_id)`、`(section_id, ordinal)`、
  `(doc_id, ordinal)` 建 B-tree；子表通过外键级联。
- 幂等与增量：`content_hash` 按层计算 SHA-256。同一 `kb_version` 重跑时，hash 不变则跳过；
  文档内容变化则在事务内替换该文档的 sections/chunks/embedding，不重复插入。
- 灰度与回滚：活跃版本发布后不可变；新规则/模型/语料发布为新 `kb_version`。Go 只查询
  当前 active 版本，支持按比例或请求头灰度到 canary；回滚只切版本指针，不重写旧数据。

### 4.2 独立 Python 离线仓库

仓库名暂定 `jade-kb`，与 Jade Go 仓库分离。建议结构：

```text
jade-kb/
  schema/                 # SQL migrations，唯一拥有 kb schema
  src/jade_kb/ingest/     # 来源清单、Docling、HybridChunker、标签、embedding
  src/jade_kb/db/         # psycopg3 repo
  golden/                 # 黄金测试集 JSONL
  eval/                   # 检索与 Faithfulness 实验
  tests/                  # 契约、分块、幂等、中文检索测试
  docs/                   # 来源清单、元数据词表、运行说明
```

技术选型与流水线：

1. 默认 `Python + Docling + HybridChunker + psycopg3 + Pydantic`。CocoIndex 只在需要
   复杂增量数据流编排时再评估，不一开始增加框架复杂度。
2. 维护来源 manifest：标题、机构/作者、年份、URL/文件、版权状态、source_key。
3. Docling 解析 PDF/HTML/Markdown；HybridChunker 保留标题层级、章节路径与表格边界，
   表格以 Markdown/HTML 形式保存在对应章节/切片，不把表格行随意拆散。
4. 规则 + 受控词表打标；可让模型辅助建议标签，但必须经过 schema 校验和抽检后写入。
5. Embedding 使用 `BAAI/bge-m3` 1024 维。离线批量调用硅基流动或固定版本本地模型均可，
   但必须在 `kb_versions` 记录 provider、模型 revision、归一化和 chunker 版本。
6. 入库按文档事务执行，支持断点续跑、限速/重试、失败清单和 dry-run；重复执行幂等。

首批资料范围：50–100 篇精选 NSCA/ACSM 指南、权威动作规范、康复手册/机构科普；
覆盖力量训练、器械、常见伤病与禁忌、动作替代和回归训练。每篇都须有来源与版权记录。

验收：

- 空库执行迁移后，四张 KB 表及索引、约束完整；重复迁移无副作用。
- 同一资料连续导入两次，`docs/sections/chunks` 行数不增长，内容 hash 一致。
- 修改一篇文档后重跑，只替换该文档对应树，其他文档不变。
- 任取一个中文口语查询，向量、全文、JSONB 预过滤都能在 `kb_version` 范围内返回结果。
- 所有 chunk embedding 非空且维度严格为 1024。

### 4.3 黄金测试集（Golden Dataset）

在 `golden/` 用 JSONL 维护 30–50 条常见口语化提问，字段固定：

```json
{
  "id": "q001",
  "question": "推胸肩膀前面咔咔响怎么办",
  "expected_chunk_ids": ["chunk_..."],
  "reference_answer": "……",
  "tags": ["shoulder", "injury", "bench_press"],
  "difficulty": "easy|medium|hard"
}
```

覆盖要求：

- 口语表达、同义表达、中英混合术语、器械约束、伤病禁忌、表格/指南型问题、多跳问题。
- `expected_chunk_ids` 必须指向当前冻结 `kb_version` 中真实存在的 ID，并人工复核相关性。
- 至少留出约 1/3 作为 held-out test，不用它反复调参；训练/调参只使用其余部分。
- 数据版本与 `kb_version` 绑定，修改问题或标准 ID 时记录变更原因。

验收：30–50 条全部可解析；不存在悬空 chunk ID；至少一条能暴露纯向量检索的短板，
为 P3 的对照实验提供真实差异。

## 5. P2：Go 在线 Agent 核心闭环（第 3–5 周）

### 5.1 Eino 三路状态图

在 `internal/biz` 用 Eino `compose.Graph` 编排顶层分支，节点保持粗粒度：

1. **输入校验/归一化** → 2. **意图路由**：
   - `chitchat`：日常闲聊/鼓励，直连 LLM，不检索、不调工具，低延迟。
   - `personal_data`：个人档案、训练历史、热量/蛋白质计算，走 Tool Calling。
   - `fitness_knowledge`：专业健身/伤病咨询，走 Agentic RAG 循环。
   - 低置信度或混合意图默认偏向 RAG，或按“先数据、后知识”组合；路由结果写入 trace。
3. 各分支使用 ADK `ChatModelAgent` 或确定性 usecase；最后统一进入
   `finalize` 节点做引用校验、SSE 输出和持久化。

个人数据分支第一版工具：

- `get_user_profile`
- `get_recent_workout_logs`（9 周内查询现有 `workout_logs`）
- `calculate_nutrition`（由服务端按明确公式和目标计算热量/蛋白质，不由模型心算）

模型不得生成任意 SQL；工具只能接收白名单参数并调用 biz/data 方法。

### 5.2 混合检索 + RRF + Rerank

一次知识问答的检索链路：

1. 轻量 Query 改写：保留用户原问题，生成用于检索的关键词/标准化表达；改写结果写入 Debug。
2. 从显式条件构造 JSONB 预过滤（部位、器械、伤病、禁忌）；信息不足时不用过窄过滤。
3. 在同一个 `kb_version` 内并行取：
   - pgvector cosine Top 20–30；
   - `tsvector` Top 20–30；
   - 满足 JSONB 过滤条件的结果。
4. 按 chunk 去重后用 RRF（初始 `k=60`，权重可配置）融合，再做来源多样性裁剪，
   避免同一文档挤满候选。
5. 调硅基流动 BGE-Reranker 对 RRF Top 20 重排，取 Top 3–5 作为上下文。
6. 上下文包必须带：`chunk_id`、`section_id`、`doc_id`、标题、章节路径、来源编号和分数。
7. 降级：Reranker 超时/失败 → 使用 RRF Top-K；向量查询失败 → 退到全文检索；
   全部失败 → 明说“证据不足”，不编造引用。

Go 分层：`biz.KBRepo` 声明检索契约，`internal/data` 实现 SQL、pgvector、tsvector 和
RRF 查询；`biz` 负责业务编排和降级，`service` 只做 DTO/SSE 转换。

### 5.3 按需读全文：`read_full_section`

当 Top-K 切片缺少前提、表格被截断、多个片段互相冲突，或问题要求完整步骤时，Agent 可调用
`read_full_section`：

- 推荐入参为 `{section_id, doc_id?}`：`section_id` 是主键，`doc_id` 用于校验归属；
  若外部命名保留 `read_full_section(doc_id)`，其语义也必须落到具体 section，不能默认整篇灌入。
- 返回完整章节、标题、来源和章节路径；按 token 预算截断并标明截断位置。
- 每次请求最多调用 1–2 次，读过的 section 在请求内缓存；不允许无界翻页。
- 只读取当前 active/canary `kb_version`，与初次检索版本一致。

### 5.4 工具护栏与 SSE 引用契约

- **入参校验**：工具参数使用带 JSON Schema/tag 的 Go struct，校验必填、类型、长度、枚举；
  未知字段或越界参数直接返回可读错误。
- **超时与重试**：检索、Rerank、个人数据查询、read_full_section 各自有超时；只对幂等的
  网络错误重试一次，重试耗尽后走降级。
- **最大迭代**：Agentic RAG 默认最多 5–6 轮工具调用；达到上限或时间/Token 预算后，
  必须基于已有证据收敛答案，不能无限循环。
- **引用约束**：答案只允许引用本轮检索结果中的编号；最终发送前校验 `[n]` 都在引用表中。
- **安全提示**：伤病问答标注非医疗诊断；红旗症状建议线下就医，不提供危险训练指令。
- **SSE 事件**：流中 `delta` 携带正文和 `[1][2]` 标记；`citations` 帧携带
  `index`、`chunk_id`、`section_id`、`doc_id`、标题、来源标题/URL；`final` 固定本轮引用，
  `error` 表示失败并允许前端恢复。引用编号在一次回答内稳定且去重。

### 5.5 验收

- 三类问题分别命中正确路由；mock 和真实 DeepSeek 均可复现。
- 专业问题返回 Top 3–5 证据与可解析引用，不能引用未检索到的编号。
- 构造 Reranker 超时、向量查询失败、非法工具参数、循环调用四类测试，均能降级/收敛。
- `read_full_section` 能补足一个切片缺失的表格前提，且受版本和 token 上限约束。
- 全部改动遵守 `service → biz → data` 分层，`go test ./...` 通过。

## 6. P3：可观测性、离线评测与对比数据（第 6–7 周）

### 6.1 Tracing 与运行指标

采用 OpenTelemetry 作为 trace 标准，Langfuse 作为 LLM 可观测后端/查看面板
（若接入成本过高，至少保留 OTel exporter，不能让业务代码绑定单一厂商）。

建议 Span：

- `chat.request`、`intent.route`、`llm.generate`
- `tool.get_user_profile`、`tool.get_recent_workout_logs`、`tool.calculate_nutrition`
- `retrieval.vector`、`retrieval.fts`、`retrieval.rrf`、`rerank`、`tool.read_full_section`

记录属性：`trace_id`、`session_id`（脱敏）、`kb_version`、模型名、输入/输出 Token、
TTFT、总耗时、Top-K、Rerank 变化、是否降级、错误类型。默认不记录完整敏感对话和 API Key；
内容采样必须显式开启。

需要能回答：TTFT p50/p95、工具失败率、Rerank 降级率、每轮 Token/成本、每日配额消耗。

### 6.2 黄金集对照实验

在 `jade-kb/eval/` 跑两轮固定对照，输入同一个黄金集和冻结 `kb_version`：

1. **基线**：纯向量检索 Top-5。
2. **优化后**：Query 改写 + 混合检索（向量 + tsvector + JSONB）+ RRF + Rerank Top-5。
3. 可选消融：混合检索不 Rerank、Rerank 不 Query 改写，用于解释收益来自哪里。

指标定义：

- **Recall@5**：Top-5 命中标准相关 chunk 的比例，按黄金集求平均。
- **MRR**：第一个相关 chunk 排名倒数的平均值。
- **Faithfulness**：答案中的事实性陈述被引用证据支持的比例；固定 judge 模型、版本和 rubric，
  并抽检人工复核，不能只给一个没有口径的模型自评分。

实验报告必须绑定 `kb_version`、黄金集版本、commit、模型、Rerank 配置和运行时间，输出
Markdown/JSON 结果。只把真实跑出的提升数字写进 README 和简历；若结果不好，先分析失败样本。

验收：一条命令可重跑实验；能复现两轮结果；报告里能解释优化前后每个指标的差值。

## 7. P4：安全鉴权、低成本部署与 APK 分发（第 8–9 周）

### 7.1 Kratos 鉴权与双层限流

- **Access Key → 短期 JWT**：Kratos 中间件校验 Access Key（只保存哈希，支持吊销/轮换），
  换取 15–30 分钟 TTL 的 JWT；JWT 带 scope、过期时间和 demo 标识，免注册。
- **预置 Demo Key**：对应演示用户和“左肩弹响”伤病史、个人档案及训练记录；Key 可单独限流，
  演示数据和真实数据隔离。
- **第一层：IP 令牌桶**：单实例先放内存，按 IP 限制突发与每分钟速率；应用重启后的重置可接受，
  但必须记录并可配置。
- **第二层：全局每日配额**：用 PostgreSQL 原子计数/事务扣减，重启不丢；超限统一返回 429，
  不继续调用模型。可再加每 Demo Key 每日上限。
- **输入和调用上限**：服务端截断问题长度（例如按字符/Tokens 配置上限）、限制消息上下文和
  工具轮次，防止刷 Token。
- **预算硬上限**：模型平台后台设置月度消费封顶；应用层同时设置每日 Token/估算成本预算，
  达限时 fail closed。两层都要有，不能只靠后台告警。
- **传输保护**：Nginx 终止 HTTPS，CORS 白名单，Go/PostgreSQL 不对公网暴露；密钥只放环境变量。

### 7.2 单机 Docker Compose 部署

一台 2 核 2G 可起步，建议 2 核 4G。Docker Compose 只跑：

- Go 服务
- PostgreSQL + pgvector（持久化卷、健康检查、低内存参数）
- Nginx（TLS、反代、静态 APK/下载入口）

线上 Embedding、Rerank 和 Chat 全部走外部 API，不在服务器本地加载 BGE 模型。
Python 知识库仓库负责在发布前执行 `kb` schema 迁移和版本切换；生产关闭 `auto_migrate`，
应用迁移显式执行。提供 `.env.example`、启动脚本、健康检查和最小备份步骤。

验收：全新目录按 README 可启动；只通过 Nginx 暴露 80/443；重启后数据与配额计数仍在；
无真实密钥入库、无明文 HTTP、无裸奔 Postgres。

### 7.3 前端体验与分发

- **可折叠引用卡片**：回答中的 `[1][2]` 可点击定位；卡片展开显示标题、来源、章节路径和
  命中片段，收起后不打扰阅读。
- **开发者 Debug 面板**：仅在 Demo/Debug 权限下显示改写后的 Query、向量/全文候选、
  RRF 分数、Rerank 排名变化、`kb_version`、降级原因；不显示系统提示词和密钥。
- **Demo 故事线**：预置左肩弹响/训练记录，让面试官能问“推胸肩膀前面咔咔响怎么办”
  并看到检索—重排—引用—按需读全文的完整链路。
- **APK 分发**：Capacitor 构建正式 APK，关闭 cleartext，指向 HTTPS API；发布到服务器直链
  或 GitHub Releases，并在 README/简历放二维码与体验 Key。

验收：扫码安装后能换取 JWT 并完成一次带引用的 SSE 对话；引用卡片和 Debug 面板工作；
公开仓库不泄露 Demo Provider Key。

## 8. 原产品能力里程碑（9 周主线之后或按余力并行）

以下保留原 M0–M7 的产品设计，不与 9 周交付线冲突。除已并入 P2/P4 的切片外，其余在主线
稳定后按优先级推进。

### M0 基线验收（前置/第 1 周）

目标：给当前最小原型加安全网，保证后续重构可快速验证。

- `Makefile` 增加 `verify`，串联 `go test ./...`、关键构建和前端构建。
- 补 service 测试：SSE 的 delta/final/error 帧、DTO ↔ DO 转换、非法输入。
- 补 biz/usecase 测试：用 fake repo 覆盖档案 → 生成计划 → 记一条训练 → 对话 → 再生成计划，
  不把业务用例测试绑在 SQLite 上。
- 补 repo 契约测试骨架：同一套 CRUD/分页/过滤/排序/错误映射用例按 driver 参数化，
  先在 SQLite 上跑；data 层之后切 PostgreSQL 时同一套用例直接复用。
- 守住 storage 边界：`biz` 只依赖 `Repo` 接口与 DO，`ent` 类型与 SQL 只出现在
  `internal/data`；避免 SQLite 专有语法（upsert、序列、时间/布尔存取差异），为切 PG 留缝。
- `ChatView` 加 `AbortController`；断流或缺少 `done` 时回滚乐观消息并重载历史。
- 跑一次真实 DeepSeek 对话/计划生成冒烟并写入 README 验证清单。

验收：`make verify` 通过；mock 闭环可走通；真实模型冒烟通过；错误不留下假 assistant 消息；
repo 契约测试在 SQLite 上通过且用例不依赖具体 driver。

### M1 动作库与计划校验

- 新增 `exercises`：`id`、`name` 唯一、`muscle_group`、`equipment`、`instructions`、
  `is_custom`、时间戳；启动时幂等写入 30–50 个种子动作。
- 计划动作带 `exercise_id`，保留名称快照；训练日志增加可空 `exercise_id` 兼容旧数据。
- 动作查询/创建 API；计划生成按器械过滤动作目录并由服务端校验 ID。
- 同步更新核心表测试；不做动作图片/视频、肌群图和完整 CRUD。

### M2 训练会话闭环

- 新增 `workout_sessions`；`workout_logs` 增加 `session_id`、`exercise_id`、`sets`、`rpe`。
- 从计划某天开始训练，记录实际组次/重量，支持完成与恢复未结束会话。
- 记录页拆“本次训练”和“历史训练”；Agent 上下文改为最近 session 摘要。
- 明确不做逐组计时/休息计时器、训练中视频、离线队列。

### M3 确定性进展

- 新增进展 API：完成次数 vs 目标、连续训练、训练容量、动作最佳组/趋势、计划完成率。
- 计算放 `biz` 纯函数/calculator，data 只做聚合查询；UI 与 Agent 共用同一结果。
- 不做体重趋势（M6）、饮食/热量全量记录或未注明公式的 1RM 估算。

### M4b 受控写入（M4a 已并入 P2）

- 新增 `pending_actions`（`id`、`session_id`、`action_type`、`payload_json`、`status`、
  `created_at`、`expires_at`）。
- 工具只创建 pending action；前端确认后调用普通 REST 接口，复用同一校验。
- 第一批：`create_workout_log`、`update_workout_log`；无确认绝不落业务表。

### M5 计划可控与对话改计划

- 计划激活原子事务、计划历史/切换、编辑名称与动作、非法动作/组次校验。
- `propose_plan_update` pending action 展示“原值 → 新值”，确认后才应用。
- 不做复杂拖拽、多套并行计划、周期化模板。

### M6 身体记录与数据所有权

- 新增 `body_entries` 与体重趋势；导出/导入 JSON（带 schema 版本和引用校验）；
  开发重置、生产删除二次确认、SQLite/Postgres 备份说明。
- P4 已完成远程鉴权/限流/HTTPS 基础；这里补完整数据可携带与清理流程。
- 不做云同步、多用户、加密云备份或跨设备冲突合并。

### M7 按需扩展（现在不要做）

| 能力 | 触发条件 |
| --- | --- |
| 饮食/营养全量记录 | 训练闭环稳定且需要长期饮食档案时 |
| 照片/视频/语音 | 文本闭环有真实使用量且具备媒体存储与隐私方案时 |
| Apple Health / Health Connect | 确定移动端平台优先级后 |
| 账号/云同步/多设备 | 确认需要跨设备且鉴权/冲突策略已定后 |
| 后台任务/重试队列 | 出现超一次请求的耗时任务时 |
| 多 Agent/工具注册表/Skill | 工具超过 5 个且出现真实路由/权限需求时 |
| 多模型供应商 | 有明确切换需求时，先抽象 provider 接口 |

## 9. 接下来 4 个具体迭代

| 迭代 | 内容 | 涉及位置 | 完成标准 |
| --- | --- | --- | --- |
| 1 | M0 安全网 + KB 契约落表 | `Makefile`、Go tests、`internal/data`、`jade-kb/schema/` | `make verify` 可用；repo 契约测试骨架通过；KB 四表迁移与契约测试通过 |
| 2 | Python 解析与幂等入库最小闭环 | `jade-kb/ingest/`、`jade-kb/db/`、10 篇样本 | 同一文档重跑不增行；chunk 层级/表格保留；1024 维向量落库 |
| 3 | 50–100 篇语料 + 30–50 条黄金集 | `jade-kb/golden/`、来源 manifest、导入报告 | 语料覆盖与版权记录完整；黄金 ID 无悬空；三种检索可冒烟 |
| 4 | Go 只读 KB repo + 混合检索/RRF/Rerank | `internal/biz`、`internal/data`、`internal/service` | 同一 `kb_version` 内混合召回；Rerank 降级可测；返回结构化引用 |

## 10. 每次迭代前的检查清单

- [ ] 这次改动对应 P1–P4 或哪个 M 里程碑？是否只动必要的纵切？
- [ ] 是否保持分层：`service` 不碰 PO，`biz` 不碰 DTO/PO，`data` 不碰 DTO？
- [ ] KB 读写边界是否清晰：Python 写 `kb`，Go 只读，查询是否始终带 `kb_version`？
- [ ] `embedding` 是否为 1024 维 `BAAI/bge-m3`，归一化与距离算子是否和 Python 一致？
- [ ] 新增/修改 PostgreSQL 表时，是否正确处理 JSONB、GIN/HNSW 索引、幂等与回滚？
- [ ] 中文口语查询是否同时覆盖向量、全文和 JSONB 预过滤，而不是只测英文关键词？
- [ ] 工具参数是否有 JSON Schema、超时/重试、降级和最大迭代限制？
- [ ] SSE 引用是否能解析回真实 chunk，且不会出现未检索到的 `[n]`？
- [ ] 是否记录 trace、工具链、TTFT、Token、`kb_version` 与降级原因？
- [ ] 评测是否使用冻结黄金集和固定配置，指标是否真实可复现？
- [ ] 鉴权/限流/配额/预算是否 fail closed，是否避免泄露 Key 和完整敏感对话？
- [ ] 资料版权、医疗安全提示和 Demo 数据隔离是否检查？
- [ ] mock 模式、真实模型、`go test ./...`、前端构建和 RAG 集成测试是否通过？
