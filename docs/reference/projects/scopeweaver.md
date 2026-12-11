---
id: scopeweaver
name: "ScopeWeaver"
tier: S
repo: "https://github.com/cskwork/scopeweaver"
pinned_sha: "a4815b69f5ccdec57976e174d51b10554faa6894"
license: "AGPL-3.0"
status: ok
family: [artex-family, agent-adapter, i18n]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 1
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 2
  reporting: 2
  knowledge: 1
  sandbox: 1
  ui: 2
  benchmark: 0
  mcp: 2
  skills: 1
confidence: code_verified
---

# ScopeWeaver

## 结论摘要

ScopeWeaver 是 ARTEX 基线提交 `160fe13` 的独立衍生版，当前 `v0.9.6-13-ga4815b6`（689 个提交）。它不是简单换皮：完成了英文默认 + 韩/简中/繁中/日/西六语言、Claude Code/Codex/Pi 的本地 stdio MCP 适配器、Ollama 原生 profile、`local_llm_only` 出站收紧、报告语言化和大量可验证性文档。

它最值得 ARTEX 借鉴的是 **Agent 控制适配器**：外部编码 Agent 只能调用 8 个窄工具，读默认开放、写必须显式 `SCOPEWEAVER_ALLOW_WRITES=true`，不暴露通用 HTTP、shell、删除、审批绕过、provider 配置或任意端点；请求固定同源、拒绝重定向、2 MiB 响应上限、错误信息脱敏。相反，它的授权边界明显弱于 ARTEX 主线：README 明确说 scope 只是提示词 + 资产记录过滤，不是网络边界；`guard` 注释更直接写明 RoE scope 机制已被移除。采用时应把适配器和 i18n 拿走，但不要连带移除范围强制。

## 架构与执行流

- **形态**：Go 后端 + Next.js 前端 + PostgreSQL；前端静态导出后内嵌，单二进制交付；`third_party/norma` 是仓库内 vendored 的 SDK 分支（10 个上游文件有本地修改）。
- **Agent 层**：保留 ARTEX 的 planner/worker/mainagent，worker 仍是单意图执行；planner 负责目标拆解与意图生成；mainagent 负责人机对话。`agent/capture.go` 仍按 capture approval 记录工具调用。
- **双图**：资产图与探索图沿用 ARTEX；finding 可直接从独立对话保存到 Findings 页的 unassigned-task 分组，不强制先建任务。
- **语言流**：请求按 `lang` → `Accept-Language` → `scopeweaver_locale` cookie → 服务端默认解析；任务创建时保存语言，跨队列/重启保持；内置 Agent 指引和输出指令用运行语言，用户编辑过的模板和证据不被翻译。
- **代码规模**：`server/server.go` 248 处 `HandleFunc`；`web/src/app` 27 个 `page.tsx`（24 个在 `(main)` 下）。

## Agent 角色与编排

保留 goals/planner/worker/mainagent；另有两类特殊入口：

1. **独立渗透对话**：不建任务也能确认 finding，直接落 Findings 页；每个会话保留自己的 finding 历史。
2. **外部 Agent 控制面**：Claude Code/Codex 通过 stdio MCP，Pi 通过原生 extension；适配器登录现有 `ARTEX` 管理员账号，JWT 仅内存保存，也接受已有 `SCOPEWEAVER_TOKEN`；过期/无效 token 不静默替换。
3. **角色默认回退**：Auto、Penetration testing、Report writer、Finding retest 的缺失/非法提示词回退到角色默认；渲染失败写后端日志。
4. **写操作**：任务创建与暂停/恢复必须显式开 `SCOPEWEAVER_ALLOW_WRITES`；失败不自动重试，超时后要求先查任务状态再决定是否重发。

## 工具/MCP/技能

- **适配器工具（8 个）**：`scopeweaver_health`、`list_tasks`、`get_task`、`get_coverage`、`list_findings`、`get_finding`、`create_task`、`control_task`。读默认开放，写需 `allowWrites`；schema 用 `z.strictObject`，id 只接受 1–19 位十进制，limit 上限 100。
- **无通用执行面**：README 明确“No generic HTTP, shell execution, deletion, approval bypass, provider configuration or arbitrary endpoint tool is exposed”；请求限制在配置 origin，拒绝重定向，2 MiB 以上显式失败。
- **MCP 服务端**：对外是 stdio MCP（Claude/Codex）与 Pi 原生 extension，不是 ARTEX 的内置 MCP 管理页那套；`mcphttp/client.go` 仍保留对内 MCP 客户端。
- **技能**：树内只有 3 个 `SKILL.md`（api-recon、playwright-cli、scopesentry），明显少于 ARTEX 主线；强项是适配器和文档，不是方法论库。

