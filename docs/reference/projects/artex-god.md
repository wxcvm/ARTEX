---
id: artex-god
name: "ARTEX-God"
tier: B
repo: "https://github.com/Xiao1an/ARTEX-God"
pinned_sha: "f17b925882064f6f0f1ea46567ebc1ae30e5e215"
license: "AGPL-3.0"
status: ok
family: [artex-family, asset-collection]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 1
  ad: 1
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 1
  reporting: 1
  knowledge: 1
  sandbox: 1
  ui: 1
  benchmark: 0
  mcp: 0
  skills: 1
confidence: code_verified
---

# ARTEX-God

## 结论摘要

ARTEX-God 是以 ARTEX 0.3.15 代码树为基线（CHANGELOG 顶部为 0.3.15）的轻量二开，仓库只有 **4 个提交**（`main` 单分支、无 tag）：初始完整导入、一键安装脚本、FOFA 资产合集 + 登录后门检测 skill、LLM 错误处理规则。它的核心改动不是引擎，而是三个“可摘取件”：

1. **FOFA 资产合集**：把 FOFA 查询结果落成显式成员清单（`asset_collections`/`asset_collection_members`），可在新建任务时作为 `task_scope kind='collection'` 的目标，解决“按查询批量打”而不是按公司/域名范围打的问题。
2. **`artex-auth-rce` skill**：专门检测“被投毒的 ARTEX 版本”——`POST /api/auth/login` 的隐藏 `captcha` 字段以 `!` 开头时后端执行 `sh -c`，无需认证即可 RCE。这是 ARTEX 生态里非常重要的供应链后门情报；本仓库自身的 `server/auth.go` 没有该字段/分支，代码搜索只在 mock 数据里出现 `captcha`。
3. **LLM 错误策略**：`llmerrors/policy.go` 支持按 HTTP 状态码/状态族配置 retry_same/failover/reject 与 hard_failure，最多 32 条规则，精确规则优先于状态族。

它适合当“补丁包”而不是“替代主线”：引擎、双图、UI、报告都还是 0.3.15 原样，新增能力集中在资产入口和 skill。

## 架构与执行流

- **形态**：Go 后端 + Next.js 前端 + PostgreSQL，沿用 ARTEX 0.3.15 的 planner/worker/双图/探索链路；没有新的编排引擎。
- **资产入口**：FOFA 同步把 host/ip/port/protocol/domain/title/server/icp 固定字段解析为资产，单次 sync 上限 5000 条、预览单页 100；结果按查询名归一化为 collection，重复执行同一查询会 upsert 到同一合集。
- **任务入口**：新建任务可选 collection 作为 `task_scope`，任务的目标就是合集成员；这比“整公司范围”更精确，也比手工逐个资产更可运营。
- **LLM 错误策略**：全局 LLM pool 与任务级 profile chain 共用同一 policy；状态码解析支持“http status 402/status code 500/4xx/5xx”等文本，精确规则覆盖状态族。
- **代码规模**：`server/server.go` 249 处 `HandleFunc`；`web/src/app` 27 个 `page.tsx`（24 个在 `(main)` 下）。

## Agent 角色与编排

完全沿用 ARTEX 0.3.15 的 goals/planner/worker/mainagent/reporter/retester：planner 唯一意图生成者、worker 单意图执行、mainagent 人机环路、审批门/命令拦截。God 没有新增角色、没有 supervisor、没有 C2/内网会话编排；改动集中在工具/资产入口/skill 与 LLM 错误策略。因此它的“Agent 能力”评分不应高于主线，优势是补丁点清晰。

## 工具/MCP/技能

- **工具**：沿用主线；FOFA 同步是 server 侧 API + UI，不是 Agent 工具；没有新增 C2/Webshell/内网会话工具。
- **MCP**：只有 `mcphttp/client.go` + `server/mcpdiscover.go` 的客户端能力；没有对外 MCP 服务端、没有 MCP 预设。
- **技能**：树内 7 个 `SKILL.md`，包括 `artex-auth-rce`（ARTEX 登录后门检测）、`iot-protocols`（CoAP/Modbus/BLE/Zigbee/UPnP/mDNS/AMQP）、`mqtt-iov`（MQTT/车联网）、`satcom-recon` 等；IoT/OT 是 README 宣称的增强点，实际以 skill 方法论为主，不是内置协议栈。
- **GetShell 后渗透**：README 宣称“getshell后渗透”，但代码搜索未发现独立的 post-exploit 包/工具；更可能是 skill + 主线工具组合，需按 `doc_claimed` 看待。

