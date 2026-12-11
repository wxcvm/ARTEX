---
id: xalgorix
name: "Xalgorix"
tier: S
repo: "https://github.com/xalgorix/xalgorix"
pinned_sha: "b6ac72baa39eb6d36ed0a3d614562272560c73d1"
license: "Apache-2.0"
status: ok
family: [agent-harness, pentest-agent, verifier, go]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 2
  ad: 1
  cloud: 2
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 3
  sandbox: 1
  ui: 3
  benchmark: 1
  mcp: 0
  skills: 3
confidence: code_verified
branch_summary: "531 个分支：fix 172、release 203、feature 67、docs 23、chore 17、agent 1、其他 48"
evidence:
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/agent/verifier.go#L1-L45"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L93-L111"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L113-L139"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L178-L194"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/methodology/registry.go#L31-L54"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/web/auth_session.go#L23-L45"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L72-L91"
  - "xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:README.md#L90-L98"
---

# Xalgorix

固定提交 `b6ac72baa39eb6d36ed0a3d614562272560c73d1`（main，2026-12-10）。许可证 Apache-2.0（`LICENSE`）。仓库 1087 个文件：Go 后端 `internal/` 934、React `webui/` 80、部署 `deploy/` 14；单二进制 + 内嵌 dashboard。

## 结论摘要

- Xalgorix 是**单二进制 Go 渗透 agent**：`cmd/xalgorix` 分发 web 模式（`internal/web` dashboard/API）与 scan 模式（agent 循环），工具、报告、认证、数据存储全部编译进一个二进制。
- 方法论是硬编码的 **22 phase**：从 Deep Recon/Attack Surface Mapping、Manual Discovery 到 Exploit Verification、Final Report；phase 编号是分类而非时序，引擎按 surface applicability 调度，但每个适用 phase 必须有真实义务或显式 disposition（`internal/methodology/registry.go#L31-L54`）。
- **源码/黑盒差异**：白盒支持是提示级/分支级——`agent_prompt.go` 有 whitebox guidance，`code-scan-source-scanning` 分支扩展源码扫描；主线仍是黑盒 22-phase，未见独立 source→sink 引擎（`docs/ARCHITECTURE.md#L83`）。
- 多代理是 **coordinator + 最多 3 个 specialist**：侦察后按“授权/业务逻辑、注入/服务端、源码/客户端”拆分不重叠角色；`agentsgraph.Graph` 是 scan-scoped，包含 runner、信号量、取消、部分证据与结果（`docs/ARCHITECTURE.md#L93-L111`）。
- 核心记忆是 **hypothesis/evidence ledger**：类型化图，按 class/endpoint/parameter/role 去重，状态 `queued/testing/proven/rejected/blocked/exhausted`，原子持久化到 `<scanDir>/ledger.json`，重启可恢复（`docs/ARCHITECTURE.md#L113-L139`）。
- 验证门是**双层的**：报告工具 `report_vulnerability` 先过方法/利用证明/误报/一致性/去重/严重度门；随后独立 Verifier（8 turns、3 分钟上限、只读工具、不能报告/派生 agent）重新测试，给出 `confirmed/rejected/inconclusive`（`internal/agent/verifier.go#L1-L45`）。
- 最终 finding 带唯一验证标签：`verified`（独立复现）、`exploit-proven`（Verifier 不确定但自身 PoC 有具体利用结果）、`needs-manual-verification`（保留但未证实）（`docs/ARCHITECTURE.md#L186-L192`）。
- 还有 **precision finish-gate**：ledger 中标记 `proven` 但没有关联 finding 时拒绝完成（有界，不会死锁），强制“先记录再收口”（`docs/ARCHITECTURE.md#L137-L139`）。
- 专项证据工具：`authz_matrix` 用 primary/second/anonymous 三种身份重放同一请求做差分（IDOR/BOLA/BFLA）；`browser_action command=verify_xss` 用带 nonce 的 dialog 确认 XSS 执行，而不是看反射（`docs/ARCHITECTURE.md#L141-L163`）。
- 安全边界偏弱：默认单机 root 运行，Docker 推荐 `--privileged`；没有容器内 agent 沙箱，只有 `scopeguard`（host/URL 范围、loopback）+ 限速 + `sandbox/policy.go` 的凭据策略。
- 产品化程度高：React dashboard `127.0.0.1:9137`、REST + WebSocket、PDF 报告、Discord/Telegram 通知、扫描队列/恢复、API token、计划任务；适合作为 ARTEX 的**单机版交互/编排参考**。

