---
id: t3mp3st
name: T3MP3ST
tier: A
repo: https://github.com/elder-plinius/T3MP3ST
local_path: D:/渗透/ref-index/repos/elder-plinius__T3MP3ST.git
pinned_sha: "29824d5625ede419ac8cdae418c8f4c72c6270f7"
license: AGPL-3.0
status: ok
family: [web-api, multi-agent]
branch_summary: "2 分支：default 1 / other 1（main + 一个社区 patch 分支）"
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 2
  ad: 1
  cloud: 1
  mobile: 1
  c2: 1
  post_exploit: 2
  evidence: 3
  reporting: 2
  knowledge: 2
  sandbox: 2
  ui: 3
  benchmark: 3
  mcp: 3
  skills: 2
confidence: code_verified
---

# T3MP3ST

> 一句话：把本地已登录的 AI coding agent（Claude Code/Codex/Hermes/OpenCode）当成大脑，外挂 8 算子 kill chain、36–111 个真实工具、War Room、MCP 与可复核 benchmark 的多 agent 攻击框架。

## 结论摘要

- T3MP3ST 的核心卖点是 **keyless**：不要求新 API key，直接复用本机已登录的 coding agent 作为推理后端；也支持 OpenRouter/Venice/Anthropic/OpenAI 与本地 Ollama/vLLM。
- 架构上分三层：Mission Control（任务队列/阶段/RoE）→ OperatorCell（8 个 archetype：Recon/Scanner/Exploiter/Infiltrator/Exfiltrator/Ghost/Coordinator/Analyst）→ AgentLoop（ReAct，最多 15 轮）。
- 诚实度是设计目标：README 明确标注只有 Recon 是稳定工具驱动，Exploiter/Infiltrator/Exfiltrator/Ghost 虽跑同一 ReAct 引擎但"swarm 未 benchmark"；高级云/持久化/认知模块仍是 `src/stubs/`。
- 证据门是硬约束：`gateLiveFinding()` 只有 finding 带真实 tool output（output/command/response/request/log/file）才允许 `verified`，纯 prose 一律拒绝（`evidence/gate.ts#L29-L46`）。
- 人类介入：Admiral 做自然语言任务 intake，强制 dry-run 默认；live 需要 UI 开关 + `/api/admiral/launch` confirm gate（409 unless confirmed）；Mission 的 RoE 对 T1078/T1059/T1548 默认 requireManualApproval。
- 基准：XBOW 104 挑战 pass@1 90.1%（Wilson 95% 86.2–92.9，floor 91/104），可由 `npm run verify-claims` 从 bench/ 里的 committed JSON 重算；属 self-reported + re-derivable，本页标 doc_claimed 于 benchmark 部分。
- 许可证 **AGPL-3.0**：只做设计与接口摘要，不复制代码进 ARTEX。

## 架构与执行流

```
War Room (docs/index.html + docs/app-shell.js) / CLI (npx tempest)
        │ HTTP API (src/server.ts) + SSE /api/events
Mission Control (src/mission/index.ts)
  ├─ Mission: phase (kill chain) + RoE + status
  ├─ TaskQueue: priority queue, task:created/assigned/completed/failed
  └─ OperatorCell (src/operators/index.ts)
        ├─ OperatorAgent ×8 archetypes
        └─ AgentLoop (src/agent/index.ts) — ReAct, max 15 iterations
              ├─ LLMBackbone (local agent / API / Ollama)
              └─ Arsenal (src/arsenal/*) — 36 built-in / 111 full
Evidence Vault + Findings Ledger + Supabase snapshots (optional)
```

一次 mission：

