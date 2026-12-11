---
id: cyberstrike
name: "CyberStrike"
tier: S
repo: "https://github.com/CyberStrikeus/CyberStrike"
pinned_sha: "5242515f7b1fa86060c80cfc6b961c4fc06e92ad"
license: "AGPL-3.0-only"
status: ok
family: [agent-harness, pentest-agent, mcp, skills]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 2
  ad: 1
  cloud: 2
  mobile: 1
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 3
  sandbox: 2
  ui: 3
  benchmark: 1
  mcp: 3
  skills: 3
confidence: code_verified
branch_summary: "13 个分支：dependabot 10、dev/main 2、seo 1；无 feature/fix 分支"
evidence:
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/agent/prompt/vuln/common-prompt.txt#L139-L158"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/tool/report_vulnerability.txt#L1-L7"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/agent/agent.ts#L163-L204"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/core/src/permission.ts#L76-L90"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/methodology/intel.ts#L14-L43"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/methodology/phase.ts#L6-L35"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/core/src/config/mcp.ts#L15-L48"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:README.md#L86-L90"
  - "CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:README.md#L146-L168"
---

# CyberStrike

固定提交 `5242515f7b1fa86060c80cfc6b961c4fc06e92ad`（main，2026-12-10）。许可证 AGPL-3.0（`LICENSE`）。仓库 21387 个文件，Bun/TypeScript monorepo：`.cyberstrike/skill` 7751、`packages/rea` 6883、`packages/ui` 1788、`packages/cyberstrike` 1094、`packages/docs` 785、`packages/app` 596、`packages/core` 492。

## 结论摘要

- CyberStrike 是**以 CLI/TUI 为主、Web/Desktop 为辅的 agent 平台**：`packages/cyberstrike` 是 CLI/会话/工具/agent 实现，`packages/core` 是可复用的 Effect 运行时（session/permission/tool/skill/MCP），`packages/ui`/`app`/`console`/`desktop` 是多种前端。
- **源码/黑盒差异**：以黑盒流量为中心（`http_replay`/Vortex/HackBrowser）；源码只通过 `read`/`grep`/`codesearch`/`terminal` 辅助，没有独立 SAST/taint 引擎。
- 验证门写得最明确：**Confirmation Protocol 三道门**——Gate 1 Baseline、Gate 2 Exploit、Gate 3 Diff；只有可度量差异才算漏洞，“both 200”“both same error”一律不报（`packages/cyberstrike/src/agent/prompt/vuln/common-prompt.txt#L139-L158`）。
- 报告强制 `evidence_request_ids`：WEB finding 必须附捕获/回放的请求 ID（IDOR 要 baseline + exploit 两条），报告从真实 traffic 自动生成 curl 与 Burp 风格 raw HTTP，而不是让模型编 PoC（`packages/cyberstrike/src/tool/report_vulnerability.txt#L1-L7`）。
- 有独立 **triage agent**：只读 + `http_replay`，逐条回放 draft finding，能证实才 `triaged`，否则 `rejected`/`duplicate`/留 draft；系统提示明确“never trust the reporting agent narrative”（`packages/cyberstrike/src/agent/agent.ts#L163-L204`）。
- 方法论是 **13 phase**（scope_analysis → passive_recon → active_recon → technology_profiling → authentication/session/authorization/input/business/data/api/infrastructure → reporting），每 phase 有 prerequisites、requiredTags、minDeliverables、适用 scope 与 agent 列表（`packages/cyberstrike/src/methodology/phase.ts#L6-L35`）。
- 记忆是**类型化 intel + VRT coverage**：intel 有 17 种类型（endpoint/subdomain/technology/credential/parameter/vulnerability_hint/configuration/api_schema/authentication_flow/business_rule/sensitive_data/infrastructure/attack_path/iam_principal/lateral_movement/cloud_misconfiguration/cloud_exposure），带 confidence/severity/status/chainPotential/relatedEntries（`packages/cyberstrike/src/methodology/intel.ts#L14-L60`）。
- 工具面很大：`packages/cyberstrike/src/tool` 211 个文件，含 `http-replay`（compare 模式一次发 baseline+exploit 并返回 diff）、`attack-script`、`hackbrowser`、`vortex`、`ebpf`、`containerhook`、`identity-probe`、`inject-probe`、`error-probe`、`crypto-probe`、`cloud-audit` 等。
- 技能是核心资产：`.cyberstrike/skill` 7751 个文件，README 声称 7,600+ 方法论文档；`skill/index-engine.ts` 建索引，`skill/killchain.ts` 做链式组合，`skill/signing.ts` 做技能签名。
- MCP 完整：local stdio 与 remote HTTP/SSE 两种 transport，支持 OAuth、超时、headers、`disabled`、工具 list_changed；推荐 5 个安全 MCP server（hackbrowser/cloud-audit/github-security/cve/osint）（`packages/core/src/config/mcp.ts#L15-L48`、`README.md#L146-L160`）。
- 权限模型是**声明式 ruleset**：`Permission.Rule { action, resource, effect }`，默认 `ask`；每个 agent 可 merge 自己的规则（triage 默认 `*: deny` 再逐项 allow），支持 saved approvals（`packages/core/src/permission.ts#L76-L112`）。
- 部署形态多：npm 全局 CLI、`cyberstrike web`、Desktop、Cloudflare Tunnel、Bolt 远程执行；无官方容器沙箱，安全边界主要是权限审批 + 本地进程。

