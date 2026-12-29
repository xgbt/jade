# Jade KB 读取契约（Go ← PostgreSQL）

> 状态：2026-12-29 对齐 `rag-pipline`（`/Users/xgbt/rag-pipline`）。
> KB 表的 schema、迁移与写入由 Python 仓库 `rag-pipline` 独占；jade（Go）只读。
> 事实来源：`rag-pipline/migrations/0001~0003`、`src/rag_pipeline/repository/postgres.py`、
> `src/rag_pipeline/domain.py`、`src/rag_pipeline/config.py`、`docs/ARCHITECTURE.md`。
> 若两边不一致，以 `rag-pipline` 当前实现为准，并回来更新本文档。
> 早期规划的 `jade-kb` 骨架已废弃，不再作为 owner。

## 1. 仓库分工与共享边界

| 侧 | 仓库 | 职责 |
| --- | --- | --- |
| 写入端 | `rag-pipline`（Python 3.12） | 拥有 `docs` / `doc_versions` / `sections` / `chunks` / `active_chunks` 的迁移、解析、切片、Embedding、发布与离线评测 |
| 读取端 | `jade`（Go） | 只读查询 KB，做在线混合检索、RRF、Rerank、工具调用与 SSE 引用 |

- 二者共用同一个 PostgreSQL 16 + `pgvector` 实例；当前 KB 表建在**默认 schema**（尚未拆
  `kb` / `app`），Go 只通过 `active_chunks` 视图与 `sections`（按 active 版本）读取。
- Go **不得**执行 KB 的 DDL/DML（`CREATE/ALTER/INSERT/UPDATE/DELETE`），也不复制迁移 SQL；
  发布与迁移只由 `rag-pipline` 负责。
- jade 的 `app` 数据（`user_profile` / `training_plans` / `workout_logs` / `chat_messages`）
  仍在 Ent/SQLite（或 MySQL）；KB 读取可独立开一个 pgx 连接池，不要求先把 `app` 表迁到 PG。
- 分层约束不变：pgx、`pgvector`、SQL 只能出现在 `internal/data`；`biz` 只持有 DO 与
  `KBRepo` 接口；`service` 只做 DTO/SSE 转换。

## 2. 表与只读视图

### 2.1 写入侧表（Go 只读，不直接拼接查询）

- `docs`：`source_uri`（PK，逻辑文档 ID）、`active_version_id`、`doc_hash`、`updated_at`。
- `doc_versions`：`(source_uri, version_id)` PK、`base_version_id`、`status`
  （`active | superseded`）、`doc_hash`、`schema_version`、`title`、`normalized_markdown`、
  `parser_info`、`page_mappings`、`metadata`、`created_at`、`superseded_at`。
  `doc_versions_one_active_idx` 保证每文档恰有一个 active 版本；旧版本物理保留。
- `sections`：`(source_uri, version_id, section_id)` PK、`parent_section_id`、`level`、
  `order_index`、`title`、`content`、`page_start`、`page_end`、`metadata`。
- `chunks`：`(source_uri, version_id, chunk_id)` PK、`section_id`、`chunk_hash`、
  `raw_content`、`context_prefix`、`embedding_text`、`metadata`、`embedding vector(1024)`、
  `embedding_model`、`embedding_dimension`、`is_active`、生成列 `search_vector tsvector`。

索引：`chunks_embedding_hnsw_idx`（HNSW，`vector_cosine_ops`）、`chunks_active_search_idx`
（GIN，partial `WHERE is_active`）、`chunks_version_idx`、`sections_version_order_idx`、
`doc_versions_one_active_idx`。`chunks.metadata` **当前没有 GIN 索引**。

### 2.2 `active_chunks` 视图（Go 的唯一常规检索入口）

返回 `docs.active_version_id` 指向版本中 `is_active = true` 的切片，列固定为：

