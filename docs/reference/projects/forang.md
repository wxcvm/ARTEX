---
id: forang
name: "FORANG"
tier: S
repo: "https://github.com/F0ran9/forang"
pinned_sha: "aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23"
license: "AGPL-3.0"
status: ok
family: [artex-family, c2, webshell]
capabilities:
  recon: 2
  web: 2
  api: 2
  network: 2
  ad: 2
  cloud: 0
  mobile: 1
  c2: 3
  post_exploit: 3
  evidence: 2
  reporting: 2
  knowledge: 2
  sandbox: 1
  ui: 3
  benchmark: 0
  mcp: 1
  skills: 1
confidence: code_verified
---

# FORANG

## 结论摘要

FORANG 是 ARTEX 系里“从漏洞发现一路打到 Webshell/C2 控制”的重型二开，当前 tag **v0.5.76**（154 个提交，单 `main` 分支）。它保留 planner/worker/探索图，但把后链路做成了平台一等能力：蚁剑 raw / 冰蝎 AES / 哥斯拉 XOR 三协议 Webshell 管理器、L0/L1/L2 免杀生成、Tomcat Filter 内存马、`auto_escalate` 四场景联动、对接外部 goc2 teamserver 的 C2 指挥台（Classic 12 面板 + SSE）、9 平台载荷、Windows 原生适配、源码只读审计、批量资产战役、知识蒸馏、CVSS 与 Word/Markdown 报告。

它的工程完整度高，但有两个采用前必须核实的硬问题：**C2 服务端本体不在仓库内**，`c2client` 明确写“只做 HTTP 对接，不移植服务器本体”，默认指向 Docker 宿主网关 `http://172.25.0.1:18400`；**版本/来源不自洽**，仓库只有一个 2026-10-28 的根提交“FORANG: Agent-driven automated penetration testing platform”，没有声明精确 ARTEX 上游 commit，CHANGELOG 顶部是 0.5.70 而 tag 是 v0.5.76。另有 `c2_shell.go` 的 token 只检查“是否存在”、不复验 JWT 签名，虽在 `requireAuth` 全局中间件之内，仍属防御纵深不足。

## 架构与执行流

- **形态**：Go 单二进制（内嵌 Next.js）+ PostgreSQL；Docker Compose 一键部署。README 自述 planner 拆解目标、worker 驱动 40+ 工具、supervisor 实时纠偏。
- **Agent 层**：`agent/` 87 个文件，保留 goals/planner/worker/mainagent，新增 codeaudit、poc_packet、presets、promptcatalog、frida_scripts；worker 仍按意图执行，supervisor 对活动流做避险建议注入。
- **攻击链**：侦察/指纹 → 漏洞发现 → `auto_escalate`（upload/rce/shell 三场景）→ Webshell 管理器 → 可选升级 C2 Beacon；每类动作写成探索链路图节点，报告生成“攻击动作痕迹”时间线。
- **源码审计**：上传源码 zip（流式 2GB、防 zip bomb/路径穿越），多 Agent 只读审计，工具面收口为 Read/Grep/Glob（无 Bash/无出网/无攻击工具）；接口权限判定 + SQLi/RCE/SSRF/路径穿越/硬编码凭据，数据流三步确认（参数可控→校验缺失→到达 Sink）+ 对抗式自检。
- **代码规模**：`server/server.go` 367 处 `HandleFunc`；`web/src/app` 34 个 `page.tsx`（31 个在 `(main)` 下）。

## Agent 角色与编排

planner/worker/supervisor 三角色是核心：planner 拆意图链，worker 领意图执行真实工具，supervisor 定时巡视活动流并注入 guarded/offensive/stealth 等五策略建议。另有 reporter（Word/Markdown 报告）、retester（确定性重放复测）、code audit agent（只读工具面）。审批是“规则拦截 + LLM 裁判 + 人工审批”三档：未命中规则的工具调用交裁判小模型，D1-D6 破坏判据 / A1-A6 放行判据，判不准转人工，judge 失败 fail-closed；人工审批队列 + 全量调用流水 + 真实拦截率统计。`steer_work` 支持运行中纠偏。

## 工具/MCP/技能

