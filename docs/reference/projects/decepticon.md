---
id: decepticon
name: "Decepticon"
tier: S
repo: "https://github.com/BitterSecurity/Decepticon"
pinned_sha: "f5321cc2c64e706adbb51c4271e2e114a4109314"
license: "Apache-2.0"
status: ok
family: [red-team, multi-agent, pentest-orchestration, sandbox]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 3
  ad: 3
  cloud: 3
  mobile: 3
  c2: 3
  post_exploit: 3
  evidence: 3
  reporting: 2
  knowledge: 3
  sandbox: 3
  ui: 3
  benchmark: 3
  mcp: 2
  skills: 3
confidence: code_verified
---

# Decepticon — Autonomous Red Team Agent

## 结论摘要

Decepticon 是当前开源生态里工程完成度最高的「自主红队」系统之一：Apache-2.0，Python 3.13 + LangGraph（deepagents harness）+ LiteLLM 网关，README 声称 16 个按 kill-chain 阶段划分的特种 Agent（`docs/agents.md` 实际列出 18 个可派发子 Agent），全部命令跑在独立 `sandbox-net` 上的 Kali 容器里，用 tmux 维持交互式会话。README 自报 XBOW validation-benchmarks 102/104（98.08%），并附 LangSmith trace 与逐题结果索引。

它真正值得 ARTEX 借鉴的不是「又一个 AI 打靶 demo」，而是三件事：

1. **编排面与执行面彻底分离**：LangGraph 只负责图/状态/检查点，沙箱通过 HTTP（`HTTPSandbox`）访问 `sandbox:9999` 守护进程，LangGraph 容器不挂 Docker socket；管理面 `decepticon-net` 与作业面 `sandbox-net` 双网隔离。
2. **OPPLAN 是可执行的版本化 DAG**，不是待办清单：`commit_opplan(expected_revision)` 提交全图，`task()` 只派发「就绪叶子」，陈旧 revision 直接拒绝，`revoke_plan_fact` 会把下游依赖传递性置为 blocked。
3. **证据合约可机器校验**：`findings/FIND-*.md` 的 `evidence_pointer`/`evidence_manifest`/`attack_steps` 由 `decepticon.tools.reporting.evidence_contract` 校验路径合法性、symlink、大小上限，`finding_verifier` 独立复现后才由 `finding_reporter`（无 shell 工具）写最终报告。

弱点同样明确：报告层（reporting=2）偏「本地 markdown + SARIF 导出」，没有 AntiFox 那种交付级 docx；MCP 只是 opt-in loader，尚未自动接线到所有角色（mcp=2）；Rust 重写（Quantum）已在 main 上作为独立 crate 存在，但关键能力仍在 `feat/quantum-*` 分支推进，尚未替换 Python 运行时。

## 架构与执行流

默认 OSS 部署由 `docker-compose.yml` 定义，常驻服务与按需服务分离：

| 平面 | 服务 | 职责 |
| --- | --- | --- |
| 管理面 `decepticon-net` | `litellm`、`postgres`、`skillogy`、`langgraph` | 模型路由/凭据/花费、应用持久化、技能检索、Agent API 与检查点 |
| 作业面 `sandbox-net` | `sandbox`（Kali）、`c2-sliver`、`rea-mcp`、目标 | HTTP 守护进程、tmux 会话、工具与 workspace 文件操作、C2/逆向 |
| 双栖 | `neo4j` | 攻击图 + Skillogy 目录（逻辑分区，不是物理隔离） |
| 可选 | `bhce*`、`cli` | BloodHound CE（独立 Neo4j）、操作员 CLI 容器 |

执行流（一次 Red 交战）：

