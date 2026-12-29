# Jade 迭代路线（本地闭环 → 有据可依的远程 Demo）

> 状态：2026-12-29 对齐。以 9 周交付线为主线：独立 Python 知识库仓库 `rag-pipline` →
> PostgreSQL + pgvector 数据契约 → Go 在线 RAG Agent → 评测与 Tracing → 安全远程体验。
> 原有 M0–M7 产品能力全部保留，但按“前置 / 并入 9 周主线 / 9 周后补齐”重新排期。
>
> 离线知识库管线 `rag-pipline` 已完成 M0–M6；早期规划名 `jade-kb` 只有一次未提交的
> schema 骨架，视为废弃，不再作为 owner。Go 侧只读 KB 的字段与查询契约见
> [`docs/kb-contract.md`](docs/kb-contract.md)。

## 0. 当前基线

已具备：

- **四张表**：`user_profile`、`training_plans`、`workout_logs`、`chat_messages`
- **闭环 API**：档案、生成/查询计划、训练记录增删查、对话历史、SSE 流式对话
- **AI**：Eino ADK 单个 `ChatModelAgent`（对话） + 独立 `planModel.Generate`（计划生成）；
  DeepSeek 与确定性 mock 双路径
- **前端**：React 19 + Vite + Tailwind + Capacitor，四页：教练 / 计划 / 记录 / 我的
- **测试**：Go 测试覆盖 agent / usecase / service / data repo 契约（SQLite 默认，PG 可选门控）；前端仅构建检查
- **离线知识库（Python `rag-pipline`）**：M0–M6 完成——解析、层级切片、幂等增量、
  批量向量化、单文档事务发布、离线混合检索评测；`active_chunks` 视图可作为 Go 的只读契约
- **离线评测基线**：`fitness-eval-v1` 36 题（Markdown 语料）Recall@5 1.0000 / MRR 0.9861；
  `fitness-real-v1` 36 题（真实指南）Recall@5 0.75 / MRR 0.55、9 个 Bad Case

当前不足：

- 对话 Agent 没有工具，不能读写业务数据，只是“带上下文的问答”
- Go 侧尚未接入知识库：没有 `KBRepo`、混合检索、Rerank、按需读全文和 SSE 引用溯源
- Python 侧黄金集仍是首版、真实语料只有 20 篇 smoke 样本，还没有 50–100 篇精选语料与版权 manifest
- 离线评测只有 Recall@5/MRR，没有 Faithfulness 对照，也没有 CI 回归阈值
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
5. **知识库有唯一 owner**：独立 Python 仓库 `rag-pipline` 拥有 `docs` / `doc_versions` /
   `sections` / `chunks` 的 schema、迁移和写入；Go 在线服务只通过 `active_chunks` 视图读取。
   二者共用同一 PostgreSQL 实例（当前表在默认 schema，`kb`/`app` 物理隔离留到需要时），
   避免 2C 服务器再维护一套数据库；Go 不复制迁移 SQL。
6. **SQLite 与 PostgreSQL 分工明确**：SQLite 继续服务本地轻量开发和无需 RAG 的单元测试；
   RAG 集成测试、离线入库和远程 Demo 一律使用 PostgreSQL。不要用 SQLite mock 假测
   `vector`、`tsvector` 或 JSONB 查询。`internal/data` 的 repo 实现后续切换到 PostgreSQL：
   只改 data 层实现、迁移与配置，`biz` 的 Repo 接口与 DO 不动；repo 行为用 driver
   无关的契约测试锁定，SQLite 先行、PG 复用同一套用例。
7. **契约先于实现**：`BAAI/bge-m3`、1024 维、L2 归一化、cosine `<=>`、切片参数、
   标签词典版本（`fitness-tags-v2`）、`rag_search_tokens` 分词和 `metadata` 字段必须由
   Python 写入端和 Go 查询端共同验证；读取契约固定为 `active_chunks`。
8. **不造指标**：Recall@5、MRR、Faithfulness 必须来自固定版本黄金集和可复现实验；
   没有提升就如实记录并分析，不写“预计提升”。
