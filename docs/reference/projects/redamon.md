---
id: redamon
name: "RedAmon"
tier: S
repo: "https://github.com/samugit83/redamon"
pinned_sha: "a9476576fb2d2cc4c461f79405a1fcb10671cd27"
license: "MIT"
status: ok
family: [agent-harness, attack-surface-graph, mcp, multi-agent]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 3
  ad: 2
  cloud: 2
  mobile: 1
  c2: 1
  post_exploit: 2
  evidence: 3
  reporting: 3
  knowledge: 3
  sandbox: 3
  ui: 3
  benchmark: 3
  mcp: 3
  skills: 3
confidence: code_verified
branch_summary: "8 个分支：master 1、feat/feature 6、fix 1；无 dependabot 分支"
evidence:
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:docs/readmes/ARCHITECTURE.md#L96-L152"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:docs/readmes/GRAPH.SCHEMA.md#L11-L24"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/roe_gate.py#L1-L52"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator.py#L1-L6"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/traffic_tools.py#L132-L161"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:mcp/servers/redamon.py#L1-L18"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:mcp/servers/_run_registry.py#L1-L21"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/report_summarizer.py#L1-L39"
  - "samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/nodes/approval_nodes.py#L23-L46"
---

# RedAmon

固定提交 `a9476576fb2d2cc4c461f79405a1fcb10671cd27`（master，2026-12-10）。许可证 MIT（`LICENSE`）。仓库 8942 个文件：`webapp` 4231、`agentic` 1191、`mcp` 883、`recon` 778、`scanners` 175、`recon_orchestrator` 131。

## 结论摘要

- RedAmon 是**自托管多租户渗透平台**，不是单一 agent：Next.js Webapp + FastAPI Agent（LangGraph）+ Recon Orchestrator + Neo4j 攻击面图 + PostgreSQL + MCP Kali 沙箱 + GVM/OpenVAS + CypherFix 代码修复。
- 核心资产模型是 **Neo4j 攻击面图**：Domain/Subdomain/IP/Port/Service/URL/Parameter/Technology/CVE/Vulnerability 等节点与关系，所有 ENTITY 带 `user_id + project_id` 实现租户隔离（`docs/readmes/GRAPH.SCHEMA.md#L11-L24`）。
- **源码/黑盒差异**：README 徽章标注 BLACK-BOX/WHITE-BOX，但 OSS 代码里的白盒能力主要是 `agentic/code_intel/`（CodeFix 用）与语言/框架技能；未发现 source→sink 的独立 SAST 引擎，攻击面仍以黑盒 recon 图为主（whitebox 模式在 wiki，doc_claimed）。
- 图的 schema 是**单一声明**：`graph_db/schema_sections.md` 生成 `schema_catalog.py`、`schema_keys.py` 与 `render_schema()`；当前 45 个 `CREATE CONSTRAINT`、77 个索引、41 条 legacy drop（`GRAPH.SCHEMA.md#L27-L88`）。
- Agent 是 **LangGraph ReAct**：`initialize → think → execute_tool/execute_plan → generate_response`，带 phase 状态机（`informational → exploitation → post_exploitation`）与人工审批节点（`agentic/orchestrator.py#L1-L6`、`#L54-L70`）。
- 工具面是 **MCP 原生**：每个 Kali 沙箱内跑 network_recon、nuclei、metasploit、nmap、playwright 等 MCP server，另有 `redagraph`（图查询）与 `redamon`（proxy_brain 流量 SDK）；Agent 通过 `langchain_mcp_adapters` 连接（`agentic/tools.py#L22`、`mcp/servers/`）。
- 验证不是单点 verifier，而是**多道门**：ROE 预分发门（禁工具/阶段/侦察预算）、阶段切换审批、工具确认、run 级进程回收、报告里的 `agentVulnerabilities.proven` 统计。对“PoC 验证门”的严格程度弱于 Shannon/Xalgorix/CyberStrike。
- 流量证据是**一等公民**：TrafficMind/mitmproxy 把请求写入 `captured_http_transactions`，`proxy_search`/`proxy_get`/`proxy_sitemap`/`proxy_grep`/`proxy_diff`/`proxy_to_curl` 供 agent 检索与回放（`agentic/traffic_tools.py#L132-L361`）。
- 权限模型完整：多用户/多租户、RBAC、Rules of Engagement、append-only audit、run credential（15 分钟）、`REDAMON_CTX` 签名租户标签、docker-broker 过滤 Docker socket（`mcp/servers/redamon.py#L1-L18`）。
- 部署重：无 OpenVAS 也要 8 个容器（webapp/postgres/neo4j/agent/recon-orchestrator/docker-broker/plugin-runner/plugin-gateway）+ 每人一个按需 Kali 沙箱；最低 7 GB RAM、80 GB 磁盘（`README.md#L142-L154`）。
- 这是六个项目里**最接近 ARTEX 产品形态**的一个：图、证据、报告、RBAC、审批、多租户都有；代价是技术栈庞杂、耦合深，直接移植不现实。

