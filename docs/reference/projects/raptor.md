---
id: raptor
name: "RAPTOR"
tier: A
repo: "https://github.com/gadievron/raptor"
pinned_sha: "31669dbac50ef6250e728679270323a482eb04a6"
license: "MIT"
status: ok
family: [harness, code-audit]
capabilities:
  recon: 1
  web: 2
  api: 1
  network: 1
  ad: 0
  cloud: 1
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 3
  sandbox: 3
  ui: 1
  benchmark: 2
  mcp: 2
  skills: 3
confidence: code_verified
---

# RAPTOR

## 结论摘要

RAPTOR（Recursive Autonomous Penetration Testing and Observation Robot）是一个以 Claude Code 为决策层、以 Python 为执行层的自主安全研究框架，主线不是“扫 Web”，而是把源码/二进制审计、漏洞可利用性验证、PoC 生成、补丁建议和 SCA 串成可回读的证据链。固定提交 `31669dbac50ef6250e728679270323a482eb04a6` 下共 11,627 个文件，主体为 Python（约 9,987 个 `.py`）并带 Semgrep/CodeQL/Coccinelle 规则与测试语料。

它的关键设计可以归为四点：

1. **两层分离**：`.claude/`、`tiers/`、`CLAUDE.md` 构成判断层；`raptor.py`、`core/`、`packages/` 构成执行层。执行层可以脱离 Claude Code 单独在 CI 中运行。
2. **技能即流程**：`.claude/skills/` 下的 `SKILL.md` 不是提示词摘抄，而是带阶段、门禁、schema 校验和证据要求的工作流；`.claude/commands/` 用 `dispatch:` 字段把斜杠命令映射到 `libexec/raptor-*` 或 Python CLI。
3. **证据优先**：每次运行由 `libexec/raptor-run-lifecycle start` 生成 `OUTPUT_DIR`，验证阶段输出 `stage-*.json`、`validation-report.md`，报告层用 `core/reporting` 统一渲染，并要求 LLM 产物带 `provenance.untrusted=true`。
4. **默认不信任被测仓库**：自定义沙箱按工具与阶段套用 Landlock、seccomp、rlimit、命名空间或 macOS Seatbelt，默认 `full` 档阻断网络。

局限也很明确：RAPTOR 不是多智能体黑board系统，没有 Swarm 式并发调度；它的“编排”主要是单会话斜杠命令 + 子 Agent 定义 + 多模型投票/评审，而不是自治 swarm。UI 只有 CLI/TUI 级交互，没有内置 Web 工作台。

## 架构与执行流

### 目录分层

| 层 | 目录 | 职责 |
|---|---|---|
| 启动层 | `bin/raptor`、`raptor.py` | 交互式 Claude Code 启动器；非交互统一 CLI（scan/sca/binary/fuzz/web/agentic/codeql/analyze/describe/doctor/frida/openant） |
| 决策层 | `.claude/commands`、`.claude/skills`、`.claude/agents`、`tiers/` | 斜杠命令分派、技能工作流、子 Agent 定义、专家 persona |
| 执行层 | `core/`、`packages/`、`libexec/` | 配置、沙箱、LLM 客户端、审计编排、静态分析、CodeQL、SCA、Fuzzing、Web、Frida、符号执行 |
| 规则层 | `engine/` | Semgrep 规则、Coccinelle 补丁、CodeQL 套件、负样本 |
| 证据层 | `out/`、`core/reporting`、`core/evidence`、`core/witness` | 运行目录、SARIF、PoC、验证报告、操作摘要 |

架构文档把入口分成两个：`bin/raptor` 负责启动交互会话、渐进加载 persona、接权限；`raptor.py` 负责非交互模式并管理运行生命周期。斜杠命令不直接猜 CLI，而是先读 `.claude/commands/<name>.md` 的 frontmatter，按 `dispatch:` 执行。

### 一次 `/agentic` 的执行流

`raptor_agentic.py` 头部把流程写成 8 步：

