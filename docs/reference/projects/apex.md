---
id: apex
name: Apex
tier: A
repo: https://github.com/pensarai/apex
local_path: D:/渗透/ref-index/repos/pensarai__apex.git
pinned_sha: "872f584ce5d01fb58a095055f4bcc6ac6a8cbc45"
license: Apache-2.0
status: ok
family: [web-api, autonomous]
branch_summary: "500 条分支记录（默认 canary）：feature 87 / docs 14 / experiment 2 / dependabot 1 / other 396；909 个 refs 在缓存中，TSV 只收录前 500"
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 2
  ad: 1
  cloud: 1
  mobile: 0
  c2: 1
  post_exploit: 2
  evidence: 3
  reporting: 2
  knowledge: 2
  sandbox: 2
  ui: 3
  benchmark: 3
  mcp: 2
  skills: 3
confidence: code_verified
---

# Apex（Pensar Apex）

> 一句话：单包 TypeScript + Bun 的终端渗透 agent，TUI 里跑 `/pentest` 与 `/operator` 两种模式，支持黑白盒、子 agent 编队、持久记忆、证据化 finding 与 Docker/Kali 执行环境。

## 结论摘要

- Apex 是**终端优先**的产品：OpenTUI/React 的 TUI 为默认入口，另有 headless CLI（`pensar pentest --target ...`）用于 CI/脚本。
- 单包 TypeScript（Bun runtime），核心是 `OffensiveSecurityAgent` 泛型 agent + `AgentRuntime` 定义式组装 + `SubagentSpawner` 七类子 agent（pentest/code/recon-worker/whitebox-attack-surface/blackbox-attack-surface/authentication/finding-judge）。
- 黑白盒统一：`--cwd` 给源码即白盒，不给即黑盒；内置 attack surface registry、topology、finding registry、CVSS scorer、finding judge。
- 记忆：默认 `~/.pensar/memories/` 的文件式 memory（`add_memory/list_memories/get_memory`），hosted 场景可注入 `MemoryBackend`（`withMemoryBackend`），无文件回退。
- 人类介入：operator 模式有 plan/manual/auto，`requireApproval` 默认 true；工具级 approval gate；TUI 有 plan review、ask_user_questions。
- 基准：`benchmarks/argus` 60 个 Docker Compose 靶场（单漏洞/多漏洞/多步链）+ 早期 XBEN 日志；结果以 committed JSON 形式保存。
- 许可证 Apache-2.0；可复用设计，代码复制需保留 NOTICE/版权。

## 架构与执行流

```
pensar (TUI) / pensar pentest (headless)
        │
src/core/agents/AgentRuntime ──► OffensiveSecurityAgent (streamText + tools)
        │                         ├─ Session（~/.pensar/）
        │                         ├─ FindingsRegistry / AttackSurfaceRegistry
        │                         ├─ MemoryStore（~/.pensar/memories）
        │                         └─ SubagentSpawner
        │                               ├─ pentest
        │                               ├─ code
        │                               ├─ recon-worker
        │                               ├─ whitebox/blackbox attack-surface
        │                               ├─ authentication
        │                               └─ finding-judge
        └─ ToolBackends：local shell / Docker / sandbox / Playwright MCP / desktop computer-use
```

一次 pentest：

1. TUI/CLI 解析 target、model、cwd、mode（exfil 可选）、prompt/threat-model。
2. 创建 Session（保存 provider/model/scope/headers/credentials/outcome guidance），默认 outcome 是"证明可利用但不外泄/不破坏"。
3. `AgentRuntime` 按 `AgentDefinition` 组装 system/prompt/activeTools/responseSchema/stopWhen，构造 `OffensiveSecurityAgent`。
4. Agent 通过 AI SDK `streamText` 流式调用模型；tool calls 经 `wrapToolExecutionContext`、`ToolLifecycleTracker` 执行并记录。
5. 需要并行/专精时，`SubagentSpawner` 起子 agent（pentest worker / recon / attack-surface / auth / finding judge），子 agent 继承 runtime hooks。
6. 发现漏洞时调用 `document_vulnerability`：先跑 PoC/HTTP 证据、CVSS scoring、finding judge，再写入 FindingsRegistry。
7. 会话消息、run context、tool executions、usage 分别落盘；`--resume <session-id>` 恢复。