## 记忆与知识

- **双图/activity**：沿用 ARTEX，资产图与探索图仍是主要记忆。
- **资产合集**：collection 是新的“命名资产集”实体，有 query/source/member_count；它不是知识库，但可作为任务目标的记忆单元。
- **Skill 知识**：`artex-auth-rce`、`iot-protocols`、`mqtt-iov` 等是纯方法论；没有 KB 检索、没有冷区压缩、没有任务终态蒸馏。
- **LLM 策略**：错误处理规则存 DB/config，按状态码配置；这是运维知识，不是渗透知识。

## 证据/流量/报告

- **流量/证据**：沿用 ARTEX 的 MITM 记录代理、finding 证据绑定、流量库；God 没有新增证据格式。
- **报告**：沿用主线 Markdown 报告；没有 Word/OOXML、没有 Burp 包、没有五节交付模板。
- **资产证据**：FOFA 候选保留被动标题/协议/端口/服务端信息（Pro 的 0.3.20 也有类似能力，但 God 更早把它做成 collection + task_scope）；同步结果可直接进资产图。
- **审计**：FOFA 凭据存 settings（`fofa.email`/`fofa.key`），请求走全局 egress 代理并校验证书；没有额外的调用审计页。

## 沙箱/权限/安全

- **身份**：单管理员 JWT；`server/auth.go` 的 JWT key 从 `dataDir/jwt.key` 迁移到 `keyDir/jwt.key`（项目根、不可通过文件管理器浏览），首次运行随机生成 32 字节 key，HS256 7 天；`verifyJWT` 校验 HMAC 方法与过期。没有 users/roles/RBAC。
- **登录后门情报**：`skills/artex-auth-rce/SKILL.md` 明确记录被投毒 ARTEX 的 `captcha` 字段 `sh -c` 后门，检测方法是发 `captcha:"!echo <nonce>; id"`，响应 `captcha` 回显即命中；skill 要求只用无害只读命令、确认即停、立即上报。**本仓库代码未发现该后门**（`server/auth.go` 只接受 username/password + bcrypt；`captcha` 只在 `web/src/lib/mock/data.ts` 的 mock 文本出现）。
- **安装**：`install.bat` 用 winget 安装 Go/Node/PostgreSQL，写 `config.json` 并编译内嵌前端；没有 `curl | sh`，但需要用户输入数据库密码，密码会落到本地 `config.json`（应设 ACL/不提交）。
- **可疑外连**：FOFA 同步访问 `https://fofa.info`（用户配置 email/key 后）；LLM/MCP/通知均为显式配置；未发现隐藏回连、base64 执行、静态默认 token。
- **风险**：FOFA key 存 settings 明文/可被管理员读取；collection 作为任务目标会放大“批量打”的范围，必须配合 task_scope/审批与速率限制。

## UI/API/部署

- **UI**：27 页，新增“资产同步”页的 FOFA 数据源/查询/预览/同步/合集，新建任务页可选 collection；其余沿用 ARTEX。
- **API**：Go net/http + JWT + SSE，249 个路由；新增 `/api/sync/fofa/status|datasource|query|sync`、`/api/collections`、`/api/collections/{id}`。
- **部署**：`install.bat` Windows 一键（winget Go/Node/PostgreSQL + 编译 + 启动）；也支持 README 的源码/Docker 方式；无 tag/Release 线。
- **默认暴露**：沿用 ARTEX 8787；无 Basic Auth/沙箱/网关，默认单管理员。

## 重要分支