9. **证据边界与内容合规**：专业问答只基于检索到的证据回答，伤病内容明确非医疗诊断；
   50–100 篇资料注意版权，公开仓库只放代码、来源清单和可公开片段，不直接提交受限全文。
10. **数据兼容与生成文件**：新增列优先可空/带默认值；schema 变更与生成代码同提交；
    提交使用 Conventional Commits。

## 2. 关键决策表

| 决策 | 9 周主线采用方案 | 约束 |
| --- | --- | --- |
| 知识库仓库 | 独立 Python 仓库 `rag-pipline` | PyMuPDF / python-docx / RapidOCR / RapidTable + 自研层级切片 + psycopg3 + Pydantic；早期 `jade-kb` 骨架废弃 |
| 在线存储 | 本地 SQLite；RAG/部署 PostgreSQL + pgvector | Python 写 KB 表（当前默认 schema），Go 只读 `active_chunks` 视图；不复制迁移 SQL |
| Embedding | `BAAI/bge-m3`，1024 维，L2 归一化，cosine | 写入端与 Go 查询端固定同一模型名、维度与向量版本（默认 `v1`），查询向量同样 L2 归一化 |
| 关键词检索 | PostgreSQL `tsvector` + GIN（partial `is_active`） | 生成列 `search_vector = to_tsvector('simple', rag_search_tokens(...))`；查询侧用同一函数拼 OR `tsquery` |
| 元数据过滤 | `chunks.metadata JSONB` + `@>` 预过滤 | 词表 `fitness-tags-v2`（`metadata.tags` 下 6 类）；当前未建 GIN 索引，语料变大后再补 |
| 版本切换 | `docs.active_version_id` + `doc_versions`（`active`/`superseded`） | 单文档版本原子切换、旧版本物理保留；全局 `kb_version` / canary 延后 |
| Reranker | 硅基流动 BGE-Reranker（P2 在线启用） | 离线 M6 首版不启用；在线失败降级 RRF Top-K 并在 trace/debug 标记 |
| 在线模型 | DeepSeek Chat + Eino | mock 路径必须覆盖路由、工具错误和降级 |
| 部署 | Docker Compose：Go + PostgreSQL(pgvector) + Nginx | 2C2G 可起步，2C4G 推荐；线上不本地加载 BGE 模型 |
| 鉴权 | Access Key 换短期 JWT | 免注册、可吊销、预置 Demo Key；不做账号体系 |

## 3. 路线总览

### 3.1 9 周交付主线

| 阶段 | 周期 | 目标 | 核心交付 | 退出标准 |
| --- | --- | --- | --- | --- |
| P1 数据契约与离线 RAG | 第 1–2 周（离线管线已完成，语料待补） | 把高质量知识稳定写入 pgvector | `rag-pipline` M0–M6 + 20 篇 smoke 样本 + 36 题金标；Go 只读契约文档 | 真实语料扩到 50–100 篇并带版权 manifest；金标复核与 CI 阈值；向量/全文/JSONB 契约测试通过 |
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

> 离线侧由独立 Python 仓库 `rag-pipline`（`/Users/xgbt/rag-pipline`）承载，M0–M6 已完成；
> Go 侧读取契约见 [`docs/kb-contract.md`](docs/kb-contract.md)。早期规划的 `jade-kb`
> 只有 schema 骨架、从未产出代码，视为废弃，不再作为 owner。

### 4.1 PostgreSQL 唯一数据契约

Python `rag-pipline` 独占 KB 表的迁移与写入（`migrations/0001~0003`），Go 在线服务只通过
`data` 层读取 `active_chunks` 视图；Go 的 `biz` 不出现 pgvector 行类型或 SQL。当前表建在
默认 schema（尚未拆 `kb`/`app`），`kb` schema 隔离留到部署需要时再做，Go 读取路径不变。

核心对象：

- **`docs`**：`source_uri`（PK，逻辑文档）、`active_version_id`、`doc_hash`、`updated_at`。
- **`doc_versions`**：`(source_uri, version_id)` PK、`base_version_id`、`status`
  （`active|superseded`）、`doc_hash`、`schema_version`、`title`、`normalized_markdown`、
  `parser_info`、`page_mappings`、`metadata`、`created_at`/`superseded_at`；
  `doc_versions_one_active_idx` 保证每个文档只有一个 active 版本，旧版本物理保留。