## 记忆与知识

- **对话持久化**：`chatstate/` 与 `db/chat_transcript_cleanup.go` 管理 transcript；每个对话独立 finding 历史。
- **norma memory/transcript**：`third_party/norma/memory` 与 `transcript` 提供长期记忆、相关性检索和上下文窗口；仓库没有额外 KB 服务。
- **报告/证据语言化**：报告、CSV、ZIP 标签按导出请求语言生成；用户编辑过的模板、存储证据保持原文，避免翻译污染证据。
- **限制**：没有 Pojun 那种 KB 知识包、冷区压缩或 intent 复盘；长任务记忆仍主要靠 transcript + PG。

## 证据/流量/报告

- **流量**：保留 ARTEX 的记录型 MITM 代理、流量库和 evidence store；`traffic/upstream_bridge.go` 增加双代理链修复。
- **报告**：`report/report.go` 渲染 Markdown（任务目标、资产计数、按严重度排序的 finding、PoC/证据），支持多语言标签；没有 Word/OOXML 生成。
- **核验**：`docs/VERIFICATION.md` 是少见的“诚实验证”文档：明确区分历史 receipt、当前 exact-head CI、原生 Windows、live provider 未验证；报告 75/75 web tests、18/18 adapter tests、31 页静态导出等具体数字，也明确不构成生产可用性证明。
- **证据边界**：finding 的 PoC 直接进报告代码块；原始请求/响应仍由 traffic/evidence 层保存，报告不复制全部流量。

## 沙箱/权限/安全

- **身份**：单管理员 JWT（后端仍用 `ARTEX` 管理员用户名），没有多用户/RBAC；适配器用同一管理员登录。
- **授权边界（重要缺陷）**：README 明确“Company/task scope is the declared test scope: prompt-level guidance plus an asset-recording and coverage filter, not a network boundary”；默认只阻断内置破坏性命令，要阻断 WebFetch/Bash 越界必须自己配 Interception rules；真实网络边界要靠外部防火墙/代理。
- **RoE 移除**：`guard/guard.go` 头注释写明“The RoE authorization-scope mechanism was removed; a replacement may be added later. Destructive/exfil gating is no longer hard-coded here — it lives in the DB intercept rules”。这意味着如果直接采用该 guard，ARTEX 的范围强制会退化。
- **本地模型收紧**：`local_llm_only` 开启后，Web 搜索、更新检查、外部 provider 均拒绝；strict destinations 只允许 loopback + 显式 inference CIDR；拒绝重定向/代理。这是可借鉴的“离线/内网模式”，但不等于整机离线保证。
- **适配器安全**：仅 HTTPS 或 loopback HTTP origin；拒绝重定向；凭据只从环境读、错误信息脱敏；写不自动重试；响应 2 MiB 上限；证据被视为不可信目标内容。
- **可疑安装/外连**：`install.sh:77` 有 `curl -fsSL https://get.docker.com | sh`（仅在用户选择自动装 Docker 时）；未发现其他管道执行、base64 解码执行或隐藏回连。适配器默认 `http://127.0.0.1:8787`，不主动外连。

## UI/API/部署

- **UI**：27 页，六语言；仪表盘、任务、发现、资产、流量、工作空间、系统设置、Agent/MCP/Skill/LLM 模板；landing 是独立静态页（无框架、无 CDN、无 tracker）。
- **API**：Go net/http + JWT + SSE，248 个路由；适配器只覆盖任务/覆盖/发现/创建/控制这几个稳定面。
- **适配器安装**：Node.js 22+，`cd adapters/agent && npm ci`；Claude Code `claude mcp add --transport stdio ...`，Codex `codex mcp add ...`，Pi `pi -e .../pi-extension.js`。
- **部署**：Docker Compose 本地构建、Release 压缩包、源码构建；README 承认 Docker/Windows 未完全验证。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `a4815b6` | v0.9.6 主线，已合并 #128 dev | 以此为准 |
| `dev` | `1e8f6f7` | 日常开发线，main 的父提交 | 已并入 main |
| `checkpoint/gh24-token-consumption-20261026` | `8f9c099` | GH24 token 消耗调查检查点 | 历史证据，不合并 |
| `checkpoint/handoff-evidence-20261026` | `b994191` | 交接证据检查点 | 历史证据 |
| `checkpoint/pr40-before-six-locales-20261025` | `568231f` | 六语言 PR40 前快照 | 回滚参照 |
| `checkpoint/pr46-resume-20261026` | `afb82ed` | PR46 恢复点 | 历史证据 |
| `feat/ollama-native-flexible-providers` | `10ffa60` | Ollama 原生 profile、keyless 本地模型 | 功能线，需与主线合并策略核对 |
| `feat/ollama-zero-egress-hardening` | `22ec0cb` | 本地模型零出站加固 | 高价值安全线 |
| `feat/gh-15-extensible-i18n` | `d065410` | 可扩展 i18n | 六语言前身 |
| `fix/gh-108-report-integrity` | `1a37366` | 报告完整性/前端校验 | 报告线 |
| `fix/gh-50-scope-enforcement` | `744b583` | 范围强制修复（实际为 web 依赖补丁） | 名称与内容不完全对应，需看 diff |
| `release/v0.3.0` / `v0.3.1` | `208949c`/`c846b1e` | 发布线 | 历史版本 |
| `recovery/gh49-original-snapshot` | `5e644d4` | GH49 原始快照 | 灾难恢复参照 |

