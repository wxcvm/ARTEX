---
id: ycode
name: "月落 YUELuo（ycode-auto-pentest）"
tier: B
repo: "https://github.com/2561769445/ycode-auto-pentest"
pinned_sha: "ffef5e28d9c1b3186c6195efc4995a2b5b351bc0"
license: "AGPL-3.0"
status: ok
family: [artex-family, intranet, auth-gate]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 2
  ad: 2
  cloud: 0
  mobile: 1
  c2: 0
  post_exploit: 2
  evidence: 2
  reporting: 2
  knowledge: 1
  sandbox: 1
  ui: 2
  benchmark: 0
  mcp: 0
  skills: 2
confidence: code_verified
---

# 月落 YUELuo（ycode-auto-pentest）

## 结论摘要

月落是 ARTEX 0.3.23 的二开版，当前版本号 `0.3.23-yueluo`，但仓库只有 **3 个提交**（`main` 单分支、无 tag），是一次性导入的完整源码 + 两次文档/清理提交。它的定位很集中：**打点绕防、内网纵深一条龙、Windows 域攻击、报告与证据链自动化**，外加“外层 Basic 门禁 + 内层 admin JWT”的两层认证。

代码层面最值得看的是 13 个纯 Go 渗透原子工具和两段 code-owned 提示词：`expand_cidr/tcp_probe/dir_probe/subdomain_probe/ssh_check/http_login_check/ssrf_probe/waf_probe/smb_check/asrep_roast/ldap_enum/db_check/nbns_probe`；`prompt_intranet.go` 把“先本机后远程、凭据复用优先、串行纵深链、445/88 必检、不破坏不留后门”写进代码固定尾，`prompt_thorough.go` 用“穷尽门槛/否定结论证据义务/收尾三段式”防 AI 偷懒。两者都不进 `agent_prompts`，DB 编辑删不掉。

## 架构与执行流

- **形态**：Go 后端 + Next.js 前端 + PostgreSQL，单文件二进制（前端内嵌）；上游 0.3.23 的 planner/worker/双图/探索链路保持不变。
- **内网链**：立足点 → 本机侦察（接口/路由/ARP/配置/历史/进程凭据）→ `expand_cidr` + `tcp_probe` 摸授权网段 → 凭据复用（ssh_check/http_login_check/smb_check/db_check）→ Windows 域面（`nbns_probe` 拿主机名/登录用户，`ldap_enum` 拉用户/组/机器，`asrep_roast` 烤无预认证账号）→ 新凭据/新权限回到下一跳。
- **打点绕防**：`waf_probe` 30+ WAF 指纹 + ≤40  payload 变形 + 三基线差分；`ssrf_probe` 回环/内网/云元数据 16 目标差分；`http_login_check` 表单/JSON 登录成败差分 + 防锁定。
- **报告链**：发现页一键生成 HTML/Markdown 渗透报告（执行摘要/风险统计/漏洞详情含复现/资产清单），HTML 为月落主题、零外部依赖、打印友好。
- **代码规模**：`server/server.go` 277 处 `HandleFunc`；`web/src/app` 29 个 `page.tsx`（26 个在 `(main)` 下）。

## Agent 角色与编排

沿用 ARTEX 的 goals/planner/worker/mainagent/reporter/retester；没有新增 supervisor 或独立 C2 角色。差异化在提示词编排：

- **内网条令**：worker/planner/pentest 三版；worker 版要求“意图涉及内网/横向/后渗透时生效”，planner 版要求按纵深链拆串行意图，pentest 版是 solo 纵深链。
- **严审深挖条令**：worker 版要求判死路前完成参数/路径/方法/编码/大小写/认证前可达面/常见绕过；否定结论必须附已试手段清单；完成意图必须三段式（已测/未测与原因/结论与依据）；planner 版把“零产出 ≠ 完成”和“否定结论复核门槛”写进规划。
- **防锁定**：ssh_check/http_login_check/smb_check 都强调每组合一次、防锁定；这是内网凭据复用最容易出事故的点。
- **人机环路**：保留 ARTEX 的对话、审批、steer/kill；没有额外的 RBAC 或任务级多用户隔离。

## 工具/MCP/技能

