---
id: strix
name: "Strix"
tier: S
repo: "https://github.com/usestrix/strix"
pinned_sha: "a760d50dcefd8ed112797cb04bde797184262420"
license: "Apache-2.0"
status: ok
family: [agent-harness, pentest-agent, multi-agent, sandbox]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 1
  cloud: 1
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 3
  reporting: 3
  knowledge: 2
  sandbox: 3
  ui: 3
  benchmark: 1
  mcp: 3
  skills: 3
confidence: code_verified
branch_summary: "348 个分支：feature 80、fix 79、dependabot 35、agent 22、docs 10、chore 17、release 1、其他 104"
evidence:
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/core/runner.py#L237-L330"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/reporting/tool.py#L1003-L1044"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/skills/analysis/counterevidence.md#L17-L49"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/coverage/tools.py#L378-L452"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/agents_graph/tools.py#L495-L554"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/agents/factory.py#L706-L751"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/core/action_approvals.py#L46-L91"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/runtime/docker_client.py#L236-L257"
  - "usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/report/sarif.py#L1-L14"
---

# Strix

固定提交 `a760d50dcefd8ed112797cb04bde797184262420`（默认分支 HEAD，核查日 2026-12-11）。许可证 Apache-2.0（`LICENSE`）。仓库 571 个文件，Python 包 `strix/` 约 372 个文件，另有 Go 编写的 TUI 与 React viewer。

## 结论摘要

- Strix 是**单机多代理渗透 harness**：一个 Python 进程按扫描创建 Docker Kali 沙箱，在沙箱内跑 root agent，由 root 通过工具动态派生 child agent；没有外部队列/服务端依赖。
- 编排不是图，而是**运行时星形结构**：root 用 `create_agent` 派生、`wait_for_agents` 收敛、`send_message_to_agent` 通信，`view_agent_graph` 只读展示。未发现持久化任务图或 lease。
- 验证门落在报告工具上，而不是独立 verifier：`create_vulnerability_report` 强制 `poc_description`、`poc_script_code`、`evidence`、`counterevidence`、`confidence` 等字段，并在 filing 前跑 LLM 去重与 `http_exchange_ids` 回读校验（`strix/tools/reporting/tool.py#L1003-L1044`、`#L231-L267`）。
- `counterevidence` 技能把候选闭环强制为三态：`confirmed` / `ruled_out` / `open_proof_gap`，并明确禁止把未证实候选伪装成 ruled_out（`strix/skills/analysis/counterevidence.md#L17-L49`）。这是本仓库最值得 ARTEX 借鉴的“反误报”契约。
- 记忆是**文件型工作记忆**：notes + coverage ledger + threat model + todo，均按 run 落盘并支持 `hydrate_*_from_disk` 恢复；没有向量库/RAG（`strix/tools/notes/tools.py#L55-L110`、`strix/tools/coverage/tools.py#L75-L134`）。
- 工具面分两层：约 40 个静态 `_BASE_TOOLS`（含 notes/coverage/report/MCP/agent graph），加上 `register_agent_tools` 的进程级扩展；MCP 工具再按 server 名命名空间动态注入（`strix/agents/factory.py#L706-L793`、`README.md#L337-L353`）。
- 权限模型是“沙箱全权 + 少量动作审批”：容器内默认可执行命令；`exec_command`、`write_stdin`、`repeat_request`、`call_mcp`、`apply_patch` 五类动作可交给 LLM judge 判风险，必要时挂起等人审批（`strix/core/action_approvals.py#L46-L91`）。
- 源码/黑盒差异只在 prompt 与 skill 选择：`is_whitebox` 打开 `source_aware_discovery`/SAST 技能，扫描模式 quick/standard/deep/diff 改变深度，agent 循环本身相同（`strix/agents/prompt.py#L78-L140`、`docs/usage/scan-modes.mdx#L6-L53`）。
- 交付面完整：TUI（Go/Bubble Tea）、stdlib HTTP viewer + React、PDF/SARIF/CSV/Markdown 报告；适合当 ARTEX 的**交互与报告参考**，不适合直接替换 ARTEX 的编排/证据层。

## 架构与执行流

```text
CLI / viewer
   -> run_strix_scan(scan_config, image, ...)
      -> Docker sandbox (Kali, per-scan)
         -> root SandboxAgent (system prompt + skills + tools)
            -> create_agent -> child SandboxAgent(s)
            -> terminal/browser/proxy/MCP/report tools
         -> notes / coverage / reports / run state (host mount)
      -> report artifacts (MD/JSON/CSV/SARIF/PDF)
```

