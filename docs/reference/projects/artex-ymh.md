---
id: artex-ymh
name: "ARTEX-ymh（r0th-m）"
tier: S
repo: "https://github.com/panda0x123/artex-ymh"
pinned_sha: "48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1"
license: "AGPL-3.0"
status: ok
family: [artex-family, intranet, honeypot]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 3
  ad: 2
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 3
  evidence: 2
  reporting: 1
  knowledge: 2
  sandbox: 2
  ui: 2
  benchmark: 0
  mcp: 1
  skills: 1
confidence: code_verified
---

# ARTEX-ymh（r0th-m）

## 结论摘要

ARTEX-ymh 是本批里 **内网纵深做得最深** 的 ARTEX 二开：基于上游 v0.3.10，README 称跟进至 v0.3.12；当前 414 个提交、单 `main` 分支、无 tag。它不是加几个工具，而是新增了四个子系统与两套作战流程：

- `session/`：立足点会话抽象（http_shell php/jsp/aspx、reverse 预留、ssh 预留），所有目标侧命令统一走 `Session.Exec/ReadFile/WriteFile`。
- `tunnel/`：probe/plan/deploy/health/teardown 四件套，suo5（目标无出网）/chisel（能出网）选型，隧道状态热切换任务级 MITM 上游。
- `recon/` + `stage/`：被动侦察命令包解析（网卡/路由/邻居/hosts/netstat）、一次性 token + TTL 的文件投递。
- `server/handoff.go` + `server/pendingscope.go`：外网→内网任务移交、发现 scope 外网段先登记待人工批准。

外加反测绘伪装门控、蜜罐静态签名识别（honeydetect）、chains 九类反问骨架（chainskel）、工具钉版清单、`artex doctor`、systemd unit、LLM 硬墙钟、deadline 冻结感知。它最适合作为 ARTEX“从外网到内网”这一段的参考实现；短板是报告/证据仍沿用上游、没有 C2、没有 RBAC、伪装门控只是隐匿层不是认证。

## 架构与执行流

- **形态**：Go 单体 + Next.js 内嵌 + PostgreSQL；沿用上游 planner/worker/双图，新增包以独立子系统接入（`session/`、`tunnel/`、`stage/`、`tools/`、`recon/`、`honeydetect/`），交汇面集中在 `server/assembly.go`、`server/engine.go`、`agent/worker.go` 的工具注入。
- **两阶段作战**：阶段一外网 Web 突破；拿到 webshell/反弹 shell 后注册为会话资产；发现新网段写 `pending_scope`，人工批准后扩 `task_scope`；阶段二以立足点为起点建子任务（handoff），初始 scope 仅立足点 `/32`，被动优先，隧道四件套进内网。
- **会话执行**：`session_exec` 是普通工具调用，自动过 guard 审批、自动进 activity；复杂命令 base64 落盘到目标临时文件再 `sh` 执行，临时文件按 worker/task_intent 前缀隔离，同会话串行防输出串台。
- **隧道**：`tunnel_plan` 生成完整 Plan（含 server/remote pid、stage token、authfile、verify target），`tunnel_deploy` 部署并做隧道内决定性验证（经 socks5 真实拨测/portfwd 真实访问），`tunnel_teardown` 远端 kill -0 + /proc/<pid>/cmdline 核对后清理。
- **代码规模**：`server/server.go` 248 处 `HandleFunc`；`web/src/app` 26 个 `page.tsx`（23 个在 `(main)` 下）。

## Agent 角色与编排

沿用 goals/planner/worker/mainagent/reporter/retester，新增两类“阶段编排”：

1. **foreign→internal handoff**：`POST /api/sessions/{id}/handoff` 以会话为起点建子任务；`handoffGoal` 写入立足点信息、原任务已发现但未授权网段、已授权 scope（仅背景参考，不自动继承）、以及四条纪律（初始 scope 只有 `/32`、被动优先、隧道四件套、OPSEC）。
2. **内网 worker 提示词变体**：任务存在活隧道/存活会话时自动切换 `worker.intranet`；关键纪律放代码固定尾，不可被 DB 编辑覆盖。
3. **pending scope**：`session_recon` 落库后对超出 `task_scope` 的新 IP 按 `/24` 聚合登记（幂等、累 hits、首次通知）；审批 approve 写 `task_scope(source='manual')`，guard 每次工具调用现查 scope，批准即时生效。
4. **chains**：九类骨架（web/ad/app/priv/pwn/recon/rev/pivot/meta）按意图 `chain_tags` 注入 worker，上限 2 类 8K 字符；L2 meta 铁律常驻 planner/worker；verifier 按漏洞类别做反证 checklist，误报写 fact、真漏洞才落 finding。

## 工具/MCP/技能