## Agent 角色与编排

- **OffensiveSecurityAgent**：统一 agent 基类，支持 mode（plan/manual/auto）、approval gate、code-mode、connectors、sandbox、browser、desktop computer-use、SMS/email 工具。
- **AgentRuntime**：把 `AgentDefinition` 的 system/prompt/tools/stopWhen/responseSchema 解析成具体 agent；所有 hook 必须显式列在 `RequiredAgentHooks`，漏一个就编译失败（`agentRuntime.ts#L26-L84`）。
- **SubagentSpawner**：七类子 agent 的工厂；pentest 子 agent 可带 objectives、systemScope、findingsRegistry；finding-judge 用于二次判定（`subagentSpawner.ts#L59-L120`）。
- **Operator 模式**：plan/manual/auto 三档；默认 `requireApproval: true`；plan 模式只出计划不执行；manual 每个敏感工具确认；auto 自动执行但高风险仍走 approval。
- **TUI 角色**：主 chat + 侧边 status/cockpit + 权限 modal + plan review；支持 `/operator` 手动调查与 exploit chain。

## 工具/MCP/技能

- **工具面**：`execute_command`（local/Docker/sandbox 后端）、`http_request`/`http_poc`、browser/Playwright、`read_file/write_file/apply_patch`、`grep/glob`、`web_search/web_fetch`、`clone_repository`、`document_vulnerability`、`create_attack_surface_report`、`spawn_pentest_agent/spawn_recon_agent/spawn_pentest_swarm`、`ask_user_questions`、`submit_plan`、memory 工具、email/SMS 工具、`computer_use`。
- **MCP**：`playwrightMcp.ts` 管理 Playwright MCP 会话；`offsec-mcp-camoufox.Dockerfile` 提供 stealth 浏览器 MCP；没有通用 MCP client 总线，MCP 是浏览器/连接器特化。
- **技能**：`src/core/skills/` 内置 pentest/promptInjection/threatModel 技能，`readSkill` 工具按需加载；还支持 `.agents/skills/` 仓库开发技能（与产品技能分离）。
- **模型接入**：AI SDK 多 provider（Anthropic/OpenAI/Google/Ollama/自定义 OpenAI-compatible/Hoonify/Inference.net），支持 per-agent model、reasoning effort、context compaction。
- **Connectors**：`src/core/connectors/` 提供外部系统工具（如 issue tracker/workspace），由 `ConnectorToolProvider` 注入。

## 记忆与知识

- **文件式 memory**：`~/.pensar/memories/` 或 `PENSAR_DATA_DIR`；三类 category：app / framework / general；工具 `add_memory`、`list_memories`、`get_memory`。
- **Hosted memory**：`withMemoryBackend(backend, () => agent.consume())` 把整个 run 包进宿主后端；backend 实现 add/list/get；无文件回退；异步子 agent 继承 scope（`docs/memory-backends.md#L1-L28`）。
- **会话记忆**：Session 保存 conversation、compacted memory、target state、context snapshots；支持 `/compact`、自动 compaction、resume recap。
- **知识结构**：FindingsRegistry 去重/语义判重；AttackSurfaceRegistry 保存 endpoint/参数/拓扑；threat model 可被 `--threat-model` 注入。
- **结论**：记忆偏"跨会话技巧库 + 项目知识"，没有图数据库；优点是文件可读可编辑，缺点是无向量检索/无跨项目自动归纳。

## 证据/流量/报告

