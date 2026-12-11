---
id: darkmoon
name: "DarkMoon"
tier: A
repo: "https://github.com/ASCIT31/Dark-Moon"
pinned_sha: "69b83b2a05b7397b3deef50ece878aa8349e9941"
license: "AGPL-3.0"
status: ok
family: [multi-agent, mcp-gatekeeper, audit]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 3
  cloud: 2
  mobile: 1
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 2
  sandbox: 3
  ui: 3
  benchmark: 2
  mcp: 3
  skills: 2
confidence: code_verified
---

# DarkMoon

固定提交 `69b83b2a05b7397b3deef50ece878aa8349e9941`（master，2026-12-08）。许可证 **AGPL-3.0**（`LICENSE` + `LICENSES/AGPL-3.0.txt`，并从 GPL-3.0 迁来，见 `LICENSING.md`）。分支 23 个：master 1、release 1、fix 8、feature 3、docs 10。仓库规模 544 个文件。

## 结论摘要

- 多场景 Agent 的形态不是“一个 Agent 会 50 种技能”，而是 **opencode 宿主 + 51 个 Markdown 专家 Agent + 1 个 MCP 执行门 + Docker 工具箱**；编排靠 opencode 的原生 `task` 工具派发（`README.md#L405`）。
- 执行链严格单向：`DarkmoonCLI → OpenCode(大脑) → MCP(执行门) → Docker Toolbox(真工具)`，AI **没有**直接 shell（`README.md#L418-L442`）。这是本项目最有移植价值的一条架构约束。
- 授权范围由 Agent 自己守住：`conf/agents/pentest.md` 定义 STATUS QUALIFICATION——`EXPLOITED / CONFIRMED / UNCONFIRMED` 三档，未演示影响一律 ≤ low / CVSS ≤ 3.9，并列出六类“看似证据但不是证据”的反例（裸 200、差分响应、回显 JSON、文件未执行、仅见密钥、public-by-design 密钥）（`#L12-L35`）。
- MCP 面干净可数：13 个工具（`get_session`、`tokenize_prompt`、`health_check`、`check_tool`、`diagnose`、`execute_command`、`list_allowed_tools`、`list_workflows`、`run_workflow`、`dashboard_init_campaign`、`dashboard_push_finding`、`dashboard_push_infra_node`、`dashboard_finalize_campaign`）。
- 安全不是文档，是代码：`mcp/src/tools/core/allowlist.py` 是**共享白名单**（nmap/masscan/rustscan 被刻意排除，只留 naabu）；`mcp/src/execution_guard.py` 在**启动前**判定“这条命令不可能在有限时间结束”，并把失败升级路径写成教条：`bounded attempt → different approach → declare not-exploitable`。
- 证据模型是双层：Agent 侧写 finding（带命令原文 + 原始输出），服务端侧**自己记录**覆盖率信号（时长/派发 agent 数/注册资产数/执行的工具命令数），从不采信 Agent 的声明；不达标则评级直接降为 `Not rated` 或 `Limited test`（`docs/cyber-score-methodology.md#L15-L44`）。
- 攻击路径图同样是“假设→证据”两级：Agent 声明“A 使能了 B”只记为 **Possible Attack Path**，只有当服务端自己观察到支撑记录时才升级为 **Evidence-Backed**，全程不调用模型判定（`README.md#L31`）。
- 隐私网关是差异化设计：模型只看 token 化后的占位符（`IP_PRIVATE_001`、`HOST_INTERNAL_001`…），真值在**工具执行前**本地回填、输出再重新打码（`docs/security-threat-model.md#L87-L89`）。
- 许可为 AGPL-3.0：ARTEX 只能“读设计、取思想”，不可复制代码；本页所有结论均为**设计层**抽象。

## 架构与执行流

```text
User ──> DarkmoonCLI ──> OpenCode (AI Brain) ──> MCP (Security Gatekeeper) ──> Docker Toolbox (Real Tools)
```

实际启动路径：`darkmoon.sh` 是 docker compose 包装器（先探 `docker compose` v2 插件，再退 `docker-compose` v1；TTY 感知 `-it`/`-T`），支持 `--log <session>` 回看某个 session 的实时 MCP 流（`darkmoon.sh#L1-L46`）。

启动前有一条**预检**：从容器**内部**探 `ANTHROPIC_BASE_URL` / `OPENCODE_LOCAL_BASE_URL` 是否可达，避免 `opencode run` 静默挂死（`darkmoon.sh#L48-L60`）——这是 issue #28 的直接产物。