```
operator CLI / MCP client
   │  目标 + RoE + 可选 Plan 文档
   ▼
LangGraph Server（langgraph.json → graph_registry.py 合并内置图 + 插件入口点）
   │  Decepticon 编排器：读 OPPLAN → 选就绪叶子 → task() 派发
   ▼
子 Agent（新上下文窗口）
   │  middleware 槽位装配：engagement-context / untrusted-output / budget / opplan …
   ▼
bash 工具 → HTTPSandbox → sandbox:9999 守护进程 → tmux 会话 → Kali 工具
   │  结果写入 /workspace（findings/、recon/、exploit/、report/）
   ▼
kg_record / kg_ingest → Neo4j；finding_verifier 复现 → finding_reporter 出报告
```

模型侧统一走 LiteLLM：`config/litellm.yaml` 由 `model-catalog/generate.py` 生成（禁止手改），包含 Anthropic/Bedrock/OpenAI/xAI 等 provider 与逐 token 计价、cache 价格；`litellm_dynamic_config.py` 负责运行时动态路由与按角色/会话的模型覆盖。

## Agent 角色与编排

`docs/agents.md` 给出权威 roster：

- **编排器**：`Decepticon`（主红队编排，子 Agent 18 个）、`Vulnresearch`（五阶段流水线 scanner→detector→verifier→patcher→exploiter，状态只经知识图传递）、`Soundwave`（可选规划器，独立图，产出 7 份规划文档，不切换 Red）。
- **侦察**：`Recon`（端口/服务/DNS/子域/OSINT，写 KG）。
- **利用与后渗透**：`Exploit`、`PostExploit`（拿到 C2 会话后提权/横移/凭据/持久化）。
- **领域专家**：`AD Operator`（Kerberoasting/AS-REP/ADCS ESC1-15/DCSync/BloodHound）、`Cloud Hunter`（IAM 提权/S3/K8s RBAC/元数据）、`Contract Auditor`（Solidity）、`Reverser`（REA/Ghidra）、`Analyst`（源码审计 semgrep/bandit/gitleaks）、`Phisher`、`Mobile Operator`（apktool/jadx/frida/objection/MobSF）、`Wireless Operator`、`OSINT Operator`、`IoT Operator`、`ICS Operator`、`Forensicator`、`Supply Chain Operator`。
- **质量闸门**：`finding_verifier`（复现 + 等价阴性对照，CRITICAL/HIGH 需 2 种方法）、`finding_reporter`（无 shell 工具，只写报告）。

关键设计是 **fresh context per objective**：每个目标开新上下文，只带 objective、RoE 护栏和磁盘上的相关 finding，Agent 结束返回 PASSED/BLOCKED，编排器更新 OPPLAN 再派下一个。这样长交战不会因上下文膨胀而降智。

中间件是「槽位枚举 + 角色白名单」：`MiddlewareSlot` 的枚举声明顺序就是装配顺序，每个角色用 `SLOTS_PER_ROLE` 声明自己启用哪些槽，插件可按名替换/禁用（`PluginBundle.replaced_middleware`）。基础安全栈包含 `time-window`、`untrusted-output`（把工具输出包进 `<UNTRUSTED_TOOL_OUTPUT>`）、`prompt-injection-shield`、`event-log`、`budget`；执行类 Agent 另加 `engagement-context`、`sandbox-notification`、可选 `hitl-approval`。`SAFETY_CRITICAL_SLOTS` 只有 `DECEPTICON_ALLOW_SAFETY_OVERRIDES=1` 才能被插件覆盖，否则抛 `SafetyOverrideViolation`。

## 工具/MCP/技能