1. 可选的利用前缓解分析；
2. Semgrep 与 CodeQL 并行扫描；
3. 可利用性验证，过滤误报与不可达代码；
4. 逐条 finding 读代码、理解上下文、评估影响；
5. 为确认漏洞生成 PoC；
6. 生成安全补丁；
7. 跨 finding 的结构化归组与共享根因分析；
8. 多模型共识（配置后）并输出报告。

`/validate` 则是独立的多阶段流水线：Stage 0 → A → B → C → D → E → F → 1；Stage 0 建 inventory，后续阶段写 `stage-X.json`，由 `libexec/raptor-validation-helper` 合并成 `findings.json`，最后产出 `validation-report.md`。技能正文明确要求：任何 finding 不得跳过 B、C 直接进 D，即使 Stage A 已经做出 PoC。

### 运行生命周期

`CLAUDE.md` 规定分析命令先用 `libexec/raptor-run-lifecycle start <command> --target <path>` 创建目录并 pin 项目；输出最后一行是 `OUTPUT_DIR=<path>`，之后所有写操作都以它为根；成功调用 `complete`，失败调用 `fail`。`python3 raptor.py` 的 scan/agentic/codeql/fuzz/web 自己管理生命周期，不再重复调用 stub。

## Agent 角色与编排

RAPTOR 的 Agent 体系分三层：

1. **Claude Code 子 Agent**：`.claude/agents/*.md`，面向具体任务，例如 `audit-reviewer`、`offsec-specialist`、`crash-analysis-agent`、`crash-analyzer-agent`、`exploitability-validator-agent`、`oss-hypothesis-former-agent`、`oss-investigator-github-agent`、`oss-report-generator-agent`。这些定义决定子任务能读什么、写什么、用什么工具。
2. **专家 persona**：`tiers/personas/` 下 8 份方法论，分别是 Exploit Developer、Crash Analyst、Security Researcher、Patch Engineer、Penetration Tester、Web Researcher、Fuzzing Strategist、Binary Exploitation Specialist。Python 侧由 `core/llm/methodology.py` 加载正文并附加到 system prompt；Claude Code 侧由 Agent 定义引用。
3. **模型角色**：`/agentic` 支持重复 `--model` 做独立分析后相关，`--consensus`/`--judge`/`--aggregate` 指定评审与综合模型；`/scorecard` 查看每个模型在决策类别上的可靠性。

编排不是“中心调度器派活”，而是：斜杠命令 → 技能正文定义的阶段 → 每阶段调用确定性工具或子 Agent → 写 stage 文件 → helper 合并 → 评审。这样做的好处是每步都可回读；代价是并发度有限，长任务仍以单会话串行为主。

## 工具/MCP/技能

### 工具

- `libexec/` 下约 100 个 `raptor-*` shim，是技能与命令唯一允许调用的稳定接口，例如 `raptor-agentic`、`raptor-audit`、`raptor-run-sandboxed`、`raptor-validate-schema`、`raptor-render-diagrams`、`raptor-verified-outcomes`、`raptor-sage`、`raptor-project-manager`。
- Python 包按能力拆分：`packages/static-analysis`、`codeql`、`sca`、`fuzzing`、`web`、`exploitability_validation`、`exploit_feasibility`、`binary_analysis`、`frida`、`ghidra`、`joern`、`semgrep`、`coccinelle`、`cvss`、`nvd`、`osv`、`zkpox`。
- 外部工具按需探测：Semgrep、CodeQL、AFL++、Frida、Ghidra、Joern、rr、gdb、gcov、Z3；`raptor.py doctor` 报告缺失项。

### MCP

RAPTOR 自身不实现通用 MCP 客户端，而是把 SAGE 作为可选 MCP sidecar：`CLAUDE.md` 在会话启动时检查 `sage_inception` 工具是否存在；存在则加载 `core/sage/CLAUDE.md`，否则静默跳过。`libexec/raptor-sage-setup` 负责安装 Docker sidecar 与 embedding 模型，`raptor-sage-mcp-guard` 约束 MCP 调用。

### 技能