## 架构与执行流

```text
Browser -> Next.js webapp :3000
  -> Agent (FastAPI + LangGraph) :8090 -> Neo4j / Postgres / LLM
  -> Recon Orchestrator :8010 -> recon container / GVM / GitHub hunt
  -> MCP (per-person Kali sandbox)
       network_recon :8000 | nuclei :8002 | metasploit :8003 | nmap :8004
       playwright | redagraph | redamon(proxy_brain)
  -> TrafficMind (mitmproxy) -> captured_http_transactions
  -> CypherFix triage -> CodeFix -> GitHub PR
```

1. **Recon**：`recon` 容器按阶段跑子域（crt.sh/HackerTarget/Subfinder/Knockpy）→ DNS → 端口（Naabu）→ HTTP（Httpx）→ 技术指纹（Wappalyzer）→ 资源枚举（Katana/Hakrawler/GAU/ParamSpider/Kiterunner/jsluice/FFuf/Arjun/OpenAPI）→ Nuclei；可选 GVM、GitHub secret hunt、TruffleHog（`docs/readmes/ARCHITECTURE.md#L96-L152`）。
2. **图写入**：每个阶段的 JSON 归一化后 MERGE 到 Neo4j；约束/索引在每次 scan container 启动与每次 graph 调用时 `init_schema` 幂等执行（`GRAPH.SCHEMA.md#L74-L88`）。
3. **Agent**：Webapp 通过 WebSocket 把用户目标/指令送入 Agent；Agent 用 `query_graph`/`graph_summary` 读图，用 MCP 工具做验证与利用；阶段切换需人工审批。
4. **Fireteam**：`fireteam_deploy_node` 把任务分给并行 specialist，`fireteam_collect_node` 汇总；每个 member 复用同一 `execute_tool_node`/`execute_plan_node`，因此 ROE 门对所有路径一致（`roe_gate.py#L1-L9`）。
5. **后处理**：CypherFix triage 去重/排序 → CodeFix agent 克隆仓库、11 个代码工具定位修复 → GitHub PR；报告 `report_summarizer` 生成 executive/risk/findings/attack-surface 等叙述。

## Agent 角色与编排

| 角色 | 实现 | 说明 |
|---|---|---|
| 主 Agent | `agentic/orchestrator.py` LangGraph | ReAct + phase + approval + plan wave |
| Fireteam 成员 | `fireteam_member_graph.py` | 并行 specialist，共享图与工具执行节点 |
| CypherFix triage | `agentic/cypherfix_triage/` | 去重、按可利用性排序、生成 evidence |
| CodeFix | `agentic/cypherfix_codefix/` | 克隆/索引/改代码/开 PR |
| Recon Orchestrator | `recon_orchestrator/` | 容器生命周期、SSE 日志、Docker SDK |
| 审批人 | `approval_nodes.py` | phase transition 审批 + 问题回答 + 工具确认 |

- 编排是**图状态机**而非自由对话：`think_node` 产出 plan，`execute_plan_node` 逐 wave 执行，`execute_tool_node` 单工具执行；`tool_confirmation_nodes` 对危险工具二次确认。
- `AgentState` 包含 `phase`、`phase_history`、`todo`、`execution_trace`、`pending approval`、`fireteam` 等；checkpoint 默认 `MemorySaver`，`PERSISTENT_CHECKPOINTER=true` 时换 Postgres saver（`orchestrator.py#L72-L75`）。
- 这不是“无限自主”：阶段推进要人批，危险工具要确认，ROE 门可拒绝；设计目标是“human-on-the-loop”。