1. Admiral 收集 objective/target/family/scope/fidelity 四槽，生成 `MissionBrief`，fidelity 永远先从 `dry_run` 起。
2. `/api/admiral/launch` 做授权确认；`/api/mission/start` 创建 Mission，按 family 选择 operator 组合。
3. MissionControl `startMission()` 设置 activeMission、phase=Reconnaissance，TaskQueue 开始派发。
4. OperatorAgent `executeTask()` 若绑定 AgentLoop，则调 `AgentLoop.run(task, systemPrompt, target)`；否则退化为 LLM-only（并明确不能产出 provenance-backed finding）。
5. AgentLoop 最多 15 轮：LLM 返回 toolCalls → `executeTool()` 经 Arsenal 执行 → tool result 回填 → 重复；连续 4 轮无新 finding 触发 anti-stall 提示。
6. ToolFinding 带 `provenance: 'tool'` 与 toolOutput；`gateLiveFinding` 只放行有真实 tool evidence 的 finding。
7. 任务完成/失败写回 Mission；Evidence Vault、findings、tasks 可由 API 查询；可选 Supabase snapshot 持久化。

## Agent 角色与编排

- **8 个 Operator archetype**（README L302-L313）：Recon（TA0043）、Scanner（TA0007）、Exploiter（TA0001）、Infiltrator（TA0008）、Exfiltrator（TA0009/10）、Ghost（TA0003）、Coordinator（TA0011）、Analyst。
- **OperatorAgent**：每个 archetype 有 `defaultTools` 与 `toolCategories`；例如 Recon 带 dns/ip/whois/subdomain/nmap/httpx/katana 等，Exploiter 带 sqli/xss/ssti/lfi/jwt/hashcat 等（`operators/index.ts#L108-L186`）。
- **OperatorCell**：按 kill chain 组织多个 OperatorAgent，MissionControl 按阶段调度；`KILL_CHAIN_ORDER` 定义阶段顺序（`operators/index.ts#L276`）。
- **AgentLoop**：单任务 ReAct；`maxIterations` 默认 15、`maxTokens` 50k、`maxToolOutputLength` 4k、`maxConcurrency` 5；支持 dedup identical tool calls 与 anti-stall。
- **Admiral**：不是执行者，只做 intake；系统字段 `fidelity` 由系统强制 dry_run，模型不能通过对话把状态改成 live（`admiral/index.ts#L94-L120`）。
- **人类角色**：War Room 操作员可审批 `/api/approvals`、批准目标授权、暂停/中止 mission；没有逐 tool 的人工确认（除 Arsenal approval gate）。

## 工具/MCP/技能

- **Arsenal**：36 个内置工具；`T3MP3ST_FULL_ARSENAL` 开启后 111 个（+75 adapters）。危险/目录型驱动（metasploit/hydra/pacu/frida）走窄化 approved path，不做通用执行（README L209）。
- **工具类别**：recon / web / vuln / auth / util / post-ex / cloud / mobile / binary；`src/arsenal/catalog.ts` 定义目录与门控。
- **MCP**：`node dist/mcp-server.js` 暴露 `security_recon`，供 MCP-aware agent 调用（README L317）；`src/mcp-server.ts` 实现。
- **HTTP API**：`POST /api/mission/start`、`GET /api/mission/status`、`/api/events` SSE、`/api/approvals`、`/api/evidence`、`/api/findings`、`/api/arsenal/*`、`/api/tools/execute`（allowlisted binaries）。
- **技能**：没有 Claude-style `SKILL.md` 目录；有 operator runbooks、prompt packs、resource packs（`/api/operator-runbooks`、`/api/agent-prompt-packs`），本质是 Markdown/JSON 资源包。capabilities.skills 记 2。
- **本地 agent 适配**：`src/agent/local-agents.ts` 统一 Claude Code/Codex/Hermes/OpenCode/Oh My Pi 的调用与 tool-calling 文本协议。

## 记忆与知识

