---
id: wpsec-artex-pro
name: "ARTEX-Pro（wpsec）"
tier: A
repo: "https://github.com/wpsec/ARTEX-Pro"
pinned_sha: "1bc088e1a0edab7db58d6eaafa63c58dda3dfef6"
license: "AGPL-3.0"
status: ok
family: [artex-family, reporting, sandbox]
capabilities:
  recon: 2
  web: 3
  api: 2
  network: 1
  ad: 1
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 1
  sandbox: 1
  ui: 2
  benchmark: 0
  mcp: 2
  skills: 2
confidence: code_verified
---

# ARTEX-Pro（wpsec）

## 结论摘要

ARTEX-Pro 是从原生 ARTEX 0.3.15 接续的独立维护版，当前 **v0.3.20**（630 个提交）。它没有走“加更多攻击工具”的路线，而是把 **报告交付、证据可复现、Web/API 扫描基础设施** 做深：五节式交付报告（描述/攻击链路/测试过程/Burp 复现/修复建议）、单行 CVSS 4.0、Burp 数据包下载（请求/响应/清单/sha256）、六类合成样本的报告评测、内置 OWASP ZAP 2.17.0 + MCP Integration 0.4.0、ffuf/sqlmap、八家网络空间搜索引擎的候选资产工作流、六渠道通知。

最需要区分的是两条线：`main`（`1bc088e`，v0.3.20）是稳定发布线；`artex-dev`（`3d8b033`，2026-12-11）比 main 多 **414 个文件、53,455 行插入**，包含 sandbox/supervisor/egress/honeypot 等尚未进正式版的安全工程。采用时应明确选 main 还是 artex-dev，不能把 dev 的沙箱能力当成 v0.3.20 已有。

## 架构与执行流

- **形态**：Go 后端 + Next.js 前端 + PostgreSQL；ZAP 作为容器内进程运行并通过内置 MCP 提供 Web 测试工具；支持 Release 二进制（无容器）与 Docker Compose 两种部署。
- **Agent 层**：保留 ARTEX 的 goals/planner/worker/mainagent/reporter/retester；reporter 负责交付报告，retester 负责复测；planner 仍是唯一意图生成者，worker 单意图执行。
- **双图**：资产图 + 探索图沿用 ARTEX；任务支持按指定日期启动/暂停（IANA 时区），暂停后由操作人员确认恢复。
- **报告链**：finding 确认 → 证据绑定（请求/响应）→ reporter 生成详细报告与交付报告 → 保存前做结构/CVSS/攻击链校验 → 下载 Burp 包或复制请求。
- **代码规模**：`server/server.go` 264 处 `HandleFunc`；`web/src/app` 28 个 `page.tsx`（25 个在 `(main)` 下）。

## Agent 角色与编排

保留 goals/planner/worker/mainagent/reporter/retester。Pro 的差异化在 reporter：

- 交付报告字段固定五节：`描述、攻击链路、测试过程、Burp 复现、修复建议`；正文以 800 字为参考预算，描述通常 ≤150 字、攻击链 ≤230 字、测试过程 ≤300 字、修复建议 ≤70 字。
- 每条 HTTP 报告必须有独立 Burp 复现章节和至少一段可导入 Burp Repeater 的请求包；请求包单独放在 `http` 代码块，首行是完整请求行；真实 Authorization/Cookie/Token/个人数据必须替换为占位符。
- 合成材料（`synthetic=true` 或离线合成）第一句必须写“离线合成场景，未测试真实目标”；不得把样本观察写成真实数据泄露。
- 保存前校验固定章节、攻击链树枝结构、CVSS 向量；不靠关键词拦截文风或语义。
- 另有 reporter 恢复逻辑：报告 Agent 生成期间容器重启会丢内存队列，启动后自动重试已有报告 Agent 会话且两份报告均未保存的漏洞。

## 工具/MCP/技能

