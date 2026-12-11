---
id: ruoji6-artex
name: "ARTEX（RuoJi6 主线）"
tier: S
repo: "https://github.com/RuoJi6/ARTEX"
pinned_sha: "c556195791832f207986059bbac46abf7737696e"
license: "AGPL-3.0"
status: ok
family: [artex-family, mainline]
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
  sandbox: 2
  ui: 3
  benchmark: 0
  mcp: 2
  skills: 1
confidence: code_verified
---

# ARTEX（RuoJi6 主线）

## 结论摘要

RuoJi6/ARTEX 是当前这批二开项目实际对齐的 ARTEX 主线参照，当前 **v0.3.39 后 1 个提交（v0.3.39-1-gc556195，832 个提交）**。它保持 Go 单体 + 内嵌 Next.js + PostgreSQL、planner/worker 双角色、资产图 × 探索图、事件驱动意图闭环，同时把“可交付性”做成了平台能力：可选 HTTP Basic Auth、对外 MCP 服务端（带作用域令牌/企业限定/来源白名单/审计）、ScopeSentry 资产同步、按任务/会话的 Docker 沙箱隔离、透明出口网关、年度报告、Vercel Mock Demo。

与其它二开相比，它的优势是 **边界清晰且默认保守**：MCP 端点只认 Bearer 令牌、不走 Basic Auth；沙箱镜像不含主服务/LLM key/数据库凭据、非 root 运行；网关单独持 `CAP_NET_ADMIN` + host network；内置命令拦截规则默认生效。短板同样明确：只有单管理员、没有 RBAC；MCP 服务端一旦暴露就是真实任务创建面；报告只有 Markdown/年度汇总，没有 Word 级客户交付。

## 架构与执行流

- **总体分层**：前端 Next.js 静态导出并 `go:embed`；server 提供 REST + JWT + SSE；engine 每任务一个 plannerLoop + N 个 worker goroutine；agent 层 goals/planner/worker/mainagent；db 层用 pgx 落双图；支撑层包括 MITM 记录代理、guard/intercept 审批门、enrich 异步补全、MCP/skills/memory/report。
- **双图**：资产图全局共享（root_domain/subdomain/ip/service/app/endpoint，按公司归属）；探索图每任务独立（goal/intent/fact/finding/hint，spawns/derived_from/yields/proves 等血缘边）；`exploration_anchors` 把两边缝起来，支持资产测试覆盖度与覆盖图。
- **意图生命周期**：图变更 debounce 唤醒 planner → planner 读 `graph_overview` + coverage/scope → 派 0..N 条意图进 frontier → worker `claimNext` 领一条 → 取意图 asset_ids 原始资产 → 真实工具执行（HTTP 默认过 MITM）→ 写回 fact/asset/finding + activity → 再次唤醒 planner，直到 `prove_goal`。
- **worker 过程交换**：`search_all_worker_traces`/`list_worker_traces`/`get_worker_trace` 允许后续 worker 检索其他 work 的执行过程，不必等事实先落图。
- **planner todolist**：按任务保留、跨唤醒共享，串行利用链只记录一次、按依赖逐步派意图，避免并行乱序。
- **代码规模**：`server/server.go` 344 处 `HandleFunc`；`web/src/app` 32 个 `page.tsx`（29 个在 `(main)` 下）。

## Agent 角色与编排

内置 goals/planner/worker/mainagent/reporter/retester 六类角色。planner 是唯一意图生成者；worker 领一条意图、执行、写回即停；mainagent 负责对话、报告补写、工具触发即时任务；reporter 负责发现报告；retester 负责复测。编排特性包括：意图暂停/取消、`steer_work` 实时纠偏、`kill_work` 终止、暂停/恢复、任务 deadline、空转收尾、目标 gate（`prove_goal`/goal_met）。审批门是 guard/intercept：内置破坏性命令规则默认生效，LLM judge 与人工 ask 共同组成三档。

## 工具/MCP/技能

- **内置技能**：树内 3 个 `SKILL.md`（api-recon、playwright-cli、scopesentry），技能体系比二开薄；但支持 MCP 与自定义工具作为主要扩展面。
- **MCP 客户端**：`mcphttp/client.go` 支持 HTTP/stdio；系统设置可配远程 MCP（Streamable HTTP 或旧版 SSE）。
- **MCP 服务端（本仓库最有价值的新增）**：无状态 Streamable HTTP `/mcp`，只支持 initialize/ping/tools/list/tools/call，响应一律 `application/json`，不开 SSE、不维护会话。令牌作用域 `read` / `task:create` / `task:control`；read 工具含 list_tasks/get_task/get_task_graph/list_task_findings/list_companies/list_task_categories/list_llm_profiles；写工具含 spawn_task/pause_task/resume_task/add_task_hint。
- **MCP 安全**：`/mcp` 不走 Basic Auth、不接受管理员 JWT，只认 `Authorization: Bearer artex_mcp_...`；支持来源白名单（IP/CIDR）、可信代理 `X-Forwarded-For` 解析、企业限定、未结束任务上限、每小时建任务上限、有效期/吊销、每次调用审计（保留 20000 条）、带 Origin 的跨源浏览器请求直接 403、不发 CORS 头。
- **工具面**：Bash/HTTP/自定义工具/MCP 均可被 Agent 使用；自定义工具支持 command/script/http/shell；沙箱模式下这些执行面进入 per-task/per-session 容器。

