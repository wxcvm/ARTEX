# ARTEX 外部项目/分支全景（2026-12-11）

本文件是 [`INDEX.md`](INDEX.md) 的横向分析层：先给家族地图，再给与 ARTEX 的对接点、优先级与不宜吸收项。项目级证据在 `projects/`，分支清单在 `branches/`，机器数据在 `data/index.json`。

## 1. 规模

- 入册项目 **80** 个（Tier S 14 / Tier A 24 / Tier B 42），其中 78 个取到远端固定 SHA，2 个为本地发行包快照，1 个仓库不可达（CyberStrikeAI：`AIPentest/CyberStrikeAI` 已 404）。
- 分支记录 **2698** 条；27 个项目分支数超过 10。`xalgorix`、`apex`、`strix` 的分支数按 500 上限截断，表中已标 `branch_limit_reached`。
- 语言以 Python、TypeScript、Go 为主；许可证分布以 AGPL-3.0、MIT、Apache-2.0 为主。AGPL 项目只做阅读与摘要，不把代码复制进 ARTEX。

## 2. 五大家族

| 家族 | 代表项目 | 共同模式 | 对 ARTEX 的价值 |
|---|---|---|---|
| 网络杀伤链 | PentAGI、RedAmon、Xalgorix、Pentest-Swarm-AI、LuaN1aoAgent、AIRecon、redcell、PentestCode、cain-agent、DarkMoon | 侦察→漏洞利用→后渗透全流程，Kali/Docker 沙箱，工具链密集 | 工具目录、沙箱、阶段编排、报告 |
| Web 应用与 API | Strix、Shannon、Parrier、T3MP3ST、Apex、deadend-cli、PentesterFlow | 黑盒/白盒、PoC 验证、证据先行、报告交付 | 证据门、复现、报告、移动端 |
| C2 集成 | Sage、Echidna、virga、Pojun、FORANG | LLM 作为 C2 操作员或植入体内嵌模型 | ARTEX 已有 c2/session/tunnel，可对照其会话/任务模型 |
| Harness | Decepticon、RAPTOR、CyberStrike、cyber-harness、Nebula、Cybermes、Cairn | 包装通用编码 Agent，用技能/提示词/工具注册扩展 | 提示词组织、技能目录、工具桥、审批 |
| 研究原型 | Incalmo、hackingBuddyGPT、VulnBot、HackSynth、AutoPT、Ares | 小内核、明确论文问题、可复现实验 | 评测方法、状态机、失败语义 |

另有一类需要单列：**ARTEX 家族**。artex.sh 在 2026-12-10 追踪到 872 个镜像/副本，其中 57 个是有实质提交的跟踪副本；本索引收录其中 20 余个有代表性的。它们不是“另一个产品”，而是同一套代码的不同演化路线，最适合按文件/分支做差分吸收。

## 3. 共同模式与 ARTEX 现状

