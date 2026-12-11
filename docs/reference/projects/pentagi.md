---
id: pentagi
name: "PentAGI"
tier: A
repo: "https://github.com/vxcontrol/pentagi"
pinned_sha: "bfe9bf15a5748c71d265cad6c1ef8eab293ce98b"
license: "MIT"
status: ok
family: [multi-agent, self-hosted, memory, observability]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 2
  cloud: 2
  mobile: 0
  c2: 1
  post_exploit: 2
  evidence: 2
  reporting: 2
  knowledge: 3
  sandbox: 3
  ui: 3
  benchmark: 1
  mcp: 1
  skills: 1
confidence: code_verified
---

# PentAGI — 自托管多 Agent 渗透平台（pgvector 记忆 + Graphiti）

## 结论摘要

PentAGI 是 VXControl 的自托管自主渗透平台：Go 后端 + React 前端 + PostgreSQL/pgvector + Docker 沙箱，MIT 许可（另附 EULA），把「团队式」多 Agent（primary / pentester / coder / installer / searcher / memorist / adviser / reporter / reflector…）编排成 flow→task→subtask 三层执行树，并给出一套相当完整的「记忆 + 监督」工程实现。

对 ARTEX 最有价值的是三个子系统：

1. **三层 pgvector 记忆**：`memory`（研究结论与解题经验）、`guide`（执行指南）、`code`（代码样本）三个独立 doc_type，阈值 0.2、返回 3 条，metadata 里带 `user_id/flow_id/task_id/subtask_id` 做四级作用域，flow 删除时显式清理 memory 行。
2. **Graphiti 知识图（可选）**：`graphiti-go-client` 封装 7 种检索（时间窗、实体关系、多样性、episode 上下文、成功工具、近期上下文、按标签实体），通过 `GRAPHITI_URL` 接 Neo4j；客户端带 3 次健康检查 + 2s 退避，失败则整个进程生命周期内保持禁用而不是每次重试。
3. **执行监控 / Agent Supervision**：adviser（mentor）在「同一工具调用 20 次」或「总调用 40 次」时自动介入，返回 `<original_result>` + `<mentor_analysis>`；另有 planner 生成 3-7 步计划、工具调用硬上限（通用 100 / 受限 20）、reflector 在 LLM 连续 3 次不产工具调用时纠偏。

短板：证据/报告层弱于 AntiFox（报告是 flow report 的 web/markdown/PDF，无结构化证据链）；MCP 只在 Enterprise 版提及；无基准成绩；技能体系薄弱（skills=1）。

## 架构与执行流

```
用户 → Web UI / REST / GraphQL（Bearer token）
          │
      controller（flows → tasks → subtasks；每层一个 worker 对象）
          │
   primary agent（msgchain）─── adviser（mentor / planner）
          ├── pentester   ── terminal / file / browser / search / sploitus
          ├── coder       ── code_result
          ├── installer   ── maintenance
          ├── searcher    ── google/tavily/firecrawl/traversaal/perplexity/searxng/duckduckgo
          ├── memorist    ── search_in_memory / search_guide / search_code
          ├── generator / reporter / enricher / reflector / summarizer / tool_call_fixer
          └── assistant（人机对话，可 use_agents）
          │
   Docker sandbox 容器（primary/secondary）── 20+ Kali 工具（nmap/msf/sqlmap…）
          │
   PostgreSQL（sqlc + GORM + goose migrations） + pgvector（LangChain 表） + Neo4j（Graphiti，可选）
```

持久化分层很清晰：`database/sql`（lib/pq，默认 25 连接）给 sqlc/GORM 用，`pgxpool`（默认 10 连接）只给 pgvector store 用；启动时先校验租户 schema（`TENANT_ID` → `search_path` → `VerifySearchPath`），再在 advisory lock 下跑 goose 迁移，schema 不匹配或迁移失败直接拒绝服务。

## Agent 角色与编排

`MSGCHAIN_TYPE` 枚举就是角色清单：`primary_agent`、`reporter`、`generator`、`refiner`、`reflector`、`enricher`、`adviser`、`coder`、`memorist`、`searcher`、`installer`、`pentester`、`summarizer`、`tool_call_fixer`、`assistant`。