1. `run_strix_scan` 生成 `scan_id` 与 `run_dir`，初始化 state 目录、日志、MCP roster 与 coordinator（`strix/core/runner.py#L237-L330`）。
2. 会话管理器创建或复用 Docker 容器；镜像默认是 Kali 工具集，容器启动后挂载目标源码/工作区。
3. `build_strix_agent` 渲染 Jinja 系统提示（技能正文、扫描模式、是否 whitebox、是否 root），装配 `_BASE_TOOLS` + `finish_scan` 或 `agent_finish`（`strix/agents/factory.py#L796-L880`）。
4. root 循环调用 LLM；工具执行结果回填；子代理由 `create_agent` 异步启动，结果通过 `agent_finish` 投递到父 inbox。
5. 报告写入 run 目录；`report/state.py` 保存 CSV/Markdown/JSON，`report/sarif.py` 额外写 `findings.sarif`（失败不阻塞主产物）。
6. viewer/TUI 从事件流和运行目录读取状态，支持 live agent graph、coverage、report 列表与审批。

关键点：没有中央调度器、没有持久任务队列；扫描中断后靠 run 目录与 `--resume` 恢复，子代理生命周期跟随父进程。

## Agent 角色与编排

| 角色 | 实现 | 说明 |
|---|---|---|
| root agent | `build_strix_agent(is_root=True)` | 唯一持有 `finish_scan` 的代理；负责范围、分工、最终收口 |
| child agent | `create_agent` + `SandboxAgent` | 由 root 派生，`inherit_context` 默认 true，`skills` 最多 5 个，`effort` 选模型档位 |
| 协作面 | `agents_graph/tools.py` | `view_agent_graph`、`send_message_to_agent`、`wait_for_agents`、`stop_agent` |
| 审批人 | `ActionApprovalGuard` | 对高风险工具动作挂起，等待 TUI/viewer 的人工决定 |

- `create_agent` 明确要求“先看 agent graph，避免重复专家”，并把 `task` 写成具体目标/成功标准/已知覆盖，否则子代理会重复侦察（`strix/tools/agents_graph/tools.py#L495-L554`）。
- 子代理完成后 `agent_finish` 生成 completion report，父代理可继续并行工作，最后 `wait_for_agents` 收敛。
- 这是一种**主从式（root-supervisor）编排**：没有固定角色表，角色由 `skills` 组合与任务文本决定；与 Cairn 的无角色黑板、Redamon 的固定 phase/fireteam 都不同。

## 工具/MCP/技能

- **内置工具**（`_BASE_TOOLS`，约 40 个）：`think`、`load_skill`、todo 6 件套、notes 5 件套、`register_test_object`、coverage 3 件套、`get/save/amend_threat_model`、`web_search`/`web_get_contents`、报告 5 件套、HTTP 会话 6 件套、MCP 5 件套、agent graph 5 件套（`strix/agents/factory.py#L706-L751`）。
- **MCP**：`strix/tools/mcp/` 提供 client、registry、auth、failures、naming、session；支持 local stdio 与 remote http，工具按 server 名加前缀，例如 `github_list_issues`（`README.md#L337-L353`）。`call_mcp` 也在审批名单内。
- **技能**：`strix/skills/` 下按 analysis/cloud/coordination/custom/frameworks/protocols/reconnaissance/scan_modes/technologies/tooling/vulnerabilities 分类，全部是 Markdown + Jinja 片段；`render_system_prompt` 会按扫描模式与 whitebox 自动装载共享技能（`strix/agents/prompt.py#L78-L140`）。
- **技能不是可执行插件**：没有脚本钩子、没有 tool 声明，只有提示词与检查清单；扩展工具必须走 `register_agent_tools` 或 MCP。
- **代理图工具**是编排工具，不是资产图：节点是 agent，不是 host/endpoint/finding。

## 记忆与知识

| 面 | 实现 | 持久化 |
|---|---|---|
| notes | `create_note`/`list_notes`/`get_note`/`update_note`/`delete_note` | 是，`hydrate_notes_from_disk` |
| coverage | `record_coverage`/`update_coverage`/`list_coverage`，outcome 含 `needs_follow_up` | 是，按 state 目录 JSON |
| threat model | `get_threat_model`/`save_threat_model`/`amend_threat_model` | 是 |
| todo | 6 个 todo 工具 | 运行内 |
| 报告 | `list_reports`/`get_report` | 是 |

- notes 带 `agent_id` 作者归属，支持按 agent 过滤；coverage 用 `surface + risk_area` 去重，并统计 `outcome_counts`（`strix/tools/coverage/tools.py#L143-L171`）。
- 没有知识图谱、没有 embedding、没有跨 run 学习；跨 run 的“记忆”只是保留的 run 目录与报告。
- `counterevidence`/`severity_calibration`/`source_aware_discovery` 是“程序性知识”，通过 skill 文本注入，不是可查询知识库。

## 证据/流量/报告