- **工具**：`packages/decepticon/decepticon/tools/` 下 158 个 Python 文件，按域分目录——`adcs/kerberos/dcsync/delegation/gpo`（AD）、`aws/k8s/metadata/terraform`（云）、`foundry/slither`（合约）、`ghidra/rea/rop/packer/strings`（逆向）、`evidence_contract/sarif/executive/timeline/cvss/finding_*`（证据与报告）、`graphql/http/jwt/oauth`（Web）。核心 bash 工具只有 4 个，全部落到沙箱终端会话，输出边界/后台作业/日志读取由 `tools/bash` 与 `sandbox_kernel` 实现。
- **Skills**：仓库内 329 个 `SKILL.md`（`packages/decepticon/decepticon/skills/**`），按角色目录（recon/exploit/ad/cloud/mobile/osint/…）+ 插件目录（vulnresearch/llm-redteam t01-t09）组织。`SkillsMiddleware` 只把 frontmatter 描述注入 system prompt，正文由 `load_skill` 按需取；`/skills/*` 由进程内 `FilesystemBackend` 提供，`read_file`/`bash cat` 读不到——这是一条重要的边界。
- **Skillogy**：默认用 Skillogy 替换本地 `SkillsMiddleware`（`DECEPTICON_USE_SKILLOGY=0` 可关），经 REST 暴露 `find_skill`/`load_skill`/`traverse`，目录与交战图共用同一个 Neo4j 实例。
- **MCP**：`docs/mcp.md` 描述 opt-in 集成——装 `langchain-mcp-adapters`、设 `DECEPTICON_MCP__SERVERS`（JSON，支持 `streamable_http`/`sse`/`stdio`），坏的配置只记日志不崩进程。文档明确「自动接线到 live graph 是后续工作」，所以当前 MCP 只是 seam。反向地，Decepticon 自己可作为 MCP server 暴露给 Claude Code / Codex（`decepticon mcp serve`）。
- **图注册表**：`graph_registry.py` 把 `STANDARD_GRAPHS`（21 个）与 `PLUGIN_GRAPHS`（vulnresearch 6 个）按 `DECEPTICON_PLUGINS` 启用情况合并，再叠加入口点发现的外部插件——所以 `langgraph.json` 只是静态清单，运行时真源是注册表。

## 记忆与知识

三层：**上下文内**（LangGraph checkpointer + `SummarizationMiddleware` 自动压缩）、**磁盘 workspace**（`/workspace` 下 `findings/`、`recon/evidence/`、`exploit/evidence/`、`report/`，文件寿命独立于模型上下文）、**Neo4j 攻击图**（`NodeKind`/`EdgeKind` 强类型，分区元数据）。

知识图工具面（`tools/research/tools.py`）：`kg_add_node`、`kg_add_edge`、`kg_query`、`kg_neighbors`、`kg_stats`、`kg_backend_health`、`plan_attack_chains`、`suggest_objectives_from_chains`、`kg_ingest_sarif`/`kg_ingest_nmap_xml`/`kg_ingest_nuclei_jsonl`；`KG middleware` 另给 `kg_record`/`kg_ingest`，只对 Analyst、AD Operator、Contract Auditor 三个角色开启。文档特别强调：**转录不会自动入图，必须有工具显式记录**；图里的假设不等于已验证 finding。

## 证据/流量/报告

- **证据合约**：finding 文档 frontmatter 支持 `evidence_pointer`、`evidence_manifest[]`（path/label/role/supports）、`attack_steps[]`（status=observed|untested + evidence_refs）。校验器只接受 `findings/`、`report/` 下的 Markdown，引用必须落在 `findings/evidence/`、`recon/evidence/`、`exploit/evidence/` 或 `evidence/`；拒绝绝对路径、`..`、反斜杠、URL 编码、控制字符，逐段 `O_NOFOLLOW` 打开，防 symlink 替换；文档 1 MiB、manifest 100 条、steps 30 条、每步引用 100 条的上限。
- **流量**：不内建 MITM 代理；Web 访问走 `sandbox-web`（改编 insane-search 的取页引擎，Rust 分支正在重写）与 Playwright 浏览器，终端交互录制成 asciicast（`tools/asciicast.py`）作为证据附件。
- **报告**：`finding_reporter` 产出 canonical report；`reporting-sarif.md` 定义 SARIF 导出/回导及其沙箱传输限制；`tools/reporting/executive.py`、`timeline.py` 提供执行摘要与时间线。整体偏「工程化证据链」，交付排版能力弱于 AntiFox。