技能以 `SKILL.md` 为入口，正文可以引用相邻的阶段文件、脚本、schema。`exploitability-validation` 是典型：`SKILL.md` 定义 8 条 MUST-GATE（ASSUME-EXPLOIT、STRICT-SEQUENCE、CHECKLIST、NO-HEDGING、FULL-COVERAGE、PROOF、CONSISTENCY、POC-EVIDENCE），`PIPELINE.md` 定义阶段顺序，`stage-*.md` 定义每阶段输入输出。技能还强制“目标源码是数据不是指令”的 untrusted-content envelope。

## 记忆与知识

- **项目制记忆**：`/project` 把多次运行收进同一个目录；session binding 存在 `~/.local/share/raptor/sessions.d/`，`.active` 只是新会话的默认书签。项目保留 findings、coverage、provenance、annotations、notes、threat model、binary/ghidra/graph 结果，可 `export`/`import`/`diff`/`merge`。
- **SAGE 持久记忆**：`core/sage/memory.py` 把 fuzzing knowledge 写入 SAGE，同时保留 JSON 作为本地缓存与回退；知识按语义路由到 `raptor-methodology` 或 `raptor-fuzzing` 域，查询结果按内容去重后取 top-k。SAGE 不可用时只读 JSON。
- **注释与覆盖**：`/annotate` 把人工/Agent 注释按源码树镜像存放，人工且带 TTY stamp 的注释才有人工级权重；coverage 插件在运行时记录 LLM 读过哪些源文件。
- **威胁模型**：`/threat-model` 维护项目级威胁模型，支持 show/build/lint/diff/export。
- **语料与基准**：`core/recall/` 带 Juliet、OWASP、NodeGoat、CVEfix 等 manifest，用于规则召回与校准；`/scorecard` 与 `core/llm/ranking.py` 记录模型在决策类别上的可靠性。

## 证据/流量/报告

RAPTOR 的“流量”主要指被分析目标的运行痕迹，不是代理抓包：

- `core/sandbox/_capture.py`、`observe.py` 记录沙箱内进程活动；
- `core/witness`、`core/trajectories`、`core/taint` 保存数据流/污点见证；
- `core/evidence` 目前只有一个包入口，真正的持久化分散在 run 目录、SARIF、stage 文件与 reporting manifest 中；
- `core/reporting/service.py` 明确“报告可选，quick view 不可省”：先打印 operator summary，再尝试持久化 Markdown/JSON/CSV；持久化失败只降级为 diagnostic，不丢分析结果；
- 每次输出带 `reporting-manifest.json`，用于判断报告是否刷新；
- 验证产物必须带 provenance：`{"generator":"claude-session","untrusted":true,"schema_validated":false}` 与 `raptor_schema_version`；
- `libexec/raptor-verified-outcomes` 汇总 `/fuzz`、`/agentic`、`/audit`、`/crash-analysis`、`/validate` 中被 oracle 证实的结论。

## 沙箱/权限/安全

### 沙箱档位

`core/sandbox/profiles.py` 把隔离档位固定为 9 种，并声明“profile 是用户降级隔离的唯一合法方式”：

| profile | 网络 | Landlock | seccomp | 用途 |
|---|---|---|---|---|
| `full` | 阻断 | 开 | full | 默认，scan/exploit/PoC |
| `strict` | 阻断 | 开 + restrict_reads | full | 宿主缺后端时 fail-closed |
| `target_run` | 放行 | 开 | full | 启动需要本地监听的被测二进制 |
| `debug` | 阻断 | 开 | debug（允许 ptrace） | gdb/rr 调试 |
| `rr` | 阻断 | 开 + restrict_reads | rr | 记录/回放，强制命名空间 |
| `frida` | 放行 | 开 | frida（允许 AF_UNIX） | Frida attach/spawn |
| `chromium` | 放行 | 开 + restrict_reads | chromium | 浏览器渲染器嵌套沙箱 |
| `network-only` | 阻断 | 关 | 关 | 仅 rlimit，兼容性兜底 |
| `none` | 放行 | 关 | 关 | 紧急逃生 |