- **Primary agent**：flow 的主循环，持有 msgchain（LLM 链 JSON + usage/cache/cost/duration），通过工具委派给 specialist（`pentester`、`coder`、`installer` 等 `AgentToolType`）。
- **Adviser**：双重身份——平时是 mentor（执行监控介入），开启 `AGENT_PLANNING_STEP_ENABLED` 后变成 planner，在 specialist 动手前产出 3-7 步计划，并把原请求包进 `<task_assignment>`。
- **Memorist**：唯一直接操作三个向量库的角色（`search_in_memory`/`search_guide`/`search_code`）。
- **Reporter / Generator**：分别负责最终报告与中间产物生成。
- **Reflector**：LLM 连续 3 次不产工具调用时介入，引导到 `done`/`ask` 或纠正工具用法。
- **Assistant**：flow 级交互助手，`use_agents=true` 时可自己起子 Agent（`ASSISTANT_USE_AGENTS` 默认 false）。

编排代码在 `backend/pkg/controller/`：`flow.go`（FlowWorker 接口：PutInput/Report/Stop/WaitTaskCompletion/InvalidateTaskSubtasks）、`task.go`、`subtask.go`，每个 worker 有独立 goroutine 与 slot lock，`stopTaskTimeout=60s`。

## 工具/MCP/技能

- **工具注册表**（`backend/pkg/tools/registry.go`）：`terminal`、`file`、`browser`、`google`/`duckduckgo`/`tavily`/`firecrawl`/`traversaal`/`perplexity`/`searxng`/`sploitus`/`web_search`、`search`/`search_result`、`search_in_memory`/`search_guide`/`store_guide`/`search_answer`/`store_answer`/`search_code`/`store_code`、`graphiti_search`、`pentester`/`coder`/`installer`/`memorist`/`adviser` 委派工具、`subtask_list`/`subtask_patch`、`get_flow_status`/`stop_flow`/`submit_flow_input`/`patch_flow_subtasks`、`done`/`ask`/`maintenance`。
- **MCP**：README 只把 MCP servers 列为 PentAGI Enterprise 的能力（agent profiles、plugins、MCP），开源版没有 MCP 客户端/服务端实现，故记 1 分。
- **技能**：无 SKILL.md 体系，知识以「工具指南 + guide/code 向量库」形式存在（`guide` 存执行指南、`code` 存代码样本），属于「记忆替代技能」。
- **搜索**：9 个搜索引擎适配器 + Sploitus（漏洞利用搜索），`searchlogs` 表记录 engine/query/result。

## 记忆与知识

**三个 pgvector 库（同一张 LangChain 表，按 `doc_type` 区分）**：

| 库 | 默认类型 | 阈值/条数 | 用途 | 工具 |
| --- | --- | --- | --- | --- |
| memory | `memory` | 0.2 / 3 | 研究结论、目标情报、可复用经验 | `search_in_memory` |
| guide | `guide` | 0.2 / 3 | 执行指南、步骤性 know-how | `search_guide` / `store_guide` |
| code | `code` | 0.2 / 3 | 代码样本（带 `code_lang`） | `search_code` / `store_code` |

作用域靠 `cmetadata`：`user_id`、`flow_id`、`task_id`、`subtask_id`、`doc_type`、`guide_type`、`answer_type`、`code_lang`、chunk 参数、`manual` 标记。物理表只有 `langchain_pg_collection`（集合）与 `langchain_pg_embedding`（文本 + 向量 + metadata），没有 `memories` 关系表——这点在 `database.md` 里被明确强调。

**README 的另一套三层叙事**（长期/工作/情景记忆）是概念模型：长期=向量库+知识库+工具知识，工作=当前上下文/目标/系统状态，情景=历史动作/结果/成功模式；实现上落到上面三个 doc_type + `msgchains`/`toolcalls`/`*logs`。

**上下文压缩**：chain summarization 把对话链转成 ChainAST，做分段摘要、超长 pair 处理、末段控制、QA 摘要，最后只在「确实变小」时才替换（`docs/chain_ast.md`、`docs/chain_summary.md`）。

**Graphiti**：可选知识图，把主机/服务/发现写成 episode，检索接口有 7 种（temporal / entity-relationship / diverse / episode-context / successful-tools / recent-context / entity-by-label）；`docker-compose-graphiti.yml` 单独拉起 Neo4j + Graphiti 服务，`GRAPHITI_ENABLED=false` 默认关闭。

## 证据/流量/报告