## 沙箱/权限/安全

- **隔离**：Kali 沙箱独占 `sandbox-net`，管理面服务默认不在该网；LangGraph 无 Docker socket；CLI 容器才挂宿主 docker socket（不同信任边界）。文档诚实指出 LangGraph 与 Neo4j 同时加入 `sandbox-net`，且 workspace 在同一 stack 内共享，进程命名空间/`/tmp`/tmux 历史并不隔离。
- **RoE 机器执行**：`docs/security/roe-machine-enforcement.md`；配置缺失时**拒绝**受控调用（fail-closed），旧的 audit/warn 宽松模式已移除。`TimeWindowMiddleware` 在运行前与每次模型调用前检查 `authorized_windows`/`blackout_windows`。
- **注入防御**：`UntrustedOutputMiddleware` + `PromptInjectionShieldMiddleware` 双层，后者只做 deny-list 包裹且与前者去重，不重注入系统策略。
- **预算与审批**：`BudgetEnforcementMiddleware` 按交战花费上限；`HITLApprovalMiddleware` 默认关闭（`DECEPTICON_HITL__ENABLED` 才开），用于凭据转储/破坏性操作。
- **提示注入/不可信输出/安全覆盖闸门**三条都是 safety-critical slot，插件想改必须显式开环境变量。

## UI/API/部署

- **CLI**：Ink/Bubble Tea 交互式终端，`/model`、`/plan`、`/mode red|blue`、`/sessions`、`/resume`、`/queue` 等斜杠命令；Windows 原生 PowerShell 安装脚本。
- **Web workspace**：自托管 Docker 镜像，把终端、浏览器、Ghidra、BloodHound 汇到一个浏览器界面，可实时观看 Agent 操作。
- **API**：LangGraph Platform HTTP 契约（`/threads`、`/runs`、流式事件），`server/plugins_api.py` 提供插件侧 API；`decepticon mcp serve` 提供 MCP 面。
- **部署**：`docker-compose.yml`（默认栈）+ `docker-compose.dev.yml`/`watch`/`havoc`；`decepticon onboard` 引导 provider/API key/model profile；`decepticon doctor --json`、`status --json`、`kg-health` 做诊断。
- **pip 作为库**：`pip install decepticon` 是 client SDK（agent 工厂、middleware、tools、skills），LLM 与沙箱走 `DECEPTICON_LLM__PROXY_URL` / `SANDBOX_URL`，方便嵌进别人的产品。

## 重要分支

截至 pinned sha，仓库共 **104 个分支**（含 main）：31 个已并入 main，72 个未合并。

| 分支族 | 数量 | 内容 | 判断 |
| --- | --- | --- | --- |
| `experiment/agent-parity-functional-20261116`、`experiment/llm-http-comparison-20261117`、`experiment/minimal-agent-comparison-20261116` | 3（已合并） | 同功能 Agent 对照实验：Deep Agents 0.7.32 / LangChain 1.4.7 直构 / Rig 0.46.0 / 自研 Rust 状态机 / Python 对照，明确声明「不是 LangGraph 全量 Rust 移植的等价证明」 | 方法论价值 > 代码价值；证明团队在用对照实验而非口号做技术选型 |
| `feat/quantum-*`（artifact-registry-core、browser-tool-bridge、budget-proxy、checkpoint-audit、compose-preview、event-log、kg-slot、model-output-cap、native-openshell-policy、operator-roe-preflight、opscontrol、osint-kg-compat、role-model-profiles、runtime-status、workspace-verifier） | 15（未合并） | Rust `runtime/quantum-agent` 逐步对齐 Python 运行时：协调器 + 双规划器 + 18 个 specialist、OPPLAN 模型、EngagementContext、ModelOverride/RunControls、OpsControl 四工具 + 通知中间件、KG slot、事件日志 | 最值得跟踪的一条线：Rust 侧已实现 LangGraph SDK HTTP 契约，可用同一套客户端切换后端 |
| `feat/sandbox-web-*` + `feat/rust-sandbox-web-core-pr` | 15（未合并） | `runtime/sandbox-web` Rust 重写：providers、safety、url_parts/url_transforms/validators、waf_detector、fetch tiers、session pool、ytdlp adapter | 把「取页/搜索」做成独立可复用服务，安全校验（URL 变换、WAF 识别）单独成模块 |
| `feat/mcp-*` | 10（未合并） | MCP headless onboard/start、CLI 管理面（opscontrol、skill 安装/卸载）、artifact 审批、workspace guard、resume | 说明作者把 MCP 当作「外部编排入口」而非附属功能 |
| `fix/roe-egress-fail-closed-20261101`、`refactor/remove-roe-middleware-20261112` | 2 | RoE 出网失败即关闭、把 RoE 从中间件迁到沙箱策略 | 安全边界从「提示词约束」下沉到「策略执行」的证据 |