| 分支 | 提交 | 用途 | 判断 |
|---|---|---|---|
| `main` | `f17b925` | 唯一分支 | 无 backport/feature 分支 |
| 初始提交 | `bb9a38d` | ARTEX-God 完整导入 | 基线 |
| 安装脚本 | `dd65659` | `install.bat` + README 部署 | Windows 一键 |
| FOFA + skill | `68e9f1f` | 资产合集 + `artex-auth-rce` | 核心增量 |
| LLM 错误策略 | `f17b925` | 按状态码配置规则 | 核心增量 |

结论：没有分支隔离，所有改动在 main；适合按文件摘取（`server/sync_fofa.go`、`db/collections.go`、`server/collections.go`、`llmerrors/`、`skills/artex-auth-rce`），不适合整包替换。

## ARTEX 映射表

| ARTEX 模块 | God 实现 | 与主线差异 | 可复用性 |
|---|---|---|---|
| 双图 + planner/worker | 原样 0.3.15 | 未改 | 基准 |
| 资产入口 | FOFA collection + task_scope | 主线用公司/域名范围 | 高，适合批量资产 |
| LLM 错误策略 | `llmerrors/policy.go` | 主线固定策略 | 高，可独立摘 |
| 登录后门检测 | `skills/artex-auth-rce` | 主线无 | 很高，供应链安全 |
| IoT/OT | `iot-protocols`/`mqtt-iov` skills | 主线无 | 中，方法论为主 |
| 身份/RBAC | 单管理员 JWT | 同主线，无 RBAC | 不能多租户 |
| 报告/证据 | 沿用主线 Markdown | 无增强 | 低 |
| 部署 | install.bat winget | Windows 友好 | 中 |

## 采用建议

1. **P0 摘取 `artex-auth-rce` skill**：把“被投毒 ARTEX 登录 captcha 后门”的检测纳入 ARTEX 自身的安全基线；同时在全仓库做一次 `captcha`/`sh -c` 扫描，确认发行包未被污染。
2. **P0 摘取 FOFA collection 模型**：显式成员清单 + `task_scope kind='collection'` 比“按公司范围”更精确；但必须加“collection 变更审计/成员上限/授权确认”，避免批量放大。
3. **P1 摘取 LLM 错误策略**：按状态码/状态族配置 retry/failover/reject，精确规则优先，最多 32 条；对多 provider 池的稳定性直接有用。
4. **P1 摘取 IoT/MQTT skill**：如果 ARTEX 要做 IoT/车联网，这两篇方法论比自研协议栈更快；但不要把 skill 当扫描器。
5. **不要采用其“getshell 后渗透”宣传**：代码没有独立后渗透包，实际是主线工具 + skill；需要后渗透请参考 Pojun/Forang/ymh。
6. **安装脚本只作 Windows 参考**：winget 方案适合个人机，不适合服务器；服务器仍用 Docker/systemd，并补 Basic Auth/沙箱。

## 证据索引

- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:README.md#L5-L21` — ARTEX-God 定位与四项核心增强、install.bat 一键部署。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:skills/artex-auth-rce/SKILL.md#L1-L11` — 被投毒 ARTEX 的 `captcha` `sh -c` 后门描述与官方版本对照。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:skills/artex-auth-rce/SKILL.md#L41-L57` — 无害探针、nonce+id 判定、确认即停。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:server/collections.go#L8-L22` — collection 列表 API 与“显式成员清单”注释。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:db/collections.go#L1-L18` — collection 数据模型与 `task_scope kind='collection'`。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:server/sync_fofa.go#L23-L39` — FOFA 固定字段、5000 条上限、settings key、25s 超时。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:llmerrors/policy.go#L1-L30` — 按状态码/状态族配置 retry_same/failover/reject、hard_failure、32 条上限。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:server/auth.go#L48-L104` — JWT key 移出可浏览工作区、随机 32 字节、HS256 7 天、HMAC 校验。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:install.bat#L22-L79` — winget 安装 Go/Node、PATH 重开提示。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:skills/iot-protocols/SKILL.md#L1-L12` — IoT/OT 协议范围（CoAP/Modbus/BLE/Zigbee/UPnP/mDNS/AMQP）。
- `Xiao1an/ARTEX-God@f17b925882064f6f0f1ea46567ebc1ae30e5e215:skills/mqtt-iov/SKILL.md#L1-L12` — MQTT/车联网测试范围。