## 架构与执行流

```text
CLI/TUI 或 Web/Desktop
  -> packages/cyberstrike: session + agent + tools
     -> packages/core: Effect runtime (permission/tool registry/skill/MCP)
        -> local tools (http_replay/attack_script/hackbrowser/vortex/...)
        -> MCP servers (stdio/http, OAuth)
        -> Bolt remote servers (Ed25519)
  -> SQLite (sessions/intel/coverage/findings)
  -> report tool (Bugcrowd template, evidence IDs)
```

1. 用户选择 agent（`cyberstrike`/`general`/`explore`/`triage`/wstg 子代理），CLI 建立 session；`SessionV2` 持久化消息/输入/上下文 epoch。
2. `AgentV2` 解析 agent 配置（prompt、mode、permission、skills），合并 user config 的 permission ruleset；缺省 agent 权限为 `*: deny`（`packages/core/src/permission.ts#L15`）。
3. 模型发起 tool call；`ToolRegistry.settle` 查注册、校验 advertised identity（防 stale tool）、执行并把大输出交给 `ToolOutputStore` 截断/落盘（`packages/core/src/tool/registry.ts#L50-L80`）。
4. 每次危险 tool call 过 `Permission.ask`；用户可 allow/deny/correct，规则可保存；agent 级规则可覆盖默认。
5. 发现先以 draft 写入 vulnerability store；triage agent 回放 evidence 后改 `triaged/rejected/duplicate`；`generate_report` 按 Bugcrowd 模板渲染。
6. `cyberstrike web` 起本地 server + 静态前端；`app.cyberstrike.io` 是托管静态前端，可连自托管 server。

## Agent 角色与编排

| Agent | mode | 权限/职责 |
|---|---|---|
| `cyberstrike` | primary | 全工具访问，默认渗透 agent；prompt = 方法论 common + cyberstrike |
| `general` | subagent | 通用多步任务；禁用 todo/report/triage 工具 |
| `triage` | subagent | 只读 + `http_replay` + `triage_vulnerability`；独立复现 draft |
| `explore` | subagent | 只读代码探索；bash/webfetch/websearch/codesearch |
| `wstg-*` | subagent | OWASP WSTG 编排 + 12 个 specialist；每个 `steps=60` |
| `compaction`/`title`/`normalize-request`/`summary` | subagent | 会话维护，最小权限 |

- 编排以**主 agent + 可调用子代理**为主；没有持久 DAG/lease，子代理通过 task tool 调用并返回结果。
- `wstg-agent` 是 OWASP WSTG 的编排器 + 12 specialist，属于“方法论驱动”的角色分工；`wstg-*` 默认 step 60，防止无限循环。
- Agent 之间不共享黑板；共享的是 session 的 intel/coverage store 与 vulnerability store。

## 工具/MCP/技能

- **HTTP 核心**：`http-replay` 支持 replay、raw、compare（baseline+exploit 一次调用，返回 status/body length/body content/timing diff）、sweep、credential swap、unauthenticated；`compare` 直接满足三门的 Gate 1+2+3（`packages/cyberstrike/src/tool/http-replay.ts#L299-L359`）。
- **专项工具**：`attack-script`（ssrf_listener/file_upload_tester/cloud_storage_enum/subdomain_takeover/github_dorker/wayback_endpoints）、`authn_test`（JWT）、`business_test`（race + signal fabric）、`hackbrowser`、`vortex`、`cve-lookup`、`cloud-audit`、`ci-audit`、`ebpf`、`containerhook`。
- **MCP**：`packages/core/src/config/mcp.ts` 定义 local/remote/OAuth；`packages/cyberstrike/src/mcp/index.ts` 用官方 SDK 建 stdio/SSE/streamableHttp transport，处理 OAuth 回调、工具 list_changed、进程树清理。
- **技能**：`.cyberstrike/skill` 7751 个文件，按 CIS benchmarks、云厂商、漏洞类、方法论组织；`skill/index-engine.ts` 建检索索引，`skill/killchain.ts` 组合攻击链，`skill/signing.ts` 校验技能来源。
- **Bolt**：远程执行服务器，Ed25519 配对；一个 CyberStrike 可编排多台 Bolt，每台有独立工具链与网络位置（`README.md#L146-L148`）。
- **Vortex**：HTTP 流量引擎 + DSL 规则 + canary 自动验证；作为原生代理/重放层，不依赖外部 Burp/Caido（`README.md#L138-L142`）。

