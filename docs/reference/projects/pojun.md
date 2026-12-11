---
id: pojun
name: "Pojun（破军）"
tier: S
repo: "https://github.com/chu0119/Pojun"
pinned_sha: "4add13058ee84d05b68014a605759b5d73806c16"
license: "AGPL-3.0"
status: ok
family: [artex-family, c2, post-exploit]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 2
  ad: 1
  cloud: 0
  mobile: 0
  c2: 3
  post_exploit: 3
  evidence: 2
  reporting: 2
  knowledge: 1
  sandbox: 1
  ui: 2
  benchmark: 0
  mcp: 1
  skills: 2
confidence: code_verified
---

# Pojun（破军）

## 结论摘要

Pojun 是 ARTEX 0.3.15 基线之后独立演进的 Go 单体重型分支，当前 tag 为 **v0.4.133**（968 个提交）。它保留 ARTEX 的 planner/worker、frontier、双图与事件驱动闭环，同时把 ARTEX 的“外网 Web 探索平台”扩成带 **原生 C2、Payload Lab、特权宿主助手 hostd、代理池/Clash/SSH 跳板、出口回执、OPSEC 身份层、知识库、Word 报告** 的完整作战平台。README 标称 32 个内置技能，树内实际有 35 个 `SKILL.md`；另有 13 个 MCP 预设、5 个 Playbook、92 项宿主工具/协议库。

最重要的可复用资产不是“更多工具”，而是三条工程边界：C2 植入体注册必须人工批准；Payload Lab 只生成不执行且明确不自带 EDR 绕过；审批/写回/出口都有代码级闸门。风险同样集中：单管理员无 RBAC；C2、Payload、Bash、MCP 构成高危执行面；分支体系大量保留“内部版下放”backport 线，读代码应以 main 树为准、分支只作回溯。

## 架构与执行流

- **形态**：Go 单体后端 + Next.js 静态导出后 `go:embed` + PostgreSQL 唯一状态源；前端无需 Node 运行时。
- **闭环**：图变更 800ms 防抖唤醒 planner；planner 持有跨唤醒共享 todolist，只派 0..4 条意图；worker 用 CAS 领取一条意图，真实工具执行后写回 fact/asset/finding，再触发下一轮。mainagent 负责对话、报告补写和即时任务。
- **目标闸门**：`set_goals` 强制带 criteria；`goal_met` 在还有未达成目标时拒绝收官；未达成时终态统一为 `timeout`，报告如实列 x/y 目标。
- **双图**：资产图全局共享（root_domain/subdomain/ip/service/app/endpoint），探索图每任务独立（goal/intent/fact/finding/hint），用 anchor 缝合。
- **扩展面**：Skill、MCP、自定义工具、Playbook、自定义 Agent 五类均在 UI 配置，下一次 Agent 装配生效，不中断运行中的 run。
- **代码规模**：`server/server.go` 有 385 处 `HandleFunc` 注册；`web/src/app` 有 38 个 `page.tsx`（35 个在 `(main)` 下）。

## Agent 角色与编排

内置 goals/planner/worker/mainagent/reporter/retester/pentest 七类角色；planner 是唯一意图生成者，worker 一次只做一条意图且不持有跨意图记忆，mainagent 接管人在环路。支撑机制包括 `steer_work` 实时纠偏、`kill_work` 终止失控链、autopilot 一键自主推进、空转 nudge/prevent、规划轮超时与瞬时故障重跑。审批是三层：`deny` 明令禁止（10 条，直接拒）、`judge` 交裁判模型（12 条，严格 JSON、解析失败按失败策略）、`ask` 转人工（1 条）。另有写回范围守卫：`record_fact`/`report_finding` 锚定非本任务范围资产时直接拒绝。

## 工具/MCP/技能

- **技能**：35 个 `SKILL.md`，覆盖 vuln-hunting、attack-surface-recon、api-security-testing、source-code-hunting、cloud-k8s-hunting、active-directory-attack、apk-reverse、mini-program、redteam-ops、src-hunting 等；按 agentskills.io 规范只把 SKILL.md 当索引，`references/` 按需读取。
- **MCP**：13 个预设（FOFA/one-fox、Quake、Censys、ZoomEye、Playwright、Chrome DevTools、Burp、Fetch、Sequential Thinking、Memory、Filesystem、HexStrike、Context7）；有启动健康检查、失败冷却、HTTP/stdio。
- **工具**：92 项宿主工具/协议库，按“体检 + 按需安装”管理；自定义工具支持 command/script(Python)/http/shell 四类执行面。
- **Playbook**：5 个任务模板（Web 全流程、内网域渗透、APP 逆向 + API、纯侦察资产盘点、微信小程序），把授权边界、最小验证纪律、证据要求写进目标结构。

## 记忆与知识