| 面 | 现状 | 证据 |
|---|---|---|
| 证据 | 报告强制 PoC 脚本/描述、evidence、counterevidence、confidence；`http_exchange_ids` 会做存在性与归属校验 | `strix/tools/reporting/tool.py#L1003-L1044`、`#L231-L267` |
| 流量 | 内置 Caido 代理工具（`list_requests`/`view_request`/`repeat_request`/sitemap/scope），可回放请求；不把所有流量默认落盘为独立证据库 | `strix/tools/proxy/tools.py`、`strix/agents/factory.py#L690-L705` |
| 报告 | Markdown/JSON/CSV + SARIF 2.1.0 + PDF（viewer 的 `report_pdf.py`） | `strix/report/sarif.py#L1-L40` |
| 去重 | LLM 级 dedupe，返回 `duplicate_of`；要求改已有报告而不是重复 filing | `strix/tools/reporting/tool.py#L1070-L1075` |

- SARIF 以 CWE 为 rule id（回退 CVE/finding id/title），把五级严重度压缩成 error/warning/note，并把原始 severity/CVSS 保存在 `result.properties.strix`；有 fix 时输出 SARIF `fixes`（`strix/report/sarif.py#L16-L39`）。
- 报告内容明确禁止泄露 workspace、内部工具、agent、sandbox、模型、系统提示等内部标识（`strix/tools/reporting/tool.py#L1086-L1097`）。
- 证据链的弱点是**没有独立 verifier**：report 的 PoC 由提交者自证，counterevidence 也是提交者自评；LLM 去重与字段校验只能降低噪声，不能独立复现。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 隔离 | 每次扫描一个 Docker 容器，Kali 工具集；`StrixDockerSandboxClient` 统一创建 | `strix/runtime/docker_client.py#L191-L257` |
| 能力 | 默认追加 `NET_ADMIN`/`NET_RAW`（nmap SYN 扫描等）；部分模式加 `SYS_ADMIN` | `strix/runtime/docker_client.py#L14-L20`、`#L236-L257` |
| 资源 | CPU/内存/日志上限与 run label 由 `_apply_resource_limits`/`_apply_log_limits` 设置 | `strix/runtime/docker_client.py#L96-L151` |
| 动作审批 | 五类工具动作可由 LLM judge 判 `deletes_data`/`changes_target`/`disrupts_service`/`safe`，风险动作挂起等人工 | `strix/core/action_approvals.py#L46-L91` |
| 范围 | `scope_rules` 工具 + target 校验；没有独立的网络层 scope guard（与 Xalgorix 的 scopeguard 不同） | `strix/agents/factory.py#L740` |
| 供应链 | 工具镜像预装大量安全工具；MCP server 由用户配置，`call_mcp` 可触发外部进程 | `README.md#L337-L353` |

结论：Strix 的安全边界主要是**容器边界 + 人工审批**，不是细粒度 RBAC；容器内是 root/工具全权，逃逸或恶意 MCP 的后果由 Docker 隔离承担。ARTEX 若复用，应保留动作审批但补上网络 scope 与工具白名单。

## UI/API/部署

- **TUI**：Go + Bubble Tea，`strix-tui` 通过 sidecar/HTTP 读后端事件，展示 chat、agent graph、coverage、report、MCP、审批（`strix/interface/tui/`）。
- **Viewer**：Python 标准库 `ThreadingHTTPServer` + React（Vite），轮询 JSON 端点（约 1s），提供 live run、agent detail、vulnerability detail、PDF 导出；静态资源已编译进 `strix/interface/viewer/static/`（`strix/interface/viewer/server.py#L1-L13`）。
- **CLI**：`strix --target ...`，支持 `--scan-mode quick|standard|deep|diff`、`--resume`、`--max-budget-usd`、`--mcp-servers`；云模式另有 `strix cloud` REST 客户端。
- **部署**：本地 pipx/uv 安装 + Docker；无服务端集群依赖；CI 通过 GitHub Action 调用 CLI 并上传 SARIF（`docs/integrations/github-actions.mdx`）。
- **API**：viewer/server 内部 API 不是稳定公开契约；云 API 由 `strix/interface/cloud/` 客户端封装，需登录与 workspace/domain 概念。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `agent/agent-tool-registration` | `7ae906dfad6c07da5ab5fd5952042d4ef793b214`（2026-07-11） | 根扫描 prompt 选项与工具注册；对应 `register_agent_tools` 扩展点 |
| `agent/http-differential-tooling` | `7cb8da7e5aaf8760fc85a84d7a353febe27946bf`（2026-08-19） | HTTP 差分测试工具，适合对照 ARTEX traffic diff |
| `agent/reporting-dependency-fields` | `0c952352b17fe9216bc010193feab2bde3a7a59c`（2026-07-12） | 报告增加依赖字段，对应 `create_dependency_report` |
| `agent/ecosystem-supply-chain-skills` | `2f8ddb3c35cb874cf482f989b5146af91bc61ca1`（2026-07） | 供应链技能族，可对照 ARTEX knowledge/skills |
| `main` | `a760d50dcefd8ed112797cb04bde797184262420`（2026-12-10） | 默认分支，发布基线 |