- **证据**：以日志为主——`termlogs`（stdin/stdout/stderr，必须带 container_id + flow_id）、`toolcalls`（args/result/status/duration）、`screenshots`（name/url，必须带 flow_id）、`msglogs`/`assistantlogs`（含 thinking）、`vecstorelogs`（检索/写入审计）。没有 ARTEX/AntiFox 那种「finding ↔ 原始报文」的强关联模型。
- **流量**：不自建 MITM；浏览器走 `scraper` 服务（public/private 两个 URL），HTTP 证据靠 `termlogs` 里的 curl 输出与截图。
- **报告**：`reporter` agent + Flow Report（Web 查看、复制、Markdown 下载、PDF 下载）；README 明确「JSON flow-report 导出当前不是受支持格式」。
- **可观测性**：内置 Langfuse（LLM trace）+ Prometheus/Grafana（`observability/`、`docker-compose-observability.yml`、`pgexporter`），`VECSTORE_ACTION_TYPE` 记录 retrieve/store。

## 沙箱/权限/安全

- **沙箱**：所有命令在 Docker 容器内执行，`containers` 表记录 primary/secondary 类型、镜像、状态与 Docker local_id；支持「给 Agent Docker 但不给宿主」的受限 Docker 访问模式。
- **认证**：本地/OAuth 用户（`users.type=local|oauth`）、角色 + `privileges` 表做 REST/GraphQL 授权、Bearer API token（`api_tokens.token_id/user_id/role_id/ttl/status`，软删除）。
- **租户隔离**：`TENANT_ID` 混入 cookie 与 API token 签名密钥并重命名 session cookie，多实例共享同一 DB 时互不接受对方会话。
- **密钥**：`COOKIE_SIGNING_SALT`、`SERVER_SSL_CRT/KEY`、`PENTAGI_POSTGRES_*`、`NEO4J_*` 全部走 `.env`；EULA 与 MIT 并存，商用需读 EULA。
- **资源上限**：`MAX_GENERAL_AGENT_TOOL_CALLS=100`、`MAX_LIMITED_AGENT_TOOL_CALLS=20`、`EXECUTION_MONITOR_SAME_TOOL_LIMIT=20`、`EXECUTION_MONITOR_TOTAL_TOOL_LIMIT=40`，外加 `stopTaskTimeout` 与 `ResourcesPushTimeout`。

## UI/API/部署

- **UI**：React 前端（`frontend/`），flow 列表/详情、任务树、实时消息流、assistant 对话、知识库管理、设置页（LLM provider、prompt、资源）；默认 `https://localhost:8443`，初始账号 `admin@pentagi.com` / `admin`。
- **API**：REST + GraphQL（`gqlgen` 生成，`backend/gqlgen`、`backend/fern` 生成客户端），Bearer token 认证，支持脚本化创建 flow、查询状态、拉日志。
- **部署**：交互式安装器（Charm，支持 Linux/macOS/Windows）+ Docker Compose；核心服务 `pentagi`、`pgvector`、`scraper`、`pgexporter`，可选 `docker-compose-graphiti.yml`、`docker-compose-langfuse.yml`、`docker-compose-observability.yml`；支持 Podman。
- **多实例**：`TENANT_ID` + 独立 schema + `search_path` 校验，适合一套 PG 跑多个 PentAGI。

## 重要分支

单主线（`main`）+ 版本 tag，无长期实验分支；主要「分支」是部署形态：`docker-compose.yml`（默认）、`docker-compose-graphiti.yml`（+Neo4j/Graphiti）、`docker-compose-langfuse.yml`（+LLM trace）、`docker-compose-observability.yml`（+Prometheus/Grafana）、`docker-compose.e2e.yml`（测试）。

值得记录的是代码里的「能力边界」声明（README `Current Capability Boundaries`）：PentAGI 明确不是 CALDERA 式 BAS、不支持 JSON flow-report 导出、BAS 式攻击脚本属于未来工作——这种「把没做的写清楚」的做法值得 ARTEX 学。

## ARTEX 映射表

