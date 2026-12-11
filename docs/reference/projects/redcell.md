---
id: redcell
name: Redcell
tier: A
repo: https://github.com/martian56/redcell
local_path: D:/渗透/ref-index/repos/martian56__redcell.git
pinned_sha: "8f5bc49eab32659125983195c60b58d46901493b"
license: MIT
status: ok
family: [network-kill-chain, langgraph]
branch_summary: "34 分支：default 1 / feature 2 / fix 4 / dependabot 23 / other 4"
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 0
  cloud: 0
  mobile: 2
  c2: 1
  post_exploit: 2
  evidence: 3
  reporting: 3
  knowledge: 2
  sandbox: 3
  ui: 3
  benchmark: 0
  mcp: 0
  skills: 0
confidence: code_verified
---

# Redcell

> 一句话：把"编排器 + 执行器"两级 LangGraph agent、Kali 容器、浏览器、反弹 shell、 pivot、证据面板和 PDF/JSON/SARIF 报告串成一台可中断可续跑的渗透控制台。

## 结论摘要

- Redcell 是 Python 3.12 后端（FastAPI + arq worker + PostgreSQL + Redis + SeaweedFS/MinIO）加 React/Vite 操作台的完整平台，不是单机 CLI。
- 执行引擎是 LangGraph 的 `plan -> act -> plan` 状态机：orchestrator 只做规划与派单，executor 真正跑命令；orchestrator 默认 40 步、executor 10 步、最多 3 个并发 executor。
- 状态持久化分两层：业务数据在 PostgreSQL 的 SQLAlchemy 模型；agent 循环状态用 LangGraph `AsyncPostgresSaver` 以 `thread_id = run_id` 每步落盘，崩溃/重启可从中断点续跑。
- 人类介入有两条通道：`ask_operator`（问答，600 秒超时）和 interception gate（autonomous / rules / approve-each，超时自动批准）；另可随时 pause/stop/interrupt。
- 证据面较完整：findings 支持 candidate/verified/dismissed、文件绑定、代理请求/响应证据；报告输出 PDF + JSON + SARIF 三种格式。
- 没有内建 benchmark、MCP server 或技能包；能力重点在"可运营的渗透平台"而不是研究框架。
- 许可证 MIT（LICENSE 正文），采用时可移植设计，代码复制需按 MIT 保留版权声明。

## 架构与执行流

```
React/Vite 操作台
  │ REST + WebSocket
FastAPI（apps/api，无状态）
  │ PostgreSQL（业务状态）
  │ Redis（arq 队列 + pub/sub）
arq worker（apps/worker）
  └─ LiveRunner（LangGraph + LiteLLM）
       ├─ orchestrator agent（规划/派单/记录）
       ├─ executor agents ×3（真实工具调用）
       └─ ExecutionBackend：LocalDocker(Kali) / SSH(VPS) / Sim
```

一次 run 的路径：

1. 操作台创建 session（scope/targets/ROE/provider/model）→ 创建 run → API 入队 `run_engagement`。
2. worker 启动 `LiveRunner.run()`：加载 session、启动执行后端、按 kind 决定是否挂载源码或种入 hosts。
3. `_orchestrate()` 编译 StateGraph：`plan` 调 LLM 产出 tool calls，`act` 分发；`finish` 或步数耗尽时结束。
4. `plan` 每步先 `_gate()` 处理 pause，再 drain operator steer 与 executor 报告，然后调用 `ORCHESTRATOR_TOOLS`。
5. `delegate` 起 `asyncio` executor task；executor 循环最多 `MAX_EXEC_STEPS=10` 次，每次 `EXECUTOR_TOOLS`，命令走 scope 检查与 NoiseGovernor 限速后进入 Kali 容器。
6. 结束后进入 Reporting 阶段，写 run 状态、发通知、抽取 engagement memory。
7. 报告生成独立任务：汇总 session/findings/hosts/loot/intel，由 LLM 写 narrative，再渲染 PDF/JSON/SARIF 并存对象存储。

关键代码证据：`runner.py#L402-L466` 的图定义与 checkpoint 恢复；`runner.py#L468-L516` 的 plan/act；`execution.py#L100-L124` 的 Kali 容器启动。

## Agent 角色与编排

- **Orchestrator**：唯一持有全局视野的 agent；工具包括 `delegate`、`set_phase`、`await_executors`、`record_finding/loot/host/entity`、`save_file/load_file`、`start_listener`、`shell_exec`、`open_pivot/close_pivot`、`ask_operator`、`finish`（`tools.py#L6-L258`）。
- **Executor**：由 `delegate(agent, objective)` 创建，继承 orchestrator 的 parent_id，在 `agents` 表登记、在 `shells` 表登记一个 tool shell；可用 `run_command`、`report`、`browser_*`、`nmap_scan/nuclei_scan/web_discover/msf_search/msf_run`、`shell_exec`、`mobile`、记录类工具。
- **并发控制**：最多 3 个 executor 同时运行，超出返回 `at_capacity`；orchestrator 用 `await_executors` 阻塞收集。
- **会话类型**：`engine/kinds/` 提供 network / code / mobile / osint / general 等 kind，每种定义自己的 orchestrator/executor system prompt、是否 `seeds_hosts`、是否 `mounts_source`。
- **人类角色**：操作员可通过 chat 注入 `[Operator steer]` / `[URGENT Operator steer]`，可暂停、停止、打断当前命令；interception 模式可逐工具审批。