## 记忆与知识

- **持久事实**：任务、双图、意图、finding、证据、activity、LLM 记录全部入 PostgreSQL；重启后不需要重新向模型解释历史。
- **memory/transcript**：由外部 `norma` SDK 提供（agentcore/tool/permission/harness/memory/transcript），本仓库没有自研 KB 或冷区压缩；长期记忆主要靠 transcript + 双图事实。
- **资产真值库**：资产图跨任务复用，公司归属与 task_scope 挂在其上；ScopeSentry 同步把外部资产按项目/任务维度导入并归并，避免重复收集。
- **年度报告**：`server/annual_report.go` 提供按年汇总（默认 2026、5 分钟缓存、800ms 流量超时），是运营视角的知识沉淀，不是 RAG。

## 证据/流量/报告

- **流量**：go-mitmproxy 记录型代理；worker 的 Bash/HTTP 全程留痕；finding 可绑定原始请求/响应流量；证据库独立于流量库，删除流量不影响已绑定证据。
- **证据面**：activity（每步工具调用/写回/错误/停止原因）、commands、traffic、artifacts、egress、LLM 记录；finding 复测支持确定性重放比对。
- **报告**：`report/report.go` 渲染 Markdown（标题、目标、生成时间、汇总、按严重度排序的 finding、PoC/证据）；`server/annual_report.go` 做年度汇总。没有 Word/OOXML。
- **人工复核**：发现支持手动复测、合并、状态流转；审批记录详情可展开查看调用详情。

## 沙箱/权限/安全

- **身份**：单管理员 JWT；可选 HTTP Basic Auth 作为外层访问验证（独立用户名/密码，bcrypt 存储，12 小时 HttpOnly cookie，网页/静态/API 均保护，`/api/health` 也保护；`/mcp` 例外，只认 Bearer 令牌）。没有 users/roles/RBAC。
- **沙箱（#217/#218）**：`internal/sandbox` 支持 local/docker 两种模式，scope 为 task/session/ephemeral；Docker 镜像承载 Bash/Python/扫描器/Playwright，不含 ARTEX 主服务、LLM key、数据库凭据，非 root 运行；工作区固定 `/workspace`，MITM CA 只读挂载；Manager 负责容器生命周期、exec/stream、per-target 锁与活跃 run 防自动停止。
- **出口网关**：`Dockerfile.gateway` + `cmd/artex-gateway` 作为沙箱全流量透明代理，只有该轻量容器持 `CAP_NET_ADMIN` + `network_mode: host`，接管沙箱网桥 TCP/DNS/UDP，消除环境变量绕过；沙箱容器保持非 root + `CapDrop: ALL`。
- **MCP 暴露面**：`/mcp` 按设计绕过 Basic Auth，令牌是唯一凭证；公网必须 HTTPS，且应配来源白名单/可信代理；令牌可按企业限定，但这是资产范围而非网络层拦截。
- **可疑安装/外连**：`install.sh:25` 有 `curl -fsSL https://get.docker.com | sh`（用户选择自动装 Docker 时）；未发现其他管道执行、base64 解码执行或隐藏回连。MCP 服务端、ScopeSentry、通知、LLM 都是显式配置的外连。

## UI/API/部署

- **UI**：32 页，覆盖仪表盘、任务/执行过程/探索图/覆盖图、发现/资产/流量、工作空间、Agent/LLM/MCP/命令拦截/日志、系统设置、MCP 服务端卡片、ScopeSentry 同步、Mock Demo。
- **API**：Go net/http + JWT + SSE，344 个路由；主要面 `/api/tasks`、`/api/assets`、`/api/exploration`、`/api/traffic`、`/api/mcp`、`/api/sync/*`、`/api/annual-report`。
- **部署**：一键 `install.sh`、Docker Compose、预编译 Release、源码 `-tags embedui`；支持反向代理 HTTPS、只开放 443、SSE 同源；Demo 只跑 Mock 前端，不执行真实扫描。
- **默认安全**：控制台默认本地；Basic Auth 默认关闭；MCP 服务端默认关闭（关闭时 `/mcp` 返回 404）；内置命令拦截规则默认生效；新库默认开启流量捕获/自动绑定/网络搜索/操作约束注入。

## 重要分支