| 模式 | 外部代表 | ARTEX 现有对应 | 判断 |
|---|---|---|---|
| Planner/Worker + 事实图 | Decepticon、Cairn、PentAGI、AntiFox | `agent/planner.go`、`agent/worker.go`、`db/exploration.go` | ARTEX 已成熟；重点看 intent 语义、分支路由与失败恢复 |
| 证据先行 / PoC 门 | Strix、Shannon、Parrier、Xalgorix | `evidence/`、`traffic/`、`db/finding_traffic*` | ARTEX 有流量证据；需要对照“无 PoC 不报告”的判据与 UI |
| 长期记忆 / RAG | PentAGI pgvector 三臂、AntiFox pgvector、Cairn 事实图 | `knowledge/`、`kb/`、`knowledgeindex/` | ARTEX 有文档检索，缺少跨任务经验记忆的可验证模型 |
| 技能/提示词包 | Decepticon、Parrier、Cybermes、RAPTOR、PentesterFlow | `skills/`、`knowledge/prompts/` | 可吸收目录结构与触发规则，不照搬文案 |
| 沙箱与执行隔离 | PentAGI Docker、Parrier disposable containers、Strix sandbox | `sandbox/`、`egress/`、`toolrunner/` | ARTEX 有容器边界；需对照每任务 UID/网络出口与回收 |
| 审批 / 人类介入 | Parrier、Strix、PentesterFlow、RedAmon | `intercept/`、`guard/`、`sidequestion/` | ARTEX 领先；可吸收审批 UI 与风险分类 |
| C2 / 后渗透 | Pojun、FORANG、Sage、virga | `c2/`、`session/`、`tunnel/`、`stage/` | ARTEX 已有内网子系统；重点对照 Pojun 的原生 C2 与证据留痕 |
| 报告与交付 | AntiFox、Shannon、redcell、PentesterFlow | `report/`、`db/report_store.go` | AntiFox 的 DOCX/复现链已部分吸收；仍需对照模板与证据绑定 |
| 多租户 / 权限 | AntiFox、RedAmon、CyberStrike | `server/` 单管理员 + 桥凭证 | 属于产品定位差异，不因索引而改认证契约 |

## 4. 最值得先读的 15 个点

| # | 来源 | 机制 | ARTEX 对接点 | 建议 |
|---|---|---|---|---|
| 1 | Decepticon | 104 个分支中的 bounty-hunter / blue-cell / quantum 系列 | `agent/`、`intercept/`、`server/` | `design_ref`，先读分支差异 |
| 2 | AntiFox | 复现就地落库、发现页利用链、每步关联流量包 | `report/`、`db/finding_*`、`web/` | `adapter`（已有部分实现，做差距核对） |
| 3 | Parrier | proof-first、Android/Frida、proxy pool、可丢弃容器 | `agent/worker.go`、`tools/`、`sandbox/` | `port_candidate`（移动端独立模块） |
| 4 | PentAGI | pgvector 三臂记忆、Graphiti、执行监控/顾问/反思者 | `knowledgeindex/`、`agent/`、`llmpool/` | `design_ref` |
| 5 | Pojun | 原生 C2、Payload Lab、批量任务/配额、峰谷调度 | `c2/`、`session/`、`server/` | `port_candidate`（按分支拆分） |
| 6 | ScopeWeaver | 六语言本地化、上游对齐、发布说明 | `web/src/i18n/`、`server/` | `adapter`（本地化工程） |
| 7 | Strix | 子 Agent 模型选择、动作审批判据、扫描配置统一 | `agent/`、`intercept/`、`server/` | `design_ref` |
| 8 | Shannon | 源码/白盒分析到可复现利用 | `agent/`、`evidence/`、`report/` | `design_ref` |
| 9 | Cairn | 无角色、无固定流程的 fact/intent/hint 状态空间搜索 | `db/exploration.go`、`agent/planner.go` | `design_ref` |
| 10 | RedAmon | 攻击面图、RoE 强制、append-only 审计 | `db/assets.go`、`guard/`、`db/audit` | `design_ref` |
| 11 | Xalgorix | 22 阶段方法论 + 独立 verifier 复打 | `agent/`、`guard/`、`scripts/benchmark/` | `adapter` |
| 12 | RAPTOR | Claude Code 封装、静态/二进制分析到 PoC/补丁 | `skills/`、`tools/` | `design_ref` |
| 13 | cyber-harness | 一切皆 extension 的 harness 抽象 | `agent/toolcatalog.go`、`mcpx/` | `design_ref` |
| 14 | Cybermes | 200+ 技能手册 + Go 工具链 + secret_scan | `skills/`、`tools/`、`kbclient/` | `adapter` |
| 15 | T3MP3ST | 复用本机编码 Agent 的多 Agent 框架 | `agent/`、`skills/` | `design_ref` |

## 5. 不建议吸收

