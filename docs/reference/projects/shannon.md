---
id: shannon
name: "Shannon"
tier: S
repo: "https://github.com/KeygraphHQ/shannon"
pinned_sha: "ccd96a286f635c6d1d7ccab1e353f7146ed81fc0"
license: "AGPL-3.0"
status: ok
family: [agent-harness, pentest-agent, sast, evidence-gate]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 1
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 2
  sandbox: 2
  ui: 1
  benchmark: 2
  mcp: 0
  skills: 1
confidence: code_verified
branch_summary: "3 个分支：main、shannon-v1、ctf-mode；无 feature/fix 前缀分支"
evidence:
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/temporal/workflows.ts#L1430-L1478"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/types/agents.ts#L15-L30"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/collectors/exploit-collector.ts#L192-L260"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/report-finalization.ts#L7-L36"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/agent-execution.ts#L7-L42"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:README.md#L259-L293"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/exploitation-checker.ts#L39-L57"
  - "KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/cli/README.md#L23-L40"
---

# Shannon

固定提交 `ccd96a286f635c6d1d7ccab1e353f7146ed81fc0`（main，2026-12-02）。许可证 AGPL-3.0（`LICENSE`）。仓库 410 个文件，pnpm/turbo monorepo：`apps/cli`（TypeScript CLI）、`apps/worker`（Temporal worker，254 个文件）、`plugins/`、`prompts/`、`benchmark/`、`sample-reports/`。

## 结论摘要

- Shannon 是**源码可得的白盒 AI 渗透流水线**，不是通用 agent 平台：OSS 版要求同时提供运行中的 URL 与源码目录，worker 在临时 Docker 容器内把“代码分析 → 侦察 → 漏洞假设 → 真实利用 → 报告”串成 Temporal 工作流。
- 口号 **“No exploit, no report”** 是硬门：只有 exploit agent 产出 `status: "exploited"` 且达到 Proof of Exploitation Level 3+ 的条目才进入报告与 CI 门禁；`blocked` 只作为“有外部阻断”的候选保留，不算 confirmed（`apps/worker/src/collectors/exploit-collector.ts#L192-L260`）。
- 编排是**明确阶段 + 固定角色**：`pre-recon → recon → 5 个漏洞类 lane（vuln→exploit）→ report`，另有并行的 agentic SAST（Capella）在 reconciliation 前汇合（`apps/worker/src/temporal/workflows.ts#L1430-L1478`）。
- 14 个 agent 名是硬编码常量：`pre-recon`、`recon`、`injection/xss/auth/ssrf/authz-vuln`、对应 5 个 `*-exploit`、`miscellaneous-exploit`、`report`（`apps/worker/src/types/agents.ts#L15-L30`）。没有动态派生 agent。
- 报告管线是**可校验产物**：canonical `report.json` + Markdown 提交到 git，SARIF 作为条件产物，PDF 为派生；`ReportFinalizationManifest` 记录每个产物的 sha256 与 input fingerprint，损坏直接终止而不是降级（`apps/worker/src/services/report-finalization.ts#L7-L36`、`#L86-L99`）。
- 记忆是**git checkpoint + workspace**：每个 agent 执行前建 checkpoint、成功后 commit，失败 rollback；中断扫描可从 workspace 恢复并跳过已完成 agent（`apps/worker/src/services/agent-execution.ts#L7-L42`）。没有向量库。
- 工具面很窄：没有 MCP、没有插件化工具注册；agent 通过 Pi coding agent 的 bash/浏览器能力与专用 collector 工具（`add_exploit`、`add_vulnerability`）工作。
- 权限/安全：worker 容器临时创建，目标仓库只读挂载；规则交战（rules of engagement）与认证配置通过 YAML 注入 prompt；无 RBAC、无 Web UI、无多租户（`apps/cli/README.md#L23-L40`）。
- 对 ARTEX 的最高价值不是 agent 循环，而是**结果状态机**：`completed`（有结论）/`partial`（有失败 lane）/`cancelled`/`failed` 的区分，以及“只有 exploited 才计数”的 CI 门禁语义。

## 架构与执行流

```text
npx @keygraph/shannon start -u <url> -r <repo>
  -> CLI 解析配置、拉取 worker 镜像、启动本地基础设施
  -> worker 容器（临时、源码只读挂载）
     -> Temporal workflow: pentestPipeline
        -> pre-recon agent
        -> recon agent
        -> 并行 lane: vuln-<class> -> exploit-<class>
        -> Capella agentic SAST（并行，按类汇合）
        -> reconciliation（merge + dedupe + exploitation queue）
        -> report agent -> report.json / MD / SARIF / PDF
  -> workspace 落盘，CLI 展示进度
```