| 分支 | 提交 | 用途 | 合并状态 |
|---|---|---|---|
| `main` | `c556195` | v0.3.39 主线 | 当前基准 |
| `mcp-server-implementation` | `0a0158a` | 对外 MCP 服务端/令牌/审计 | 已并入 main |
| `feat/issue-217-sandbox-container-isolation` | `f5b446e` | Worker/Chat 沙箱容器隔离 | 已并入 main |
| `RuoJi6/issue-160-one-click-backup` | `566c533` | 一键备份 | 已并入 main |
| `RuoJi6/issue-171-hot-reload-worker-concurrency` | `e65c0b0` | worker 并发热更新 | 已并入 main |
| `RuoJi6/issue-235-docker-proxy` | `449d9bf` | Docker 代理 | 已并入 main |
| `RuoJi6/gemini` | `044f420` | Gemini provider | 已并入 main |
| `RuoJi6/feat/issue-189-ai-auto-merge-findings` | `257b158` | AI 自动合并 finding | 已并入 main |
| `RuoJi6/feat/issue-194-memory-limit` | `ea4377e` | 内存限额 | 已并入 main |
| `RuoJi6/fix/issue-196-read-only-review` | `e2433c6` | 只读复核 | 未合并 |
| `feat/proxy-auto-resume-on-reconnect` | `497f128` | 代理重连自动恢复 | 未合并 |
| `agent/mika/github-5` / `codex/fix-issue-35` / `codex/fix-date-filter-layout` | `0d1b042`/`b9a59e0`/`08eb01b` | 外部贡献/修复 | 未合并，需逐条审 |

结论：主线分支大多是已合并的历史 issue 分支，适合按 issue 回溯；未合并的只读复核、代理恢复、外部贡献分支可作为后续 patch 候选。

## ARTEX 映射表

| ARTEX 模块 | 本仓库实现 | 与主线关系 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | README#L552-L718 完整定义 | 主线本体 | 基准 |
| 身份/RBAC | 单管理员 + 可选 Basic Auth | 主线本体；无 RBAC | 基准 |
| MCP 服务端 | `server/mcp_server.go` + 作用域令牌 | 主线新增，领先多数二开 | 很高，直接采用 |
| 沙箱/出口 | `internal/sandbox` + `cmd/artex-gateway` | 主线新增 #217/#218 | 很高，直接采用 |
| 证据/流量 | MITM + evidence + finding traffic binding | 主线本体 | 基准 |
| 报告 | Markdown + 年度报告 | 主线本体，无 Word | 需补强 |
| 知识/记忆 | norma memory + 双图 | 主线本体，无 KB | 中 |
| UI/部署 | 32 页、Docker/二进制/Compose | 主线本体 | 基准 |

## 采用建议

1. **P0 以本仓库作为 ARTEX 基线**：其它二开的差异都应相对 `c556195` 计算；它的双图、意图生命周期、审批门定义最完整。
2. **P0 直接采用 MCP 服务端设计**：作用域令牌 + 来源白名单 + 企业限定 + 配额 + 审计 + 不走 Basic Auth 的明确边界，是“对外可控入口”的范本。
3. **P0 直接采用沙箱 + 网关分层**：主服务/密钥与执行面分离，沙箱非 root + CapDrop，只有网关持 CAP_NET_ADMIN；这比在 Agent 进程里直接跑 Bash 安全得多。
4. **P1 补 Basic Auth 之外的 RBAC**：当前只有单管理员；若要多人/多团队使用，需要 users/roles/task 级权限，不能只靠企业令牌。
5. **P1 补报告交付**：Markdown 适合内部/SRC，客户交付需要 Word/OOXML、截图嵌入、攻击动作时间线；可参考 Pojun/Pro。
6. **P2 评估 ScopeSentry 同步**：它是资产入口而非扫描器，适合已有 ScopeSentry 的团队；没有该系统的团队不要为此引入额外依赖。

## 证据索引

- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:README.md#L552-L610` — 总体分层、组件职责、双图与支撑子系统。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:README.md#L612-L718` — 双图、意图生命周期、worker 过程交换、planner todolist。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:README.md#L363-L373` — 可选 HTTP Basic Auth 的保护范围、`/mcp` 例外、12 小时 cookie。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:README.md#L384-L460` — 对外 MCP 服务端、令牌作用域、来源白名单、企业限定、审计与安全提示。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:server/mcp_server.go#L17-L31` — 无状态 Streamable HTTP、只认 Bearer、不开 SSE、协议版本。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:server/mcp_server_tools.go#L18-L38` — MCP 工具白名单、令牌 scope、不可信内容提示。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:Dockerfile.sandbox#L1-L12` — 沙箱镜像不含主服务/LLM key/DB 凭据、非 root。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:Dockerfile.gateway#L1-L8` — 网关仅持 CAP_NET_ADMIN + host network，沙箱保持 CapDrop ALL。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:internal/sandbox/types.go#L16-L42` — local/docker 模式、task/session/ephemeral scope、`/workspace` 与 MITM CA 挂载。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:internal/sandbox/manager.go#L33-L50` — 容器生命周期、exec/stream、per-target 锁与活跃 run 防自动停止。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:report/report.go#L1-L14` — Markdown 报告入口。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:server/annual_report.go#L14-L23` — 年度报告默认年份、缓存与流量超时。
- `RuoJi6/ARTEX@c556195791832f207986059bbac46abf7737696e:install.sh#L20-L30` — 自动安装 Docker 的 `curl ... | sh` 路径。