- **内置 ZAP**：ZAP 2.17.0 + MCP Integration add-on 0.4.0 随镜像提供并默认启动；传统 Spider/被动/主动扫描默认可用；AJAX Spider/Client Spider 需额外 Firefox 驱动，默认镜像未包含，可用内置 Playwright MCP 补 SPA 探索。
- **命令行工具**：镜像预装 ffuf 2.3.0、sqlmap 1.10.11.9#dev；ffuf 提供 `/opt/artex/wordlists/web-common.txt`；sqlmap 保留完整源码/tamper/许可证，但默认不启用绕过脚本、不自动选脚本。
- **MCP**：`mcphttp/client.go` + `server/mcp_secrets.go`；MCP 凭据字段可引用 ARTEX 进程环境变量；默认集成 ZAP MCP，通用 MCP 仍可接外部服务。
- **技能**：12 个 `SKILL.md`，默认收敛到 Web、API、代码审查、内网测试和必要工具流程；移除了 BloodHound 默认部署。
- **网络空间搜索**：FOFA/Quake/ZoomEye/Shodan/Censys/Hunter/Chaos/SecurityTrails/VirusTotal 等 provider；搜索结果先存任务候选，由红队专项 Skill 交叉验证后每批最多安排 20 项测试。

## 记忆与知识

- **持久事实**：任务、双图、finding、证据、流量、报告、通知事件全部入 PostgreSQL；任务归档格式已到 v4，保存/恢复候选评估记录。
- **记忆**：沿用 norma SDK 的 transcript/memory；没有独立 KB 服务。
- **报告评测知识**：`tools/report-eval/` 是离线固定样本评测集（越权、注入、并发、登录会话、非 HTTP、证据不完整六类），包含事实、利用条件、完整请求响应或终端材料、证据缺口、人工审阅标准和参考报告；参考报告不进入模型输入。
- **候选资产知识**：FOFA 候选保留被动标题、协议、端口、服务端信息，作为测试优先级研判线索；这是“资产情报”而非 RAG。

## 证据/流量/报告

- **流量**：支持内容检索、路径/状态码/长度筛选、列排序；全文索引 + `auto_vacuum=incremental` + 删除后分块合并，解决“删流量反而索引变大”；绑定到 finding 的流量证据在独立证据库，不受清空流量影响。
- **证据**：finding 可绑定请求/响应；Burp 包下载包含 `manifest.json`（binding id/role/source traffic id/captured at/URL/method/status/request file/response file/request_host_added/request_body_sha256/response_body_sha256）。
- **报告**：详细报告保留完整台账；交付报告五节 + CVSS 4.0 + Burp 请求包；支持复制复现请求与脚本；报告编辑/预览/复制体验完善。
- **报告评测**：六类固定样本，`prepare/collect/review/compare/run-live`；`run-live` 只连本机 ARTEX、需显式 `ARTEX_REPORT_EVAL_ENABLED=true`，默认关闭，完成后应关闭；示例输入通过终端交互，token 只在进程内。
- **通知**：钉钉、飞书、企业微信、通用 Webhook、Telegram、邮件六渠道；实时/汇总两种模式；过滤维度含最低级别、任务/资产范围、漏洞类型关键词、处置状态变更；投递历史与失败重发。

## 沙箱/权限/安全

- **身份**：单管理员 JWT；没有 users/roles/RBAC；登录页有《使用须知》版本确认。
- **范围**：任务允许白名单时，会拦截资产绑定意图中的范围外资产；但单用户本地部署不会在网络层限制 Bash/CLI 任意 URL——README 明确要求启动扫描前核实授权目标与排除范围。
- **报告安全**：Burp 请求包强制脱敏真实 Authorization/Cookie/Token/个人数据；合成材料不得写成真实泄露；CVSS VC:L 在只有合成内容时只能写“潜在影响假设”。
- **通知安全（0.3.15 审计修复）**：目标地址变化时凭据字段必须显式表态，防“改地址保留旧凭据”；markdown 渠道单行化 + 元字符转义，防标题注入外链/图片 IP 泄露；投递拨号阶段防 SSRF（DNS 重绑定、跨主机重定向），环回/链路本地需 `ARTEX_NOTIFY_ALLOW_LOCAL=1`，RFC1918 放行；失败信息脱敏 access_token/key/bot token；汇总消息按整条打包，避免截断静默丢失；`rate_per_min=0` 真正不限流；租约领取 `FOR UPDATE SKIP LOCKED`，崩溃可自愈。
- **沙箱（仅 artex-dev）**：`sandbox/server.go` 是 Supervisor 窄网关，只处理 Runner 协议，创建/路由/撤销/销毁任务容器前必须验证 control-plane 签名；`docker-compose.sandbox.yml` 使用带 digest 的镜像、固定控制网 IP、TLS CA/客户端证书、policy token；`honeypotrules/rules.go` 对沙箱出站做类型 3/4/5 规则分类。main v0.3.20 不含这些。
- **可疑安装/外连**：`install.sh:51` 有 `curl -fsSL https://get.docker.com | sh`（用户选择自动装 Docker 时）；`Dockerfile` 从 `ghcr.io/zaproxy/zaproxy:2.17.0` 拉 ZAP，并在构建期 `curl` 取 `raw.githubusercontent.com` 的 LEGALNOTICE（构建期外连，非隐藏回连）；ZAP/ffuf/sqlmap 随镜像提供，不额外下载；未发现 base64 执行。网络空间搜索、通知、MCP 都是显式配置外连。