一次 campaign 的七步（`README.md#L368-L376`）：发现 → 指纹 → 建模攻击面 → 按技术派专家 Agent → 智能漏洞扫描循环 → 证据化验证 → 结构化报告。

## Agent 角色与编排

| 层 | 角色 | 实现 |
|---|---|---|
| 顶层 | `pentest`（Strategic Orchestrator） | `conf/agents/pentest.md`，YAML 头只有 `name`/`description`，正文是 ISO 27001 / NIST SP 800-115 / EBIOS / MITRE ATT&CK 对齐的编排指令 |
| 专家 | 51 个 Markdown Agent | `conf/agents/`：ad、aws、azure、gcp、entra-id、kubernetes、container-platform、container-registry、docker、terraform、ansible、gitops、github、gitlab、jenkins、hashicorp-vault、pki-adcs、sso-idp、vpn-remote-access、firewall-network、edge-proxy、hypervisor、sql-databases、nosql-databases、messaging-cache、storage、observability、business-platforms、wordpress、drupal、joomla、magento、prestashop、moodle、flask、nodejs-express-angular、nest、php、aspnet、springboot、golang、ruby、graphql、llm、mobile、firmware、headless-browser、mdm、email-infrastructure、backup、pentest |
| 派发 | opencode 原生 `task` 工具 | 从“已安装 agent 的 name + description”里选，每个专家带自己的 playbook（`README.md#L405`） |
| 客户端覆盖 | `darkmoon-settings/agents/` | 用户 overlay：新文件新增 Agent，同名文件覆盖镜像内版本；升级时未改动的镜像副本会被清理并记账（`README.md#L407-L414`） |
| 并行 | 多 Agent 并行 | 混合架构可并行，`README.md#L401` |

**关键设计：凭据面不靠推断**。云账号、CI/CD、密钥库、数据库、AD、Kubernetes 这些“必须有凭据才有意义”的面，**绝不在仅靠推断时派发**；只有发现具体工件（key、token、可达 metadata endpoint）或用户显式授权时才触发，否则在报告里标记（`README.md#L403`）。

## 工具 / MCP / 技能

MCP 是唯一执行面，13 个工具分三组：

| 组 | 工具 | 作用 |
|---|---|---|
| 会话/隐私 | `get_session`、`tokenize_prompt` | 建立 session、把 prompt 里的敏感值 token 化（`mcp/src/server.py#L139-L152`） |
| 执行 | `execute_command`、`list_allowed_tools`、`check_tool`、`health_check`、`diagnose` | 唯一命令入口 + 白名单自省 + 自检（`#L395-L476`、`#L599-L640`） |
| 工作流 | `list_workflows`、`run_workflow` | 把多步流程做成可复用单元（`#L641-L737`） |
| 报告/图谱 | `dashboard_init_campaign`、`dashboard_push_finding`、`dashboard_push_infra_node`、`dashboard_finalize_campaign` | 服务端侧记账：campaign、finding、基础设施节点、收尾（`#L738-L1175`） |

工作流实现（`mcp/src/tools/workflows/`）：`port_scan`、`subdomain_discovery`、`web_crawler`、`vulnerability_scan`、`ad_enumeration`、`kubernetes_audit`、`list_workflows`，另有 `base.py` 与 `TEMPLATE.py`——**加工作流就是加一个文件**。

工具箱白名单（`allowlist.py#L6-L50`）：`naabu`（唯一的端口扫描器，nmap/masscan/rustscan 被明令禁止）、`httpx`、`nuclei`、`ffuf`、`dirb`、`wafw00f`、`sqlmap`、`arjun`、`garak`、`finalrecon`、`lightpanda`、`vulnx`、`hydra`、`whatweb`、`cmseek`、`wpscan`、`subfinder`、`waybackurls`、`katana`、`zgrab2`、`grpcurl`、`dig`/`nslookup`，以及 EV 专项的 `websocat`、`testssl.sh`、`esptool.py`。

**技能**：没有独立 SKILL 体系；“技能”就是那 51 份 Markdown Agent playbook。另有 `conf/tui`（Terminal Explorer）、`conf/toolbox-shims`、`conf/plugins/darkmoon-explorer`（含 `_vendor/exec_core/` 的 frameworks_assess、evidence_redaction、framework_catalogues 等）。

## 记忆与知识