- **会话工具**：`register_session`、`session_exec`、`session_read`、`session_write`、`session_list`、`session_recon`、`reverse_listen`；全部普通工具调用，自动过 guard/activity。
- **隧道工具**：`tunnel_deploy/probe/list/teardown` 四件套；支持 suo5/chisel；平台侧端口池默认 `20000-21000`；auth token crypto/rand 16 字节，只存 deploy_params 与平台侧 `--authfile(0600)`，不进命令行。
- **侦察/投递**：`recon/` 解析 ip/route/neigh/hosts/netstat；`stage/` 随机 token + 15min TTL + 字节数校验的文件投递。
- **MCP**：`mcphttp/client.go` + `server/mcpdiscover.go`；没有对外 MCP 服务端；有 browser MCP proxy 测试。
- **技能**：树内 12 个 `SKILL.md`；方法论主要由 chainskel 九类骨架 + 12 个技能承载。
- **外部工具**：`packaging/tools-manifest.json` 钉 17 项（suo5/chisel/gogo/naabu/httpx/katana/fscan/impacket/nxc/mimikatz/pypykatz/laZagne/ligolo/peass/penelope 等），启动自检 sha256（空串=未钉，只校验非空，不匹配只警告）；`artex doctor` 做 7 项部署预检。

## 记忆与知识

- **双图/activity**：沿用上游；新增会话、隧道、凭据三台账，统一进任务视图。
- **凭据库**：`db/credentials.go` 把凭据做成一等实体，secret 用 AES-GCM 加密存储（`jwt.key` → SHA-256 域分离，不同域标签；与 sessions 密钥互相独立）；支持 password/hash_nt 等类型、来源血缘、复用。
- **chains 知识**：九类骨架 + L2 meta 铁律 + L4 全书 skill；按意图 tags 代码路由，不依赖模型自觉；每轮成本有上限（2 类/8K 字符）。
- **蜜罐知识**：`honeydetect/signatures.json` 内嵌签名库（Cowrie/OpenCanary/Kippo/Glastopf/HFish/Dionaea），签名必须带 source，不编造；支持 dataDir 热更新，缺失回退内嵌库。
- **稳定性记忆**：deadline 冻结感知（时钟跳变 >60s 顺延）、LLM 单次调用 600s 硬墙钟、启动时会话探活（陈旧 alive 并发探活，失败标 dead）。

## 证据/流量/报告

- **流量**：沿用上游 MITM 记录代理；隧道状态变化会热切换任务级 MITM 上游，后续 worker 流量自动走隧道。
- **证据**：session 命令/文件操作进 activity；finding 可绑定 traffic refs（proof/baseline/verification）；`server/finding_traffic*.go` 支持证据导出。
- **报告**：沿用上游 Markdown 报告；没有 Word/OOXML、五节交付模板或 Burp 包；报告能力不是该分支重点。
- **复盘**：有 `AB-REPORT-RED-SUN-3.md`/`POSTMORTEM-RED-SUN-3.md` 实战复盘（红日靶场 3 外网→Linux 跳板→Windows 成员机→域控），README-FORK 诚实说明域管口令人工投喂一次；这些是 doc_claimed，未在代码中验证。

## 沙箱/权限/安全

- **身份**：单管理员 JWT；无 users/roles/RBAC。
- **RoE 三态**：off/warn/strict；strict 复用 ask 审批流；`pending_scope` 批准才扩 `task_scope`；handoff 初始 scope 只有 `/32`。这是本批里最完整的“人在环路扩范围”实现。
- **伪装门控**：`server/gate.go` 对未过门控的请求（SPA/API/SSE/favicon/错误页）一律返回逐字节固定的 nginx 默认欢迎页，随机入口路径 + HMAC 签名 cookie + 每 IP 每分钟 10 次口令限速；注释明确“隐匿 ≠ 认证，入口 URL 泄漏即失效，只挡自动化指纹匹配，不挡定向攻击”。
- **凭据加密**：AES-GCM + 域分离密钥；`Get/List` 解密后由调用方脱敏，secret 不明文出 server。
- **会话/隧道管控**：session 工具自动过 guard/activity；隧道是长寿命受管资源，deploy_params 记 server/remote pid、stage token、authfile、远端路径，teardown 远端核对；不允许 agent 用裸 Bash 自起隧道（端口审计/收割兜底）。
- **工具链**：17 项外部工具钉版 + sha256 自检（空哈希不编造）；但很多条目 version 为空、哈希来自 2026-09 linux/amd64，换平台需重钉。
- **可疑安装/外连**：`install.sh:22` 有 `curl -fsSL https://get.docker.com | sh`（用户选择自动装 Docker 时）；suo5/chisel/penelope 等外部二进制需用户自行放入 `data/tools/`，仓库不自动下载；未发现隐藏回连/base64 执行。
- **风险**：伪装门控不是认证；隧道/会话是长寿命资源，必须有 TTL/清理；外部工具哈希为空时无法防篡改。

## UI/API/部署

- **UI**：26 页，新增“内网作战”页（主机/网段/存活链路力导向图 + 会话/隧道/凭据三台账）、任务详情“待授权网段”审批、会话台账“移交内网”按钮。
- **API**：Go net/http + JWT + SSE，248 个路由；新增 `/api/sessions/*`（注册/探活/handoff/recon）、`/api/tunnel/*`、`/api/pending-scope/*`、`/api/credentials/*`。
- **部署**：`install.sh` 支持全 Docker/本地编译；systemd unit（崩溃重拉、开机自启、退出码 75 换装兼容）；`artex doctor` 7 项预检；`packaging/tools-manifest.json` 工具钉版。
- **默认暴露**：非 loopback 监听默认开启伪装门控，直接访问看到 nginx 欢迎页；入口路径写 `data/gate.path`，日志打印 `[gate] 伪装门控已启用,入口路径: /g-xxxx`。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `48adc7f` | 唯一分支，414 个提交 | 无 backport/feature 分支 |
| 基线 | 上游 v0.3.10 | README 称跟进至 v0.3.12 | 上游差异需按文件比对 |