| ARTEX 模块 | PentAGI 对应 | 差距 | 建议 |
| --- | --- | --- | --- |
| `agent/planner.go` / `worker.go` | controller 三层（flow/task/subtask）+ primary agent + adviser | PentAGI 用「执行树 + 每层 worker 对象」，ARTEX 用「意图队列」 | 可借鉴 task/subtask 的显式父子状态与 `InvalidateTaskSubtasks` |
| `knowledge/` + `kb/` | 三库 pgvector（memory/guide/code）+ Graphiti | PentAGI 把「经验/指南/代码」分库，检索阈值与条数固定 | ARTEX 可在现有 knowledge 表加 `doc_type` 三分类 + `task_id` 作用域 |
| `db/schema.sql`（单库） | sqlc + GORM + goose + 双连接池 + 租户 schema | PentAGI 的连接预算与迁移锁更工程化 | 引入 goose 式有序迁移与 advisory lock，避免 ARTEX 手工 schema |
| `guard/`（命令拦截） | 工具调用硬上限 + execution monitor + reflector | PentAGI 用「次数阈值 + mentor 介入」防死循环 | ARTEX 的 planner 可加「同工具 20 次 / 总 40 次」触发 adviser |
| `llmpool/` | provider 抽象 + 每 flow 模型/参数 + Langfuse | PentAGI 的 provider 配置模型更完整（13 类 + 自定义） | 参考其 provider config JSON 结构 |
| `report/` | reporter agent + flow report（md/PDF） | ARTEX 的 docx 交付更强 | 不必替换，补 PDF 导出即可 |
| 无 | Graphiti 知识图 | PentAGI 独有（可选） | 若 ARTEX 要「跨任务攻击图」，Graphiti 是现成方案 |

## 采用建议

1. **抄三库记忆的「doc_type 分区 + 四级作用域」**：ARTEX 的 knowledge 目前是单库，按 `memory/guide/code` 分区后，planner 查「经验」、worker 查「指南/代码」会精准很多；阈值 0.2 / top-3 是可直接复用的默认值。
2. **抄执行监控的触发条件**：同工具 20 次 / 总 40 次触发 adviser，返回 `<original_result>` + `<mentor_analysis>`。这是小模型场景下性价比最高的稳定性改造（README 自报质量 2x、耗时 2-3x）。
3. **抄「能力边界」文档**：把没实现的能力（BAS、JSON 导出、MCP）写进 README，避免使用者误解。
4. **Graphiti 按需引入**：如果 ARTEX 的攻击图要跨任务累积，Graphiti 的 7 种检索比自建 Cypher 更省事；但它是独立服务 + Neo4j，运维成本要算进去。
5. **别抄它的证据模型**：PentAGI 的 `termlogs`/`toolcalls` 适合排障，不适合交付；ARTEX 应保留自己的 finding↔流量关联。

## 证据索引

1. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:README.md#L60-L63` — 产品定位：pgvector 记忆、可选 Neo4j 知识图、执行监控、REST/GraphQL。
2. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:README.md#L73-L91` — 功能清单（20+ 工具、记忆系统、Graphiti、监控、API token）。
3. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:README.md#L339-L385` — 记忆系统三层：长期（向量库/知识库/工具知识）、工作、情景。
4. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:README.md#L471-L516` — 执行监控阈值、planner 3-7 步、工具调用硬上限、reflector（其中「质量 2x」为 doc_claimed，仅 README 自述）。
5. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:README.md#L821-L834` — Graphiti/Neo4j 环境变量与默认关闭。
6. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/docs/database.md#L5-L11` — vector 扩展、sqlc/GORM/goose/pgxpool 分工。
7. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/docs/database.md#L172-L181` — `langchain_pg_collection`/`langchain_pg_embedding`、cmetadata 字段、flow 删除时清 memory。
8. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/tools/memory.go#L22-L34` — memory 库阈值 0.2、返回 3 条、doc_type=memory。
9. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/tools/guide.go#L25-L44` — guide 库与 user/flow/task/subtask 四级作用域字段。
10. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/tools/code.go#L25-L45` — code 库与 `code_lang`。
11. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/graphiti/client.go#L41-L53` — Graphiti 客户端包装、enabled/timeout、健康检查 3 次 + 2s 退避。
12. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/tools/graphiti_search.go#L34-L43` — 7 种检索接口（temporal/entity/diverse/episode/successful-tools/recent/entity-by-label）。
13. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/tools/registry.go#L36-L43` — 三个向量库工具与 graphiti_search 的注册名。
14. `vxcontrol/pentagi@bfe9bf15a5748c71d265cad6c1ef8eab293ce98b:backend/pkg/controller/flow.go#L40-L60` — FlowWorker 接口（PutInput/Report/Stop/WaitTaskCompletion/InvalidateTaskSubtasks）。