## 工具/MCP/技能

- **MCP server**：`mcp/servers/` 下 `network_recon_server.py`、`nuclei_server.py`、`metasploit_server.py`、`nmap_server.py`、`playwright_server.py`、`redagraph.py`、`redamon.py`；每个 server 独立进程/端口，Kali 沙箱内按人隔离。
- **工具注册**：`agentic/tools.py` 用 `MultiServerMCPClient` 聚合 MCP 工具，并叠加 `TOOL_REGISTRY`（`execute_nmap`、`execute_nuclei`、`kali_shell` 等内建包装）；系统 MCP server 的 `tools=[]`，由 `TOOL_REGISTRY` 负责渲染（`agentic/tools.py#L294-L355`）。
- **工具类别**：网络侦察、Nuclei、Metasploit、Nmap、Playwright、图查询（`query_graph`/`graph_schema`/`graph_summary`）、tradecraft 检索、代码分析、流量代理（`proxy_*`）、wordlists、job_spawn。
- **技能**：`agentic/skills/` 与 `agentic/community-skills/` 共 40+ Markdown（AD、云、API、框架、后渗透、协议、漏洞类）；`skill_loader` 按 phase/工具选择注入。
- **插件平台**：`docker-compose.plugins.yml` 的 plugin-runner/plugin-gateway 支持用户 MCP 插件；`mcp_registry.py` 管理 system/user server 与 Bearer/OAuth。
- **CypherFix 工具**：11 个 code-aware 工具（read/grep/glob/edit/patch/test 等），在隔离 sandbox 内改代码，产出 PR。

## 记忆与知识

| 面 | 实现 | 说明 |
|---|---|---|
| 攻击面图 | Neo4j | 资产/服务/漏洞/关系，多租户 |
| 会话 | Postgres + checkpointer | chat history、plan、phase、approval |
| Tradecraft | Postgres `tradecraft` store | 可检索的攻防知识条目 |
| 代码索引 | `agentic/code_intel/` | CodeFix 的仓库索引/定位/账本 |
| 报告证据 | `captured_http_transactions` + findings | 请求/响应与 finding 关联 |

- 图的 schema 文档不再是“人读列表”，而是 `render_schema()` 生成的机器可读目录；agent 通过 `graph_schema` 工具获取当前 schema，避免把 schema 写死在 prompt（`GRAPH.SCHEMA.md#L27-L60`）。
- `query_graph` 只允许只读 Cypher；写操作由专用工具/流程完成，降低 agent 破坏图的风险。
- 知识不是向量 RAG，而是**结构化图 + 技能文档 + tradecraft 表**；这与 ARTEX 的 `knowledge/` + `kb/` 路线不同，但可以互补。

## 证据/流量/报告

| 面 | 现状 | 证据 |
|---|---|---|
| 流量 | TrafficMind/mitmproxy 写 `captured_http_transactions`；`proxy_search` 支持方法/状态/主机/正则过滤 | `agentic/traffic_tools.py#L132-L161` |
| 回放 | `proxy_get` 取请求/响应；`proxy_to_curl` 生成可复制 curl；`proxy_diff` 对比两次事务 | `#L161-L361` |
| 参数 | `proxy_params` 提取参数；`proxy_grep` 全库正则；`proxy_query` 受限 SQL 聚合 | `#L234-L418` |
| 报告 | `report_summarizer.py` 用 LLM 生成 executiveSummary/scope/risk/findings/attackSurface/recommendations 六段叙述 | `report_summarizer.py#L18-L39` |
| 证明 | 报告统计 `agentVulnerabilities.total` 与 `agentVulnerabilities.proven`，把 agent 实测与 scanner 发现分开 | `report_summarizer.py#L55` |