- **`sections`**：`(source_uri, version_id, section_id)` PK、`parent_section_id`、`level`、
  `order_index`、`title`、`content`、`page_start`/`page_end`、`metadata`。
- **`chunks`**：`(source_uri, version_id, chunk_id)` PK、`section_id`、`chunk_hash`、
  `raw_content`、`context_prefix`、`embedding_text`、`metadata JSONB`、
  `embedding vector(1024)`、`embedding_model`、`embedding_dimension`、`is_active`、
  生成列 `search_vector tsvector`。
- **只读视图 `active_chunks`**：仅暴露 `docs.active_version_id` 对应版本中
  `is_active = true` 的切片，并附带 `document_title`、`section_title`、`section_level`、
  `page_start`/`page_end`、`section_metadata` 等只读字段；Python 评测与 Go 在线检索共用同一视图。
  完整列清单与查询语义见 [`docs/kb-contract.md`](docs/kb-contract.md)。

`chunks.metadata` 实际结构（受控词表 `fitness-tags-v2`）：

```json
{
  "chunk_index": 0,
  "token_count": 123,
  "is_standalone": false,
  "table_split": true,
  "tags": {
    "equipment": ["杠铃"],
    "muscle_groups": ["胸大肌"],
    "contraindications": ["肩关节"],
    "movements": ["卧推"],
    "training_types": ["力量训练"],
    "populations": ["初学者"],
    "dictionary_version": "fitness-tags-v2"
  }
}
```

`chunk_index` / `token_count` / `is_standalone` 恒有；`table_split` 仅在超长表格拆块时出现；
`tags` 下始终有 6 类键 + `dictionary_version`，每类是命中的中文规范词列表（可为空列表）。
标签与 `token_count` 参与 `chunk_hash`，词典版本变化会触发重新向量化。过滤语法是 JSONB 包含：`metadata @> $filter::jsonb`，
例：`{"tags": {"training_types": ["有氧训练"]}}`。

约束与索引：

- 向量：`embedding vector(1024)`，HNSW + `vector_cosine_ops`（`chunks_embedding_hnsw_idx`）；
  Python 入库与 Go 查询都对查询向量做 L2 归一化，统一 cosine 距离 `<=>`。
- 全文：`search_vector` 是存储生成列
  `to_tsvector('simple', rag_search_tokens(coalesce(context_prefix,'') || ' ' || raw_content))`，
  `chunks_active_search_idx` 为 partial GIN（`WHERE is_active`）。中文由 `rag_search_tokens`
  做 CJK 二元切分 + ASCII 小写词元；查询侧对用户问题调用同一函数并用 ` | ` 拼 OR
  `to_tsquery('simple', ...)`，不依赖 `zhparser`/`pg_jieba`。
- 元数据：查询用 `metadata @> $filter::jsonb` 预过滤；`chunks.metadata` 当前**未建 GIN 索引**，
  数据量增大后再补，补索引由 Python 迁移侧负责。
- 关联与版本：子表外键级联；`doc_versions_one_active_idx` 保证每文档单一 active；
  检索永远经 `active_chunks`，不直接拼 `docs`/`chunks`。
- 幂等与增量：`doc_hash` 覆盖正文 + 解析器身份 + 切片参数 + schema 版本；`chunk_hash`
  覆盖 `embedding_text` + metadata + Embedding 身份；`chunk_id` 为内容寻址
  （`chk-<16 hex>`）且与向量配置解耦；`section_id` 为 `sec-<12 hex>`；`version_id` 由来源、
  `doc_hash`、基线版本与切片集合确定性生成（`ver-<sha256>`）。重复发布同内容为 no-op；
  文档变化时只对 `pending_embed` 切片调用 Embedding，未变化切片复制到新版本，淘汰切片不再
  进入 `active_chunks`。