- **Finding 结构**：title/description/impact/evidence/materiality（exploitPath/securityImpact/affectedAsset/falsePositiveRationale）/endpoint/remediation/references；`document_vulnerability` 强制 materiality checklist 与 PoC（`documentFinding.ts#L55-L100`）。
- **证据链**：PoC 脚本、HTTP request/response、命令输出、截图、文件 artifact 都可由 tool backend 收集；`EvidenceFileEntry` 与 artifact 目录管理。
- **流量**：`http_request` 记录请求/响应；browser/Playwright 抓 headers/cookies；没有独立 MITM 代理存储。
- **报告**：`create_attack_surface_report` 生成攻击面报告；`findings/` 输出 Markdown/JSON；CLI 可导出 trajectory（`export-trajectory`）与 pentest 结果；无 PDF/SARIF 内建报告链（SARIF 需外部转换）。
- **基准**：`benchmarks/argus` 60 个 Docker Compose 靶场，结果 JSON/Markdown 在 `benchmarks/argus/runs/consolidated/`；`benchmarks/README.md#L1-L13`。

## 沙箱/权限/安全

- **Scope guard**：`scopeGuard.ts` 校验命令与 finding endpoint 是否在 allowedHosts/allowedPorts；Session 的 `ScopeConstraints` 支持 strictScope。
- **Destructive guard**：`destructiveGuard.ts` 拦截危险命令；`assertCommandActionAllowed` 在 documentFinding 的 PoC 执行前调用。
- **Approval**：`ApprovalGate` + `ApprovalDeniedError`；TUI PermissionModal 支持 allow-once/allow-session/deny；headless 默认 non-interactive 需显式 `--yolo`。
- **Sandbox**：`UnifiedSandbox` 支持 local/Docker/远程；`offsec-sandbox` 镜像含 Camoufox/Playwright；computer-use 可隔离到专用桌面（`APEX_COMPUTER_USE=isolated`）。
- **凭据**：CredentialManager 管理 username/password/apiKey/bearer/cookies；session 可保存 auth；敏感值在日志/报告中 redact。
- **风险**：TUI 直接在本机跑 shell；Docker/Kali 只是可选；默认 outcome guidance 禁止外泄/破坏，但不阻止读取敏感数据。

## UI/API/部署

- **UI**：TUI（OpenTUI + React），全宽 chat、slash menu、permission modal、skills modal、status bar、cockpit；支持 `/model`、`/provider`、`/mode`、`/plan`、`/next`、`/report` 等命令。
- **API**：产品内没有常驻 HTTP server；核心是库 API（`src/core/api/`）+ CLI。Pensar Console 是外部云服务，SDK 可嵌入。
- **部署**：`npm install -g @pensar/apex` / Homebrew / 安装脚本 / Docker Kali 容器（`container/docker-compose`）；Windows PowerShell 安装；无数据库依赖。
- **可观测性**：结构化 JSON 日志到 stderr；W&B Weave tracing；OpenTelemetry spans（GenAI semantic conventions）；`AI_TRACE_RECORD_PAYLOADS` 控制是否记录 prompt/tool I/O。

## 重要分支

- 500 条分支记录中绝大多数是 Cursor/Codex 生成的历史 PR 分支，`ahead/behind/files` 多为空，说明分支元数据未完整计算；不可据此判断活跃度。
- 值得注意的分支名（无可靠 diff 数据，仅工作假设）：
  - `agent-redteam-framework` — agent 红队框架方向；
  - `codex/harness-engagement-lead` — 多 agent engagement lead；
  - `cursor/agentic-finding-judge` — finding judge 子 agent；
  - `cursor/operator-session-persistence` — operator session 持久化；
  - `cursor/bound-whitebox-agent-concurrency` — 白盒并发上限。
- 默认分支 `canary` 是 trunk，发布从 `release`；PR 以 canary 为目标。

## ARTEX 映射表

