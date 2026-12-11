---
id: antifox
name: "AntiFox"
tier: A
repo: "https://github.com/AntiFox-AI/antifox"
pinned_sha: "deef065c4bff34c564e560ab3a7553316e91a5ab"
license: "AGPL-3.0"
status: ok
family: [pentest-platform, evidence-driven, reporting, rbac]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 2
  ad: 2
  cloud: 2
  mobile: 1
  c2: 1
  post_exploit: 2
  evidence: 3
  reporting: 3
  knowledge: 2
  sandbox: 2
  ui: 3
  benchmark: 1
  mcp: 2
  skills: 2
confidence: code_verified
---

# AntiFox — 证据驱动的 AI 自主渗透平台

## 结论摘要

AntiFox 是 ARTEX v0.1.1 的二次开发分支（作者自述），用 Go 单体后端 + `go:embed` 内嵌 Next.js 前端 + PostgreSQL 打包成一个可交付产品。它最大的差异化不在「发现能力」，而在**交付链路**：agent 执行利用的同时把每一步的请求/响应/预期/结论结构化入库，发现页按利用链分步展示，每一步自动关联 MITM 录制的真实流量包，最后用 python-docx 渲染成交付级 `.docx`（封面/目录/页码/每漏洞属性表），支持简/繁/英三语整份输出。

工程上值得 ARTEX 直接吸收的是四块：

1. **双图 + 事件驱动**：全局资产图（跨任务真值库）+ 每任务探索图（目标/意图/事实/漏洞的推进血缘），两图靠 anchor 互连；图一变就唤醒 planner 派意图，worker 领意图执行并写回。
2. **证据即报文**：`finding_evidence`（截图，按 exploration node 归集）+ `finding_traffic`（漏洞↔流量 exchange 关联，PG 存关联、SQLite 存报文），把「证据」从截图升级为可回放的原始 HTTP。
3. **RBAC 做到资源级**：4 个系统角色 + 36 条 `module:action` 权限 + `all/assigned/own` 数据范围 + 登录/操作审计，路由级强制拦截。
4. **双层 pgvector RAG**：全局库 + 任务库，pgvector 缺失时自动降级为 ILIKE 关键词检索——这种「可选依赖、优雅降级」的写法很适合 ARTEX 借鉴。

短板：单进程 Go 单体，sandbox 依赖容器内 bash 工具而非强隔离沙箱；无 C2、无 AD 专用图、无基准测试成绩；MCP 只是客户端，不能作为 server 被外部编排。

## 架构与执行流

README 给出的分层：

```
Next.js（静态导出，go:embed 进二进制）
   │  REST /api · JWT · SSE
server（Go net/http）
   │
engine（事件驱动调度）
   ├── planner  唯一意图产出者
   ├── worker ×N 执行意图、写回 FACTS
   └── mainagent 人机接口（对话/干预）
   │
PostgreSQL：资产图（全局） + 探索图（每任务） + 发现/证据/流量关联/RBAC/知识库
   └── MITM 流量（SQLite 索引 + 文件树）、报告（python-docx）、资产补全、知识库 RAG
```

一次任务的推进：`planner` 读探索路线 + 资产 → 判断目标是否达成 → 向前沿写 0..N 个 intent；`worker` 认领**一个** intent，用真实工具（Bash 走录制代理的 Kali 工具链）完成，把发现的 FACTS 写回图，然后停止；图变化触发下一轮 planner。worker 不产生新方向，planner 不执行——职责被切得很干净。

## Agent 角色与编排

- **Planner**（`agent/planner.go`）：事件驱动 LLM 规划器，图变化（去抖）后读探索路线、查资产、判断任务目标是否满足，向前沿写 intent，是唯一意图生成者。它持有 per-task 的 todo scratchpad，让多步利用链跨唤醒存活。
- **Worker**（`agent/worker.go`）：认领一个 intent，用真实工具完成，把 FACTS 写回图后停止；多个 worker 以 goroutine 并发。
- **MainAgent**（`agent/mainagent.go`）：人机接口，接收操作员对话/引导，不直接产意图。
- **Engine**：`engine/` 下 agentcore、harness（事件/查询/流式）、hook、llm（anthropic/openai/openai_responses/sse/ratelimit/retry）、memory、permission、plan、skill、tool（bash/files/ls/multiedit/pty/monitor/ask）。
- **扩展**：`agent/assembly.go` 做角色装配；`agent/toolcatalog.go`、`promptcatalog.go` 维护工具/提示词目录；`server/orchestration.go` 管任务编排与超时。