- 版本与回滚：发布在单事务内完成（`pg_advisory_xact_lock` + `docs` 行锁 → 写新版本 →
  复制未变化切片 → 停用旧切片 → 切 `docs.active_version_id`），任一步失败整体回滚。
  已发布版本不可变（同 `version_id` 重放内容不同即 `VersionConflictError`）；旧版本
  `superseded` 保留。**全局 `kb_version` / canary / 比例灰度延后**，当前只支持单文档版本
  指针；在线 trace 记录引用切片的 `version_id`，而不是全局 `kb_version`。

### 4.2 独立 Python 离线仓库 `rag-pipline`

与 Jade Go 仓库分离，是 KB 的唯一 owner。当前结构（实际实现）：

```text
rag-pipline/
  src/rag_pipeline/
    schema.py / fingerprints.py / domain.py / errors.py / config.py   # M0 契约、指纹、领域策略
    parsers/            # M1：loading、routing、markdown、docx、pdf(+probe/support)、ocr/ocr_layout
    chunkers/           # M2：sections、splitting、chunker、tags、tokens、data/fitness-tags.json
    application/        # M3–M5 用例编排：ingestion.py；M6 evaluation.py
    clients/            # M4：硅基流动 OpenAI 兼容 /v1/embeddings 客户端
    repository/         # M5：psycopg3 PostgreSQL/pgvector 仓储
    eval/               # M6：数据集/报告 I/O；runtime.py、cli.py 为装配与 Typer 入口
  migrations/           # 0001 表与索引、0002 active_chunks 视图、0003 CJK 全文
  eval/                 # golden.jsonl、golden.rag_sources.jsonl、diverse/、report*.json
  tests/                # 离线单测（220 passed / 4 skipped）+ 可选 PG 集成测试
  docs/ARCHITECTURE.md  # 架构事实来源
  ROADMAP.md            # M0–M6 里程碑、决策、风险
```

技术选型与流水线（已实现）：

1. Python 3.12 + Pydantic v2 + Typer + psycopg3（`postgres` extra）；解析用 PyMuPDF 与
   python-docx；OCR/表格还原（RapidOCR / RapidTable）与精确 tokenizer 为懒加载 extra；
   不使用 Docling，也不引入 CocoIndex。
2. 解析路由按扩展名（未知才回退 media type）；PDF 前 12 页探针决定 native/OCR，双栏阅读
   顺序恢复、折行合并、字号识别标题；复杂表格还原为 Markdown 管道表（跨页拼接、重复表头
   去重、合并单元格锚点展开）；所有近似行为写入 `warnings`。
3. 自研层级切片：ATX 标题建章节树；默认 500 Token 上限、块内 15% 重叠；表格整表保护，
   超长表按行拆并重复表头；切片带 `[文档 > H1 > H2]` 上下文前缀；`fitness-tags-v2`
   词典抽取 6 类标签（外置 JSON，版本变化通过 `chunk_hash` 触发重算）。
4. Embedding 默认硅基流动 `BAAI/bge-m3`（1024 维）：批大小 32、并发 3、最多 3 次重试
   （仅 429/5xx/网络错误按指数退避 + 抖动）；响应校验模型、数量、index、维度与有限数值，
   落库前 L2 归一化；失败写死信 JSONL（不含原文与密钥）且整篇不发布。
5. 发布按文档单事务（`docs/doc_versions/sections/chunks` + `active_chunks`），支持
   `--dry-run`、`--embed`、`--publish` 与幂等重放；`RerankClient` 契约保留，M6 首版不启用。
6. 离线评测 `rag-pipeline eval`：同一 Embedding 配置 + `active_chunks` 视图做向量（cosine
   Top 20）与关键词（`rag_search_tokens` OR tsquery Top 20）两路召回，RRF（k=60）融合取
   Top 5；输出 Recall@K、MRR、平均/p95 耗时、分组指标与 Bad Case，支持 `--min-recall` /
   `--min-mrr` / `--baseline` 门禁。

已验收（以 `rag-pipline` README / ROADMAP / 报告为准）：

- `uv run pytest` 220 passed / 4 skipped（离线）；`ruff check` 通过；PG 集成测试在
  `RAG_TEST_DATABASE_URL` 下覆盖迁移、HNSW、并发发布串行化、幂等、淘汰、冲突拒绝与回滚。