- **服务端记账是唯一 canonical 状态**：campaign 通过 `dashboard_init_campaign` 建立，finding 与 infra node 逐条 push，`dashboard_finalize_campaign` 收尾；评级与报告都从这份记录重算，Agent 的说法不参与（`docs/cyber-score-methodology.md#L28-L34`）。
- **Agent 侧无长期记忆**：每个专家 Agent 是一次性会话，知识来自自身 playbook + 服务端回传的 campaign 上下文；没有向量库、没有跨 campaign 学习。
- **知识载体**：51 份 agent md + 12 份 `docs/*.md`（`full.md` 3437 行是唯一完整手册，其余为方法论/威胁模型/MCP/n8n/维护窗口/安全事件/整改 Agent 专项）+ 框架目录（`framework_catalogues.py`，ISO 27001/GDPR/NIS2/AI Act 控制项映射）。
- **攻击路径图**：`dashboard_push_infra_node` 维护资产图；路径由 Agent 声明为假设，服务端用自身记录提升为 Evidence-Backed（`README.md#L31`）。

## 证据 / 流量 / 报告

| 面 | 实现 |
|---|---|
| Finding | 每条带**命令原文 + 原始输出**，状态 `EXPLOITED/CONFIRMED/UNCONFIRMED`，严重度按演示影响而非观察给（`conf/agents/pentest.md#L12-L24`） |
| 反证据清单 | 六类“不算证据”的情形被写进 Agent 指令（裸 200 / 差分 / 回显 / 未执行文件 / 仅见密钥 / 声明为 demo 的密钥）（`#L18-L34`） |
| 覆盖率 | 服务端记录 kind（full/retest/short）、测得时长、派发 agent 数、注册资产数、执行命令数、启动限制（`cyber-score-methodology.md#L28-L44`） |
| Cyber Score | 0–100 + A–E 级，`darkmoon-cyber-score/1` 方法学；作者自注“未经科学验证”、文档与代码由测试 `test_cyber_score_methodology_doc.py` 绑定（`#L1-L13`） |
| 打码 | `evidence_redaction.py`（explorer 插件内）+ Privacy Gateway 输出侧重打码 |
| 流量 | 无抓包代理；工具输出即证据，MCP 侧统一结构化返回（`docs/security-threat-model.md#L72-L74`） |
| 报告 | Terminal Explorer（`/explore`）：Workspace 执行块、Prioritized Treatment Plan、Framework technical assessment（ISO 27001/GDPR/NIS2/AI Act）、Attack paths（`README.md#L49-L60`）；Pro 版另有 Web 仪表盘与自动整改复测 |
| 基准 | OWASP Juice Shop 上 57 个真实漏洞（`README.md#L337`，doc_claimed）；分支里保留 juice-shop 截图与 “community-report-parity” 等工作 |

## 沙箱 / 权限 / 安全

`docs/security-threat-model.md` 明写核心原则：“**L'IA ne doit jamais pouvoir exécuter librement du code.**”（AI 永远不应自由执行代码），并给出四层边界（`#L18-L63`）：

| 边界 | 措施 | 代码落点 |
|---|---|---|
| AI ↔ 执行 | Agent 是 Markdown；AI 无直接命令；MCP 是唯一执行点 | `conf/agents/*.md` + `mcp/src/server.py` |
| MCP ↔ Toolbox | Docker 隔离、工具白名单、受控超时、结构化解析 | `allowlist.py`、`execution_guard.py`、`mcp/src/docker_client.py` |
| Toolbox ↔ Host | Docker + 受控卷 + 受限网络 + 受控 root | `docker-compose.yml`、`docker-compose-dev.yml`、`docker-compose.gpu.yml` |
| 数据 ↔ LLM | Privacy Gateway：IP/主机名/域名/URL/email/路径 → 确定性占位符，执行前回填、输出再打码 | `mcp/src/privacy/{gateway,vault,keyblocks}.py` |

进一步的运行时防线：

- **执行守卫（pre-flight + post-mortem）**：`classify()` 在命令**启动前**判定“不可能在有限时间完成”，`remediation()` 在超时后给出**为什么阻塞 + 如何换路达成同一目标**，理由是“只回一个 timeout 会让模型重试同一件事”（`execution_guard.py#L1-L26`）。起因是 2026-08-03 IoTGoat campaign 里 `hydra -P rockyou.txt`（1400 万候选）把整条串行 campaign 冻死（`#L7-L13`）。
- **巨型字典识别**：正则 `_HUGE_LISTS` 命中 rockyou/big.txt/raft-*/seclists/top-1million 等即判阻塞（`#L39-L45`）。
- **参数白名单优先于模型自觉**：作者明说 prompt 里早就禁了 hydra、限了 50 次登录、限了 200 行字典，模型照样违规，所以规则搬进代码（`#L11-L14`）。
- **OT 专项守卫**：`execution_guard_otev.py`、`execution_guard_otport.py`（EV 充电 / OT 端口），配合 `ot/{bin,iso20,lib}`（ISO 15118/OCPP 相关）。
- **供应链**：`.github/workflows/{build-and-push,cla,tests}.yml`、`conf/agents-shipped.sha256`（Agent 包完整性）、CLA 流程。
- **作者视角的残留风险**：MCP 的 `execute_command` 仍是“白名单内的任意命令”，白名单里有 `bash`/`node`/`npm`/`npx`/`chmod`——语义上等价于容器内 RCE，风险由容器边界承担而非白名单本身（`allowlist.py#L28-L35`）。