与 ARTEX 的关系：这套 planner/worker/mainagent 三分就是 ARTEX 的原生编排，AntiFox 在其上补了「证据落库 + 报告 + RBAC + 知识库」。

## 工具/MCP/技能

- **工具**：`engine/tool/` 提供 bash（PTY）、files、ls、multiedit、monitor、ask 等基础工具；`server/platform_tools.go`、`server/customtool.go` 暴露平台级与自定义工具（`command`/`script`/`shell` 三类被视为「等价宿主机命令执行」，仅 admin 可用）。
- **MCP**：`engine/mcp/mcp.go` + `engine/mcp/stdio.go` + `mcphttp/client.go`，支持 stdio 与 HTTP 两种传输；`mcp_servers`、`mcp_tools_cache`、`mcp_stats` 三张表做服务注册、工具缓存与调用统计；`server/mcpdiscover.go` 负责发现。
- **技能**：`skills/` 下 61 个文件、26 个技能包（api-recon、api-security-testing、business-logic-testing、cloud-security-audit、command-injection-testing、container-security-testing、csrf-testing、deserialization-testing、file-upload-testing、idor-testing、incident-response、ldap-injection-testing、mobile-app-security-testing、network-penetration-testing、playwright-cli、report-generation 等），带 `reference.md` 与 `scripts/` 可执行辅助脚本；`server/skills_embed.go` 把技能内嵌进二进制。
- **自定义工具与可见性**：`tools`、`agent_visibility`、`agent_skill_visibility` 三表控制「哪个 agent 能看到哪个工具/技能」。

## 记忆与知识

- **双层知识库**：`knowledge_docs`（`scope=global|task`）+ `knowledge_chunks`（pgvector 向量块），写入时 chunk（700 字符、80 overlap）→ embed（batch 16）→ 存库；检索时若 `SemanticReady()` 为真走向量检索，否则退化为文档级 ILIKE。
- **降级设计**：`ensureKnowledgeVectorSchema` 尽力创建 pgvector 表；扩展不存在时整个系统照常跑，只是没有语义检索。
- **对话记忆**：`conversations`/`conversation_activities` + `engine/memory`（含 `relevant.go` 做相关性筛选）+ `engine/compaction`（summarizer）做上下文压缩。
- **任务上下文**：`task_project_docs` 保存任务级项目文档草稿；`db/project_docs.go` 管理。

## 证据/流量/报告

- **执行即落库**：`finding_evidence` 以 exploration node id 为规范键（与 `finding_enrichment` 对齐），文件本体落 `dataDir/report_assets/evidence/<node_id>/`，表里只存 filename/caption/step_index/sort_order。
- **流量关联**：`finding_traffic(node_id, exchange_id, source)` 幂等关联，`source=auto` 由引擎挖洞时写、`manual` 由流量页手动关联；报文元数据在 `traffic` 包的 SQLite 索引 + 文件树（`exchanges` 表）。
- **MITM 录制**：`traffic/traffic.go` 内嵌 `go-mitmproxy`，addon 把每个目标 HTTP 交换写入人类可浏览的目录树，旁路 SQLite 做分页查询；注释明确「完整捕获、明文、不脱敏、仅目标 HTTP」。
- **报告**：`report/build.go` 组装确定性骨架 + AI 叙述的 `reportDoc` JSON，交给 `report/pybuilder/report_builder.py` 用 python-docx 渲染 `.docx`；`report/docx.go`、`md.go` 提供 docx/markdown 两条出口；`report/defaults.go`、`reporti18n.go` 管模板与三语；`report/build.go` 还会把平台自身的临时路径（`.../antifox-data/...`、`/var/folders/...`）脱敏成文件名，避免交付物泄漏内部路径。
- **富化**：`finding_enrichment`（CVSS、影响、修复、结构化复现）+ `enrich/enrich.go` 做 AI 富化与批量富化。