- `rag_sources/` 20 篇样本（md/txt/pdf/docx 四格式）真实入库：20 docs、82 active chunks，
  全部 `BAAI/bge-m3` 1024 维；重复导入 0 新增、0 次 Embedding，修改文档只重算变化切片。
- 评测基线：`eval/golden.jsonl` 36 题（4 篇 Markdown 语料）Recall@5 = 1.0000、
  MRR = 0.9861；`eval/golden.rag_sources.jsonl` 36 题（真实指南）Recall@5 = 0.75、
  MRR = 0.55、9 个 Bad Case（`eval/report.rag_sources.json` 快照）。

P1 仍缺（下一迭代）：

- 真实语料扩到 **50–100 篇**并补来源/版权 manifest（当前 `rag_sources/manifest.json` 只有
  20 篇 smoke 样本的标题/格式/校验和，没有版权与 URL 字段；KB 表也还没有 `publisher` /
  `source_url` / `language` 字段）。
- 首版黄金集复核（真实指南 9 个 Bad Case 的归因：金标标注 vs 切片粒度 vs RRF 权重），
  划出 held-out 1/3，并把当前基线固化为 CI 门禁阈值。
- 是否需要全局 `kb_version` / canary：若 Demo 需要整库原子切换再补；否则维持单文档版本，
  在在线 trace 记录各引用切片的 `version_id`。

### 4.3 黄金测试集（Golden Dataset）

在 `rag-pipline/eval/` 用 JSONL 维护，一行一个 `GoldenCase`（schema `0.1.0`）：

```json
{
  "schema_version": "0.1.0",
  "case_id": "squat-knee-001",
  "question": "深蹲时膝盖应该朝哪里？",
  "expected_chunk_ids": ["chk-..."],
  "expected_section_ids": ["sec-..."],
  "metadata_filters": {"tags": {"training_types": ["力量训练"]}},
  "dataset_version": "fitness-eval-v1",
  "tags": ["力量训练"],
  "question_type": "动作规范",
  "notes": ""
}
```

- `expected_chunk_ids` / `expected_section_ids` 至少填一组，`metadata_filters` 可选；
  命中任一期望 chunk 或 section 即覆盖该期望键。
- 检索指标：`Recall@K = 覆盖键数 / 期望键总数`；`MRR = 首个相关命中排名倒数`，用例内无
  命中记 0；报告记录数据集版本、代码版本、切片参数、Embedding 与解析器版本。
- 黄金 ID 由当前解析器 + 默认切片参数（500 Token / 15% 重叠）+ 标签词典确定性生成，
  修改解析器/切片参数/词典后须重新发布语料并更新金标（单测会复算校验 ID 不悬空）。
- 当前三套数据：`eval/golden.jsonl`（36 题，`fitness-eval-v1`，自带 Markdown 语料）、
  `eval/golden.rag_sources.jsonl`（36 题，`fitness-real-v1`，依赖仓库外真实指南，干净检出
  不可直接复跑）、`eval/diverse/golden.jsonl`（41 题，11 份多格式语料）。
- 覆盖要求（首版尚未全部达标）：口语/同义/中英混合术语、器械约束、伤病禁忌、表格/指南型、
  多跳问题；留约 1/3 作为 held-out 不参与调参；数据集内容变更写入 `notes`。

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
3. 只查 `active_chunks`（当前生效版本），并行取两路各 Top 20（`candidate_limit`）：
   - pgvector cosine（`1 - (embedding <=> $query)`，查询向量 L2 归一化）；
   - `search_vector` 全文（`rag_search_tokens` 切词 + OR `tsquery`，`ts_rank` 排序）；
   - 两路都带 `metadata @> $filter::jsonb` 预过滤（`metadata_filters` 为空时传 `{}`）。
4. 按 `(source_uri, chunk_id)` 去重后用 RRF（初始 `k=60`，与 Python
   `reciprocal_rank_fusion` 同分值、同确定性排序：`-fused_score`、`vector_rank`、
   `keyword_rank`、`source_uri`、`chunk_id`）融合，再做来源多样性裁剪，避免同一文档挤满候选。
5. 调硅基流动 BGE-Reranker 对 RRF Top 20 重排，取 Top 3–5 作为上下文（离线 M6 首版未
   启用重排，在线由 P2 接入）。