1. CLI 生成 `PipelineInput`（webUrl、repoPath、config、model、timeout、maxConcurrency），启动 Temporal workflow（`apps/worker/src/temporal/workflows.ts#L381-L490`）。
2. `runSequentialPhase` 依次执行 `pre-recon` 与 `recon`；两者是串行前置，因为后续 lane 依赖侦察产物（`#L1440-L1441`）。
3. `buildPipelineConfigs()` 生成 5 个漏洞类 lane，每个 lane 内部先 `runVuln` 再 `runExploit`；`miscellaneous` lane 最后排队，避免占用并发槽（`#L1446-L1457`）。
4. 每个 agent 的 `AgentExecutionInput` 带 `deliverablesPath`、`configData`、`analysisClasses`、`attemptNumber`；执行前 git checkpoint，成功后提交并写 metrics（`apps/worker/src/services/agent-execution.ts#L47-L73`）。
5. 队列文件由 `queue-validation` 校验；`ExploitationCheckerService.checkQueue` 在读队列失败时抛错而不是当作“无漏洞”，避免把未评估的类误报为 clean（`apps/worker/src/services/exploitation-checker.ts#L39-L57`）。
6. 报告阶段 `finalizeReportPipeline` 校验 canonical report、写 manifest、渲染 PDF；`state.status` 由 `partialReasons` 决定 completed/partial（`apps/worker/src/temporal/workflows.ts#L1468-L1478`）。

关键设计：**lane 失败不会拖垮全扫描**，但会进入 `failedPipelines`/`partialReasons`；报告仍可产出，状态标 partial。这比“失败即无报告”更适合 CI。

## Agent 角色与编排

| 角色 | 职责 | 产物 |
|---|---|---|
| `pre-recon` | 预侦察、环境/认证/入口摸底 | pre-recon 交付物 |
| `recon` | 运行中应用侦察、端点/参数/角色 | recon 交付物 |
| `*-vuln` ×5 | 按类分析源码 + 运行时，生成候选队列 | `<class>_vulnerabilities.json` |
| `*-exploit` ×5 | 对队列逐条尝试真实利用 | `<class>_exploitation_evidence.md` + `add_exploit` 结构化记录 |
| `miscellaneous-exploit` | 兜底类（不属于五大类） | 同上 |
| `report` | 汇总、去重、写报告 | canonical report |
| Capella（agentic SAST） | 架构/威胁建模/计划/研究/三角验证/去重/复核 | SAST 候选，进 reconciliation |

- 编排没有“主管 agent”：Temporal workflow 是唯一调度者，agent 之间不直接通信，靠 deliverables 文件与 reconciliation 队列交接。
- `maxConcurrency` 控制 lane 并发；默认 `PIPELINE_LANE_COUNT`。并发限制下 Capella 会先完成，避免与渗透 lane 抢模型（`apps/worker/src/temporal/workflows.ts#L1430-L1438`）。
- 每个 agent 有 `prerequisites` 与 `deliverableFilename`，resume 时按 `completedAgents` 跳过（`apps/worker/src/types/agents.ts#L47-L53`）。
- Capella 的 prompt 阶段包括 `architecture`、`threat_model`、`plan`、`research`、`triage`、`critic`、`confirm`、`dedupe`、`review`，是仓库里最完整的“多阶段 SAST 推理”实现（`apps/worker/prompts/sast/capella/`）。

## 工具/MCP/技能

- **无通用 MCP 平台**：仓库没有用户可配置的 MCP client/server 或 tool registry；Pi coding agent 内置能力 + 每个 agent 的 collector 工具构成工具面。仅 Playwright 浏览器通过 `PLAYWRIGHT_MCP_*` 配置驱动（`apps/worker/src/ai/pi/pi-executor.ts#L266`），不是可扩展工具协议。
- **collector 工具**：`add_vulnerability`（vuln agent）、`add_exploit`（exploit agent）是 TypeBox schema 校验的结构化出口；`add_exploit` 对 `vulnerability_id` 做严格队列 ID 校验，幻觉 ID 会被拒绝并返回有效 ID 列表（`apps/worker/src/collectors/exploit-collector.ts#L28-L35`）。
- **浏览器**：Playwright 会话池（`apps/worker/src/utils/browser-agents.ts`、`playwright-config-writer.ts`），每个 agent 可用独立会话，支持登录/TOTP。
- **技能**：OSS 仓库只有 `plugins/shannon/skills/shannon/SKILL.md` 与 `.claude/commands/*`，用于把 Shannon 作为 Claude 插件调用；不是通用 skill 库。
- **扩展点**：`promptDir`、`configPath`、`deliverablesSubdir` 可覆盖；没有第三方工具插件机制。