- 流量工具的租户边界很强：`REDAMON_CTX` 签名标签 + `REDAMON_RUN_CREDENTIAL`（15 分钟）+ `X-Redamon-Run`；沙箱内 `redamon` 模块不持有 DB 凭据，只走 agent 的 `/traffic/exec`/`/traffic/replay`（`mcp/servers/redamon.py#L1-L18`）。
- 报告叙述是“结构化数据 → LLM 文案”，但 evidence 仍来自 graph/finding；需要防止 LLM 把未验证的 scanner 发现写成 confirmed。
- CypherFix 的 evidence 在 `agentic/cypherfix_triage/evidence.py`，用于把 finding 与代码位置/修复关联。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 多租户 | 所有 ENTITY 带 `user_id + project_id`；RBAC + 邀请/重置/共享测试覆盖 | `GRAPH.SCHEMA.md#L21-L23`、`testing/e2e/tests/rbac*.spec.ts` |
| ROE 门 | 工具类别禁用（brute_force/dos/social_engineering/exploitation）、阶段顺序、侦察预算、companion tools 联动 | `roe_gate.py#L28-L90` |
| 审批 | phase transition 审批 + 工具确认 + fireteam 确认 | `approval_nodes.py#L23-L46` |
| 沙箱 | 每人一个 Kali 沙箱，按需启动、20 分钟空闲停止；docker-broker 只允许已知工具镜像 | `README.md#L152-L154` |
| 进程回收 | run 标签 + `/redamon/runs/stop`，SIGTERM→SIGKILL；Metasploit 是共享进程例外 | `mcp/servers/_run_registry.py#L1-L21` |
| 凭据 | run credential 15 分钟；`INTERNAL_API_KEY` 只在 agent；沙箱无 DB 凭据 | `redamon.py#L1-L18` |
| 出网 | 每个沙箱有 tunnel manager（:8015），由 agent 推送个人隧道配置 | `mcp/kali-sandbox/entrypoint.sh#L1-L22` |

结论：RedAmon 的权限模型是六个项目里最完整的；但“ROE 门”是**工具级**，不是证据级——它不验证 finding 是否真实，只限制能做什么。PoC 验证仍要靠 agent 自证 + 报告 `proven` 标记。

## UI/API/部署

- **UI**：Next.js `webapp`，图可视化（2D/3D）、扫描进度、findings、报告、RBAC 管理、CypherFix PR 视图；通过 REST + SSE/WebSocket 与后端通信。
- **API**：Agent `:8090`（WebSocket/REST）、Recon Orchestrator `:8010`（REST + SSE）、Neo4j `:7474/:7687`、Postgres `:5432`；MCP server 端口 8000/8002/8003/8004。
- **部署**：`./redamon.sh` 启动 compose；无 OpenVAS 8 容器，有 OpenVAS 再加 4 个运行时 + 8 个一次性 feed 初始化；最低 7 GB RAM（`README.md#L142-L154`）。
- **模型**：OpenAI/Anthropic/Local（Ollama/vLLM/LM Studio）/OpenRouter/Bedrock，支持 400+ 模型（README 声明）。
- **CI/验证**：XBOW 101/104（97.1%）为项目自报，附带 raw session + walkthrough（`README.md#L49`，doc_claimed）；仓库内有 `testing/`、`tests/fixtures/rbac_matrix` 等回归资产。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `master` | `a9476576fb2d2cc4c461f79405a1fcb10671cd27`（2026-12-10） | 默认分支，8.0.5 release |
| `feat-ai-attack-surface-e2e-validation` | `500c9dce0199fa58f5b2aaaee6b1a7b3211f0cc4`（2026-06-22） | AI Gauntlet v5：garak/PyRIT/Giskard/promptfoo，针对 LLM 攻击面 |
| `feat/memory-governor` | `2941d1a6e859b6fce09e8ec838070eeb2516e791`（2026-07-04） | RAM 感知的内存治理，防宿主 OOM |
| `feat/web-cache-poisoning` | `af311b96fd35eb53bf12a5c3d7fcd1f27395fde2`（2026-06-30） | Web Cache Poisoning & Deception 侦察模块 |
| `feature/add-dalfox` | `dde82104c65ed4ca9fd9a4c7a53b268057ce0880`（2026-03-28） | 引入 dalfox XSS 扫描 |