6. 上下文包必须带：`chunk_id`、`section_id`、`source_uri`、`version_id`、`document_title`、
   `section_title`、`section_level`、`page_start`/`page_end`、`context_prefix`、`raw_content`
   和分数（均来自 `active_chunks` 只读列）。
7. 降级：Reranker 超时/失败 → 使用 RRF Top-K；向量查询失败 → 退到 `search_vector` 全文检索；
   全部失败 → 明说“证据不足”，不编造引用。

Go 分层：`biz.KBRepo` 声明检索契约，`internal/data` 用 pgx 实现与
`rag_pipeline.repository.postgres` 等价的 `VectorSearch` / `KeywordSearch` SQL；
`biz` 负责 RRF、业务编排和降级，`service` 只做 DTO/SSE 转换。

### 5.3 按需读全文：`read_full_section`

当 Top-K 切片缺少前提、表格被截断、多个片段互相冲突，或问题要求完整步骤时，Agent 可调用
`read_full_section`：

- 推荐入参为 `{section_id, source_uri?}`：`section_id` 是 `sections` 主键的一部分，
  `source_uri` 用于校验归属；若外部命名保留 `read_full_section(source_uri)`，其语义也必须
  落到具体 section，不能默认整篇灌入。
- 返回完整章节（`sections.content`，不在 `active_chunks` 视图里，需 join `docs.active_version_id`
  + `doc_versions.status='active'` 读取当前生效版本）、标题、来源和章节路径；按 token 预算
  截断并标明截断位置。
- 每次请求最多调用 1–2 次，读过的 section 在请求内缓存；不允许无界翻页。
- 只读取当前生效版本，且与初次检索命中的 `(source_uri, version_id)` 一致，不跨版本读。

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
  `index`、`chunk_id`、`section_id`、`source_uri`、`version_id`、`document_title`、
  `section_title`、`page_start`/`page_end`（当前 KB schema 没有 `source_url`/`publisher`，
  引用卡片先用 `source_uri` + 标题；需要 URL 时由 Python 迁移补字段）；`final` 固定本轮引用，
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

记录属性：`trace_id`、`session_id`（脱敏）、引用切片的 `version_id` 列表、Embedding 模型与
向量版本、模型名、输入/输出 Token、TTFT、总耗时、Top-K、Rerank 变化、是否降级、错误类型。
默认不记录完整敏感对话和 API Key；内容采样必须显式开启。

需要能回答：TTFT p50/p95、工具失败率、Rerank 降级率、每轮 Token/成本、每日配额消耗。

### 6.2 黄金集对照实验

在 `rag-pipline/eval/` 跑两轮固定对照，输入同一个黄金集和冻结的 `active_chunks` 快照
（记录被引用切片的 `version_id` 列表）：

1. **基线**：纯向量检索 Top-5。
2. **优化后**：Query 改写 + 混合检索（向量 + tsvector + JSONB）+ RRF + Rerank Top-5。
3. 可选消融：混合检索不 Rerank、Rerank 不 Query 改写，用于解释收益来自哪里。

现状：`rag-pipline` M6 已完成第一轮“向量 + 全文 + RRF（无 Rerank）”基线
（`fitness-real-v1` Recall@5 0.75 / MRR 0.55，9 个 Bad Case），P3 需在同一黄金集上补齐
纯向量对照、Query 改写与 Rerank 消融，以及 Faithfulness 评测。

指标定义（与 `rag-pipline` 实现一致）：

- **Recall@5**：`覆盖键数 / 期望键总数`（命中 `expected_chunk_ids` 或
  `expected_section_ids` 即覆盖对应键），按黄金集求平均。
- **MRR**：首个相关命中排名倒数的平均值，用例内无命中记 0。
- **Faithfulness**：答案中的事实性陈述被引用证据支持的比例；固定 judge 模型、版本和 rubric，
  并抽检人工复核，不能只给一个没有口径的模型自评分。