## UI/API/部署

- **UI**：28 页，含任务/发现/资产/流量/报告/通知/MCP/ZAP/系统设置/登录须知；交付报告编辑/预览/复制。
- **API**：Go net/http + JWT + SSE，264 个路由；主要面 `/api/tasks`、`/api/exploration`、`/api/research/*`（候选）、`/api/notifications/*`、`/api/reports/*`、`/api/mcp/*`、Burp 包下载。
- **部署**：Release 二进制（需外部 PostgreSQL；不含 ZAP/ffuf/sqlmap）+ Docker Compose（含 ZAP、ffuf、sqlmap）；`VERSION` 当前 0.3.20；`artex-dev` 本地镜像名 `artex-pro-dev:0.3.20`，正式镜像 `artex-pro:<VERSION>`；支持反向代理 443。
- **默认安全**：新库默认开启流量捕获、Agent 自动绑定已核实流量、网络搜索、planner/worker 操作约束注入；内置命令拦截规则默认生效；MCP 服务端/通知/ZAP 可关。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `1bc088e` | v0.3.20 正式发布线 | 索引/生产基准 |
| `artex-dev` | `3d8b033` | 日常开发线，领先 main 414 文件/53,455 行 | 沙箱/honeypot/出口工程在此，采用前需评审 |
| `artex-native-backup` | `828814c` | 原生 ARTEX 源码备份 | 对照基线 |
| `dependabot/docker/python-3.15-slim-bookworm` | `7a4d95a` | 基础镜像升级 | 依赖更新 |
| `dependabot/go_modules/github.com/Autumn-27/norma-0.4.4` | `5a6b91e` | norma SDK 升级 | 依赖更新，需回归 |
| `dependabot/go_modules/github.com/lqqyt2423/go-mitmproxy-1.9.5` | `711b69a` | MITM 代理升级 | 依赖更新，影响流量录制 |
| `dependabot/go_modules/github.com/miekg/dns-1.1.73` | `b2f0ced` | DNS 库升级 | 依赖更新 |
| `dependabot/npm_and_yarn/web/base-ui/react-1.9.0` 等 | `5b6741a` 等 | 前端依赖 | 依赖更新 |

结论：Pro 的分支策略清楚——main 发布、artex-dev 开发、artex-native-backup 留底、dependabot 管依赖。`artex-dev` 的 sandbox/honeypot 是当前最值得跟踪但尚未进入 v0.3.20 的部分。

## ARTEX 映射表

| ARTEX 模块 | Pro 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 保留 | 与主线同源，任务定时启停增强 | 高 |
| 报告/交付 | 五节交付报告 + CVSS 4.0 + Burp 包 | 主线只有 Markdown | 很高，优先采用 |
| 报告评测 | 六类合成样本 + 离线对照 | 主线无 | 很高，可独立使用 |
| Web/API 扫描 | 内置 ZAP 2.17 + ffuf/sqlmap | 主线需外部工具 | 高，但镜像变重 |
| 资产发现 | 八家网络空间搜索引擎候选工作流 | 主线 ScopeSentry 同步 | 高，适合外部资产 |
| 通知 | 六渠道 + SSRF/脱敏/租约修复 | 主线较弱 | 高 |
| 沙箱/出口 | artex-dev 的 Supervisor/egress/honeypot | main 不含 | 很高，但需等稳定 |
| 身份/RBAC | 单管理员 | 同主线，无 RBAC | 不能解决多租户 |