## 工具/MCP/技能

- **结构化工具**：nmap、nuclei、目录/虚拟主机发现、Metasploit search/run 各自解析输出并直接写攻击面或 findings；`run_command` 兜底任意 shell 命令。
- **执行后端**：`LocalDockerBackend` 以 `--network host` 启动 Kali 容器并 `docker exec`；`SSHBackend` 连远程 VPS；`SimBackend` 提供离线 canned 输出（`execution.py#L80-L124`）。
- **浏览器**：agent 驱动 Kali 内 Chromium，操作员可接管/归还（`_watch_browser_control` / `browser_*` 工具）。
- **MCP**：未发现 MCP server/client 实现（`mcp` 仅出现在 `.gitignore`/`.dockerignore`，无代码）；扩展点是 Python 工具函数而非 MCP。
- **技能**：没有独立 skills 目录或 SKILL.md；能力由 kind 的 system prompt 与工具白名单表达。capabilities.skills 记 0。

## 记忆与知识

- **run 内进度**：`_prior_progress()` 把当前 session 的 findings/hosts/loot 汇总后注入系统消息，避免重复劳动。
- **executor 上下文**：`_delegate_context()` 把已知主机、服务、漏洞和**已回收凭据**交给新 executor，并明确要求做 credential reuse（`runner.py#L378-L400`）。
- **跨 run 记忆**：run 完成后 `_capture_engagement_memory()` 生成摘要，调用 embedding 写入 `memory` 表；下一 run 用 `search_similar` 取 3 条 memory + 3 条 knowledge 注入（`runner.py#L299-L368`）。
- **知识库**：`memory_repo.search_knowledge` 走 pgvector 风格的相似度检索，具体知识条目来源由运营方维护；代码里没有自带知识包。
- 结论：记忆是"engagement 级摘要 + 可选知识条目"，不是长期攻击知识图谱；跨项目复用能力中等。

## 证据/流量/报告

- **Findings**：字段含 title/severity/cvss/cwe/location/status/remediation/evidence_request/evidence_response；状态 candidate → verified/dismissed，报告排除 dismissed。
- **文件证据**：`save_file` 把容器内文件存入对象存储并绑定 finding；容器销毁后仍可在 Files 面板恢复。
- **流量证据**：proxy history（`proxy_entries`）与 `_capture_traffic()` 抓取 HTTP 工具/浏览器交互；interception 面板可查看和审批。
- **报告**：`generate_report()` 依次汇总 findings（含 proxy evidence）、hosts、loot、intel，LLM 写 narrative，再渲染：
  - PDF：ReportLab，含品牌/分类/联系方式/logo；
  - JSON：报告元数据 + 全量 findings/hosts/loot/intel；
  - SARIF：每条 finding 一个 rule + result，便于 CI 消费（`reporting/generate.py#L53-L137`）。
- **审计**：events 表记录 agent/tool/steer 事件；run 状态、通知、报告生成失败都落库。

## 沙箱/权限/安全

- **范围门**：`scope.in_scope()` 支持域名、通配符、CIDR、IPv4/IPv6 及十进制/十六进制/八进制 IP 归一化；空 scope 按设计视为不限制（`scope.py#L119-L144`）。
- **命令门**：`hosts_in_command()` 从自由命令中抽取 URL/裸 IP/FQDN，先查已知 host，再交 LLM scope judge 判断第三方；`is_destructive()` 拒绝 mkfs/dd 写盘/重定向到块设备等（`scope.py#L93-L150`）。
- **限速**：`NoiseGovernor` 按主机令牌桶，quiet/balanced/aggressive 三档，遇 429/503 指数退避（`governor.py#L5-L55`）。
- **认证与密钥**：cookie session + bcrypt；provider key/服务器凭据用 Fernet 加密存库；`REDCELL_SECRET_KEY` 必须更换。
- **容器**：Kali 容器与宿主隔离，但使用 host 网络；远程执行走 SSH；容器盘临时，只有 save_file 持久化。
- **人类审批**：interception 模式 autonomous（全放行）/ rules（字面/前缀/正则匹配后 allow/deny）/ approve（逐次审批，默认 300 秒超时自动批准）。这是"可运营"与"可失控"的分界线，采用时必须改成默认拒绝或缩短超时。

## UI/API/部署