## 记忆与知识

| 面 | 实现 | 说明 |
|---|---|---|
| Session | SQLite + session store | 消息、输入、上下文 epoch、usage |
| Intel | `IntelEntryTable` | 17 类型、confidence、status、chainPotential、relatedEntries |
| VRT coverage | `VrtCheckTable` + `record_coverage_note` | 每 endpoint 一条，VULNERABLE/CLEAN 都记 |
| Findings | vulnerability store + `vulnerability-status.ts` | draft → triaged/rejected/duplicate |
| 技能 | 7751 文件索引 | 检索 + 链式组合，不是向量库（[?] 未确认 embedding） |

- Intel 的 `chainPotential` 与 `relatedEntries` 让 agent 做“链式升级”：单个低危在链中变高危；`methodology/chain.ts` 自动检测。
- `coverage-note` 明确要求“先发真实请求再记录”，否则会污染后续 agent 的 skip 判断（`common-prompt.txt#L178-L220`）。
- 模板/技能是静态知识；跨 session 记忆靠 SQLite，不跨项目共享。

## 证据/流量/报告

| 面 | 现状 | 证据 |
|---|---|---|
| 三门 | baseline → exploit → diff；200/200、401/403、<200ms timing 均不报 | `common-prompt.txt#L139-L158` |
| 证据 ID | `report_vulnerability` 强制 `evidence_request_ids`；报告自动生成 curl + raw HTTP | `report_vulnerability.txt#L3-L7` |
| 报告模板 | Bugcrowd：Title/Affected Resource/CWE/Severity/Overview/Finding Details/Steps/Recommendations/References/Impacts | `report_vulnerability.txt#L9-L60` |
| 严重度 | 按“真实攻击者能做什么”而非教科书；要求可复现配置 | `report_vulnerability.txt#L62-L70` |
| 流量 | Vortex + http-replay + captured requests | `packages/vortex/`、`packages/http-recorder/` |
| Triage | 独立回放；200 不够，必须看 body/tenant 数据 | `agent.ts#L163-L204` |

- `http-replay.compare` 返回结构化 diff（status match、body length、body content、timing delta），把“证据”从自然语言变成可比对字段（`http-replay.ts#L262-L299`）。
- 报告渲染是确定性的：步骤来自 finding 字段，curl/raw 来自 traffic，不靠模型二次编造；这是六个项目里最“可回读”的报告设计之一。
- Triage 的保守策略值得注意：无法验证就留 draft，不强行 reject；避免“为了清队列把真漏洞关掉”。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 权限模型 | `Rule { action, resource, effect }`，默认 `ask`；agent 级 merge；saved approvals | `packages/core/src/permission.ts#L76-L112` |
| 默认 agent | `cyberstrike` 全工具；`general` 禁 report/triage；`triage` `*: deny` 再逐项 allow | `agent.ts#L129-L204` |
| 目录 | `external_directory` 规则控制工作区外访问；`*.env` 默认 ask | `agent.ts#L120-L126` |
| 沙箱 | 无内置容器；本地进程 + Bolt 远程；`containerhook`/`ebpf` 是能力不是隔离 | 结构事实 |
| Web | `cyberstrike web` 本地 server；Cloudflare Tunnel 可选；密码保护 API | `README.md#L164-L168` |
| 供应链 | 技能 7751 文件 + 第三方 MCP server；`skill/signing.ts` 提供签名校验 | `packages/cyberstrike/src/skill/signing.ts` |

结论：CyberStrike 的安全模型是**细粒度权限 + 人审**，不是容器隔离；它能精确表达“triage 只能读和 replay”，但不能阻止被允许的 bash 在宿主上执行。ARTEX 可借用 ruleset + agent 级 deny，但必须叠加自己的 sandbox。

## UI/API/部署