## 采用建议

1. **P0 采用交付报告模板与校验**：五节结构、CVSS 4.0 单行、Burp 复现请求包、合成材料标注、修复建议单措施；这套规则能直接提升 ARTEX 报告可交付性。
2. **P0 采用 Burp 包格式**：请求/响应文件 + manifest + sha256 + host 补全标记，适合客户复现与证据归档；注意强制脱敏。
3. **P0 采用报告评测集**：六类样本覆盖越权/注入/并发/会话/非 HTTP/证据不完整，可作为 ARTEX 报告模型的回归基准；`ARTEX_REPORT_EVAL_ENABLED` 默认关闭。
4. **P1 采用网络空间候选工作流**：先存候选、Skill 交叉验证、后端复核、每批 ≤20 项测试，避免“搜到就打”；适合外部资产授权范围。
5. **P1 采用通知安全修复**：凭据变更显式表态、markdown 转义、拨号阶段 SSRF 防护、错误脱敏、租约领取，这些是实战踩坑后的硬经验。
6. **P1 跟踪 artex-dev 沙箱**：Supervisor 窄网关 + 控制面签名 + 固定网段 + TLS + policy token + honeypot egress 规则，方向正确；但尚未进 v0.3.20，需等稳定和迁移说明。
7. **P2 评估 ZAP 内置**：ZAP 2.17 + MCP 0.4.0 让 Web/API 扫描开箱即用，但镜像体积/资源占用明显增加（README 给出 ffuf/sqlmap/ZAP 的峰值数据），小机器慎用。

## 证据索引

- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:README.md#L1-L13` — main/artex-dev/artex-native-backup 三线定位、独立维护声明。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:README.md#L97-L119` — ZAP 内置、v0.3.20、Docker 部署、MCP 默认授权、命令拦截默认生效。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:README.md#L238-L255` — ZAP/ffuf/sqlmap 版本、资源占用、范围限制、Skill 收敛。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:agent/delivery_report_template.go#L1-L30` — 五节交付报告、CVSS 4.0、Burp 请求包、合成材料标注、修复建议单措施。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:server/burp_package.go#L23-L49` — Burp 包 manifest 字段与请求/响应 sha256。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:server/cyberspace_discovery.go#L29-L57` — 候选分页/并发/超时、八家 provider 白名单。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:CHANGELOG.md#L12-L30` — 0.3.20 候选资产、0.3.19 定时启停/Burp 包、0.3.18 交付报告五节。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:CHANGELOG.md#L96-L119` — 通知 SSRF/凭据掩码/markdown 转义/租约/汇总不丢等审计修复。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:tools/report-eval/README.md#L1-L10` — 六类合成样本、离线操作、报告评测接口默认关闭。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:NOTICE.md#L1-L20` — 来源、AGPL-3.0 与 web/LICENSE MIT 的边界声明。
- `wpsec/ARTEX-Pro@1bc088e1a0edab7db58d6eaafa63c58dda3dfef6:Dockerfile#L9-L19` — ZAP 2.17.0 + MCP add-on 0.4.0 构建期安装与 LEGALNOTICE 外连。
- `wpsec/ARTEX-Pro@3d8b033573c3110657a25218773f501957d79ea1:sandbox/server.go#L17-L63` — artex-dev 的 Supervisor 窄网关、control-plane 签名、禁止重定向。
- `wpsec/ARTEX-Pro@3d8b033573c3110657a25218773f501957d79ea1:docker-compose.sandbox.yml#L1-L60` — 带 digest 镜像、固定控制网、TLS 证书、policy token、Runner 隔离。
- `wpsec/ARTEX-Pro@3d8b033573c3110657a25218773f501957d79ea1:honeypotrules/rules.go#L13-L69` — 蜜罐出站规则类型 3/4/5 与域名/正则校验。