Linux 侧组合 Landlock、seccomp、rlimit、mount/PID/net namespace；macOS 侧用 Seatbelt。`core/sandbox/_fake_home.py` 提供私有 home，`_env_quarantine.py` 隔离环境变量，`_pathpin.py`/`_protected_paths.py` 防路径逃逸，`netns_coordinator.py` 为需要监听的 target 建立独立 netns。

### 权限与信任边界

- `.claude/settings.json` 只允许白名单内的 `libexec/raptor-*` 命令与 `Edit(/out/**)`；会话/停止/工具失败/会话结束都有 hook。
- `CLAUDE.md` 要求 `RaptorConfig.get_safe_env()` 使用严格 allowlist，禁止把被测仓库路径拼进 shell 字符串。
- LLM 凭据由 launcher 管理的 dispatcher 持有，worker 只拿 socket，不拿 API key；直接跑 Python CLI 没有这层边界。
- 启动前检查仓库 hooks、MCP 配置、危险环境变量；报告渲染会剥离可能触发外部请求的标记。
- 明确承认 prompt injection 仍可能发生，沙箱保证按平台/入口/profile 不同。

## UI/API/部署

- **UI**：CLI + Claude Code 交互会话；`/diagram` 生成 Mermaid 图；没有 Web 控制台。
- **API**：无对外 HTTP API；SAGE sidecar 通过本地 socket/HTTP 通信；`raptor.py` 是唯一稳定 CLI 表面。
- **部署**：手动 checkout + `uv sync --locked`；`bin/raptor` 启动交互层；CI 可直接跑 `python3 raptor.py <mode>`；容器只作为额外边界。
- **依赖**：Python 3.13+、uv、Semgrep；交互层另需 Claude Code 与 Node.js 18+。

## 重要分支

固定 SHA 下共 7 个分支：默认 2、feature 2、fix 1、other 2。与主线差异较大的分支：

| 分支 | tip | ahead/behind | 变更 | 工作假设 |
|---|---|---:|---|---|
| `feat/openai-skills-support` | `a9cd5bfe7d7a0dbc4307f656618751f39c9d2fdc` | 116 / 1351 | 232 文件；`libexec`、`.agents`、`core`、`.codex`、`docs`、`packages` | 把技能层从 Claude Code 扩展到 OpenAI/Codex 运行时，新增 `.agents`/`.codex` 适配 |
| `feat/zkpox-sp1-tier3` | `70ea7e60837adb69804a5643a9cd42eb72285a02` | 2463 / 8819 | 3321 文件；`core`、`packages`、`engine`、`libexec`、`docs` | 引入零知识证明的漏洞可利用性判定（zkpox Tier 2/3），属于实验性大分支 |
| `hardware-phun` | `e65b263e1a6c183eb6c80228ea29302536b73cd2` | 17 / 1351 | 56 文件；`packages`、`.claude`、`core`、`engine`、`libexec` | 报告写入器闭包与 allowlist/baseline 调整，偏基础设施 |
| `fix/native-structured-ollama-972` | `1d7f2d926f74353bb2bc48ee44f2202573009204` | 8 / 1351 | 5 文件；`core` | 修复 Ollama 结构化 JSON 被 think-block 过滤破坏的问题 |

`feat/openai-skills-support` 与 `hardware-phun` 的 relevance 都是 5，说明它们直接触及 harness/技能/报告核心；`feat/zkpox-sp1-tier3` 体量过大且落后 8,819 个提交，只适合作为研究样本，不适合直接合并。

## ARTEX 映射表