- **13 个新增工具**（纯 Go，零外部二进制）：expand_cidr、tcp_probe、dir_probe、subdomain_probe、ssh_check、http_login_check、ssrf_probe、waf_probe、smb_check、asrep_roast、ldap_enum、db_check、nbns_probe；均在 `WorkerTools()` 与 pentest agent 默认绑定（YCODE-FORK 表）。
- **实现细节**：`smb_check` 是手写 SMB2 + NTLMv2（协商/匿名/凭据验证/共享枚举/状态码 oracle）；`asrep_roast` 手写 Kerberos DER（可烤账号/hashcat 哈希行/用户名枚举）；`db_check` 支持 Redis 未授权 + MySQL/PostgreSQL（SCRAM）；`waf_probe` 有 URL 编码/双编码/大小写/注释/空白/HPP/XFF/X-Original-URL/搜索引擎 UA 等变体。
- **MCP**：只有 `mcphttp/client.go` + `server/mcpdiscover.go` 的客户端能力，没有对外 MCP 服务端、没有 MCP 预设；MCP 不是该分支的重点。
- **技能**：17 个技能库（树内 17 个 `SKILL.md`），新增 intranet-pivot、credential-reuse、web-attack-matrix、deser-exploit-matrix、ad-attack-matrix、cloud-k8s-matrix、oa-cms-fingerprint、mobile-binary-matrix、osint-recon-matrix、code-audit-matrix、pentest-methodology、report-evidence-standards、post-exploitation-clean、ai-agent-security 等；宣称纯方法论、无 IP/凭证、地址用 `<IP>` 占位。
- **工具数一致性**：README 称内置 18 个原子工具（上游 5 + 新增 13），YCODE-FORK 列出 13 个新增；两者可对上。

## 记忆与知识

- **任务记忆**：沿用 ARTEX 的探索图 + activity + 双图；没有新增 KB、黑board 或冷区压缩。
- **技能即知识**：17 个技能库 + `references/` 是主要方法论载体；`report-evidence-standards` 专门承载证据链/报告标准。
- **凭据记忆**：`agent/credentials.go` 管理任务级凭据；内网条令要求凭据复用结果（成功与失败）都 `record_fact`，凭据登记 `record_intelligence`/资产。
- **报告知识**：`report/pentest.go` 把 finding/资产/任务上下文直接渲染为报告，没有独立的报告模型或评测集。

## 证据/流量/报告

- **流量**：沿用 ARTEX MITM 记录代理；finding 可绑定请求/响应流量，报告导出自动附带。
- **证据链**：YCODE-FORK 称“同一漏洞自动归并为漏洞文件夹，统一报告”；漏洞可绑定流量证据（请求/响应报文存档）。
- **报告**：`report/pentest.go` 生成 HTML/Markdown：执行摘要、风险统计、漏洞详情（证据+复现步骤）、资产清单；HTML 自带月落主题、零外部依赖、打印友好；`server/report_export.go` 暴露 `GET /api/exploration/findings/report?format=html|md`，scope/ids/filter 语义与 findings 导出一致。
- **复现**：报告详情含复现步骤；没有 Pro 那种 Burp 包/五节交付模板，也没有 Pojun 的 Word OOXML。

## 沙箱/权限/安全

- **两层认证（本分支最大差异）**：
  - 外层 HTTP Basic 门禁：`server/basic_auth.go`，按 IP 限流、封禁期免 bcrypt、12 小时 HttpOnly cookie；用户名/密码存 settings，密码 bcrypt。
  - 内层 admin JWT：保留 ARTEX 登录；登录用户名改为 `YUELuo`（大小写不敏感，兼容 YCODE/ARTEX）。
  - `setup.sh` 在安装时用 PostgreSQL `pgcrypto` 的 `crypt()/gen_salt('bf')` 直接写 `settings.auth.http_basic`，所以首次启动就有外层门禁；门禁密码随机生成且只打印一次。
- **无 RBAC**：没有 users/roles 表或多用户权限；两层认证只是“入口门禁 + 单管理员”，不能当多租户。
- **安装风险**：`setup.sh` 要求 root、仅 x86_64，使用 `docker.m.daocloud.io/library/postgres:16-alpine` 第三方镜像源；`pkill -TERM -x artex` 会按进程名杀所有 artex 进程（同机多实例会误杀）；Docker 用 `apt-get install docker.io`，不执行 `get.docker.com` 管道脚本。
- **更新禁用**：`cmd/artex/main.go` 禁用一键更新（防上游覆盖），版本号 `0.3.23-yueluo`；这避免品牌被覆盖，但也意味着安全补丁需要手工跟。
- **可疑安装/外连**：未发现 `curl | sh`、base64 解码执行或隐藏回连；外部依赖只有 daocloud 镜像源（供应链风险，建议改私有 registry/固定 digest）和用户配置的 LLM 端点。

## UI/API/部署