## 架构与执行流

```text
cmd/xalgorix
  -> web mode: internal/web (REST + WS + embedded React)
  -> scan mode: internal/agent loop
       reason -> tool call -> observe -> repeat
       coordinator -> 3 specialists (agentsgraph)
       ledger (scanctx) <- hypotheses/evidence
       report_vulnerability -> gates -> independent Verifier
  -> internal/reporting (PDF)
```

1. 用户创建 scan（single/dast/wildcard）；`internal/web` 为每个 scan 建独立 goroutine + `scanctx`，并发扫描互不串线（`docs/ARCHITECTURE.md#L68-L71`）。
2. Agent 构建 22-phase 方法论系统提示，循环调用 LLM；每次工具调用前过 scope guard、phase guard、passive-recon guard 与 rate policy（`#L72-L91`）。
3. 侦察产出计划后 `hookLedgerSeed` 为每个候选漏洞类播种 hypothesis；coordinator 按 ledger 状态把不重叠工作分给 3 个 specialist。
4. specialist 用 `record_hypothesis`/`add_hypothesis_evidence`/`update_hypothesis`/`read_ledger` 读写共享图；`authz_matrix`/`verify_xss` 产出确定性证据。
5. 候选 finding 调 `report_vulnerability`：字段/证明/误报/一致性/去重/严重度门 → Verifier 复测 → 打 `verified/exploit-proven/needs-manual-verification` 标签。
6. `internal/reporting` 从持久化 findings 渲染品牌 PDF；`report.go` 提供报告 API；`notify.go` 发 Discord/Telegram。

## Agent 角色与编排

| 角色 | 实现 | 约束 |
|---|---|---|
| Coordinator | root agent | 侦察后分派 specialist，自己继续工作，收齐子结果才 finish |
| Specialist ×3 | `agentsgraph` 子代理 | 固定 profile：授权/业务逻辑、注入/服务端、客户端/源码；证据契约 + 停止规则 |
| Verifier | `internal/agent/verifier.go` | 只读工具（terminal/curl、http、browser、notes、web_search、oob），8 turns/3 分钟，不能报告/派生 |
| 报告 agent | `internal/tools/reporting` | 负责 `report_vulnerability` 与 finding store |

- 三个 specialist 不是动态角色：`hookLedgerSeed` + deterministic profiles 决定分工；ledger 驱动调度，避免重复测试。
- `spawn_agent`/`check_agent`/`wait_agent` 始终注册；finish gate 在子代理仍在运行或结果未收集时阻塞；停止 root 会取消全部后代并等待清理（`docs/ARCHITECTURE.md#L101-L111`）。
- 共享资源账本：duration 从 root 开始、token 跨 LLM client 聚合、iterations/tool calls 原子预留，防止并行 specialist 超预算。

## 工具/MCP/技能

- **工具注册表**：`internal/tools/registry.go` 是模型看到的工具面；每个子包一个能力：`terminal`、`browser`+`pageagent`、`httpclient`、`websearch`、`codesearch`、`fileedit`、`notes`、`python`、`reporting`、`agentmail`、`agentsgraph`、`proxy`、`oob`、`finish`、`iolimit`、`skills`（`docs/ARCHITECTURE.md#L165-L176`）。
- **无 MCP**：仓库没有 MCP client/server；扩展靠内置工具子包与 skills 语料，不支持第三方 MCP server（`internal/tools/` 中无 mcp 模块）。
- **技能**：`internal/tools/skills/data/` 是嵌入二进制的 methodology corpus，按 ai-security/api-security/application-security/cloud-security 等分类，每类多个 `SKILL.md`；`internal/methodology` 只定义 phase，不定义技能。
- **工具注册细节**：`Registry.Register`、`Get`、`List`、`SchemaXML`、`VisibleToolSnapshots`、`SetSchemaHidden`；工具 schema 以 XML 形式给模型，支持 lean schema 与隐藏工具（`internal/tools/registry.go#L180-L245`、`#L406-L485`）。
- **OOB**：`internal/oob` + `interactsh` 集成，盲类漏洞用回调确认；`agentmail` 处理邮件/OOB 交互。

## 记忆与知识