- **上下文分层**：planner 态势固定三层——Index ≤3KB 永远注入（目标缺口、hints、终态经验、失败方向）、Summary 默认注入（最新事实/漏洞、意图窗口、覆盖摘要）、Raw 按需（node_detail/list_facts/expand_digest）；被截掉的内容仍可按 id 取回，hints 与失败经验永不折叠。
- **冷区压缩**：`agent/compaction.go` 的 Compactor 按 hot/cold 分层，minor/major 两种模式后台压缩冷节点，commit 时复核节点是否复活，避免 digest 覆盖热节点。
- **知识库**：`server/knowledge.go` + `kb_search/kb_get/kb_mark_used` 工具，支持条目管理、检索评测、随包分发知识包；知识正文上限 20k 字符、请求体 1MB。
- **持久化**：任务、双图、意图、finding、证据、活动全部落 PG；进程重启不需要重新向模型解释历史。

## 证据/流量/报告

- **流量**：go-mitmproxy 记录型代理，HTTP(S) 逐请求留痕；finding 可绑定原始流量并生成回归 spec（proof/baseline 流量、断言、最近判定）。
- **证据面**：activity、commands、traffic、artifacts、egress、OTel 六套视图；证据快照带 sha256；截图/数据样本/日志/流量快照可归属 finding。
- **报告**：手写 OOXML 生成专业 Word（封面、目录、页眉页脚、严重度着色、复测记录、流量证据、修复路线图），另有 Markdown 与“一漏洞一 docx”批量 zip；报告含目标达成情况，逐条列已达成/未达成及 criteria。
- **回归**：`eval/` 评测 harness 支持内置场景、真实任务只读打分、A/B 对比与 CI 退出码；MCP 有启动健康检查，OTel 可接外部观测。

## 沙箱/权限/安全

- **身份**：单管理员 JWT + 令牌吊销（`server/auth_revoke.go`）；代码中未发现 users/roles/user_roles 表或 RBAC 路由，不能把 Pojun 当多租户平台直接开放给不同团队。
- **范围**：Program Profile 提供 allowed_hosts/denied_hosts、rps、时间窗、max_concurrent、dry_run 等硬约束，但只对原生 HTTP 执行器生效；README 明确承认 Bash/MCP/浏览器没有统一出口，不能宣称“Bash 也被硬限制”。
- **出口回执**：任务首次构建 Agent 时记录只读快照（代理/直连/严格阻断、角色是否一致、捕获/CA、UA 分面、旁路解析），并明确标注“实际公网出口 IP 构建期不可观测”。
- **不可信输出**：工具输出用 `<UNTRUSTED_TOOL_OUTPUT tool="...">` 包裹并转义分隔符，命中“ignore previous instructions/你现在是/忽略以上”追加警示；结构化只读工具豁免。
- **凭据池**：任务级 admin/user_a/user_b 多角色，支持 form/JSON/Basic/Bearer/Cookie + TOTP；秘密只进数据库，提示词只见 credential_id/角色/登录地址/健康状态；连续 2 次 401/403 熔断 30 分钟。
- **可疑安装/外连**：`install.sh` 未发现 `curl ... | sh` 管道执行（仅注释提到该用法）；hostd 的 APT/PyPI 镜像只允许空/tencent/tuna 三个预设，特权助手不接受 Web 服务传入任意包索引 URL。MCP FOFA 服务器只在用户配置 key 后访问 `https://fofa.info`，属于显式功能而非隐藏外连。

## UI/API/部署

- **UI**：Next.js 38 页，覆盖仪表盘、任务/会话/探索图、资产覆盖图、发现/证据、流量、工作空间、Agent/LLM/MCP/Skill/命令拦截/宿主环境/诊断包。
- **API**：Go net/http + JWT + SSE，385 个路由注册；主要面包括 `/api/tasks`、`/api/assets`、`/api/exploration`、`/api/traffic`、`/api/mcp`、`/api/skills`、`/api/egress`、`/api/c2`、`/api/payload`。
- **部署**：Linux 一键 `install.sh`（systemd）、macOS launchd、Docker Compose（普通/Windows/macOS/hardened/egress-guard 多种 override）、预编译包、源码 `-tags embedui` 单二进制。
- **默认暴露**：控制台默认绑 `127.0.0.1`；公网需显式 `--listen=0.0.0.0` 或反向代理，README 明确提示防火墙与 HTTPS。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `4add130` | v0.4.133 主线 | 以此为准 |
| `feat/backport-internal-batch1` | `5456d88` | 内部版安全/稳定性首批下放（任务隔离、证据 WAL、归档经验、依赖安全） | 未按祖先合并，内容可能已被 main 其他提交吸收，作回溯线 |
| `feat/backport-internal-batch2` | `ed22dce` | 白盒审计五件套、triage、MCP 工具指纹、LLM 正文策略 | 同上 |
| `feat/backport-kb` | `dda8d09` | KB schema/检索 v2、三个知识包、kb 工具与管理页 | 知识库功能线 |
| `feat/backport-tls` | `9f3bf7f` | 内置 HTTPS/证书管理（自签/导入/ACME/同端口嗅探） | 部署安全线 |
| `feat/backport-vision` | `7669cc6` | 原生视觉三态、view_image、MCP 图片审计 | 模型能力线 |
| `feat/backport-resource` | `8aed0f7` | 容量探测、资源计划、systemd 资源护栏 | 运维线 |
| `feat/backport-async-cleanup` | `21f2161` | 异步清理队列、流量/LLM 留存治理 | 数据治理线 |
| `feat/backport-m-remaining` | `092a50f` | EPSS 同步、LLM Base URL 归一、更新进度 | 杂项下放 |
| `feat/s1-fixes-and-quota` / `s2-batch-tasks-webshell-skills` / `s3-c2-payload-lab` | `d0b99f3`/`6e1450d`/`87dd406` | 额度、批量任务、WebShell 台账、原生 C2/Payload Lab | main 已含同名包，分支保留分批证据 |
| `release/v0.4.121`–v0.4.123 | `35e5ece`/`b0c2d82`/`05b9faf` | 发布线 | 历史版本 |