## 记忆与知识

| 面 | 实现 | 持久化 |
|---|---|---|
| 工作区 | 每个 scan 一个 workspace，交付物在 `deliverables/` | 是 |
| 检查点 | git checkpoint/commit/rollback | 是（git） |
| 恢复 | `resumeFromWorkspace` + `completedAgents` | 是 |
| 知识 | prompts（按类/共享片段）+ Capella 阶段 prompt | 代码内 |
| 运行指标 | `AgentMetrics`、`StageMetrics`、`OperationalMetrics` | 是（summary/report） |

- `agent-git-paths.ts` 定义每个 agent 可提交的路径，避免 agent 越界写其他交付物。
- `compaction-core.ts` 对长上下文做压缩；`prompt-manager.ts` 负责模板渲染与共享片段（`_rules-of-engagement.txt`、`_target.txt`、`_shared-session.txt`）。
- 没有跨 scan 的漏洞记忆/去重库；每次扫描独立。Pro/Enterprise 才有 findings management（文档声明，`README.md#L247-L254`）。

## 证据/流量/报告

| 面 | 现状 | 证据 |
|---|---|---|
| 证据 | `add_exploit` 必填 `proof_of_impact`、`severity_reasoning`、`steps_to_reproduce`、`evidence`、`how_this_would_be_exploited`；只有 exploited 才 required | `apps/worker/src/collectors/exploit-collector.ts#L219-L260` |
| 流量 | agent 直接对运行中应用发请求；没有统一代理/抓包存储，证据由 agent 记录到 exploit evidence markdown | 结构事实 |
| 报告 | `report.json`（canonical）+ Markdown + SARIF 2.1.0（默认 exploit 模式）+ PDF（Typst 派生） | `apps/worker/src/services/report-finalization.ts#L57-L74` |
| 完整性 | `input_fingerprint` + 每个产物 sha256；canonical 损坏抛 `ReportFinalizationIntegrityError`（terminal） | `#L86-L140` |
| CI 门禁 | 只有 `status: exploited` 计入 severity gate；代码分析假设不 fail pipeline | `README.md#L193-L196` |

- 报告字段的语义区分很清晰：`exploited`（已复现）与 `blocked`（有外部阻断、未复现）分开；`blocked` 仍可记录但不计入“已利用”。
- `ReportSarifRenderError` 是可重试错误，而 `ReportFinalizationIntegrityError` 是不可重试终止错误——这类错误分类值得 ARTEX 直接借鉴。
- 报告是“先写 canonical JSON，再派生 MD/PDF/SARIF”，避免多份产物各自为真；ARTEX 的 report/findings.go 可对照这一“单一真相源 + 派生视图”模式。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 隔离 | 每次扫描一个临时 Docker worker 容器；目标仓库只读挂载；结果写本地 workspace | `apps/cli/README.md#L23-L40` |
| 网络 | 容器可访问目标 URL 与模型 API；无出网白名单 | 部署结构 |
| 授权 | 启动参数要求 URL + repo；prompt 注入 rules of engagement；文档反复要求仅测试授权目标 | `docs/safety.md`、`README.md#L314-L328` |
| 认证测试 | 支持 credentials、登录流程、TOTP、邮箱认证；配置在 YAML | `README.md#L167-L179` |
| 密钥 | BYOK，模型请求直连所选 provider；不经过 Keygraph 代理 | `README.md#L134` |
| 多租户/RBAC | 无（Pro/Enterprise 才有 SSO/RBAC/audit） | `README.md#L247-L254`（doc_claimed） |

结论：Shannon 的安全模型是**单租户、单机、临时容器**；它不试图在 OSS 版解决多用户权限。导入 ARTEX 时应复用其容器生命周期与只读挂载，而不是其授权模型。

## UI/API/部署