| 列 | 类型 | 说明 |
| --- | --- | --- |
| `source_uri` | text | 逻辑文档 ID（当前实现为源文件路径，稳定来源 URL 待补） |
| `version_id` | text | 该文档的当前生效版本，`ver-<sha256>` |
| `doc_hash` | char(64) | 文档级内容指纹 |
| `document_title` | text | `doc_versions.title` |
| `version_created_at` | timestamptz | 当前版本创建时间 |
| `chunk_id` | text | 内容寻址 ID，`chk-<16 hex>`，与向量配置解耦 |
| `chunk_hash` | char(64) | `embedding_text` + metadata + Embedding 身份 |
| `section_id` | text | `sec-<12 hex>`，同一文档版本内稳定 |
| `raw_content` | text | 切片正文（不含上下文前缀） |
| `context_prefix` | text | `[文档 > H1 > H2]` 标题路径前缀，可为空串 |
| `embedding_text` | text | 实际向量化文本：`context_prefix + "\n" + raw_content` |
| `metadata` | jsonb | 切片结构化元数据，见 §4 |
| `embedding` | vector(1024) | L2 归一化后的 `BAAI/bge-m3` 向量 |
| `embedding_model` | text | 固定 `BAAI/bge-m3` |
| `embedding_dimension` | int | 固定 `1024` |
| `search_vector` | tsvector | 生成列，`rag_search_tokens(context_prefix || ' ' || raw_content)` 的 `simple` 词典结果 |
| `parent_section_id` | text | 父章节，可为 NULL |
| `section_level` | int | 章节层级 |
| `section_order` | int | 章节顺序 |
| `section_title` | text | 章节标题，可为 NULL |
| `page_start` / `page_end` | int | 页码（可为 NULL） |
| `section_metadata` | jsonb | 章节 metadata |

> `sections.content`（完整章节正文，供 `read_full_section`）**不在** `active_chunks` 视图里。
> 读取全文需按当前 active 版本 join：`docs.active_version_id = sections.version_id` 且
> `doc_versions.status = 'active'`，见 §5。

## 3. 检索契约（与 Python M6 同构）

### 3.1 Query 向量

- 模型与写入端一致：硅基流动 `BAAI/bge-m3`，1024 维；响应必须校验模型名、数量、维度、
  有限数值，再 **L2 归一化** 成 `float32`（与 `rag_pipeline` 的
  `normalize_embedding_vector` 相同）。
- 空问题或 Embedding 调用失败：go 侧走 §3.4 降级，不得用零向量硬查。

### 3.2 向量路（pgvector cosine）

```sql
SELECT chunk_id, section_id, source_uri, version_id, raw_content, context_prefix,
       metadata, document_title, section_title, section_level,
       page_start, page_end, 1 - (embedding <=> $1::vector) AS score
FROM active_chunks
WHERE metadata @> $2::jsonb
ORDER BY embedding <=> $1::vector, source_uri, chunk_id
LIMIT $3;
```

- `$1` 为归一化后的查询向量，`$2` 为空过滤时传 `{}`，`$3` 默认 20（`candidate_limit`）。
- `embedding <=> query` 是 cosine 距离；分数 `1 - distance`。

### 3.3 关键词路（中文二元分词 tsvector）

```sql
WITH query AS (
    SELECT CASE WHEN token_text IS NULL THEN NULL::tsquery
                ELSE to_tsquery('simple', token_text) END AS tsquery
    FROM (
        SELECT string_agg(DISTINCT token, ' | ') AS token_text
        FROM regexp_split_to_table(rag_search_tokens($1), ' ') AS token
        WHERE token <> ''
    ) AS tokens
)
SELECT c.chunk_id, c.section_id, c.source_uri, c.version_id, c.raw_content,
       c.context_prefix, c.metadata, c.document_title, c.section_title,
       c.section_level, c.page_start, c.page_end,
       ts_rank(c.search_vector, query.tsquery) AS score
FROM active_chunks AS c, query
WHERE query.tsquery IS NOT NULL
  AND c.search_vector @@ query.tsquery
  AND c.metadata @> $2::jsonb
ORDER BY score DESC, c.source_uri, c.chunk_id
LIMIT $3;
```