结论：ymh 没有分支隔离，所有内网/蜜罐/chains 改动都在 main；适合按包摘取（`session/`、`tunnel/`、`recon/`、`honeydetect/`、`agent/chainskel/`、`server/handoff.go`、`server/pendingscope.go`），不适合整包替换。README-FORK 明确建议上游开 `dev-intranet` 分支承载，但仓库本身未这样做。

## ARTEX 映射表

| ARTEX 模块 | ymh 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 保留 | 新增 session/tunnel/凭据台账 | 高 |
| 内网会话 | `session/` 统一 Session 契约 | 主线无 | 很高，优先采用 |
| 隧道 | `tunnel/` 四件套 + suo5/chisel | 主线无 | 很高 |
| 阶段编排 | handoff + pending_scope + intranet worker prompt | 主线无 | 很高 |
| 蜜罐识别 | `honeydetect/` 静态签名 | 主线无 | 高，需运营签名库 |
| chains | 九类骨架 + verifier + pivot hints | 主线无 | 高，需语料/调优 |
| 门控/反测绘 | `server/gate.go` | 主线无 | 中，按需 |
| 报告/证据 | 沿用上游 Markdown | 无增强 | 低 |
| 身份/RBAC | 单管理员 | 同主线，无 RBAC | 不能多租户 |

## 采用建议

1. **P0 采用 Session 契约**：`Session{Test/Exec/ReadFile/WriteFile/Close}` 把 webshell/ssh/reverse 统一成一种工具面，agent 只看到“会话工具”；这是内网能力可扩展的关键抽象。
2. **P0 采用 tunnel 四件套 + Plan 持久化**：probe→plan→deploy→health→teardown；部署参数完整落库，断链可重拉；必须保留“隧道内决定性验证”和“远端进程核对”两个反作弊点。
3. **P0 采用 pending_scope + handoff**：新网段先登记、人工批准才扩 scope；handoff 初始 scope 只有 `/32`、原任务 scope 只作背景不自动继承。这是最符合授权边界的两阶段实现。
4. **P1 采用 chainskel**：九类反问骨架 + 代码路由 + verifier 反证 checklist；先小范围启用，观察 token 成本和误报率。
5. **P1 采用 honeydetect**：静态签名库 + 资产评分 + planner 纪律；签名必须带 source、空库回退内嵌、误报优先于漏报。
6. **P1 采用工具钉版 + doctor**：17 项工具清单 + sha256 + 7 项预检；但要把空哈希补齐、按平台/版本钉，否则只是“有清单”。
7. **P2 评估伪装门控**：它只挡自动化指纹，不挡定向攻击；如果 ARTEX 要公开部署，仍应上 Basic Auth/RBAC/HTTPS/WAF。

## 证据索引

- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:README-FORK.md#L9-L24` — 代码基线、独立子系统接入、DB 幂等迁移、与上游关系。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:README-FORK.md#L26-L58` — 内网作战、阶段编排、安全/反测绘、蜜罐、chains、武器库、稳定性。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:session/session.go#L1-L40` — Session 统一契约与哨兵同步/引号规避/断线诚实。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:tunnel/tunnel.go#L1-L15` — 隧道 probe/plan/deploy/health 四件套、受管资源原则、三条缺陷修正。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:server/handoff.go#L38-L70` — handoff goal 模板：立足点、待授权网段、原 scope 仅背景、四条纪律。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:server/pendingscope.go#L1-L6` — pending_scope 发现侧 /24 聚合、审批 approve 写 task_scope、guard 现查。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:server/gate.go#L1-L6` — 伪装门控是隐匿层不是认证、只挡指纹匹配。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:db/credentials.go#L1-L3` — 凭据 AES-GCM 加密、与 sessions 域分离。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:server/session.go#L392-L440` — session_exec 工具契约、目标侧执行、64KB 截断、per-worker 临时文件命名空间。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:honeydetect/honeydetect.go#L1-L8` — 蜜罐静态签名识别、内嵌签名库、热更新、签名必须有来源。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:agent/chainskel/chainskel.go#L1-L12` — 九类 chains 骨架、L2 meta 铁律、代码路由、静默降级。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:packaging/tools-manifest.json#L1-L12` — 17 项工具钉版、sha256 空串不编造、启动只校验非空。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:README-FORK.md#L59-L83` — 红日 3 实战验证、部署验证、测试与已知不足的诚实声明。
- `panda0x123/artex-ymh@48adc7f1d8f62cbc47e658c9a2b47d6f63ca6cb1:install.sh#L14-L24` — 自动安装 Docker 的 `curl ... | sh` 路径。