348 个分支中 `agent/*` 22 个、feature 80、fix 79、dependabot 35，说明上游采用高频 agent 生成 PR 的开发模式；分支名可读性高，但多数为短期功能分支，不宜当作稳定接口。

## ARTEX 映射表

| ARTEX 面 | Strix 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| `agent/` 主循环与子代理 | `strix/core/runner.py`、`agents/factory.py`、`tools/agents_graph/` | root-supervisor + create/wait/message 模式；子代理技能组合 | ARTEX 已有 planner/blackboard，建议只借鉴“先看 graph 再派生”的约束 |
| `agent/finding_recorder.go`、`finding_workflow.go` | `reporting/tool.py` + `counterevidence.md` | 三态闭环、强制 counterevidence/confidence、LLM 去重 | 高价值；可直接映射为 ARTEX finding 的必填证据字段 |
| `agent/blackboard`/`coldgraph` | notes + coverage ledger | coverage outcome（含 `needs_follow_up`）可作为黑板节点属性 | 中价值；注意 Strix 无图，需自行建模 |
| `mcphttp/` | `tools/mcp/` | server 命名空间、allowed_tools 过滤、失败分类 | 高价值；与 ARTEX MCP 客户端同层，建议对齐命名/错误语义 |
| `sandbox/`（ARTEX 目录） | `runtime/docker_client.py` | 资源上限、NET_ADMIN/NET_RAW、run label | 中价值；Strix 的 `SYS_ADMIN` 不应默认移植 |
| `evidence/`、`traffic/` | Caido proxy tools + `http_exchange_ids` | 请求 ID 回读、报告内禁止内部标识 | 高价值；ARTEX 已有 traffic store，可补“报告字段到 traffic ID”的强校验 |
| `report/`（findings/sarif） | `report/sarif.py` | CWE rule、severity 映射、SARIF fixes | 高价值；与 ARTEX `report/sarif.go` 可直接对照 |
| `web/` | Go TUI + React viewer | live agent graph、coverage 面板、审批 UI | 中高价值；ARTEX web 可借鉴信息架构，不必移植技术栈 |

## 采用建议

1. **优先采用（低风险）**：把 `counterevidence`/`confidence`/`severity_change_conditions` 变成 ARTEX finding 的必填字段；把 `open_proof_gap` 映射为“待补证”，禁止自动关闭。
2. **优先采用**：coverage ledger 的 `surface + risk_area` 去重与 `needs_follow_up` 计数，补 ARTEX 黑板缺少的“覆盖缺口”视图。
3. **选择性采用**：MCP server 命名空间与 `allowed_tools` 过滤；ARTEX `mcphttp` 可对齐 `server_tool` 命名和失败重试分类。
4. **参考不移植**：Strix 的 Python agent runtime、Go TUI、React viewer 与 ARTEX 技术栈不同；只借鉴交互与报告结构。
5. **不要照搬**：`SYS_ADMIN` 默认能力、容器内无 scope guard、报告无独立 verifier。ARTEX 应保留自己的 adversarial gate 并增加独立复现步骤。

## 证据索引

- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/core/runner.py#L237-L330` — 扫描入口、run 目录、budget/MCP/审批参数。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/agents/factory.py#L706-L751` — `_BASE_TOOLS` 清单与工具装配。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/agents/factory.py#L796-L880` — `build_strix_agent` 的 prompt/工具/技能选择。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/agents_graph/tools.py#L495-L554` — `create_agent` 的派生约束与技能上限。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/reporting/tool.py#L1003-L1044` — 报告必填字段与“何时不 filing”。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/skills/analysis/counterevidence.md#L17-L49` — confirmed/ruled_out/open_proof_gap 三态。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/coverage/tools.py#L378-L452` — `record_coverage` 实现。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/tools/notes/tools.py#L345-L393` — notes 持久化与作者归属。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/core/action_approvals.py#L46-L91` — 审批工具集与 LLM judge 规则。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/runtime/docker_client.py#L236-L257` — 沙箱 capability 追加。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:strix/report/sarif.py#L1-L40` — SARIF 2.1.0 产物与 CWE rule 映射。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:docs/tools/sandbox.mdx#L6-L87` — 预装工具清单（文档声明，未逐项执行）。
- `usestrix/strix@a760d50dcefd8ed112797cb04bde797184262420:README.md#L337-L353` — MCP 配置与命名空间示例。