> 说明：`experiment/*` 三个分支的 tip 与 main 无差异（已 merge），所以 `git diff main...branch` 为空；其内容在 main 的 `tests/agent_parity/`、`tests/llm_http/`、`docs/research/rust-port-20261116/` 中可回读。

## ARTEX 映射表

| ARTEX 现有 | Decepticon 对应 | 差距 | 可落地动作 |
| --- | --- | --- | --- |
| `agent/planner.go`（唯一意图产出者）+ `agent/worker.go` | `Decepticon` 编排器 + OPPLAN DAG + `task()` 派发 | ARTEX 意图是「节点」，Decepticon 是带 `expected_revision`、`blocked_by`/`any_of`/`required_fact_ids` 的版本化图 | 把 `exploration_intents` 升级为带 revision 的 DAG，`task()` 只允许就绪叶子 |
| `agent/mainagent.go`（人机接口） | `Soundwave`（可选规划器）+ `assistant` 视图 | ARTEX 的 mainagent 兼做规划与对话；Decepticon 把「规划」拆成独立图 | 保留 mainagent，但把 7 份规划文档作为可选前置产物 |
| `db/exploration.go` + `db/assets.go`（双图） | Neo4j 攻击图（强类型 Node/Edge）+ workspace 文件 | ARTEX 用 PG 双图，Decepticon 用 Neo4j + 磁盘证据；两者都强调「图≠事实」 | 不必换库；补 `kg_record`/`kg_ingest_*` 式显式入图工具即可 |
| `traffic/`（go-mitmproxy 全量录制） | 无内建 MITM；sandbox-web + Playwright + asciicast | Decepticon 的流量证据弱于 ARTEX | 保留 ARTEX 的 MITM 优势，反而可以把 `traffic` 作为 Decepticon 缺失的一环反向输出 |
| `intercept/` + `guard/`（HITL、破坏性命令拦截） | `HITLApprovalMiddleware` + RoE 机器执行 + safety-critical slots | Decepticon 的 RoE 是「配置缺失即拒绝」，比 ARTEX 的规则拦截更硬 | 引入 `SAFETY_CRITICAL_SLOTS` 式「不可被插件静默覆盖」的闸门 |
| `report/`（docx 交付） | `finding_reporter` + SARIF/executive/timeline | Decepticon 报告工程化强、排版弱 | 保留 ARTEX 报告层，接 Decepticon 的 evidence_contract 做前置校验 |
| `skills/`（内嵌 SKILL.md） | 329 个 SKILL.md + Skillogy 图检索 | Decepticon 技能规模与检索层更成熟 | 给 ARTEX 技能加 frontmatter（name/description/role）+ `load_skill` 按需加载 |
| `mcphttp/`（MCP 客户端） | 同（opt-in loader）+ 自身作 MCP server | 方向相反：Decepticon 双向，ARTEX 只出 | 增加 `antifox mcp serve` 让 Claude Code/Codex 直接驱动 ARTEX |
| `llmpool/` | LiteLLM 网关 + 动态配置 + 按角色模型覆盖 | Decepticon 把模型路由外置成独立服务，支持 fallback chain/预算/缓存计价 | 把 ARTEX 的 llmpool 抽象成网关，或在 llmpool 内实现 tier-based fallback |