| 面 | 实现 | 持久化 |
|---|---|---|
| Hypothesis ledger | `internal/scanctx/ledger.go` | `ledger.json`，原子写 |
| Findings | `internal/tools/reporting` store | 每 scan `scan.json` |
| 会话 | 内存 + scan record | `scan.json`（事件/findings） |
| 知识 | 嵌入 skills corpus + phase registry | 二进制内 |
| 预算 | `agentsgraph` resource ledger | 运行内，重启重置 |

- ledger 的 hypothesis 字段包括 identity、preconditions、baseline/control、confidence、status、owner、next-best action、append-only evidence；confirmed finding 用 reporting ID 引用而不是复制（`docs/ARCHITECTURE.md#L120-L124`）。
- `scan.json` 是每个 scan 的不可变记录（metadata/events/findings），完成后缓存；`internal/storage` 原子写避免撕裂（`#L234-L241`）。
- 没有跨 scan 学习；知识是静态技能语料 + 方法论 phase，不是可查询图谱。

## 证据/流量/报告

| 面 | 现状 | 证据 |
|---|---|---|
| 利用证明 | `report_vulnerability` 强制 concrete exploitation outcome（命令输出、提取数据、OOB 回调） | `docs/ARCHITECTURE.md#L178-L192` |
| 验证 | 独立 Verifier；`verified`/`exploit-proven`/`needs-manual-verification` 三标签 | `internal/agent/verifier.go#L1-L45` |
| 差分 | `authz_matrix` 三身份重放；`verify_xss` dialog nonce | `docs/ARCHITECTURE.md#L141-L163` |
| 流量 | HTTP client + proxy + HAR（`internal/har`）；无统一抓包库，证据在 finding 的 PoC/ledger | `internal/har/` |
| 报告 | `internal/reporting/generate.go` 生成品牌 PDF；含 methodology disposition | `internal/reporting/methodology.go` |

- Verifier 的 `submit_verdict` 只接受三种 verdict：`confirmed`（独立复现真实影响）、`rejected`（能正面证明不是漏洞）、`inconclusive`（无法复现也无法否定）（`verifier.go#L79-L86`）。
- 报告门还有 `_validate_fix_verification`/`_validate_analysis_fields` 等字段校验，确保 impact/PoC/CVSS 讲同一件事（`internal/tools/reporting/reporting.go`）。
- 这套“提交者自证 + 独立 verifier + 三标签”是六个项目里最接近 ARTEX `adversarial_gate` 的设计。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 运行身份 | 原生运行为当前用户（通常 root）；Docker 推荐 `--privileged` | `README.md#L85-L96` |
| scope | `internal/scopeguard` 校验 host/URL 白名单、loopback、端口；`agent_guard.go` 做 phase/passive 限制 | `internal/scopeguard/scopeguard.go`、`docs/ARCHITECTURE.md#L82-L91` |
| 限速 | `XALGORIX_RATE_LIMIT_*` / `_RATE_RPS` / `_RATE_BURST`，每次请求过 guard | `docs/ARCHITECTURE.md#L259-L260` |
| 凭据 | `internal/sandbox/policy.go` 凭据策略；dashboard 密码 bcrypt hash；API token 存 SHA-256 摘要、常量时间比较 | `internal/web/auth_session.go#L23-L45`、`README.md#L96-L98` |
| Web 认证 | session cookie 24h、登录失败按 IP 退避、CSRF 中间件 | `internal/web/auth_session.go#L23-L56` |
| 隔离 | 无容器内 agent 沙箱；工具直接在宿主/容器 root 下执行 | 结构事实 |

结论：Xalgorix 的“安全”是**范围与限速**，不是隔离；`--privileged` 是官方推荐姿势。ARTEX 若部署，必须把它放进独立网络命名空间/一次性 VM，不要与生产同机。

## UI/API/部署