- **工具面**：40+ Agent 工具；新增 `webshell_gen/webshell_exec/webshell_privesc/webshell_plugin`、`auto_escalate`、`c2_exec/c2_beacon`、`codeaudit`、`poc_packet`、`fingerprint` 等；工具按任务收口。
- **Webshell 管理器**：`webshell/client.go` 是 HTTP 加密通信客户端（build_payload → encoder 加密 → POST → 解密 → parse，失败按明文兜底）；`webshell/generators.go` 生成 PHP/JSP/JSPX/PY/Node 模板，支持 raw/AES/XOR，asp/aspx 仅 raw。
- **C2**：`c2client/c2client.go` 对接 goc2 teamserver `/api/v1/c2/*`；`server/c2_api.go` 提供 status/clients/exec/tasks/listeners；`server/c2_shell.go` 提供反弹 Shell SSE；`server/c2classic/` 是 12 面板 Classic 控制台。
- **MCP**：`mcphttp/client.go` + `server/mcpdiscover.go`，支持 HTTP/SSE；没有 Pojun 那种 13 个预设，也没有 Ruoji 的对外 MCP 服务端。
- **技能**：树内只有 3 个 `SKILL.md`；方法论主要通过 README/工具内置提示，而非大型技能库。
- **移动/二进制**：`agent/frida_scripts/` 含 anti-Frida、crypto log、dex dump、Flutter bypass、native SSL bypass、OkHttp log、root detection bypass、SSL pinning bypass 等脚本。

## 记忆与知识

- **知识蒸馏**：`server/kb_distill.go` 把任务终态自动蒸馏四章节总结入知识库；`server/kb_api.go` 提供知识库 REST；`agent/tools_kb.go` 提供 `kb_search`；README 称 bigram 检索跨任务复用、六类字典命中自动回灌。
- **任务记忆**：沿用 ARTEX 的探索图 + activity；worker 之间可通过执行过程检索复用观察；任务终态总结进入 KB，下个同类目标继承经验。
- **成本治理**：关键字预过滤 + KB/计划缓存，README 称实测节省 45+ 次冗余 LLM 调用；这类数字为 doc_claimed，未在本仓库找到独立 benchmark 脚本。
- **证据记忆**：finding 绑定流量证据；Word 报告自动嵌留证截图（README 称实测 19 图 2.6MB，doc_claimed）。

## 证据/流量/报告

- **流量**：保留 ARTEX 的 MITM 记录代理；漏洞可绑定请求/响应报文存档，报告导出自动附带。
- **报告**：`server/docx.go` 是极简 OOXML 生成器（专业渗透报告版，墨绿主色/代码框/封面信息栏）；`report/report.go` 渲染 Markdown；README 称 Word 自动嵌截图、攻击动作痕迹时间线、CVSS 评审、复测闭环。
- **证据链**：同一漏洞自动归并为漏洞文件夹；攻击动作（webshell 落地/C2/扫描）作为链路图节点进报告；失败尝试也留痕。
- **复测**：确定性重放比对自动判定已修复/仍在；复测结果进 finding 状态。
- **CVSS**：`cvss/` 包做评分；报告含定级依据。

## 沙箱/权限/安全

- **身份**：单管理员 JWT（`server/auth.go`），没有 users/roles/RBAC；没有 Ruoji/Ycode 那种可选 Basic Auth 外层门禁。
- **审批**：规则拦截 + LLM judge + 人工审批；裁判输入收窄、严格 JSON、失败 fail-closed；工具调用全量流水；guard 拒绝破坏性操作。
- **源码审计隔离**：代码审计 Agent 的工具面按任务收口为 Read/Grep/Glob，无 Bash、无出网、无攻击工具；上传 zip 流式 2GB、防 zip bomb/路径穿越。这是仓库里最好的“只读执行面”实践之一。
- **C2 边界**：`c2client` 明确“C2 核心由独立运行的 goc2-server 承载，本包只做 HTTP 对接，不移植服务器本体”；默认 `GOC2_URL=http://172.25.0.1:18400`（Docker 网关到宿主机 admin 面）；`GOC2_TOKEN` 空则 fail-closed，不再有静态默认 token（2026-11-04 自审计修复）。采用时必须自己部署/审计 goc2，不能把 FORANG 当完整 C2。
- **C2 Shell 鉴权**：`server/c2_shell.go` 注释写“简单验证（不复验 JWT 签名，够用——WS 只推命令结果）”，实现只检查 token 是否为空；路由 `GET /api/tools/c2/shell/ws` 在 `server.go:969` 注册，整体 `mux` 外套 `requireAuth`（`server.go:1220`），所以正常路径仍有 JWT 中间件。但 handler 自身不应把“token 存在”当认证，若未来路由被单独挂载或中间件调整，会退化为未授权命令结果读取。
- **可疑安装/外连**：`install.sh:22` 有 `curl -fsSL https://get.docker.com | sh`（用户选择自动装 Docker 时）；C2 默认外连 `172.25.0.1:18400` 是显式 goc2 依赖；未发现其他隐藏回连/base64 执行。`README` 的合规声明与内置审批不能替代授权审查。

## UI/API/部署