| Apex 组件 | ARTEX 对应模块 | 可复用点 |
|---|---|---|
| OffensiveSecurityAgent + AgentRuntime | `agent/` + `agent/chainskel` | 定义式 agent 组装、hook 显式化、stopWhen |
| SubagentSpawner 七类子 agent | `agent/` | 子 agent 工厂、findings/attack-surface 继承 |
| Session + /resume + compaction | `session/` | 会话文件、compact、resume recap |
| MemoryStore + MemoryBackend | `knowledge/` + `session/` | 文件式 memory、hosted backend 注入 |
| FindingsRegistry + document_vulnerability | `evidence/` + `report/` | materiality checklist、CVSS scorer、finding judge |
| ScopeGuard + DestructiveGuard + ApprovalGate | `guard/` + `toolrunner/` | 命令/端点范围校验、危险命令拦截、审批 |
| Playwright MCP / Camoufox | `mcpx/` + `screenshots/` | 浏览器 MCP 会话、stealth 浏览器镜像 |
| TUI + slash commands | `web/` + `desktop/` | 终端交互、权限 modal、plan review |
| Argus benchmark | `stage/` + `tests/` | 60 靶场 Docker Compose 基准与结果 JSON |

## 采用建议

1. **AgentDefinition/AgentRuntime 的"显式 hook"模式值得移植**：把 system/prompt/tools/stopWhen/responseSchema 收敛为声明式定义，新增 hook 不实现就编译失败，能显著降低 ARTEX agent 组装的漏配。
2. **document_vulnerability 的 materiality checklist 是防幻觉关键**：exploitPath/securityImpact/affectedAsset/falsePositiveRationale 四问 + CVSS + finding judge，可直接映射到 ARTEX `report/` 的 finding 模型。
3. **子 agent 工厂**：七类子 agent 的输入/工具/scope 继承关系可做成 ARTEX `agent/` 的子 agent 注册表；特别是 finding-judge 作为独立子 agent 的二次判定。
4. **MemoryBackend 注入**：ARTEX `knowledge/` 若既要本地文件又要企业后端，可借用 `withMemoryBackend` 的 AsyncLocalStorage scope 设计，避免"本地/远端双写"。
5. **不要照搬 500 分支**：绝大多数是 AI 生成的 stale PR；真正值得看的是 canary 主干与少数 harness 分支。
6. **许可证 Apache-2.0**：可复制，需保留 LICENSE/NOTICE；TUI 依赖 OpenTUI，移植前确认 ARTEX 桌面/终端栈兼容。

## 证据索引

1. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:README.md#L25-L38` — 开发者/安全工程师用例、`/pentest` 与 `/operator`。
2. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:AGENTS.md#L65-L67` — 单包 TypeScript/Bun、TUI、决策记录入口。
3. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/agents/agentRuntime.ts#L26-L140` — RequiredAgentHooks 与 AgentRuntime 组装。
4. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/agents/offSecAgent/subagentSpawner.ts#L59-L120` — 七类子 agent 类型与 pentest 输入。
5. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/agents/offSecAgent/offensiveSecurityAgent.ts#L123-L140` — runtime-capable 工具集合（execute_command/read_file/document_vulnerability）。
6. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:docs/memory-backends.md#L1-L28` — 文件 memory 与 hosted MemoryBackend 契约。
7. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/session/index.ts#L20-L32` — 默认/EXFIL outcome guidance。
8. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/agents/offSecAgent/tools/documentFinding.ts#L55-L100` — finding 输入 schema 与 materiality。
9. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:benchmarks/README.md#L1-L13` — Argus 60 靶场与 XBEN 历史。
10. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:README.md#L101-L130` — headless CLI 参数（--cwd 白盒、--mode exfil、--task-driven）。
11. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:README.md#L57-L76` — APEX_COMPUTER_USE 桌面使用与隔离模式。
12. `pensarai/apex@872f584ce5d01fb58a095055f4bcc6ac6a8cbc45:src/core/session/index.ts#L93-L99` — operator 初始模式与 `requireApproval` 默认值。