- 必须先调用数据库中已存在的 `rag_search_tokens(text)`（migration 0003，`IMMUTABLE`）：
  ASCII 词元小写、CJK 连续串切成二元（如“卧推肩痛”→“卧推 推肩 肩痛”）。
- 用 `' | '` 拼 OR 查询、`to_tsquery('simple', ...)`；不要换成 `plainto_tsquery` /
  `websearch_to_tsquery` 或 `zhparser`/`pg_jieba`，否则与离线评测口径漂移。

### 3.4 RRF 融合与降级

- 输入两路有序候选，按 `(source_uri, chunk_id)` 去重：
  `fused_score = Σ 1 / (k + rank)`，`rank` 从 1 起，`k = 60`（`RAG_EVAL_RRF_K` / Go 配置）。
- 排序与 Python `reciprocal_rank_fusion` 完全一致：依次比较
  `-fused_score`、`vector_rank`（缺省 `+inf`）、`keyword_rank`（缺省 `+inf`）、
  `source_uri`、`chunk_id`，取 Top-K（默认 5）。
- 保留 `vector_rank / vector_score / keyword_rank / keyword_score` 供 Debug 面板与 trace。
- 降级顺序：Rerank 超时/失败 → RRF Top-K；向量路失败 → 仅关键词路；关键词路失败 → 仅向量路；
  两路都失败/空 → 明确“证据不足”，不编造引用。
- 在线 Rerank（P2，硅基流动 BGE-Reranker 对 RRF Top 20 重排取 Top 3–5）是**在线新增能力**：
  `rag-pipline` M6 只保留 `RerankClient` 契约、首版未启用；接入前先用离线对照证明收益。

### 3.5 上下文包与引用所需字段

每轮答案的上下文/引用必须来自本次检索命中，至少携带：
`chunk_id`、`section_id`、`source_uri`、`version_id`、`document_title`、`section_title`、
`section_level`、`page_start`/`page_end`、`context_prefix`、`raw_content`、分数与各路基排名/分数。

## 4. `metadata` 结构（`fitness-tags-v2`）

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

- `chunk_index` / `token_count` / `is_standalone` 恒有；`table_split` 仅在超长表格拆块时出现。
- `tags` 下 6 类：`equipment`、`muscle_groups`、`contraindications`、`movements`、
  `training_types`、`populations`，外加 `dictionary_version`；6 类键始终存在，值为词典中命中的
  **中文规范词**列表（可为空列表，如 `杠铃`、`有氧训练`），不是英文 slug；不要自行发明/翻译枚举。
- 词表定义在 `rag-pipline/src/rag_pipeline/chunkers/data/fitness-tags.json`（版本
  `fitness-tags-v2`）。Go 侧只做 `metadata @> $filter` 与展示，不在 jade 复制词典。
- 示例过滤：`{"tags": {"training_types": ["有氧训练"]}}`。
- 标签与 `token_count` 参与 `chunk_hash`；词典版本变化会触发重新向量化。

## 5. 按需读全文 `read_full_section`

`sections.content` 才是完整章节；`active_chunks.raw_content` 是被切开的片段。读取必须限定在
当前生效版本：

```sql
SELECT s.section_id, s.parent_section_id, s.level, s.order_index, s.title, s.content,
       s.page_start, s.page_end, s.metadata, d.source_uri, d.active_version_id, v.title AS document_title
FROM docs d
JOIN doc_versions v
  ON v.source_uri = d.source_uri AND v.version_id = d.active_version_id
JOIN sections s
  ON s.source_uri = v.source_uri AND s.version_id = v.version_id
WHERE d.source_uri = $1
  AND s.section_id = $2
  AND v.status = 'active';
```

- 入参建议 `{section_id, source_uri?}`；`source_uri` 用于校验归属，不能跨文档/跨版本读。
- 返回按 token 预算截断并标注截断位置；每请求最多 1–2 次，同 section 请求内缓存。
- 初次检索命中的 `(source_uri, version_id)` 与本查询结果必须一致；若发布恰好切换了版本，
  以命中时的版本为准或明确提示版本变化，不混用。