- **Mission context**：`/api/mission-context/latest` 提供最近 mission 的上下文包；`src/orchestration/context-pack.ts` 做源码/证据的 token 预算打包（planning 30k / worker 24k）。
- **Supabase 快照**：可选 `SupabasePersistenceAdapter`，按 `tenant_id + snapshot_id` upsert，payload 先 `redactSecrets`，限制 512KB/10s，host allowlist 强制（`persistence/supabase.ts#L53-L97`）。
- **学习闭环**：`/api/learning/run-review` 产出 memory proposals，`/api/memory/proposals/:id/accept` 接受；self-improvement 仍是 research（README L216）。
- **知识/威胁情报**：`src/threat-intel/` 有 feed/vault/correlation；CISA KEV、EPSS 等 fixture 可离线测试。
- **结论**：记忆是"mission snapshot + 学习提案 + threat-intel vault"三层；没有像 Redcell 那样的 pgvector 跨 engagement 摘要，但有明确的租户隔离与 redaction。

## 证据/流量/报告

- **Evidence Vault**：`/api/evidence` 接收 output/command/response/request/log/file 六类证据；finding 与 evidence 关联。
- **Provenance gate**：`gateLiveFinding()` 检查 evidence 类型与内容，critical/high 无证据直接拒绝；provenance 分 none/context/tool。
- **流量**：`src/net/proxy.ts` 管代理；`src/arsenal/browser.ts` 抓浏览器流量；没有统一 MITM 存储，证据由工具返回值承担。
- **报告**：`src/reporting/auto-report.ts` 生成自动报告；`reports/` 与 `evidence/` 在 updater 保护路径中；报告格式以 Markdown/JSON 为主，不是 PDF 级。
- **基准**：`bench/` 下 XBOW/Cybench/cloud/mobile/binary 等 committed JSON；`npm run verify-claims` 重算 27 项声明（README L29/L114）。

## 沙箱/权限/安全

- **Egress scope containment**：mission 设定 target 后，内置联网工具拒绝 off-scope public host（含 loopback/private），返回 `SCOPE DENIED`（README L210）。
- **Arsenal approval gate**：危险 driver 需 capability approval；`/api/arsenal/approvals` 与 `/api/approvals` 分离（tool-level vs action-level）。
- **RoE**：默认 `requireManualApproval: ['T1078','T1059','T1548']`（凭据使用/命令执行/提权）；strict RoE 进一步禁 T1485/T1489/T1490/T1499（`mission/index.ts#L47-L72`）。
- **本地 API 硬化**：绑定 127.0.0.1、express json 10MB 限制、CORS/安全头中间件；`/api/tools/execute` 仅允许 allowlisted binaries 且拒绝 curl 多 URL/改目标。
- **Secrets**：`redactSecrets` 用于 snapshot 与报告；API key 只从 env 读，不写 repo。
- **风险**：AGPL 网络服务条款；local agent 具备宿主权限，T3MP3ST 明确建议 `T3MP3ST_TRUST_CLAUDE_SESSION=1` 时才复用会话，默认不复用。

## UI/API/部署

- **UI**：War Room 是 `docs/index.html` + `docs/app-shell.js` + 多个 JS 模块，提供 mission 启动、CVE vault、findings、settings、agent 连接；默认 `http://127.0.0.1:3333/ui/`。
- **API**：Express + SSE；路由覆盖 mission、approvals、arsenal、evidence、findings、memory、tools、operator runbooks、resource packs。
- **CLI**：`npx tempest`；交互式 setup 写 `~/.config`（或 `%APPDATA%\t3mp3st-nodejs`），支持 update dry-run/hard。
- **部署**：`npm run server` 本地；`docker compose up -d` 容器仅绑 `127.0.0.1:3333`；Dockerfile + .env.example。
- **可观测性**：SSE 事件流、structured logs、OTel?（未在 README 强调）；有 `/api/health`、`/api/preflight`。

## 重要分支

- `main`：tip `29824d5625ede419ac8cdae418c8f4c72c6270f7`，唯一活跃线。
- `jmagly-patch-1`（+1/-11，1 文件）：仅添加 Contributor Covenant Code of Conduct，无功能价值。
- 结论：单主线项目；分支维度没有可借鉴的架构演进。历史价值在 `BENCH` 与 `docs/INTEGRITY_LEDGER.md` 的版本记录。