- **UI**：CLI/TUI（`packages/cyberstrike/src/cli/cmd/tui/`）、Web（`packages/web`/`packages/app` + `cyberstrike web`）、Desktop（`packages/desktop`）、Console（`packages/console`）。
- **API**：本地 HTTP server + WebSocket/SSE（`packages/server`、`packages/protocol`、`packages/client`）；`packages/sdk` 提供 SDK；`httpapi-codegen` 生成客户端。
- **部署**：`npm i -g @cyberstrike-io/cyberstrike`、Homebrew、Scoop、install.sh；`cyberstrike web` + Cloudflare Tunnel。`packages/containers/*` 有基础/工具/文档 Dockerfile，但没有“一条命令起完整平台”的官方 compose（[?] 未逐仓验证发布镜像）。
- **模型**：150+ provider（Anthropic/OpenAI/Google/Bedrock/Azure/Copilot/Ollama/LM Studio/OpenRouter 等），BYO key/subscription。
- **通知/集成**：MCP 生态、Bolt、Vortex；无内置 Jira/Slack（Pro/Cloud 可能有，未在 OSS 代码中确认）。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `main` | `5242515f7b1fa86060c80cfc6b961c4fc06e92ad`（2026-12-10） | 默认分支，下载统计更新 |
| `dev` | `f9201d49ac5ac5685deae2dda18a60e14914cbfb`（2026-11-18） | 开发线；命令面/TUI 对齐、`/stats` |
| `seo/readme-discoverability-2026-11` | `ee6e7ea4b0194b82c7ed2373178296567b137de8`（2026-11-29） | README 可发现性实验，非功能线 |

13 个分支中 10 个是 dependabot，说明维护以依赖升级为主；`dev` 是唯一活跃开发线，`seo/*` 是文档实验。

## ARTEX 映射表

| ARTEX 面 | CyberStrike 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| `agent/` finding workflow / adversarial gate | Confirmation Protocol + `evidence_request_ids` + triage agent | 三门、证据 ID、独立回放、draft 状态机 | 最高价值；可直接映射 ARTEX 的 finding 证据门 |
| `traffic/` | Vortex + `http-replay` + `http-recorder` | compare 结构化 diff、raw replay、请求捕获 | 高价值；ARTEX traffic 可补 compare/diff API |
| `report/` | Bugcrowd 模板 + `generate-report` | 确定性报告、curl/raw 自动附加、CWE/severity | 高价值；ARTEX report 可对齐字段 |
| `agent/blackboard` | intel entries + VRT coverage | 17 类型、chainPotential、coverage 记 VULNERABLE/CLEAN | 高价值；ARTEX 黑板可加 intel 类型与链 |
| `guard/`、权限 | permission ruleset + agent 级 deny | 声明式 allow/ask/deny、saved approval | 最高价值；与 ARTEX guard 同层 |
| `mcphttp/`、`mcpx/` | MCP local/remote/OAuth | transport、OAuth、工具变更通知、进程清理 | 高价值；ARTEX MCP 可对齐 |
| `skills/` | 7751 文件技能库 | 索引/链式组合/签名 | 中价值；体量与 ARTEX 知识库不同 |
| `web/` | TUI/Web/Desktop/Console | 多端交互、会话/审批 UI | 中价值；ARTEX web 已成型 |

## 采用建议

1. **优先采用**：三门 Confirmation Protocol + `evidence_request_ids` + 独立 triage agent；这套组合能同时解决“模型编 PoC”和“误报”两个问题。
2. **优先采用**：`http-replay.compare` 的结构化 diff（status/body/timing）作为 ARTEX traffic 的 compare API；比让 agent 自己描述差异可靠。
3. **优先采用**：permission ruleset 的 `*: deny` + 逐项 allow 模式，用于 triage/verifier 这类“只读复现”角色；ARTEX 的 adversarial gate 可直接用。
4. **选择性采用**：intel 的 17 类型与 `chainPotential`/`relatedEntries`，补 ARTEX 黑板的“链式升级”语义。
5. **不要照搬**：7751 文件技能库、Bun/Effect 全家桶、多前端；体量与 ARTEX 技术栈不匹配。
6. **必须补强**：CyberStrike 无容器沙箱，只有权限审批；ARTEX 应保留 sandbox 并限制 bash 的宿主影响。

## 证据索引

- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/agent/prompt/vuln/common-prompt.txt#L139-L158` — 三门定义与“both 200 不报”。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/tool/report_vulnerability.txt#L1-L7` — evidence_request_ids 强制与报告自动生成。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/tool/report_vulnerability.txt#L9-L70` — Bugcrowd 模板与严重度规则。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/agent/agent.ts#L163-L204` — triage agent 的独立回放协议。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/tool/http-replay.ts#L299-L359` — compare 模式与结构化 diff。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/methodology/intel.ts#L14-L43` — 17 种 intel 类型与状态。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/cyberstrike/src/methodology/phase.ts#L6-L35` — 13 phase 定义。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/core/src/permission.ts#L76-L112` — ruleset evaluate/merge/assert。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/core/src/tool/registry.ts#L50-L80` — stale tool 校验与输出截断。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:packages/core/src/config/mcp.ts#L15-L48` — local/remote/OAuth MCP 配置。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:README.md#L86-L90` — 3-gate 与 7,600+ 技能声明（doc_claimed 部分）。
- `CyberStrikeus/CyberStrike@5242515f7b1fa86060c80cfc6b961c4fc06e92ad:README.md#L146-L168` — MCP 列表、Web UI 与 Bolt。