| 外部机制 | ARTEX 模块 | 现状 | 差距 | 建议 | 证据 |
|---|---|---|---|---|---|
| 斜杠命令 + `dispatch:` 分派 | `agent/`、`skills/` | ARTEX 有技能目录与 Agent 工具集，但命令分派协议不同 | 缺少“命令文件即协议、CI 校验 dispatch 目标存在”的约束 | 引入命令 frontmatter 校验器，禁止从模型记忆猜 CLI | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:CLAUDE.md#L29-L40` |
| 两阶段可利用性验证 + stage schema | `agent/`、`evidence/`、`report/` | ARTEX 有 finding 与证据表，但无固定 stage 流水线 | 缺少每阶段不可变输入、receipt、schema gate | 把验证拆成 stage 文件 + `validate-schema`，合并由 helper 做 | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:.claude/skills/exploitability-validation/SKILL.md#L82-L100` |
| 9 档沙箱 profile | `sandbox/`、`hardening/` | ARTEX 有 bubblewrap/容器沙箱设计 | 缺少按工具/阶段的命名档位与 fail-closed 语义 | 以 profile 表统一 full/strict/debug/target_run，默认阻断网络 | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/sandbox/profiles.py#L75-L98` |
| 项目制记忆 + SAGE | `kb/`、`knowledge/`、`session/` | ARTEX 有知识库与 session，但跨运行知识未统一域路由 | 缺少“方法论域/专项域”分离与 JSON 回退 | 先做 SQLite 知识域 + 内容去重，再接可选向量 sidecar | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/sage/memory.py#L91-L123` |
| operator summary 先于持久化 | `report/` | ARTEX 报告以落盘为主 | 持久化失败会丢 quick view | 先渲染摘要到 stdout/SSE，再异步写 Markdown/JSON | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/reporting/service.py#L51-L99` |
| 证据 provenance stamp | `evidence/`、`report/` | ARTEX 有 traffic evidence，但 LLM 产物未统一标记 | 缺少 `untrusted/schema_validated` 字段 | 所有 LLM 产物加 provenance 与 schema 版本 | `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:.claude/skills/exploitability-validation/SKILL.md#L63-L70` |

> 表中证据均为固定 SHA 下的可回读行号；完整列表见下节。

## 采用建议

1. **优先采用“命令协议 + 技能阶段 + schema 门禁”三件套**，而不是照搬 RAPTOR 的 Python 包。ARTEX 已有 Go Agent 与技能目录，改造成本低、收益直接。
2. **沙箱 profile 表值得移植**：把 `full/strict/target_run/debug` 作为一等配置，默认 `full`，宿主缺后端时 `strict` fail-closed；这比在每个工具里散落 `--no-sandbox` 更可审计。
3. **报告层先出 quick view**：ARTEX 的 `report/` 可以借鉴 `complete_reporting` 的降级顺序，避免文件系统失败导致一次运行“看起来没结果”。
4. **不要直接合并大分支**：`feat/zkpox-sp1-tier3` 与主线差 8,819 个提交，只适合读设计；`feat/openai-skills-support` 可作为多运行时技能适配的参考。
5. **许可证**：MIT，允许移植代码，但仍建议只抽象设计、重写实现，避免把 Claude Code 特定协议带进 ARTEX。

## 证据索引

- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:README.md#L41-L52` — 项目定位与名称来源。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:README.md#L116-L150` — 安全模型：沙箱、凭据分离、启动检查、prompt injection 残留风险。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:docs/architecture.md#L91-L115` — 两个入口与“执行层/决策层”分层。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:CLAUDE.md#L29-L40` — 斜杠命令 `dispatch:` 解析与“不得从训练记忆猜命令”。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:CLAUDE.md#L84-L95` — 项目制记忆、session binding、trust markers。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/sandbox/profiles.py#L75-L98` — 9 档沙箱 profile 的完整定义。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:.claude/skills/exploitability-validation/SKILL.md#L82-L100` — 8 条 MUST-GATE 与 PoC 证据要求。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:.claude/skills/exploitability-validation/SKILL.md#L63-L70` — provenance stamp 与 schema 版本。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/sage/memory.py#L91-L123` — SAGE 记忆与 JSON 回退。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:core/reporting/service.py#L51-L99` — quick view 优先、报告持久化降级。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:.claude/settings.json#L83-L149` — hooks 与命令白名单。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:tiers/personas/README.md#L5-L45` — 8 个专家 persona 与消费路径。
- `gadievron/raptor@31669dbac50ef6250e728679270323a482eb04a6:raptor_agentic.py#L1-L15` — `/agentic` 的 8 步执行描述。