- **UI**：无 Web UI；`apps/cli` 提供交互式终端体验，展示 scan 进度与结果，隐藏 orchestration 日志（`README.md#L172`）。
- **API**：无公开 HTTP API；CLI 通过 Temporal client 启动/查询 workflow（`apps/cli/src/temporal-client.ts`）。
- **部署**：`npx @keygraph/shannon` 拉取 Docker Hub worker 镜像；本地 Docker + Docker Compose v2；源码构建见 `docs/development.md`。
- **CI**：官方 GitHub Action / GitLab CI 组件，上传 PDF/Markdown/SARIF artifact，可按 severity gate（`README.md#L183-L234`）。
- **运行成本**：文档声明完整扫描约 1–1.5 小时，取决于模型与应用复杂度（`README.md#L325`，doc_claimed）。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `main` | `ccd96a286f635c6d1d7ccab1e353f7146ed81fc0`（2026-12-02） | 默认分支；最新提交为 xAI cyber access 预检查 |
| `shannon-v1` | `6bcd887970d51cbd53fe238bd7b19bca69928876`（2026-07-24） | v1 线，提交说明“runs on Claude Agent SDK and supports OAuth tokens”；与当前 Pi harness 不同代 |
| `ctf-mode` | `f6efe42d55117b13b1643a4f3d33701699288453`（2025-11-04） | 早期 CTF 模式分支，仅 3 个分支中的实验线 |

分支总量只有 3 个，说明上游采用“主干 + 少量长期线”的策略；`shannon-v1` 是理解架构演进的关键历史分支（Claude Agent SDK → Pi harness）。

## ARTEX 映射表

| ARTEX 面 | Shannon 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| `report/` + 任务 outcome API | `report-finalization.ts`、`PipelineState.status` | completed/partial/cancelled/failed 四态；canonical JSON + 派生报告 | 高价值；ARTEX 已有 outcome 契约，可直接对齐状态语义 |
| `evidence/` | `add_exploit` 的 proof/evidence 字段 | “无利用不报告”、blocked 与 exploited 分离 | 高价值；可作为 ARTEX finding 状态机的第二道门 |
| `agent/` 编排 | `temporal/workflows.ts` | 串行前置 + 并行 lane + 失败 lane 隔离 | 中价值；ARTEX 是 Go 自研编排，借鉴阶段/并发模型即可 |
| `agent/blackboard` | 无 | — | Shannon 没有事实图；不适合作为黑板参考 |
| `traffic/` | 无统一代理 | 仅 agent 直连目标 | 低价值；ARTEX traffic 更完整 |
| `report/sarif.go` | `renderSarif` + manifest | SARIF 条件产物、renderer version 进 fingerprint | 高价值；可对照 ARTEX SARIF 资产身份 |
| `mcphttp/` | 无 MCP | — | 不适用 |
| `web/` | 无 Web UI | CLI 进度模型 | 低价值 |

## 采用建议

1. **优先采用**：`completed`/`partial` 与 `failedPipelines` 的区分；ARTEX 的“完成无发现”和“未完成”必须继续分开，Shannon 提供了可抄的状态机。
2. **优先采用**：报告单一真相源（canonical JSON）+ 派生 MD/PDF/SARIF + sha256 manifest；ARTEX `report/` 可据此补“产物完整性校验”。
3. **优先采用**：exploit 证据字段分层（proof_of_impact / steps / evidence / severity_reasoning），并区分 `exploited` 与 `blocked`。
4. **选择性采用**：Temporal 式 lane 隔离与失败聚合；ARTEX 可用现有 task/step 模型实现，不必引入 Temporal。
5. **不要照搬**：Capella 的全套 prompt 与 Pi harness（体量大、模型耦合深）；OSS 版无 MCP/RBAC，不能作为平台权限模型。

## 证据索引

- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/temporal/workflows.ts#L1430-L1478` — 阶段顺序、并行 lane、terminal status。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/types/agents.ts#L15-L30` — 14 个固定 agent 名称。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/collectors/exploit-collector.ts#L192-L260` — `exploited` 的 Level 3+ 要求与 proof_of_impact 字段。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/exploitation-checker.ts#L39-L57` — 队列校验失败不得当作“无漏洞”。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/report-finalization.ts#L7-L36` — canonical 产物、renderer version、manifest。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/report-finalization.ts#L86-L99` — 完整性错误的 terminal 语义。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/agent-execution.ts#L7-L42` — checkpoint/rollback/交付物校验。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/src/services/agent-execution.ts#L47-L73` — `AgentExecutionInput` 字段。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:README.md#L259-L293` — 五阶段架构与“只有 live-validated 才计数”。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:README.md#L183-L196` — CI 门禁只统计 `status: exploited`。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/cli/README.md#L23-L40` — worker 容器与只读挂载（文档声明）。
- `KeygraphHQ/shannon@ccd96a286f635c6d1d7ccab1e353f7146ed81fc0:apps/worker/prompts/sast/capella/architecture.prompt.hbs` — Capella SAST 阶段之一（文件级证据）。