- **UI**：34 页，含仪表盘、任务/会话/链路图、发现/资产/流量、Webshell 工作台、C2 指挥台/Classic 12 面板、工具箱、代码审计、知识库、报告、系统设置；中文界面为主。
- **API**：Go net/http + JWT + SSE，367 个路由；主要面 `/api/tasks`、`/api/exploration`、`/api/webshell/*`、`/api/tools/c2/*`、`/api/codeaudit/*`、`/api/kb/*`、`/api/report/*`。
- **部署**：`install.sh` 支持“全部 Docker”与“本地编译运行”；Docker Compose；预编译包；Go 1.26.3 + Next.js 14 + PostgreSQL 16；Windows 有专门适配。
- **外部依赖**：goc2 teamserver 不在仓库；部署 C2 面板前必须另行准备 goc2 并配置 `GOC2_URL/GOC2_TOKEN`。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `aa2bfa0` | v0.5.76 唯一分支 | 无 backport/feature 分支 |
| tag `v0.5.76` | — | 最新 tag | 与 CHANGELOG 0.5.70 不完全同步，引用时写清 |

结论：FORANG 没有分支隔离，所有功能（Webshell/C2/代码审计/知识库）都在 main 一条线上；这对快速迭代有利，但对“只取某能力”的 backport 不友好——只能按文件/包摘取，无法按分支 cherry-pick。仓库也没有 `README-FORK` 或上游 commit 声明，来源需标 `doc_claimed`。

## ARTEX 映射表

| ARTEX 模块 | FORANG 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 保留，新增 supervisor | 编排更复杂，攻击链动作入图 | 高，但 supervisor 需评估 |
| Webshell | `webshell/` 三协议 + 免杀 + 内存马 | 主线无同级 | 很高，高风险 |
| C2 | `c2client` + Classic UI，依赖 goc2 | 主线无，且服务端不外带 | 高，但需补服务端 |
| 源码审计 | `agent/codeaudit.go` + 只读工具面 | 主线无 | 很高，适合直接采用 |
| 知识库 | `kb_distill/kb_api/tools_kb` | 主线无 | 高，需验证检索质量 |
| 报告 | Word OOXML + Markdown + 攻击动作痕迹 | 主线偏 Markdown | 高，客户交付 |
| 身份/RBAC | 单管理员 | 同主线，无 RBAC | 不能多租户 |
| 沙箱 | 无独立沙箱；靠审批/工具收口 | 弱于 Ruoji/Pro | 需补 |

## 采用建议

1. **P0 采用源码审计的只读工具面**：Read/Grep/Glob、无 Bash/无出网/无攻击工具、zip 流式 2GB + 防 zip bomb/路径穿越；这是“让 AI 审计代码但不让它打穿本机”的正确边界。
2. **P0 采用 `auto_escalate` 的“先验证再入库”流程**：上传→PONG 验证→执行 `id` 拿真实回显→入库；不要把“上传成功”当“利用成功”。
3. **P1 采用 Webshell 协议兼容层**：三协议字节级兼容 + 回归断言很有价值；但必须默认关闭免杀/内存马，仅在明确授权任务开启。
4. **P1 采用 KB 蒸馏**：任务终态四章节总结 + bigram 检索 + 六类字典回灌；先用离线任务验证检索命中率，再开自动写入。
5. **P1 采用 Word 报告**：OOXML 零依赖、攻击动作痕迹、截图嵌入；与 Pro 的五节交付报告可以合并成一套模板。
6. **不要直接采用 C2 整包**：goc2 不在仓库、默认指向宿主机网关、C2 Shell handler 只检查 token 存在；需先补服务端部署、JWT 验签、来源限制、审计，再考虑上线。
7. **采用前先修 `c2_shell.go`**：即使当前有 `requireAuth` 中间件，也应在 handler 内校验 JWT 签名/权限，避免防御纵深单点。

## 证据索引

- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:README.md#L13-L32` — 全链路定位、Webshell/C2/auto_escalate/知识体系/报告能力。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:README.md#L23-L31` — planner/worker/supervisor、攻击动作入图、Webshell 三协议、C2 12 面板、源码审计、KB。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:webshell/client.go#L1-L5` — Webshell HTTP 加密客户端流程。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:webshell/generators.go#L1-L6` — 服务端模板支持矩阵（PHP/JSP/JSPX/PY/Node 三种加密，asp/aspx 仅 raw）。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:agent/tools_escalate.go#L1-L12` — `auto_escalate` 四场景（upload/rce/shell）。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:c2client/c2client.go#L1-L29` — goc2 客户端、默认 `172.25.0.1:18400`、`GOC2_TOKEN` fail-closed。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:server/c2_shell.go#L33-L53` — C2 反弹 Shell 的 token 仅存在性检查、注释自认不验签。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:server/server.go#L969-L969` — `GET /api/tools/c2/shell/ws` 路由注册。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:server/docx.go#L1-L12` — 极简 OOXML 专业报告生成器。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:server/kb_distill.go#L1-L10` — 任务终态知识蒸馏入口。
- `F0ran9/forang@aa2bfa02f1842451dbbbbfa5d05419d7bfe80c23:install.sh#L14-L24` — 自动安装 Docker 的 `curl ... | sh` 路径。