- **UI**：29 页，含仪表盘、任务/执行过程/链路图、发现/资产/流量、内网工具结果、技能、报告、系统设置/基础认证；品牌为月落主题（登录页夜景/新月/山脊）。
- **API**：Go net/http + JWT + SSE，277 个路由；新增 `/api/settings/basic-auth` 与 `/api/exploration/findings/report`。
- **部署**：Release zip + `setup.sh`（Docker + PG 容器 + 部署到 `/root/ycode` + 启动 + 门禁 + 健康检查）；也支持源码编译；数据库容器仅监听 `127.0.0.1`。
- **默认暴露**：`setup.sh` 默认开启 Basic 门禁；若 `--no-gate` 则只有内层 admin JWT；平台端口默认 8787。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `ffef5e2` | 唯一分支，3 个提交 | 无 backport/feature 分支 |
| 提交 1 | `010666a` | 月落 YUELuo：ARTEX 0.3.23 二开（打点绕防/内网纵深/域攻击/报告） | 一次性导入 |
| 提交 2 | `71fb70b` | 移除二进制产物，仅保留源码 | 清理 |
| 提交 3 | `ffef5e2` | 明确“ARTEX 月落二开版”定位，二开说明更新 | 文档 |

结论：没有分支可做 backport 隔离；所有改动都在 main。对 ARTEX 的价值是“按文件摘取”（tools_*.go、prompt_intranet.go、prompt_thorough.go、basic_auth.go、report/pentest.go），不是按分支合并。

## ARTEX 映射表

| ARTEX 模块 | YUELuo 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 保留 0.3.23 | 未改核心 | 基准 |
| 内网工具 | 13 个纯 Go 原子工具 | 主线无 | 很高，直接摘 |
| 内网提示词 | prompt_intranet.go 三版 | 主线无 code-owned 内网条令 | 很高 |
| 严审提示词 | prompt_thorough.go 三版 | 主线无 | 很高 |
| 认证 | Basic 门禁 + admin JWT | 主线仅 admin | 高，适合公网/多实例入口 |
| 报告 | HTML/Markdown 一键报告 | 主线 Markdown | 中高 |
| 技能 | 17 个技能库 | 主线 3 个 | 高，但需审内容 |
| MCP/C2/沙箱 | 基本没有 | 弱于 Pojun/Forang/Ruoji | 不作为来源 |

## 采用建议

1. **P0 摘取 13 个原子工具**：纯 Go、零外部二进制，特别适合 ARTEX 的内网/域面补强；先做单元测试与授权范围 gate，再接 worker。
2. **P0 摘取两段 code-owned 提示词**：内网条令与严审条令能直接降低“只试两下就判死”和“看到登录框不试弱口令”的偷懒；注意它们是中文固定文本，出海需翻译且保持代码固定尾。
3. **P1 摘取 Basic 门禁**：外层 Basic + 内层 admin JWT 对公网/多实例部署有价值；但要补“按用户/租户”的 RBAC，否则仍是单管理员。
4. **P1 摘取一键报告**：HTML 零依赖、打印友好，适合 SRC/客户快速交付；若需要 Word/Burp，改用 Pro/Pojun 的报告链。
5. **P1 修安装脚本**：把 daocloud 镜像源改为可配置/私有 registry + digest 固定；把 `pkill -x artex` 改为按 pid/端口定位，避免误杀同机其它实例。
6. **P2 评估技能库**：17 个技能里 intranet-pivot/credential-reuse/ad-attack-matrix 与工具最配套；先做“技能→工具”映射和内容审计，避免把过期/越界方法论带进 ARTEX。

## 证据索引

- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:README.md#L1-L10` — 月落定位、基于 ARTEX 0.3.23、四大增强、单文件二进制。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:README.md#L18-L23` — 多 Agent/双图/报告定位、18 个原子工具 + 17 个技能。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:YCODE-FORK.md#L17-L33` — 13 个新增工具及能力表。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:YCODE-FORK.md#L37-L42` — 内网/严审两段 code-owned 提示词。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:YCODE-FORK.md#L44-L50` — 17 个技能库清单。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:YCODE-FORK.md#L52-L65` — 报告/证据链与两层认证、安装脚本、限流/CORS 加固。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:agent/prompt_intranet.go#L1-L16` — 内网条令 worker 版：先本机后远程、凭据优先、串行纵深、445/88 必检、红线。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:agent/prompt_thorough.go#L1-L16` — 严审条令：穷尽门槛、否定结论证据义务、三段式、预算纪律、登录面弱口令。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:server/basic_auth.go#L20-L30` — Basic 门禁配置键/12 小时 cookie/保存超时。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:server/basic_auth.go#L125-L177` — requireBasicAuth 的 cookie/用户名密码校验与限流。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:report/pentest.go#L1-L7` — HTML/Markdown 报告目标与零外部依赖/打印友好。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:setup.sh#L39-L64` — apt 安装 Docker、daocloud PostgreSQL 镜像、随机密码。
- `2561769445/ycode-auto-pentest@ffef5e28d9c1b3186c6195efc4995a2b5b351bc0:setup.sh#L116-L153` — pgcrypto 写 Basic 门禁 hash、重启生效。
