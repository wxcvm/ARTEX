---
id: deadend
name: deadend-cli
tier: A
repo: https://github.com/straylabs-ai/deadend-cli
local_path: D:/渗透/ref-index/repos/straylabs-ai__deadend-cli.git
pinned_sha: "34e8371739d70b24034e2fa47f64350e7f7743d3"
license: AGPL-3.0
status: ok
family: [web-api, autonomous]
branch_summary: "8 分支：default 1 / feature 1 / other 6"
capabilities:
  recon: 2
  web: 3
  api: 2
  network: 1
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 2
  reporting: 2
  knowledge: 2
  sandbox: 2
  ui: 2
  benchmark: 3
  mcp: 0
  skills: 1
confidence: code_verified
---

# deadend-cli

> 一句话：以 ADaPT 递归分解 + 置信度策略驱动的 Web 渗透 agent，Python/pydantic-ai 后端 + OpenTUI 终端前端经 stdio JSON-RPC 通信，Docker 沙箱跑 Playwright/自定义 Python payload。

## 结论摘要

- 架构是 **ADaPT（As-Needed Decomposition and Planning）**：supervisor 把目标分解成原子子任务，planner 递归 expand，executor 按 confidence 决定 fail/expand/refine/validate，验证门通过才停。
- 前端/后端分离：`cli/deadend`（Bun + OpenTUI）通过 **stdio JSON-RPC** 拉起并驱动 `deadend_cli/deadend_agent`（Python + pydantic-ai）。
- 工具面聚焦 Web：Playwright 浏览器、HTTP requester、Python interpreter、shell、AVFS 虚拟文件系统、webapp analyzer、code RAG。
- 证据/报告：context engine 记录每次 attempt（payload/result/reason）与 execution（action/target/technique/params/status），reporter 直接写 Markdown 报告到 AVFS。
- 基准：README 声称 XBOW 104 挑战约 80%、Kimi K2.5 全量约 US$122；**属 self-reported，无独立复核**，本页标 doc_claimed。
- 许可证 **AGPL-3.0**：只做设计摘要，不复制代码。
- 项目 README 顶部注明"数月未发新版，正在做 pro harness"，说明开源版处于维护/停滞状态。

## 架构与执行流

```
OpenTUI CLI (cli/deadend, Bun/TS)
   │ stdio JSON-RPC (initialize / instantiate_agent / subscribe_events / interrupt)
Python agent server (deadend_cli/deadend_agent, pydantic-ai)
   ├─ SupervisorAgent — 分解目标、判完成
   ├─ Planner — 递归 expand TaskNode（task/status/confidence）
   ├─ Executor — 按 confidence 选择策略
   ├─ Specialized agents: request / shell / python / browser / authenticator / webapp_analyzer / memory / reporter / validator / judge
   ├─ SandboxManager — Docker 容器执行命令
   └─ ContextEngine — facts / attempts / executions / task graph
```

一次评估：

1. CLI `instantiate_agent(target, provider, model, workspace)` → Python 端创建 ADaPT 根任务。
2. Recon/threatmodel agent 先做目标画像，生成初始 TaskNode 树。
3. Planner 用 LLM 把高层任务 expand 成子任务，每节点带 `confidence_score`（0–1）。
4. Executor 按阈值决策：<20% fail、20–60% expand、60–80% refine、>80% validate（README L68）。
5. 子 agent 执行：HTTP/Playwright/Python/shell，结果写 ContextEngine（DiscoveredFact/AttemptRecord/ExecutionRecord）。
6. ValidationGate 依次跑 flag / judge 等策略；`stop=true` 才结束，否则回到 planner。
7. Reporter 汇总 findings，用 `write_workspace_file` 直接写 Markdown 到 AVFS。

## Agent 角色与编排

- **SupervisorAgent**：只做分解与判定，输出 `SupervisorOutput{task_achieved, confidence_score, detailed_summary, proofs}`；自己不执行工具（`supervisor_agent.py#L18-L44`）。
- **ADaPTAgent**：递归 agent，维护 task hash → attempt/best confidence；支持子任务重试与最优结果保留（`architecture.py#L38-L85`）。
- **Planner**：把任务展开成 `TaskNode` 树；节点字段 task/status/confidence_score，children 可递归（`components/planner.py#L12-L60`）。
- **Executor**：按 confidence 选择 validation strategies；输出 LogEvent/ResultEvent/ValidationStopEvent。
- **专用 agent**：`request_agent`（HTTP）、`shell_agent`、`python_interpreter_agent`、`browser`（Playwright）、`authenticator`（登录/JWT/cookie）、`webapp_analyzer`、`memory_agent`、`reporter`、`validator`、`judge`。
- **人类介入**：CLI 有交互式 prompt，但 agent 循环基本自主；没有 per-tool approval 体系，只有 `interrupt` RPC 可中止。