实验报告必须绑定 `active_chunks` 版本快照（`version_id` 列表）、黄金集版本、commit、模型、
Rerank 配置和运行时间，输出 Markdown/JSON 结果。只把真实跑出的提升数字写进 README 和简历；
若结果不好，先分析失败样本。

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
Python 知识库仓库 `rag-pipline` 负责在发布前执行 KB 表迁移与文档版本发布（当前是文档级
`active_version_id`，无全局版本切换）；生产关闭 `auto_migrate`，应用迁移显式执行。提供 `.env.example`、启动脚本、健康检查和最小备份步骤。

验收：全新目录按 README 可启动；只通过 Nginx 暴露 80/443；重启后数据与配额计数仍在；
无真实密钥入库、无明文 HTTP、无裸奔 Postgres。

### 7.3 前端体验与分发

- **可折叠引用卡片**：回答中的 `[1][2]` 可点击定位；卡片展开显示标题、来源、章节路径和
  命中片段，收起后不打扰阅读。
- **开发者 Debug 面板**：仅在 Demo/Debug 权限下显示改写后的 Query、向量/全文候选、
  RRF 分数、Rerank 排名变化、引用切片的 `version_id`、降级原因；不显示系统提示词和密钥。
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

| 迭代 | 内容 | 涉及位置 | 完成标准 | 状态 |
| --- | --- | --- | --- | --- |
| 1 | M0 安全网 + KB 契约落表 | `Makefile`、Go tests、`internal/data`；KB 迁移在 `rag-pipline/migrations/`（早期 `jade-kb` 骨架废弃） | `make verify` 可用；repo 契约测试骨架通过；KB 迁移与契约测试通过 | Go 安全网完成；KB 以 `rag-pipline` 为准 |
| 2 | Python 解析与幂等入库最小闭环 | `rag-pipline`：`parsers/`、`chunkers/`、`application/ingestion.py`、`repository/` | 同一文档重跑不增行；chunk 层级/表格保留；1024 维向量落库 | 完成：M0–M6，20 篇 smoke，220 tests |
| 3 | 50–100 篇语料 + 30–50 条黄金集 | `rag-pipline/eval/`、`rag_sources/manifest.json`、导入报告 | 语料覆盖与版权记录完整；黄金 ID 无悬空；三种检索可冒烟 | 部分：36 题金标已有；真实语料 20 篇待扩 |
| 4 | Go 只读 KB repo + 混合检索/RRF/Rerank | `internal/biz/kb.go`、`internal/data/kb.go`、`internal/service` | 只查 `active_chunks` 混合召回（`rag_search_tokens` 同构）；Rerank 降级可测；返回结构化引用 | 下一迭代（jade 尚无 KB 代码） |

## 10. 每次迭代前的检查清单

- [ ] 这次改动对应 P1–P4 或哪个 M 里程碑？是否只动必要的纵切？
- [ ] 是否保持分层：`service` 不碰 PO，`biz` 不碰 DTO/PO，`data` 不碰 DTO？
- [ ] KB 读写边界是否清晰：Python（`rag-pipline`）写，Go 只读 `active_chunks`，查询是否始终限定当前生效版本？
- [ ] `embedding` 是否为 1024 维 `BAAI/bge-m3`，L2 归一化、cosine `<=>` 与 `rag_search_tokens` 分词是否和 Python 一致？
- [ ] 新增/修改 PostgreSQL 表时，是否正确处理 JSONB、GIN/HNSW 索引、幂等与回滚（由 Python 迁移侧负责）？
- [ ] 中文口语查询是否同时覆盖向量、全文和 JSONB 预过滤，而不是只测英文关键词？
- [ ] 工具参数是否有 JSON Schema、超时/重试、降级和最大迭代限制？
- [ ] SSE 引用是否能解析回真实 chunk，且不会出现未检索到的 `[n]`？
- [ ] 是否记录 trace、工具链、TTFT、Token、引用切片的 `version_id` 与降级原因？
- [ ] 评测是否使用冻结黄金集和固定配置，指标是否真实可复现？
- [ ] 鉴权/限流/配额/预算是否 fail closed，是否避免泄露 Key 和完整敏感对话？
- [ ] 资料版权、医疗安全提示和 Demo 数据隔离是否检查？
- [ ] mock 模式、真实模型、`go test ./...`、前端构建和 RAG 集成测试是否通过？