- **UI**：React 18 + Vite + TypeScript，面板包括 AgentGraph、Chat、Terminal(s)、Browser、Findings、Loot、AttackSurface、Coverage、Intel、Proxy、Interception、Listeners、Files、Reports；WebSocket 推送 events/chat/shell/browser/notifications。
- **API**：FastAPI routers 覆盖 auth、ai、files、infra、interceptions、memory、notifications、reports、resources、settings、system、ws；`apps/api/app/main.py` 组装。API 不跑 agent，只入队并转发 Redis 流。
- **部署**：docker-compose 提供 dev / local / catch / targets 四种编排；生产用 Caddy 反代，只暴露 80/443；Postgres/Redis/MinIO/API/Web 均在内网；`deploy.sh` 交互式安装并生成 admin 密码。
- **本地靶场**：`docker-compose.targets.yml` 自带 DVWA、Juice Shop、WebGoat。
- **可观测性**：events + WebSocket + 通知；没有 OpenTelemetry/Tracing。

## 重要分支

- `feat/orchestrator-context`（+2944/-19）：engagement brief 与 assessment files 进 orchestrator 上下文，直接影响"计划输入"设计，值得对照。
- `fix/241-242-243`（+42/-10）：scope guard 的 LLM judge、计时器、UI 溢出修复；说明 scope judge 已在生产路径。
- `fix/live-console-chat-and-terminals`（+2945/-5）：实时控制台聊天与终端 scrollback，UI 可借鉴。
- `fix/scope-ip-lookup`（+41/-6）：允许攻击面中发现的 IP，涉及 scope 动态扩展语义。
- 其余 23 条为 dependabot，4 条 other 为文档/打包杂项，无独立功能价值。

## ARTEX 映射表

| Redcell 组件 | ARTEX 对应模块 | 可复用点 |
|---|---|---|
| LiveRunner LangGraph plan/act | `agent/` + `agent/chainskel` | plan/act 状态机、步数预算、executor 并发上限 |
| LangGraph AsyncPostgresSaver | `session/` + `db/` | 以 run_id 为 thread_id 的 checkpoint/resume |
| ExecutionBackend（Docker/SSH/Sim） | `sandbox/` + `toolrunner/` | 执行后端抽象、流式输出、容器生命周期 |
| ORCHESTRATOR_TOOLS / EXECUTOR_TOOLS | `tools/` + `toolrunner/` | 工具 schema 分层与角色白名单 |
| scope.py / governor.py | `guard/` + `egress/` + `network/` | 范围归一化、破坏性命令拒绝、按主机限速 |
| memory 摘要 + pgvector 检索 | `knowledge/` + `knowledgeindex/` | engagement 摘要写入与相似检索 |
| proxy/interception/findings | `intercept/` + `traffic/` + `evidence/` | 请求响应证据绑定 finding |
| reporting PDF/JSON/SARIF | `report/` | 三格式报告与品牌化 |
| React 操作台 | `web/` + `server/` | 多面板控制台与 WebSocket 事件流 |

## 采用建议

1. **优先移植 checkpoint 语义**：`thread_id = run_id` + 每步落盘 + `snap.next` 判断 resume，比自建 run 状态机更省事；注意 Windows ProactorEventLoop 与 psycopg async 不兼容（checkpoint.py 已显式报错）。
2. **采纳 scope 归一化与破坏性命令 denylist**：`scope.py` 的整数编码 IP 处理、通配符、CIDR 和 FQDN 过滤可直接作为 ARTEX `guard/` 的测试用例来源。
3. **采纳 NoiseGovernor**：按主机令牌桶 + 429/503 退避，符合 ARTEX 的 egress 节奏控制。
4. **谨慎移植 interception 默认超时自动批准**：生产应改成 timeout=deny，并保留 rules 模式做白名单。
5. **报告层可参考三格式拆分**：ARTEX `report/` 已有 SARIF，可对照其 JSON schema 与 PDF 版式；Redcell 的 narrative + findings + evidence_map 结构适合作为中间模型。
6. **不要复制 UI**：Redcell UI 绑定自身 API 类型；借鉴面板划分与 WebSocket 事件名即可。
7. **许可证**：MIT，复制代码需保留 copyright notice；ARTEX 若采用需在 NOTICE 中标注。

## 证据索引

1. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:README.md#L37-L77` — 多 agent 引擎、结构化工具、Kali 容器、浏览器、反弹 shell、pivot、报告与架构图。
2. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/runner.py#L402-L466` — LangGraph plan/act 图、Postgres checkpointer、resume 三种分支。
3. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/runner.py#L468-L555` — plan 节点的 steer/报告注入、act 节点工具分发、`finish` 语义。
4. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/runner.py#L763-L796` — executor 并发上限 3、后台 task、`await_executors`。
5. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/checkpoint.py#L22-L60` — AsyncPostgresSaver、thread_id/run_id、Windows 事件循环限制。
6. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/runner.py#L299-L368` — engagement memory 写入与相似检索。
7. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/runner.py#L1149-L1226` — interception gate 三种模式与超时自动批准。
8. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/scope.py#L119-L150` — in_scope、CIDR/通配符、破坏性命令 denylist。
9. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/governor.py#L5-L55` — 三档限速与退避。
10. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/reporting/generate.py#L53-L137` — PDF/JSON/SARIF 报告生成。
11. `martian56/redcell@8f5bc49eab32659125983195c60b58d46901493b:packages/core/redcell_core/engine/execution.py#L100-L124` — LocalDockerBackend 启动 Kali 容器（host 网络）。