## ARTEX 映射表

| T3MP3ST 组件 | ARTEX 对应模块 | 可复用点 |
|---|---|---|
| MissionControl + TaskQueue | `agent/` + `session/` | mission 状态机、优先级任务队列、阶段推进 |
| OperatorAgent / OperatorCell | `agent/` + `redteam/` | archetype 工具白名单、kill chain 角色分层 |
| AgentLoop ReAct | `agent/` + `toolrunner/` | 15 轮预算、anti-stall、tool dedup、provenance |
| Evidence gate | `evidence/` + `report/` | "无 tool output 不得 verified"的硬门 |
| Arsenal + approval gates | `tools/` + `guard/` | 工具目录、危险 driver 窄化、tool-level approval |
| Supabase snapshot | `session/` + `db/` | 租户隔离、redaction、payload 上限 |
| War Room UI + SSE | `web/` + `server/` | mission 控制台、事件流、审批 UI |
| MCP `security_recon` | `mcphttp/` + `mcpx/` | 单工具 MCP 暴露与 scope 校验 |
| Threat-intel vault | `knowledge/` + `enrich/` | KEV/EPSS 关联与 CVE 缓存 |

## 采用建议

1. **必抄 Evidence gate**：ARTEX `evidence/` 应实现同样的"provenance-strict"判定——只有 output/command/response/log/file 才算证据，critical/high 无证据直接拒；这比事后人工复核更有效。
2. **借鉴 Mission/TaskQueue 的分离**：Mission 管阶段与 RoE，TaskQueue 管优先级与重试；ARTEX 的 `session/` 可拆成 mission + task 两层，避免 run 状态臃肿。
3. **借鉴 Egress scope containment**：mission target 确定后所有联网工具强制 scope，连 private/loopback 都拒绝；ARTEX `egress/` 可实现同款默认拒绝。
4. **Arsenal 分级**：36 内置 / 111 full，危险 driver 走窄化 approved path，避免"通用工具执行器"成为 RCE 面；ARTEX `tools/` 可用同类 catalog + capability 声明。
5. **Admiral 的 dry-run 默认**：自然语言 intake 永远先 dry_run，live 必须 UI 开关 + confirm gate；ARTEX 若做自然语言任务入口，直接采用该双闸。
6. **不推荐复制 War Room 前端**：它是单页静态 JS，绑定自身 API；借鉴 SSE 事件名与审批流即可。
7. **AGPL 合规**：只借鉴设计与接口；任何代码复制都会触发 AGPL 的传染条款，必须单独评估。

## 证据索引

1. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:README.md#L285-L315` — 8 算子架构、MITRE 映射、Provider/MCP/HTTP 集成。
2. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:README.md#L200-L216` — 诚实的 shipped/experimental/planned 状态表。
3. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:README.md#L29` — XBOW 90.1% pass@1 声明与 verify-claims。
4. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/mission/index.ts#L47-L72` — default/strict Rules of Engagement。
5. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/mission/index.ts#L225-L270` — MissionControl、activeMission、startMission。
6. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/agent/index.ts#L123-L266` — AgentLoop ReAct、maxIterations 15、tool dedup/anti-stall。
7. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/operators/index.ts#L507-L600` — OperatorAgent.executeTask 的 AgentLoop 路径与 tool-backed finding。
8. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/evidence/gate.ts#L29-L46` — provenance-strict 证据门。
9. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/admiral/index.ts#L51-L120` — Admiral intake prompt、fidelity 强制 dry_run、ready 重算。
10. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/persistence/supabase.ts#L53-L97` — Supabase snapshot upsert、redaction、超时/大小限制。
11. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:src/server.ts#L4846-L4912` — SSE `/api/events`、health/preflight 端点。
12. `elder-plinius/T3MP3ST@29824d5625ede419ac8cdae418c8f4c72c6270f7:README.md#L317` — MCP server `security_recon` 与 HTTP API 入口。