## 沙箱/权限/安全

- **安全边界层**：`guard/guard.go` 在 PreToolUse 钩子上做副作用门控（破坏性/外带命令拦截）、审计日志、Observer/G5 失败归因；`intercept/` 提供用户可配置的拦截规则与待审批队列（`intercept_rules`/`intercept_pending`）。注释直言「RoE 授权范围机制已被移除，后续可能加回」——这是与 ARTEX 上游的差异点。
- **RBAC**：`db/rbac.go` 定义 admin/operator/auditor/viewer 四角色与 36 条权限；`server/rbac_enforce.go` 做路由→权限映射拦截，未映射路由放行（避免误伤）、admin 永不被拦、开关 `rbac.enforce` 默认 true；`isAdmin` 对「能执行宿主机命令」的工具类型（stdio MCP、command/script/shell 自定义工具）额外收紧，fail-closed。
- **认证**：JWT + 登录限流（`server/loginlimiter.go`）+ 会话；`rbac_users` 密码哈希；`audit_logs` 记录 actor/category/action。
- **多租户/范围**：`companies` + `company_scope`（domain/ip/cidr，GIST 索引）+ `company_scope.go` 做任务范围校验。
- **执行环境**：Docker 镜像内跑 Kali 工具 + python-docx；无独立沙箱守护进程，隔离强度弱于 Decepticon/PentAGI。

## UI/API/部署

- **UI**：Next.js 静态导出后 `go:embed` 进二进制，页面含仪表盘、任务、发现（分步利用链 + 流量包查看器，语法高亮/正文检索/命中计数）、资产、流量、报告、知识库、系统配置；首次访问 `/setup` 设管理员密码；全站简/繁/英。
- **API**：Go `net/http` REST（`/api`）+ JWT + SSE 推送；`server/server.go` 注册路由，`server/dto.go` 定义传输对象。
- **部署**：三种方式——Docker Compose（`ghcr.io/antifox-ai/antifox` + PostgreSQL，8787 端口）、预编译二进制（Linux amd64/arm64、macOS amd64/arm64、Windows amd64）、源码构建（`CGO_ENABLED=0 go build -tags embedui`）。
- **升级**：系统配置页从 GitHub Release 检查更新，SHA256 校验、原子换装、失败回滚；systemd 用 `RestartForceExitStatus=75` 配合重启。
- **依赖**：PostgreSQL 必需；LLM 需 Anthropic 或 OpenAI key（也可在 UI 配置）；docx 需 python3 + python-docx（镜像内置）。

## 重要分支

该仓库是单主线演进（`main`），无长期实验分支；版本节奏由 `CHANGELOG.md` 记录，pinned sha 对应 v2.1.0（2026-11-23）。相对 ARTEX 上游的「分支」应理解为**产品分叉**而非 git 分支：

| 分叉点 | AntiFox 的做法 | 对 ARTEX 的意义 |
| --- | --- | --- |
| 交付层 | 证据就地落库 + 分步利用链 + 流量关联 + docx | ARTEX 可直接借鉴的增量 |
| 权限层 | 资源级 RBAC + 审计 | ARTEX 上游只有单用户/简单鉴权 |
| 知识层 | 双层 pgvector RAG + 降级 | 比 ARTEX 的 kb/ 更产品化 |
| 安全层 | 移除 RoE 范围机制，保留 guard 拦截 | 是退步，不建议跟进 |

## ARTEX 映射表