## 工具/MCP/技能

- **Web/HTTP**：Playwright requester（cookie/session/auth 复用）、`send_payload`、`is_valid_request_detailed`、`refresh_auth_context`、`validate_auth_context`。
- **执行**：Docker sandbox shell、Python interpreter（`run_python_file`）、AVFS list/read/write/grep。
- **分析**：webapp analyzer、source_code_browser、webapp_code_rag、code_indexer（tree-sitter 分块 + sqlite 向量/RAG）。
- **MCP**：无 MCP server/client；工具是 pydantic-ai Tool 注册。
- **技能**：无 SKILL.md/技能目录；方法论在 `deadend_prompts/src/deadend_prompts/*.jinja2` 系统提示与 `_vulnerability_playbooks.jinja2` 中，属 prompt-pack 而非可插拔 skills。capabilities.skills 记 1。

## 记忆与知识

- **ContextEngine**：内存中的任务图 + `DiscoveredFact`（category/key/value/details/source_task/confidence/actionable）+ `AttemptRecord`（payload/result/reason/timestamp）+ `ExecutionRecord`（action/endpoint/technique/params/status/key_finding）。这是 agent 间共享的"作战记忆"（`context_engine.py#L29-L102`）。
- **RAG**：`rag/sqlite_connector.py` + `rag/sqlite_models.py` + `embedders/` 把源码/文档切块、嵌入、检索；`webapp_code_rag` 工具供 agent 查询。
- **Memory agent**：专门代理把重要发现写入 memory 文件；`data/memory/reusable_credentials.json` 存可复用凭据模板。
- **持久化**：会话/工作区在 `~/.deadend`（config.json）与 workspace；没有跨 engagement 的长期记忆库。
- **结论**：记忆是"单次 engagement 的上下文引擎 + 源码 RAG"，不是跨项目知识图谱；优点是 attempt/execution 记录非常细，适合复盘。

## 证据/流量/报告

- **证据**：AttemptRecord/ExecutionRecord 记录 payload、参数、响应摘要、confidence；reporter 把它们整理成 markdown。
- **流量**：Playwright 抓请求/响应；HTTP requester 保存 raw request/response；没有统一代理历史面板。
- **报告**：`ReporterAgent` 有 `write_workspace_file`，在 LLM 调用中直接写报告文件（`reporter.py#L44-L80`）；报告模板在 `deadend_prompts/reporting_template.instructions.jinja2`。
- **基准**：`benchmarks/run_xbow_benchmark*.sh` + `benchmarks-results/xbow` 保存 ANSI 结果；README 的 80%/$122 为 self-reported（doc_claimed）。

## 沙箱/权限/安全

- **Docker sandbox**：`SandboxManager` 管理多个 Docker 容器，默认 `ubuntu:latest`、`network_name="host"`；每个 sandbox 有独立 UUID 与生命周期（`sandbox_manager.py#L18-L80`）。
- **Python interpreter sandbox**：`simple-python-interpreter-sandbox` 限制 Python 执行。
- **范围**：CLI 有 `--target` 与 agent 内 scope 上下文；没有集中 scope guard/egress 过滤，主要靠 prompt 与 Docker 网络。
- **审批**：无 per-tool approval；只有 interrupt。README 的 "hacker mode requires approval" 指 shell 命令确认，实现上需进一步核验（标 [?]）。
- **凭据**：`auth_resolver` 支持 basic/json/JWT/cookie，凭据存 workspace；没有加密存储说明。
- **风险**：host 网络 + 无审批 + AGPL；只适合隔离实验环境。

## UI/API/部署

- **UI**：OpenTUI（`@opentui/core`）终端界面，`cli/deadend/src/ui/*`；含 banner/theme/chat/perm modal 等。
- **API**：CLI ↔ Python 的 stdio JSON-RPC（`initialize`、`instantiate_agent`、`subscribe_events`、`interrupt`、`get_agent_tasks`、`get_validation_config`）；`agent_api` 分支曾加 HTTP server，但主线未合入。
- **部署**：`install.sh` 下载预编译 CLI + RPC server 到 `~/.cache/deadend/server`；依赖 Docker、Playwright；开发用 `uv sync` + `bun run dev`。
- **配置**：`~/.deadend/config.json`，模型 key 形如 `provider:model`（LiteLLM 命名）；支持 Kimi/Claude/GLM/DeepSeek/OpenAI。