## UI / API / 部署

- **UI**：CLI 为开源版主体；`conf/tui` + `darkmoon-explorer` 插件提供 `/explore` 的 Terminal Explorer（workspace / treatment plan / frameworks / attack paths 四视图）。Pro 版才有 Web 仪表盘（`README.md#L191-L301`）。
- **API**：MCP 13 工具即 API；另有 `conf/auth.json`、`conf/opencode-managed.json`、`conf/entrypoint-{darkmoon,opencode}.sh` 负责运行时装配。
- **部署**：`install.sh`（交互式配置 provider，支持云或本地模型）/ `setup.sh` / `setup_py.sh` / `setup_ruby.sh`；compose 三套（默认 / dev / gpu）；`Dockerfile` + `Dockerfile.opencode`；集成面覆盖 GitHub/GitLab/Jenkins/VS Code/JetBrains/n8n/Grafana/Splunk（n8n 说明见 `docs/n8n-integration.md`）。
- **入口**：`./darkmoon.sh "TARGET: http://172.19.0.3:3000"`；Bug bounty 模式用自然语言旗标 `PROGRAM/FOCUS/EXCLUDE/CREDS/TOKEN/NOISE/SEVERITY/FORMAT`（`README.md#L455-L464`）。

## 重要分支

| 分支 | 类别 | ahead/behind | 观察 |
|---|---|---|---|
| `backup/fix/first-install-port-full-20261122` | fix | 5/18 | 70 文件；“native sub-agent dispatch, no agent registry” + “shipped agents come from the image, `darkmoon-settings/agents` is a user overlay”——正是当前 `README#L405-L414` 的设计来源 |
| `docs/ship-20261122` | docs | 0/0 | 发布文档位 |
| `fix/first-install-native-agents`、`fix/first-install-port`、`fix/install-reinstall-warning` | fix | 0/12、0/15、0/13 | 首次安装的端口冲突、重装告警、原生 agent 派发三连修 |
| `feat/community-attack-paths-tui`、`feat/community-report-parity`、`feat/executive-security-v2` | feature | 0/76、0/72、0/36 | 攻击路径 TUI、社区版报告对齐、执行摘要 v2 —— 均已并入 master 方向 |
| `docs/*`（10 个） | docs | 0/0 或小差异 | README 重排、sunburst、Juice Shop 截图、框架 v3、full.md 同步 |
| `release/community-public2` | release | 0/0 | 社区版发布点 |

[?] `feat/*` 三个分支的 `files_changed` 为 0（tsv 未算出差异），功能判断来自提交标题与后续 master 内容，属推断。

## ARTEX 映射表

| ARTEX 关注点 | DarkMoon 对应物 | 可迁移度 | 说明 |
|---|---|---|---|
| 执行门（唯一执行面） | MCP `execute_command` + 白名单 | 高 | “LLM 永无 shell”是可直接落地的架构约束 |
| 命令预检/事后补救 | `execution_guard.classify/remediation` | 高 | 阻塞识别 + 换路建议，比单纯 timeout 更有效 |
| 多场景 Agent | 51 份 Markdown playbook + 原生 task 派发 | 高 | 场景=文档，新增场景无需改代码 |
| 状态分层 | `EXPLOITED/CONFIRMED/UNCONFIRMED` + 反证据清单 | 高 | 可直接作为 ARTEX 的 finding 状态机 |
| 服务端记账 | dashboard_init/push/finalize + 覆盖率信号 | 高 | “证据与覆盖率由服务端记录，不采信 Agent”这一条最关键 |
| 评级 | Cyber Score 方法学 + 文档-代码绑定测试 | 中 | 方法可借鉴；权重与上限需按 ARTEX 场景重定 |
| 攻击路径 | 假设 → Evidence-Backed 的提升规则 | 高 | 无需模型判定即可维护的可核查图谱 |
| 隐私网关 | token 化 + 执行前回填 + 输出重打码 | 高 | 对“用云模型跑内网”的场景是刚需 |
| 报告 | Terminal Explorer 四视图 + 框架评估 | 中 | 报告结构（执行摘要/处置计划/框架映射）可作 ARTEX 报告骨架 |
| 许可 | AGPL-3.0 | — | 只取设计，不复制代码 |