- **默认无认证的通用 Agent/控制台**（Agent Zero、HexStrike 的部分部署）只是攻击面样本，不采用其认证模型。
- **纯镜像 / 空 Fork / 已归档项目**（CAI、Cyber-Zero、872 个 ARTEX 镜像中的大部分）保留目录价值，不做深档。
- **含恶意代码或后门的 ARTEX 二开副本**不进入采用候选；见 `projects/` 中的 `security_flags` 与 `validation-report.json`。
- **任何 AGPL/GPL 代码**不做源码复制；只保留设计摘要与 `repo@sha:path` 证据。

## 6. 深档补充结论（按机制）

- **Strix**：`create_vulnerability_report` 强制字段 + `http_exchange_ids` 校验；`counterevidence` 三态（confirmed / ruled_out / open_proof_gap）与 coverage ledger 适合对照 ARTEX 的 finding evidence 与 adversarial gate。
- **Shannon**：Temporal 驱动的固定 agent 流水线；`status: exploited` + Proof Level 3+ 才进报告，canonical report + SHA-256 manifest 是“报告不可抵赖”的直接参考。
- **Cairn**：Fact / Intent / Hint 黑板 DAG，Dispatcher 是唯一协议写入者；Intent 有 claim/heartbeat/conclude 三态，可直接映射 ARTEX 的 `yields: intent→fact`。
- **RedAmon**：Neo4j 攻击面图 + 每用户 Kali MCP 沙箱；ROE 三门（工具类别/阶段/预算）与 run credential + 进程回收是 ARTEX 内网子系统最值得对照的安全工程。
- **Xalgorix**：22 阶段 + hypothesis/evidence ledger（queued/testing/proven/rejected/blocked/exhausted）+ 独立 Verifier（只读、8 turns、3 分钟），验证结论三标签最接近 ARTEX 的 retester/adversarial gate。
- **CyberStrike**：Confirmation Protocol 三关 `baseline → exploit → diff`；报告强制 `evidence_request_ids` 并从真实 traffic 生成 curl/raw HTTP，适合对照 ARTEX 的 finding evidence 绑定。

### ARTEX 家族深档要点

- **Pojun v0.4.133**：968 个提交，保留 ARTEX 双图/planner-worker，新增原生 C2 注册审批、Payload Lab（只生成不执行）、hostd 安装源白名单；是 C2/后渗透分支的首选对照。
- **ScopeWeaver v0.9.6-13**：8 个外部 Agent 适配器（读默认/写显式）最值得看；但 RoE scope 已从 guard 移除，scope 只是界面约束，不是网络边界。
- **RuoJi6/ARTEX v0.3.39-1**：MCP 服务端作用域令牌 + 来源白名单 + sandbox/gateway 分层最完整，是主线后续参考。
- **ARTEX-Pro v0.3.20**：五节交付报告、CVSS 4.0、Burp 包与报告评测最完整；`artex-dev` 另有 414 文件/约 5.3 万行 sandbox/honeypot 未进正式版。
- **FORANG**：Webshell 三协议 + C2，但 goc2 服务端不外带、`c2_shell` 仅检查 token 存在；属于“能力面参考”而非可直接复用实现。
- **ycode**：13 个纯 Go 内网/域工具 + 两段 code-owned 作战条令 + Basic 门禁；适合内网 worker 工具面。
- **ARTEX-God**：FOFA collection 与 `artex-auth-rce` 后门检测 skill 值得看；仓库自身未见 captcha 后门（与传闻区分）。
- **ARTEX-ymh**：session/tunnel/handoff/pending_scope/chainskel/honeydetect 最完整；门控是隐匿层，不是认证层。

## 7. 读法建议

1. 先看 [`INDEX.md`](INDEX.md) 找同名项目与固定 SHA。
2. 再看 `projects/<id>.md` 的“结论摘要”和“与 ARTEX 的映射”。
3. 需要判断某个分支时，查 `branches/<id>.tsv` 的 `category`、`relevance`、`feature_hypothesis`。
4. 需要给实现排期时，查 `data/artx-mapping.csv` 的 `recommendation`、`effort`、`license_risk`。