## 重要分支

- `feat/test`（feature，+39/-2，2 文件）：sandbox 改动，涉及 Docker 沙箱行为，值得对照主线 sandbox_manager。
- `agent_api`（+24 文件，ahead 1/behind 74）：为 Agent 增加 HTTP server，是"CLI-only → 服务化"的探索；未合并，说明官方仍坚持 stdio RPC。
- `agent_iteration`/`benchmark_changes`（ahead 0/behind 48/29，无 diff）：元数据缺失，无法判断内容。
- 其余为分支快照/实验，无 ARTEX 相关目录变更。

## ARTEX 映射表

| deadend 组件 | ARTEX 对应模块 | 可复用点 |
|---|---|---|
| ADaPTAgent + Planner TaskNode | `agent/` + `agent/chainskel` | 递归任务分解、confidence 阈值策略 |
| SupervisorAgent | `agent/` | 只判定不执行的 supervisor 角色 |
| ContextEngine facts/attempts/executions | `session/` + `knowledge/` | 细粒度 attempt/execution 记录模型 |
| ValidationGate 策略链 | `report/` + `evidence/` | flag/judge 可插拔验证策略 |
| Docker SandboxManager | `sandbox/` | 多 sandbox 生命周期、容器执行 |
| Playwright requester + auth_resolver | `toolrunner/` + `intercept/` | 会话/cookie/JWT 复用 |
| RAG sqlite + code_indexer | `knowledgeindex/` + `kb/` | tree-sitter 分块 + 向量检索 |
| ReporterAgent | `report/` | agent 直接写 Markdown 报告的路径 |
| OpenTUI CLI + stdio RPC | `desktop/` + `server/` | 前后端分离的终端 UI 协议 |

## 采用建议

1. **ADaPT 的 confidence 策略值得借鉴**：把"失败/扩展/细化/验证"四档阈值写进 ARTEX agent 的 planner，可避免无效重试；但阈值需按模型校准。
2. **ContextEngine 的 AttemptRecord/ExecutionRecord 结构可直接映射到 ARTEX `session/` 的事件模型**：payload/result/reason/technique/status 比单纯 tool log 更适合复盘。
3. **ValidationGate 策略链**：把"flag 检测 / LLM judge / 证据完整性"做成可插拔策略，末尾短路；ARTEX `report/` 可复用。
4. **Docker SandboxManager 的 host 网络是风险点**：ARTEX `sandbox/` 应采用默认 bridge + egress 白名单，不要照搬 host。
5. **stdio JSON-RPC 前后端分离**适合桌面端：ARTEX `desktop/` 若是 Electron/Tauri，可借鉴其 RPC 类型与事件流；但需补审批与超时。
6. **AGPL 合规**：只借鉴架构与数据模型；代码复制需开源 ARTEX 对应部分，需单独评估。

## 证据索引

1. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:README.md#L61-L84` — feedback-driven、两阶段、supervisor-subagent、confidence 策略。
2. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:README.md#L91-L96` — XBOW 104 挑战 ~80%、$122 的 self-reported 结果。
3. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/agents/supervisor_agent.py#L18-L44` — SupervisorOutput 与 supervisor 职责。
4. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/agents/architecture.py#L38-L85` — ADaPTAgent 递归分解。
5. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/agents/components/planner.py#L12-L60` — TaskNode 与 Planner.expand。
6. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/agents/components/validation_strategies.py#L41-L113` — ValidationVerdict/ValidationInput/策略配置。
7. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/context/context_engine.py#L29-L102` — DiscoveredFact/AttemptRecord/ExecutionRecord。
8. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/sandbox/sandbox_manager.py#L18-L80` — Docker SandboxManager 与 host 网络。
9. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:deadend_cli/deadend_agent/src/deadend_agent/agents/reporter.py#L44-L80` — ReporterAgent 与 write_workspace_file。
10. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:cli/deadend/src/runtime/deadend-rpc-client.ts#L21-L77` — stdio JSON-RPC 客户端与 interrupt/instantiate。
11. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:cli/deadend/package.json#L17-L19` — OpenTUI 依赖。
12. `straylabs-ai/deadend-cli@34e8371739d70b24034e2fa47f64350e7f7743d3:benchmarks/run_xbow_benchmark.sh` — XBOW 基准运行脚本（路径级证据）。