结论：Pojun 的 backport 分支是“内部版 → 社区版”的下放记录，CHANGELOG 多处标注“内部版 v0.12.x 下放”；不要按分支名直接判断 main 缺失功能，先比对 main 树。

## ARTEX 映射表

| ARTEX 模块 | Pojun 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker/frontier | 原样保留并强化（todolist、CAS、goal gate） | 同源 v0.3.15 后独立演进 | 高，可直接对照 |
| 工具面 | 92 项宿主工具 + 13 MCP 预设 + 自定义四类执行器 | 远超主线内置工具 | 高，但需裁剪 |
| C2 | `c2/native` + `listener` + `payload` | 主线无同等级原生 C2 | 高，需先评审高危面 |
| 内网/出口 | 代理池、mihomo、SSH 跳板、透明代理、出口回执 | 主线只有基础录制代理 | 高，适合补 ARTEX 出口治理 |
| 证据/报告 | Word OOXML + Markdown + 回归 spec | 主线偏 Markdown | 高，报告模块可独立摘出 |
| 知识/记忆 | KB + 三层上下文 + 冷区压缩 | 主线无 KB | 高，适合补长任务 |
| 身份/RBAC | 单管理员 JWT + 令牌吊销 | 与主线同为单管理员 | 不能解决多租户 |
| 部署/UI | systemd/launchd/Docker 多形态；38 页 | 与主线同栈但页面更多 | 中高 |

## 采用建议

1. **P0 采用 C2 审批模型**：注册后 pending、管理员显式 approve、审批前 poll 只回空任务表、离线/拒绝会话在途任务置 failed；这比“直接上线”安全一个量级。
2. **P0 采用 Payload Lab 的边界**：只生成源码、不执行不上传、内置静态自检、明确不自带 EDR 绕过；不要把模板当“免杀”。
3. **P0 采用 hostd 的安装源白名单**与“特权助手不接受任意 URL”的设计，避免 Web 面变成任意包安装器。
4. **P1 摘出 KB + 三层上下文**：Index/Summary/Raw 与冷区压缩对 ARTEX 长任务直接有益；KB 先做只读检索，不要先做自动写入。
5. **P1 摘出出口回执**：把“声明出口”和“实际出口不可观测”分开写，是 ARTEX 出口治理最缺的一块。
6. **P1 报告模块**：Word OOXML 零依赖、目标达成情况、一漏洞一 docx，适合客户交付；但需先统一 finding/evidence 数据契约。
7. **P2 评估 honeyguard/OPSEC UA 注入**：它们能降低被蜜罐/指纹识别概率，但也会改变请求指纹，需与授权和目标兼容性一起评估。
8. **不建议直接整包替换 ARTEX**：Pojun 体量大、单管理员、C2/Payload 高危面广；更合适的是按模块 backport，并在每次 backport 后跑 `go test -p 1 ./...` 与前端 tsc/next build。

## 证据索引

- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:README.md#L244-L274` — 事件驱动多 Agent 闭环、planner 唯一意图生成者、worker 一条意图即停。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:README.md#L438-L514` — Program Profile、出口回执、不可信输出隔离、多角色凭据池、三层审批。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:README.md#L783-L817` — 代理池/Clash/SSH 跳板/C2 三形态、Skill/MCP/工具/Playbook/Agent 五个扩展面。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:README.md#L1248-L1300` — 32 技能标称、13 个 MCP 预设、92 项宿主工具清单。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:README.md#L858-L965` — 组件关系、技术栈、核心表、任务生命周期、架构取舍。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:AGENTS.md#L1-L20` — “接手自已删除的原作者仓库（基线 v0.3.15）”与项目一句话定位。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:c2/native/native.go#L1-L11` — 原生 C2 的 HMAC 注册、AES-GCM 信封、pending 审批、密钥仅内存边界。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:payload/payload.go#L1-L5` — Payload Lab 只生成不执行、明确不提供 EDR 绕过。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:agent/blackboard.go#L9-L39` — Index ≤3KB / Summary / Raw 三层上下文与“hints、失败经验永不折叠”。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:server/knowledge.go#L1-L17` — 知识库 API、正文上限与检索质量摘要。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:hostd/install_sources.go#L12-L31` — 特权助手只接受 tencent/tuna 镜像预设，不接受任意 APT/PyPI URL。
- `chu0119/Pojun@4add13058ee84d05b68014a605759b5d73806c16:CHANGELOG.md#L11-L23` — “内部版 v0.12.x 下放”的 backport 记录。