## 采用建议

1. **把“唯一执行面”做成硬约束**：ARTEX 若允许多条执行路径（Agent shell + 工具直连），就无法保证可审计。建议收敛为“一个执行门 + 一张白名单 + 一条守卫”，所有工具调用经同一入口。
2. **抄守卫，不抄白名单内容**：`classify/remediation` 的两段式（启动前判阻塞、超时后给换路）与“bounded attempt → different approach → declare not-exploitable”的升级阶梯，可直接落成 ARTEX 的执行策略；白名单本身要按 ARTEX 工具箱重写，`bash`/`node`/`npx` 这类通用解释器建议不进白名单。
3. **服务端记账 + 覆盖率门槛**：评级前先看“时长/agent 数/资产数/命令数”四道 floor，不达标只给 `Limited test`/`Not rated`；这能直接消除“Agent 自称扫完了”的虚假覆盖。
4. **finding 三态 + 反证据清单**：把“裸 200、差分响应、回显、未执行文件、仅见密钥、demo 密钥”写成硬规则，比事后 triage 便宜得多。
5. **攻击路径两级提升**：先存假设、再由服务端证据升级，避免模型自证；ARTEX 的图数据库可直接按这个模型建边。
6. **隐私网关优先做**：token 化/回填/重打码三段式是“云模型 + 内网目标”唯一可控的路径，且实现独立于业务逻辑。
7. **许可边界**：AGPL-3.0 只允许读设计。若要复用 `execution_guard` 的正则或 score 权重，需重写而非复制。

## 证据索引

1. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:README.md#L418-L442` —— `CLI→OpenCode→MCP→Toolbox` 单向链与“AI 永不直接碰系统”。
2. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:README.md#L364-L405` —— 七步 campaign 流程、按技术派专家 Agent、`task` 工具派发、凭据面不靠推断。
3. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:README.md#L26-L32` —— “finds AND proves”、Privacy Gateway、攻击路径假设/证据两级。
4. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:conf/agents/pentest.md#L1-L35` —— 编排 Agent 的 YAML 头与 STATUS QUALIFICATION（三态 + 反证据清单）。
5. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:mcp/src/tools/core/allowlist.py#L1-L50` —— `EXECUTOR_ALLOWED_TOOLS` 共享白名单，nmap/masscan/rustscan 被刻意排除。
6. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:mcp/src/execution_guard.py#L1-L45` —— 守卫动机（IoTGoat 被 hydra 冻死）、classify/remediation 双职责、升级阶梯。
7. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:mcp/src/server.py#L139-L152` —— `get_session` / `tokenize_prompt` 隐私与会话工具。
8. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:mcp/src/server.py#L476-L737` —— `execute_command` / `list_allowed_tools` / `list_workflows` / `run_workflow` 执行与工作流工具。
9. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:mcp/src/server.py#L738-L1175` —— `dashboard_init_campaign` / `push_finding` / `push_infra_node` / `finalize_campaign` 服务端记账。
10. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:docs/security-threat-model.md#L18-L63` —— 核心原则与四层安全边界。
11. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:docs/security-threat-model.md#L87-L89` —— Privacy Gateway 的占位符类别、DEFAULT_CATEGORIES 单一来源、执行前回填与输出重打码。
12. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:docs/cyber-score-methodology.md#L1-L44` —— Cyber Score 定义、状态门槛（Not rated/Limited test/Rated）与四道覆盖率 floor。
13. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:darkmoon.sh#L1-L60` —— compose v2/v1 探测、TTY 感知、`--log <session>`、provider 可达性预检。
14. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:conf/opencode.json#L1-L4` —— opencode 宿主配置（schema + `${OPENCODE_MODEL}`）。
15. `ASCIT31/Dark-Moon@69b83b2a05b7397b3deef50ece878aa8349e9941:README.md#L49-L60` —— Terminal Explorer 四视图（workspace / treatment plan / frameworks / attack paths）。
16. `local:D:/渗透/ref-index/repos/ASCIT31__Dark-Moon.git` —— 51 份 `conf/agents/*.md`、13 个 `@mcp.tool()`、23 个分支 tip 均由该 bare 缓存的 `ls-tree`/`grep`/`for-each-ref` 核验，未执行仓库代码。
