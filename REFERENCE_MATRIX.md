# ARTEX 外部方案参考矩阵

核查日期：2026-11-03。保留 Go + PostgreSQL + Next.js；本阶段没有引入下列项目的运行时、生产依赖或新服务。

## 状态与固定版本

“已核查”仅表示阅读了项目/文档并确认参考方向，不代表完整源码审计或复现其成绩。“已采用”指下面明确指出的设计契约，不表示移植了第三方模块。“仅供参考”不得成为当前功能声明。

| 来源 | 固定源码快照 | 状态 | 解决的问题、现有重叠、采用方式 | 验证与维护成本 |
| --- | --- | --- | --- | --- |
| [Shannon](https://github.com/KeygraphHQ/shannon) | `b9744f6cecc5429333873b86a6762f1d70c54fc2` | 已核查；结果区分契约已采用 | 参考报告与结果组织；复用 ARTEX 已有 outcome API、报告及证据存储，不另建评估运行时。明确区分完成无发现、未完成、读取失败。结构化导出后续独立提交。 | `task-outcome.test.mjs` 与 9101–9111 mock 页面；成本低，DTO 与状态文案变动时同步测试。 |
| [Strix](https://github.com/usestrix/strix) | `6b7ae2ebe4d47037a927aade23265ff4e4f27e84` | 已核查；仅供参考 | API 契约输入、执行隔离、协作记录展示；重叠于现有 MCP、资产覆盖图、Agent 会话。后续按接口导入/覆盖可视化模块评估，不启动第二个平台。 | 后续 OpenAPI 固定样例、输入错误和覆盖映射测试；成本中高，涉及契约版本与工具适配，本阶段不实现。 |
| [PentestGPT](https://github.com/GreyDGL/PentestGPT) | `e8b1bb77d1ac00329675cec3b060aba971ec1ac8` | 已核查；仅供参考 | 阶段状态、会话和模型后端组织；复用 ARTEX 模型池与生命周期，不用历史基准成绩推导当前表现。 | 后续会话中断与模型失败回归；成本中，避免重复适配层。 |
| [LangGraph](https://github.com/langchain-ai/langgraph) / [持久化文档](https://docs.langchain.com/oss/python/langgraph/persistence) | `3c916d750575b22c464790e9774494d810ccd322` | 已核查；持久化状态为准的原则已采用 | checkpoint 与执行状态分离；现有 PostgreSQL 生命周期镜像作为截止时间唯一来源。此修复不是完整 checkpoint、outbox 或崩溃恢复机制。 | `TestTaskTransitionDeadlineUsesCommittedSnapshot`、PG 恢复测试；当前成本低，未来持久化受理需要独立设计。 |
| [Temporal Go SDK](https://github.com/temporalio/sdk-go) | `17e2e8eae4ccc30db9063e3f056d12b5eef68028` | 已核查；显式取消/受理语义已采用 | 借鉴编排与执行分离、显式重试/取消；复用 Engine、taskStateMu、任务级转换锁，不引入 Temporal 服务。 | 暂停先赢、收尾先赢、提交失败、删除交错、协调器继续等待；成本中，锁顺序与终态测试需持续维护。 |
| [OpenTelemetry Go](https://github.com/open-telemetry/opentelemetry-go) / [文档](https://opentelemetry.io/docs/languages/go/) | `4aafbd5466847ad42e0d837f36d34cd8186190aa` | 已核查；仅供参考 | 调用关联与耗时观测；现有调用账本与证据是事实来源，遥测不是证据存储。后续可选 exporter，失败不得阻塞任务。 | 后续 exporter 不可用与关联 ID 测试；成本中，版本升级与标签基数需要约束。 |
| [Promptfoo](https://github.com/promptfoo/promptfoo) / [测试用例文档](https://www.promptfoo.dev/docs/configuration/test-cases/) | `06778a39b27cb63345c23872d19503da012636cf` | 已核查；固定输入、断言、重复运行方法已采用 | 扩展既有 benchmark 目录，新建独立确定性工程 runner；不调用真实模型、不混入 L3 分数。 | 10 个 loopback HTTP 用例 + 生命周期 + UI 断言，20 次重复，逐证据 SHA256；成本低，无新增 Python 包。 |
| [CAI](https://github.com/aliasrobotics/cai) | `6dc79257777f5f1c9500b4d2319935d34a47412e` | 已核查；仅历史参考 | 仓库已归档、停止维护；不成为新核心依赖。 | 无移植，无运行依赖；若后续考虑其中模块，重新审查维护状态。 |
| [AntiFox](https://github.com/AntiFox-AI/antifox) | `070f798bf590667bc2a0a13c687dd87d8a4413bf` | 2026-11-16 源码对照；部分设计已实现于专题 PR | `db/knowledge.go`、`knowledge/{service,extract,chunk,embed}.go`、`server/knowledge.go` 与全局/任务 UI；采用文档管理和作用域设计，保留 ARTEX 内置 SQLite KB。自有文档使用现有 PostgreSQL、字面关键词检索和 Go 原生 DOCX 文本提取，纳入任务归档。未移植 pgvector、外部 Embedding 或 Python 解析器。后续 #99 接入现有智能体工具和检索历史；本地语义索引专题采用 OpenAI-compatible 本机 Embedding、PostgreSQL 派生向量与 Go 精确相似度，默认关闭、手工建立/重建索引，失败保留关键词检索；后续新增批量文件导入、增量索引（精确文本复用）、可选本机 Poppler PDF 文本抽取、智能体词项排序。 | AGPL-3.0 来源；独立实现，未复制源码。测试包含作用域隔离、CRUD、字面查询、上传与归档往返；整合 CI 待验收。 |

以上 SHA 是本次 `git ls-remote <repository> HEAD` 固定的源码快照；网页文档为核查日阅读版本，不声称网页内容与源码提交严格同版。项目声明与 ARTEX 实测分开记录。

## 后续参考准入模板

每次扩展单独提交以下记录，不允许整仓覆盖：

1. 来源 URL、不可变 commit/tag、具体模块路径及必要的署名/许可证文件。
2. 当前缺陷或覆盖缺口、与模型池/MCP/资产图/结果卡片/benchmark 的重叠。
3. 采用方式：设计参考、适配器、独立模块移植，或暂不采用。
4. 固定输入、输出契约、失败语义、重复/取消/大输出测试。
5. 依赖与基础设施增量、升级责任、回退方法、可验证的维护成本。
6. 在相同 source/case version 下比较工程结果；真实模型评测另表记录。

下一批候选：OpenAPI 输入、结构化报告导出、可选观测。它们均不在本批生产执行流程中。

## AntiFox 平台与运行时差异（2026-11-16）

对照固定 AntiFox `070f798bf590667bc2a0a13c687dd87d8a4413bf` 的 `server/auth.go`、`db/audit.go`、`server/audit.go`、`server/update.go`、`selfupdate/selfupdate.go` 与 ARTEX 现有 `server/auth.go`、`server/assembly.go`、`server/engine.go`、`agent/cancelcause.go`、Windows 安装器及 release workflow：

- **更新**：AntiFox 的二进制 staging/smoke/回滚依赖外部 supervisor。ARTEX 已有 Docker/源码 update.sh、Windows Setup 升级烟测和独立桌面进程；本批仅采用明确版本比较、平台资产匹配与发布页入口，不移植退出码 75 或在线替换 EXE。运行中应用不自动退出，不自动下载/执行文件。
- **身份**：AntiFox 多用户 RBAC、token_version、滑动续期与角色权限映射与 ARTEX 单管理员及专用 Purge/隐私桥凭证不同；不在未授权情况下改变既有认证行为，完整 RBAC 另行评估。
- **审计**：AntiFox 持久化登录/平台操作日志与 ARTEX 现有任务 guard 审计、模型出站审计、工具使用账本不同。暂不重复记录请求正文/密钥或扩大日志范围。
- **运行时**：AntiFox 的 `engine/harness/streaming.go` 和 `server/engine.go` 属于另一套 harness/runtime；ARTEX 当前使用 Norma、任务级取消原因、模型预算及 lifecycle 回归测试。不整仓替换，后续按流式事件和取消/恢复契约逐项对照。


## BaaRai/ARTEX 执行器权限边界对照（2026-11-27）

来源：[BaaRai/ARTEX PR #510](https://github.com/BaaRai/ARTEX/pull/510)，固定上游实现提交 `b6748f8ec08ec61c80b6c251491d8da76c83c315`。

- 上游为 Linux 执行 shim 增加 fail-closed 身份切换与 `PR_SET_NO_NEW_PRIVS`，并用 `runtime.LockOSThread` 保证设置线程标志的线程继续执行 `exec`。
- 本 fork 的 opt-in `docker-compose.runner.yml` 和 `docker-compose.mode-b.yml` 已在 broker、executor 与 egress 边界采用容器级 `no-new-privileges:true`、`cap_drop: ALL` 和只读根文件系统；executor 仅挂载任务/会话目录，不获得 PostgreSQL、JWT 或模型密钥。
- 这不是逐任务 UID/GID 降权的等价实现：容器内执行器目前仍使用镜像默认用户。PR #510 的每线程 shim 机制不直接移植，因为当前 fork 使用独立 toolrunner 容器与 Norma 工具管理器，执行边界不同。
- 本次通过 Compose 静态回归测试锁定上述现有控制，防止后续配置误删。默认非隔离 Compose/native 部署不因此自动获得相同隔离级别；部署文档应明确 opt-in runner 的边界。

状态：已核查；容器级控制已采用；逐任务身份降权保留为独立设计缺口。

## CVE 情报开放数据格式（2026-12-16）

来源为 [NVD API 2.0](https://nvd.nist.gov/developers/vulnerabilities)、[CISA Known Exploited Vulnerabilities](https://www.cisa.gov/known-exploited-vulnerabilities-catalog)、[FIRST EPSS](https://www.first.org/epss/) 与 [OSV](https://osv.dev/docs/)。本次仅实现这些公开数据格式的本地文件导入与适用性匹配，不复制其源码，不捆绑任何真实快照或数据文件；各数据集的许可、署名与再分发条件以其发布方为准，导入文件由部署方自行取得并负责合规。格式解析采用独立实现，新增依赖仅为仓库已有 SQLite 驱动。

- **采用方式**：`kbclient` SQLite 新增 KEV/EPSS/OSV 规范化表与 `cve_intel_sources` 来源元数据（checksum、游标、更新时间、计数）；KEV/EPSS 用单事务整表替换，OSV 按 ecosystem 源替换，NVD 本地导入复用 upsert/FTS。解析失败回滚旧数据。
- **输出契约**：`cve_match`/`POST /api/cve/match` 只给 `candidate`、`not_affected`、`unknown` 三类情报结论；无安装版本为 `unknown`（仅 KEV 或 OSV 命中可给 `candidate`），仅在所有受影响范围可比较且排除安装版本时给 `not_affected`；不写 finding、不改变验证/证据状态，不把情报命中当作漏洞确认。
- **验证与成本**：合成 NVD/KEV/EPSS/OSV 临时 SQLite 测试覆盖导入、幂等替换、失败回滚、版本边界、未知生态保守结果、工具只读与路由鉴权；CVE 页面只读渲染 `/api/cve/status` 的 `feeds/intel`（数量、异常、过期、日期与 checksum）；无新外部服务/在线拉取，维护成本主要是各数据格式演进时的解析与版本比较测试。

## MITRE CAPEC 内嵌分类表（2026-12-16）

来源：[MITRE CAPEC STIX 2.1](https://raw.githubusercontent.com/mitre/cti/master/capec/2.1/stix-capec.json)，检索日期 2026-12-16，原始文件 SHA-256 `ee6244f48259c1963d0507535e1843d67ba08fe58b4dfe351c1b74f9e376fa69`。仅采用 STIX 中 `attack-pattern` 且带 `source_name=capec`、非 revoked/废弃的攻击模式，共 558 条；描述截断至 400 字符，保留编号、名称、域、状态与官方 URL。许可依据 [MITRE CAPEC Terms of Use](https://capec.mitre.org/about/termsofuse.html)，条款副本在 `knowledge/licenses/CAPEC-TERMS.html`，署名在 `knowledge/NOTICE`，来源清单 `knowledge/data/sources.json` 记录摘要/日期/条数。该表随二进制内嵌供 `knowledge_lookup(source=capec)` 只读引用，不参与目标访问或自动确认 finding；重建脚本为 `scripts/knowledge/build.py`。


## BaaRai/ARTEX 模型连接测试安全对照（2026-11-27）

来源：[BaaRai/ARTEX PR #526](https://github.com/BaaRai/ARTEX/commit/1f558d8681be3f55cfcd2e296e21af2fcfbe570a)。

连接测试必须是纯文本探测：显式传空工具列表、禁用 SDK 后台任务工具，并拒绝模型返回工具调用或 tool_use/tool_calls 结束原因（即使同时带有文本）。本 fork 采用该约束，并用流式/非流式假服务回归测试覆盖。该路径不得执行文件、Shell、后台任务或任何外部工具。


## Planner empty-context guard (2026-11-27)

- Planner rounds now resolve the task goal from the explicit argument, persisted root goal, or first non-empty goal node, in that order.
- A nil exploration store or a task with no usable goal context is rejected before compaction or model invocation and emits an error activity; database read errors propagate.
- The graph overview omits blank goal nodes and empty root fields so the planner cannot mistake placeholder data for a real objective.
- Regression tests cover nil stores, empty roots, blank goal nodes, and trimmed non-empty goal fallback.

## 深度索引（2026-12-11）

完整目录见 [docs/reference/INDEX.md](docs/reference/INDEX.md)，横向分析见 [docs/reference/LANDSCAPE.md](docs/reference/LANDSCAPE.md)，项目证据与分支清单分别在 `docs/reference/projects/` 与 `docs/reference/branches/`。本批入册 80 个项目/快照、2698 条分支记录；Tier S/A 共 38 个项目有深档，每个深档带 `repo@sha:path#Lx-Ly` 证据。

以下只记录**已核查、值得进入下一轮设计评估**的项目；状态“仅参考/待决策”表示尚未移植，也不表示本批修改了运行时。固定 SHA 以 2026-12-11 抓取为准，完整 SHA 见 `docs/reference/data/sources.lock.json`。

| 来源 | 固定快照（短 SHA） | 索引结论 | 与 ARTEX 的对接点 |
|---|---|---|---|
| [Decepticon](https://github.com/BitterSecurity/Decepticon) | `f5321cc2c64e` | 已核查；仅参考 | 104 个分支中的 bounty-hunter/blue-cell/quantum 系列可对照 `agent/`、`intercept/` |
| [AntiFox](https://github.com/AntiFox-AI/antifox) | `deef065c4bff` | 已核查；部分设计已实现于专题 PR | 证据驱动报告、复现与流量绑定对照 `report/`、`db/finding_traffic.go` |
| [Parrier](https://github.com/ichioda/parrier) | `2f6edecca637` | 已核查；仅参考（PolyForm-NC） | proof-first 与 Android/Frida 对照 `agent/`、`tools/`、`skills/` |
| [PentAGI](https://github.com/vxcontrol/pentagi) | `bfe9bf15a574` | 已核查；仅参考 | pgvector 三臂记忆与执行监控对照 `knowledgeindex/`、`agent/` |
| [Pojun](https://github.com/chu0119/Pojun) | `4add13058ee8` | 已核查；待决策 | 原生 C2/Payload Lab/峰谷调度对照 `c2/`、`server/engine.go` |
| [ScopeWeaver](https://github.com/cskwork/scopeweaver) | `a4815b69f5cc` | 已核查；仅参考 | 8 个外部 Agent 适配器（读默认/写显式）与六语言本地化对照 `agent/`、`web/src/i18n/`；注意其 RoE scope 已从 guard 移除 |
| [RuoJi6/ARTEX](https://github.com/RuoJi6/ARTEX) | `c55619579183` | 已核查；待决策 | 对外 MCP 服务端作用域令牌/来源白名单、sandbox/gateway 分层对照 `mcpx/`、`sandbox/` |
| [Strix](https://github.com/usestrix/strix) | `a760d50dcefd` | 已核查；仅参考 | 动作审批判据与子 Agent 模型选择对照 `intercept/`、`llmpool/` |
| [Shannon](https://github.com/KeygraphHQ/shannon) | `ccd96a286f63` | 已核查；仅参考（AGPL） | 白盒源码分析到利用验证对照 `agent/`、`skills/` |
| [Cairn](https://github.com/oritera/Cairn) | `8e7e0ea67552` | 已核查；仅参考（AGPL） | Fact/Intent/Hint 状态空间搜索对照 `db/exploration.go` |
| [RedAmon](https://github.com/samugit83/redamon) | `a9476576fb2d` | 已核查；仅参考 | RoE 强制、append-only 审计与攻击面图对照 `guard/`、`db/audit` |
| [Xalgorix](https://github.com/xalgorix/xalgorix) | `b6ac72baa39e` | 已核查；仅参考 | 22 阶段方法论与独立 verifier 对照 `agent/`、`report/` |
| [RAPTOR](https://github.com/gadievron/raptor) | `31669dbac50e` | 已核查；仅参考 | 静态/二进制分析到 PoC 对照 `skills/`、`tools/` |
| [cyber-harness](https://github.com/chainreactors/cyber-harness) | `9b0d42a64c66` | 已核查；仅参考（AGPL） | 一切皆 extension 的 harness 抽象对照 `agent/toolcatalog.go`、`mcpx/` |
| [Cybermes](https://github.com/Zyrexnn/Cybermes) | `657b5b27947c` | 已核查；仅参考 | 200+ 技能手册、secret_scan、Go 工具链对照 `skills/`、`tools/` |

边界：本批只建立索引与证据，不复制第三方源码、不增加运行时依赖、不改认证契约；AGPL/GPL 项目仅作阅读与设计参考。后续若要移植，必须另开变更，满足“固定输入/输出契约、失败语义、重复/取消/大输出测试、依赖增量、回退方案”的准入模板。