| ARTEX 模块 | AntiFox 对应 | 差异 | 建议 |
| --- | --- | --- | --- |
| `agent/planner.go` / `agent/worker.go` / `agent/mainagent.go` | 同名三件套（`agent/planner.go`、`worker.go`、`mainagent.go`） | 基本同源，AntiFox 增加证据落库钩子 | ARTEX 可在 worker 写回处加 `finding_evidence`/`finding_traffic` 两张表 |
| `db/exploration.go` + `db/assets.go` | 同名（双图 + anchor） | AntiFox 增 `exploration_anchors` 与前端分步视图 | 直接对照 schema 迁移 |
| `traffic/`（go-mitmproxy） | 同源，增加 `finding_traffic` 关联 | AntiFox 把「报文」变成「漏洞证据」 | 优先采用关联表设计 |
| `report/` | docx 渲染 + 三语 + 组织级模板 | AntiFox 明显更强 | 可直接移植 `pybuilder/report_builder.py` 与模板 |
| `guard/` + `intercept/` | 同源；但移除 RoE | AntiFox 在授权范围上更弱 | 保留 ARTEX 的 RoE，不要跟随移除 |
| `knowledge/` + `kb/` | 双层 pgvector + 降级 | AntiFox 更完整 | 采用 chunk(700/80)+batch16 参数与 `SemanticReady` 降级范式 |
| 无 | `db/rbac.go` + `server/rbac_enforce.go` | AntiFox 独有 | 新增 RBAC 表与路由拦截中间件 |
| `mcphttp/` | `engine/mcp` + `mcphttp` + 三张 MCP 表 | AntiFox 多了工具缓存与统计 | 增加 `mcp_tools_cache`/`mcp_stats` |

## 采用建议

1. **先抄证据链，不抄 UI**：`finding_evidence` + `finding_traffic` + `traffic` 的 exchange 索引是最小可行增量；前端分步视图可以后做。
2. **抄 pgvector 降级范式**：`ensureKnowledgeVectorSchema` best-effort + `SemanticReady()` 判定 + ILIKE 兜底。ARTEX 若引入 pgvector，必须保证「没有扩展也能跑」。
3. **抄 RBAC 的「未映射放行 + admin 永不拦 + 高危工具额外收紧」**：这是很务实的渐进式权限落地方式，比一次性全量鉴权更不容易把产品打挂。
4. **别抄它的 RoE 移除**：`guard/guard.go` 注释承认授权范围机制被删；ARTEX 的 `company_scope` 式范围校验应保留并与 RBAC 合并。
5. **报告层可以直接复用**：python-docx + 骨架 JSON 的方案比纯 Markdown 更接近客户交付，且 `redactInternalPaths` 的脱敏思路值得照搬。

## 证据索引

1. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:README.md#L24-L30` — 双图架构与「证据驱动交付」定位。
2. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:README.md#L109-L126` — 源自 ARTEX v0.1.1、相对上游的六项增强（含 RBAC 与双层 pgvector）。
3. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:README.md#L128-L131` — Go 单体 + Next.js 内嵌 + PostgreSQL 的架构描述。
4. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:db/knowledge.go#L3-L6` — 双层 RAG、pgvector 尽力创建、缺失时降级 ILIKE。
5. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:knowledge/service.go#L18-L35` — chunk 700/overlap 80/batch 16 与 `SemanticReady` 判定。
6. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:db/rbac.go#L14-L63` — 四系统角色、三种数据范围、36 条权限目录。
7. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:server/rbac_enforce.go#L10-L38` — 路由→权限拦截策略、admin 白名单、宿主机命令类工具额外收紧。
8. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:traffic/traffic.go#L1-L5` — 内嵌 go-mitmproxy、文件树 + SQLite 索引、明文不脱敏。
9. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:db/finding_traffic.go#L8-L30` — 漏洞↔流量关联表与幂等写入（auto/manual）。
10. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:db/finding_evidence.go#L9-L32` — 证据截图以 exploration node 为规范键、文件落盘+元数据入库。
11. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:agent/planner.go#L19-L22` — planner 是唯一意图产出者、事件驱动去抖。
12. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:agent/worker.go#L20-L24` — worker 认领单意图、写回 FACTS、不产生新方向。
13. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:guard/guard.go#L1-L5` — 安全边界层与「RoE 范围机制已移除」的自述。
14. `AntiFox-AI/antifox@deef065c4bff34c564e560ab3a7553316e91a5ab:report/build.go#L1-L38` — 确定性骨架 + AI 叙述 → docx，内部路径脱敏。