## 采用建议

1. **优先抄 OPPLAN DAG 与 `expected_revision` 语义**（`docs/red-team/opplan-dag.md`）。这是 ARTEX 从「意图队列」升级为「可执行计划」的最低成本、最高收益改动，且与现有 `exploration_nodes` 表兼容（加 revision + prerequisites 两列即可）。
2. **抄证据合约校验器**（`tools/reporting/evidence_contract.py` 的约束集）：路径规范化、`O_NOFOLLOW`、大小/条数上限、Markdown-only。ARTEX 已有 `evidence/` 与流量包，缺的是「机器可判定引用是否成立」。
3. **借鉴 safety-critical slot 的「不可静默覆盖」思想**：ARTEX 的 `guard/` 是运行时拦截，建议再加一层「配置缺失即 fail-closed」的 RoE 解析，而不是默认放行。
4. **不要抄 16 个 Agent 的规模**。ARTEX 的 planner/worker 双角色已够；Decepticon 的领域专家本质是「提示词 + 工具子集」，可以用技能包（skills）表达，避免 18 个图带来的维护成本。
5. **跟踪 Quantum 分支**：Rust 运行时实现 LangGraph SDK HTTP 契约这一点，若成熟，ARTEX 可在不改前端的前提下把 Go 引擎替换为 Quantum 侧车。

## 证据索引

1. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:README.md#L176-L179` — XBOW 四级通过率 45/45、50/51、7/8、102/104（doc_claimed：README 自报，未独立复现）。
2. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:README.md#L214-L226` — 双网设计（management plane / sandbox plane）与 16 个 specialist。
3. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/architecture.md#L12-L33` — 组件-网络归属表、HTTPSandbox、LangGraph 无 Docker socket、sandbox 不入 decepticon-net。
4. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/agents.md#L11-L15` — Decepticon/Vulnresearch/Soundwave 三编排器与 18 个子 Agent 名单。
5. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/agents.md#L89-L129` — middleware 槽位、安全栈、`SAFETY_CRITICAL_SLOTS` 覆盖闸门。
6. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/red-team/opplan-dag.md#L1-L21` — OPPLAN 版本化 DAG、三种前置形式、revoke 传递性失效。
7. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/tools/local-evidence-contract.md#L21-L66` — evidence_manifest/attack_steps 结构与文件系统约束（symlink、上限）。
8. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/knowledge-graph.md#L22-L44` — KG 工具面与「转录不自动入图」。
9. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:docs/mcp.md#L1-L45` — MCP opt-in、`DECEPTICON_MCP__SERVERS` 配置、坏配置跳过。
10. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:packages/decepticon/decepticon/graph_registry.py#L32-L76` — STANDARD_GRAPHS 21 图 + PLUGIN_GRAPHS 6 图合并逻辑。
11. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:runtime/quantum-agent/README.md#L1-L16` — Rust Quantum 运行时已注册协调器/双规划器/18 specialist，但未替换 Python。
12. `BitterSecurity/Decepticon@e77db91b6781e316f1d391b346edd80bfd74af8a:docs/verification/rust-opscontrol-20261206.md#L1-L34` — 分支 `feat/quantum-opscontrol` 的 OpsControl 端口验收（2/2、16/16、3/3 测试）。
13. `BitterSecurity/Decepticon@f5321cc2c64e706adbb51c4271e2e114a4109314:tests/agent_parity/README.md#L1-L26` — experiment 分支的对照实验设计与「不等于全量 Rust 移植」的自我限定。