## ARTEX 映射表

| ARTEX 模块 | ScopeWeaver 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 保留 | 重命名/本地化，核心未改 | 高，可对照 |
| Agent 适配器 | 8 工具 stdio MCP + Pi extension | 主线无同级外部 Agent 控制面 | 很高，优先采用 |
| 身份/RBAC | 单管理员 JWT | 与主线相同，无 RBAC | 不能解决多租户 |
| 范围/审批 | 资产记录过滤 + DB intercept rules；RoE 已移除 | 弱于主线，需补回 | 只采用适配器，不采用 guard 现状 |
| 记忆/知识 | norma memory + transcript | 无 KB/冷区压缩 | 中 |
| 证据/报告 | traffic/evidence + Markdown | 报告比主线轻 | 中 |
| 多语言 | 六语言全链路 | 主线以中文为主 | 高，适合国际化 |
| 本地模型/出口 | Ollama、local_llm_only、strict CIDR | 主线无同级离线策略 | 高，适合内网/离线 |
| UI/部署 | 27 页、Docker/Release/源码 | 与主线同栈 | 中高 |

## 采用建议

1. **P0 采用 Agent 适配器协议**：8 个窄工具、读默认/写显式开关、strict schema、同源 + 拒绝重定向 + 2 MiB 上限 + 凭据脱敏。这能直接给 ARTEX 增加“外部编码 Agent 可控入口”，而不暴露 shell/HTTP。
2. **P0 采用 local_llm_only + strict destinations**：为内网/离线部署提供硬开关；注意它只约束应用层出站，不是整机网络隔离。
3. **P1 采用六语言架构**：语言解析顺序、任务语言持久化、报告/CSV/ZIP 标签本地化、用户模板不翻译；对 ARTEX 出海/多团队直接有用。
4. **P1 采用验证文档写法**：把“历史 receipt / 当前 exact-head CI / 未验证平台 / live provider”分开写，避免把测试数字冒充生产保证。
5. **不要采用其范围模型**：如果 backport `guard`，必须保留 ARTEX 的 RoE/scope 强制或另建网络层边界；仅靠资产记录过滤无法阻止 Bash/WebFetch 越界。
6. **报告不要直接替换 ARTEX**：ScopeWeaver 只有 Markdown 报告；ARTEX 若需要 Word/客户交付，应保留现有报告链或引入 Pojun/Pro 的 OOXML。

## 证据索引

- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:README.md#L1-L13` — 项目定位与授权声明。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:README.md#L17-L39` — 六语言解析顺序、任务语言持久化、独立对话 findings。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:README.md#L55-L74` — scope 不是网络边界、资产 allow/block 只 gate 记录、真实边界需外部防火墙/代理。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:docs/PROVENANCE.md#L1-L12` — 基于 ARTEX `160fe13`、独立维护、AGPL 与改名/环境变量兼容说明。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:adapters/agent/README.md#L4-L20` — 外部 Agent 适配器定位、登录方式、写开关。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:adapters/agent/README.md#L57-L87` — 8 个工具、无通用 HTTP/shell、2 MiB 上限、错误脱敏、写不重试。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:adapters/agent/src/tools.js#L77-L90` — `allowWrites` 才注册 create_task/control_task。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:guard/guard.go#L1-L8` — “RoE authorization-scope mechanism was removed”的明确注释。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:report/report.go#L1-L14` — Markdown 报告渲染入口与输入结构。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:docs/VERIFICATION.md#L1-L20` — 历史 receipt、当前 CI、Windows/live provider 未验证的边界写法。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:config/config.go#L33-L33` — `LocalLLMOnly` 配置项。
- `cskwork/scopeweaver@a4815b69f5ccdec57976e174d51b10554faa6894:install.sh#L70-L80` — 自动安装 Docker 的 `curl ... | sh` 路径。