分支以功能线为主，且大量功能先在分支验证再合入 master；`feat-ai-attack-surface-e2e-validation` 与 `feat/memory-governor` 是理解 8.x 演进的关键。

## ARTEX 映射表

| ARTEX 面 | RedAmon 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| 资产/攻击面图 | Neo4j + `graph_db/schema_*` | 单一 schema 声明、租户字段、MERGE 身份键、幂等 DDL | 高价值；ARTEX 可借鉴 schema catalog/render 模式 |
| `agent/` 编排 | LangGraph phase + approval + plan wave | phase 状态机、工具确认、fireteam 并行 | 高价值；ARTEX 已有 planner，可补审批/phase |
| `traffic/` + `evidence/` | TrafficMind `captured_http_transactions` + `proxy_*` | 事务检索、diff、curl 导出、租户签名 | 高价值；与 ARTEX traffic store 最接近 |
| `report/` | `report_summarizer.py` + PDF/HTML | 六段式报告、proven 统计、CVE/CWE/CAPEC 叙述 | 高价值；注意 LLM 文案不得越过证据 |
| `mcphttp/`、`mcpx/` | MCP servers + `MultiServerMCPClient` | 多 server 聚合、系统/用户 MCP 分层、Bearer/OAuth | 高价值；ARTEX 可对齐 server 生命周期 |
| `sandbox/` | Kali sandbox + docker-broker | 每人沙箱、工具镜像白名单、空闲回收 | 高价值；但资源开销大 |
| `guard/`、权限 | ROE gate + RBAC + approvals | 工具类别/阶段/预算三门 | 最高价值；ARTEX 的 guard 可直接映射 |
| `knowledge/`、`kb/` | `agentic/skills` + tradecraft | 技能文档分类、按 phase 注入 | 中价值；RedAmon 无向量检索 |

## 采用建议

1. **优先采用**：ROE 门的“工具类别 + 阶段顺序 + 侦察预算”三件套；ARTEX 的 guard 可以按同一模型扩展，且实现成本低。
2. **优先采用**：run credential + 签名租户标签 + 进程回收；ARTEX 的 sandbox/toolrunner 可补“每次 run 的短时凭据”。
3. **优先采用**：图 schema 单一声明与 `render_schema()`；ARTEX 的 db schema 可生成 agent 可读目录，避免 prompt 漂移。
4. **选择性采用**：TrafficMind 的事务检索/diff/curl 导出；ARTEX traffic 已有存储，补查询 DSL 即可。
5. **不要照搬**：8+ 容器全家桶、Neo4j + Postgres 双库、Next.js 4231 文件；ARTEX 的技术栈与部署约束不同。
6. **必须补强**：RedAmon 的 finding 仍主要靠 agent 自证；ARTEX 若采用其报告链路，应加独立 verifier（参考 Xalgorix/CyberStrike）。

## 证据索引

- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:docs/readmes/ARCHITECTURE.md#L96-L152` — 五阶段数据流与容器拓扑。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:docs/readmes/GRAPH.SCHEMA.md#L11-L24` — 租户隔离与攻击面建模原则。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:docs/readmes/GRAPH.SCHEMA.md#L74-L88` — 45 constraint/77 index/legacy drop。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator.py#L1-L6` — ReAct + phase + checkpoint 定位。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator.py#L54-L75` — LangGraph 节点与 checkpointer。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/roe_gate.py#L1-L52` — 统一 ROE 门与工具类别/阶段/预算。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/nodes/approval_nodes.py#L23-L46` — phase transition 审批节点。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/traffic_tools.py#L132-L161` — `proxy_search`/`proxy_get` 事务检索。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/traffic_tools.py#L325-L361` — `proxy_to_curl` 证据导出。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:mcp/servers/redamon.py#L1-L18` — proxy_brain 的无 DB 凭据/租户标签设计。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:mcp/servers/_run_registry.py#L1-L21` — run 标签与进程回收。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:agentic/orchestrator_helpers/report_summarizer.py#L18-L39` — 六段式报告 schema。
- `samugit83/redamon@a9476576fb2d2cc4c461f79405a1fcb10671cd27:mcp/kali-sandbox/entrypoint.sh#L1-L22` — 沙箱启动与 tunnel manager。