- **UI**：React dashboard 编译进二进制（`//go:embed static/*`），默认 `127.0.0.1:9137`；页面含 Overview、Scan detail（22 phase 进度）、Findings、Settings、Chat、Reports、Schedules。
- **API**：REST `/api/*` + WebSocket scan events；Bearer token（`XALGORIX_API_TOKEN`/`XALGORIX_API_TOKENS`）只授权 `/api/*` 与 scan-event WS，不能进 dashboard/operator 设置；人类登录用 session cookie（`README.md#L96-L98`）。
- **部署**：单二进制（installer/go install）或 Docker/Compose；数据卷 `/data`；`XALGORIX_BIND` 默认 127.0.0.1，暴露 0.0.0.0 需显式设置。
- **扫描模式**：`single`（单 URL/host）、`dast`（深度爬取 + 参数挖掘）、`wildcard`（子域枚举 + 逐子域扫描）；多目标经 scan queue，支持 resume（`docs/ARCHITECTURE.md#L212-L218`）。
- **通知**：Discord/Telegram，按 `MIN_SEVERITY` 过滤；完成摘要默认关闭。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `main` | `b6ac72baa39eb6d36ed0a3d614562272560c73d1`（2026-12-10） | 默认分支，最新为 webhook 出网代理校验 |
| `code-scan-source-scanning` | `f72edbd3d3a28b329a1642ded7d432c1eaa03c49`（2026-07-09） | 源码扫描线，对应 whitebox/source-assisted 能力 |
| `docker-compose-persist` | `39da52f72d202a3e720603231c6c01b1aee48865`（2026-07-10） | Compose + `/data` 持久化 Settings |
| `agent/fix-llm-usage-loops` | `e60c23724b9780d93fb0f4760a515cdbebf272e8`（2026-07-31） | 修复 LLM usage 统计循环 |

531 个分支中 release 203、fix 172，说明上游发布节奏极快（大量版本分支/tag 型分支）；`code-scan-source-scanning` 是理解白盒能力的关键分支。

## ARTEX 映射表

| ARTEX 面 | Xalgorix 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| `agent/` adversarial gate / finding workflow | `report_vulnerability` 门 + Verifier | 提交门 + 独立复现 + 三标签 | 最高价值；可直接映射 ARTEX finding 状态 |
| `agent/blackboard` | hypothesis ledger | 类型化 hypothesis、append-only evidence、precision finish gate | 高价值；与 ARTEX 黑板可合并 |
| `agent/` 多代理 | coordinator + 3 specialists | 不重叠分工、共享资源账本、finish gate | 中高价值；ARTEX planner 可借鉴 |
| `tools/` | `internal/tools/*` | 工具注册表/SchemaXML/隐藏工具/lean schema | 中价值；ARTEX tools 已是 Go，可对照 |
| `traffic/` | HTTP client + HAR + proxy | HAR 导出、请求回放 | 中价值；不如 RedAmon 完整 |
| `report/` | `internal/reporting` PDF + methodology disposition | phase 覆盖声明、品牌 PDF | 高价值；ARTEX report 可补 methodology 附录 |
| `guard/` | scopeguard + rate policy | host/URL 范围、限速、phase guard | 高价值；但无隔离，需自行加沙箱 |
| `mcphttp/` | 无 MCP | — | 不适用 |

## 采用建议

1. **优先采用**：`verified`/`exploit-proven`/`needs-manual-verification` 三标签 + 独立 Verifier 的“只读工具/固定预算/不能报告”约束；这能直接强化 ARTEX 的 adversarial gate。
2. **优先采用**：precision finish-gate（proven 必须有 finding，否则拒绝完成）；用有界循环实现，避免死锁。
3. **优先采用**：hypothesis ledger 的 `baseline/control` 字段与 `authz_matrix` 三身份差分；比单纯“重放一次”更能证明越权。
4. **选择性采用**：22-phase registry 作为报告附录/覆盖声明；ARTEX 的方法论可以映射到自己的 phase/step。
5. **不要照搬**：root/privileged 运行、无沙箱、无 MCP；ARTEX 必须保留容器隔离与工具白名单。

## 证据索引

- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/agent/verifier.go#L1-L45` — 独立 Verifier 的定位、工具限制、预算。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/agent/verifier.go#L79-L86` — `submit_verdict` 三态。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L93-L111` — coordinator + specialist + agentsgraph。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L113-L139` — hypothesis ledger 与 precision finish-gate。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L141-L163` — authz_matrix 与 verify_xss。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L178-L194` — 报告门与三验证标签。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/methodology/registry.go#L31-L54` — 22 phase 定义与“编号是分类不是时序”。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/web/auth_session.go#L23-L45` — session/CSRF/退避。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:internal/tools/registry.go#L180-L245` — 工具注册/查询/list。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:README.md#L90-L98` — privileged 容器与 API token 语义。
- `xalgorix/xalgorix@b6ac72baa39eb6d36ed0a3d614562272560c73d1:docs/ARCHITECTURE.md#L212-L241` — scan 模式、数据流、持久化。