## 6. 当前契约缺口（Go 接入前/后需知道）

| 缺口 | 现状 | 处理建议 |
| --- | --- | --- |
| 全局 `kb_version` / canary | 未实现；当前是单文档 `docs.active_version_id` | 9 周内不阻塞；trace 记录引用切片的 `version_id` 列表 |
| `source_url` / `publisher` / `language` / `source_type` | KB 表没有这些列；`doc_versions.metadata` 与 `sections.metadata` 可承载但未统一 | 由 `rag-pipline` 迁移/入库补，Go 先展示 `document_title` + `source_uri` |
| `chunks.metadata` GIN 索引 | 未建，当前 `@>` 顺序过滤 | 语料/切片量上来后由 Python 迁移补 `GIN (metadata jsonb_path_ops)` |
| `source_uri` 稳定性 | 真实语料快照里是本地绝对路径 | Demo 前改为稳定来源标识/URL；金标与索引同步 |
| 离线语料规模 | 20 篇 smoke 样本；真实金标 36 题 | P1 收口到 50–100 篇 + 版权 manifest；复核 9 个 Bad Case |
| Go 侧驱动/代码 | `go.mod` 暂无 pgx；`internal/{biz,data,service}` 无 KB 代码 | 迭代 4 在 jade 新增 `biz.KBRepo` + `data` pgx 实现 + 契约测试 |

## 7. Go 契约测试清单（`JADE_KB_TEST_PG_DSN` 门控）

在 jade 的 `internal/data` 用独立测试库（由 `rag-pipline` 迁移 + 至少一篇已发布文档准备）断言：

- [ ] `active_chunks` 列存在且类型/维度正确：`embedding_dimension = 1024`、`vector_dims(embedding) = 1024`、`embedding_model = 'BAAI/bge-m3'`。
- [ ] `active_chunks` 只返回 `docs.active_version_id` 且 `is_active = true` 的切片；对某文档发布新版本后旧切片立即不可见。
- [ ] 向量路：给定归一化查询向量，`1 - (embedding <=> $1)` 排序与 `ORDER BY embedding <=> $1` 一致，Top-N 与 Python `vector_search` 相同。
- [ ] 关键词路：用 `rag_search_tokens` 生成 OR `tsquery`，给定中文口语查询（如“推胸肩膀咔咔响”）返回的 chunk 顺序与 Python `keyword_search` 相同。
- [ ] 过滤：`metadata @> '{"tags":{"training_types":["有氧训练"]}}'` 只返回命中切片；`{}` 不过滤。
- [ ] RRF：同一对 `(vectorHits, keywordHits)` 输入，Go 输出与 Python `reciprocal_rank_fusion` 的 `fused_score`、排序、`vector_rank/keyword_rank` 完全一致。
- [ ] `read_full_section`：只按 `docs.active_version_id` 读取，不返回 `superseded` 版本的 section。
- [ ] 只读门禁：jade 运行时使用的 DB 账号对 KB 表只有 `SELECT` 权限。

## 8. 参考实现位置（`rag-pipline`）

- 数据模型与迁移：`migrations/0001_m5_repository.sql`、`0002_active_chunks_view.sql`、`0003_cjk_keyword_search.sql`
- 向量/关键词 SQL 与仓储：`src/rag_pipeline/repository/postgres.py`（`_VECTOR_SEARCH`、`_KEYWORD_SEARCH`、`vector_search`、`keyword_search`）
- RRF 与门禁：`src/rag_pipeline/domain.py`（`reciprocal_rank_fusion`、`evaluate_gates`）
- 切片/tag/指纹：`src/rag_pipeline/chunkers/chunker.py`、`chunkers/tags.py`、`chunkers/data/fitness-tags.json`、`fingerprints.py`
- 配置默认值：`src/rag_pipeline/config.py`（`eval_candidate_limit=20`、`eval_rrf_k=60`、`eval_top_k=5`）
- 架构与评测口径：`docs/ARCHITECTURE.md`、`eval/README.md`、`ROADMAP.md`
