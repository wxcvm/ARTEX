---
id: cybermes
name: "Cybermes"
tier: A
repo: "https://github.com/Zyrexnn/Cybermes"
pinned_sha: "657b5b27947cc614cc4b2f3752efa86f58317099"
license: "Apache-2.0"
status: ok
family: [harness, skills]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 2
  ad: 1
  cloud: 1
  mobile: 1
  c2: 0
  post_exploit: 1
  evidence: 2
  reporting: 3
  knowledge: 3
  sandbox: 1
  ui: 1
  benchmark: 1
  mcp: 3
  skills: 3
confidence: code_verified
---

# Cybermes

## 结论摘要

Cybermes 是「MCP 工具服务器 + 技能/知识库 + 报告流水线」的组合体，而不是一个自带完整推理引擎的仓库。固定提交 `657b5b27947cc614cc4b2f3752efa86f58317099` 下 4,732 个文件，结构上分三块：

1. **Go 原生工具层**：`cmd/` 与 `pkg/` 实现 `cybermes-mcp`、`smart_pipe`、`secret_scan`、`search_knowledge`、`aggregate_reports`，以及 crawl/fuzz/nmap/report/scope 等包。
2. **技能与知识层**：`skills/` 下 207 个 `SKILL.md`；`knowledge/` 下并入 Claude-BugHunter、hack-skills、HackTricks、PayloadsAllTheThings、strix-skills 五套语料。
3. **执行/编排层**：`cybermes` 启动脚本调用外部 `hermes`（`requirements.txt` 声明 `hermes-agent>=0.1.0`），Hermes 本体不在仓库内；仓库提供的是 `.hermes/SOUL.md`、`AGENTS.md`、`skills/`、`tools/bin/` 与 `scope.yaml` 这套运行时契约。

这意味着：**MCP 服务器与工具可以 code_verified，Hermes CLI 的自主推理部分只能算 doc_claimed**（README 描述其行为，但实现不在固定 SHA 中）。

强项是「给外部 AI 客户端装上安全工具与知识」的工程化程度：MCP 工具注册、schema、知识检索、流式输出压缩、报告聚合都有可运行实现。弱项是沙箱与权限：默认 Dockerfile 基于 Ubuntu 24.04，未见容器内的强制隔离配置；安全主要靠 AGENTS.md 的速率/范围约束与外部客户端的审批。

## 架构与执行流

### 两条工作流

README 把运行方式分成两条：

- **Hermes CLI 自主流**：操作者给一句目标描述，Hermes 解析范围、初始化 `recon/<slug>/` 与 `reports/<slug>/`，顺序调用 subfinder/httpx/katana/ffuf 等，原始输出落盘，`smart_pipe` 只把高信号行送进上下文；随后检索知识、加载技能、写 PoC 验证、聚合报告。
- **MCP 服务器流**：外部 AI 客户端（Cursor、Claude Desktop、Gemini/Antigravity、Windsurf、Cline、Roo、Zed 等）通过 JSON-RPC 2.0 stdio 调用 `cybermes-mcp`；外部模型做推理，Cybermes 负责工具执行、知识查询与报告。

### Go 侧执行流

`pkg/mcp/server.go` 的 `NewServer` 解析根目录（向上找 `AGENTS.md`，再查 `CYBERMES_ROOT`/`CYBERMES_WORKSPACE`/`CYBERMES_DIR`，再查 cwd/可执行文件目录），初始化 `mark3labs/mcp-go` 服务器，写入一段操作指令作为 MCP instructions，然后按顺序注册知识、技能、密钥、报告、侦察、Fuzz、流处理、Nuclei、Nmap、系统工具、资源与 prompts。

`ServeStdio` 直接把服务器接到 stdin/stdout。工具处理器都是普通 Go 函数，没有中心调度器；每个 MCP 调用独立执行。

### 报告流

`pkg/report/aggregator.go` 的 `AggregateTarget` 读取 `reports/<target>/findings/*.md`，解析为 `FindingMeta`，按严重度排序；同时收集 `pocs/` 与 `evidence/` 文件清单，生成 `metadata.json`、`SUMMARY.md` 与 `report.html`；`AggregateTargetWithPDF` 再按需生成 PDF。`findings/` 只放已确认漏洞，信息性观察统一进 `evidence/recon_notes.md`，这是 AGENTS.md 强制的目录契约。

## Agent 角色与编排

Cybermes 不在仓库内实现多 Agent 调度；角色由三份文本契约定义：

- `.hermes/SOUL.md`：一句人格设定——精英自主进攻安全/漏洞赏金/红队 Agent，技术严谨、直接、优先高信号发现。
- `AGENTS.md`：操作手册，规定授权假设、非破坏性速率（生产目标建议 5–10 req/s）、零误报门禁（必须有原始 HTTP 请求/响应、状态码、差分时序或浏览器 console 证据）、token 经济、目标工作区目录、工具语法、429/403/缺工具的自愈策略。
- `pkg/mcp/server.go` 的 `instructions`：MCP 客户端侧的等价指令，额外要求先 `cybermes_check_environment`，缺工具时给一行安装命令但不阻塞，继续用原生 Go 工具。

因此编排发生在外部 AI 客户端或 Hermes 引擎里；Cybermes 提供的是「可被编排的工具面 + 强制工作规范」。这不是 Swarm 式的黑板协作，也没有 Planner/Executor 角色分离。

## 工具/MCP/技能

### MCP 工具面

`pkg/mcp/` 按领域拆文件：

| 文件 | 贡献 |
|---|---|
| `tools_knowledge.go` | `cybermes_search_knowledge`：按 query/source/limit/max_len/format 检索知识库 |
| `tools_skills.go` | 技能列表、读取、检索 |
| `tools_secrets.go` | 密钥/凭据扫描 |
| `tools_reports.go` | 报告聚合与 PDF |
| `tools_recon.go` | 侦察/探测 |
| `tools_fuzz.go` | Fuzz |
| `tools_stream.go` | 流式输出过滤 |
| `tools_nuclei.go` / `tools_nmap.go` | Nuclei/Nmap 封装 |
| `tools_system.go` | 环境检查等 |

`cybermes_search_knowledge` 的 schema 明确 source 枚举为 `all`、`payloads`、`hacktricks`、`claude`、`strix`、`hack`，limit 默认 3、上限 10，max_len 默认 1,400；返回 markdown 或 JSON，并带文件路径与起始行号，便于回读。

### 技能

`skills/<name>/SKILL.md` 采用 YAML frontmatter（`name`、`description`）+ 正文。以 `401-403-bypass-techniques` 为例，正文先给 related routing，再按路径操纵、HTTP 方法篡改、header 注入、协议降级、组合攻击展开；这类「路由 + 矩阵 + 代码块」的结构适合被检索后按需加载，而不是整篇注入。

### 原生工具

- `smart_pipe`：对流式输出打分，去掉静态资源、按 critical/secret marker、200/401/403/500、参数、UUID、熵值等加权，只保留高信号行；`pkg/stream/filter.go` 是核心。
- `secret_scan`：48 模式凭据扫描（README 声明）。
- `search_knowledge`：离线知识检索，MCP 工具与 CLI 共用 `pkg/search`。
- `aggregate_reports`：报告聚合。
- 外部工具：subfinder、amass、assetfinder、httpx、nmap、katana、gau、waybackurls、ffuf、feroxbuster、nuclei、sqlmap、dalfox、rg；`tools/update_tools.sh` 负责下载 ProjectDiscovery 二进制与 Nuclei 模板。

### MCP 集成

`npx -y cybermes-mcp install` 可自动写入各客户端配置；也支持 `--kilo`、`--gemini`、`--cursor`、`--global`、`--dry-run`。本地管理器是 `scripts/mcp.py`（`mcp.sh`/`mcp.bat`/`mcp.ps1`）。

## 记忆与知识

- **知识库**：`knowledge/` 并入五套上游语料；`pkg/search` 做确定性排序，MCP 返回片段 + 文件 + 行号。
- **技能库**：207 个 `SKILL.md`，`setup.sh` 会把 `skills/*` 同步到 `.hermes/skills/`，供 Hermes 运行时加载。
- **目标工作区**：`recon/<slug>/` 存原始工具输出，`reports/<slug>/` 存 findings/pocs/evidence/摘要；`scope.yaml` 与 `targets/` 存范围与目标。
- **无跨会话学习数据库**：固定 SHA 中未见 SQLite/向量库形式的长期记忆；知识是静态语料 + 技能文本，学习依赖外部模型或 Hermes（[?] Hermes 内部实现不可见）。

## 证据/流量/报告

- **证据目录契约**：`reports/<slug>/findings/<severity>_<vuln>.md`、`pocs/poc_<vuln>.py`、`evidence/recon_notes.md`、`evidence/login_trace.json`。
- **零误报门禁**：AGENTS.md 要求确认漏洞必须有可复现证据；401/403 或已正确加固的端点必须如实报告，不得伪造。
- **流量**：Cybermes 不自建 MITM 代理；浏览器 MCP（Puppeteer）与 `httpx`/`curl` 的输出是主要 HTTP 证据来源；原始响应由工具落盘到 `recon/`，`smart_pipe` 只做上下文节流。
- **报告**：`aggregate_reports` 生成 `SUMMARY.md`（严重度矩阵、CVSS、链接）、`metadata.json`（机器可读计数）、`report.html`（暗/亮主题）；`generate_pdf.py` 生成 `REPORT_<target>.pdf`。
- **报告去重**：`pkg/report/dedup.go` 与 `parser.go` 负责 finding 解析/去重；`customContent` 会保留 SUMMARY.md 中人工写的段落。

## 沙箱/权限/安全

- **容器**：`Dockerfile` 基于 `ubuntu:24.04`，入口 `entrypoint.sh`；`docker-compose.yml` 挂载 workspace。固定 SHA 中未见 `--cap-drop`、`--read-only`、非 root 用户等硬隔离参数（[?] 需在部署侧补）。
- **工具安装面**：`setup.sh` 会创建 venv、安装 Python 依赖、安装 Playwright Chromium、npm 安装 MCP servers、`go build` 五个原生工具、下载 ProjectDiscovery 工具链；这些步骤会执行网络下载与构建脚本。
- **范围**：`pkg/mcp/helpers.go` 的 `enforceScope` 会读取 `scope.yaml` 并在越界时返回 `Scope Guard Violation`；fuzz、nuclei、recon、subdomain 等主动工具在入口调用它。知识/报告/系统类工具不涉及目标，因此不做目标校验。
- **速率**：AGENTS.md 建议生产目标 5–10 req/s，429 时退避 1–3 秒并降并发；这是指令级约束，不是代码级限流。
- **凭据**：`.env` 存 API key；`setup.sh` 会把 `.env` 复制到 `.hermes/.env`；未见加密存储。
- **许可证**：Apache-2.0，允许修改与再分发，需保留 NOTICE/归属（`ATTRIBUTION.md`）。

## UI/API/部署

- **UI**：无自带 Web UI；交互面是 MCP 客户端、Hermes CLI 与 `scripts/mcp.py` 管理器。
- **API**：MCP over JSON-RPC 2.0 stdio；`pkg/mcp/server.go` 的 `ServeStdio`。
- **部署**：Linux/macOS 用 `setup.sh`；Windows 用 `setup_windows.ps1`；Docker 用 `docker compose up -d`；`cybermes`/`cybermes.bat`/`cybermes.ps1` 是入口。
- **健康检查**：`python tools/doctor.py`，`--fix` 自动补目录/工具/配置。
- **技能完整性**：`tools/validate_skills.py` 检查 200+ 技能目录的 `SKILL.md`。

## 重要分支

固定 SHA 下共 20 个分支：18 个 dependabot、2 个 default（`main`、`dev`）。没有 feature/fix 分支。

| 分支 | tip | 说明 |
|---|---|---|
| `main` | `657b5b27947cc614cc4b2f3752efa86f58317099` | 发布主线，v3.5.1 |
| `dev` | `149b9a66752244bbb78926dcdc94dfc5b647ed80` | 开发线；与 main 无 ahead/behind 差异记录，作为并行默认分支存在 |
| `dependabot/*` | 见 `../branches/cybermes.tsv` | 依赖升级：hono、body-parser、cross-spawn、fast-uri、ip-address、qs、ws、vite、strix 的 Python 依赖等 |

分支信息量低：真正的演进在 main 上；dependabot 分支不适合作为设计参考。

## ARTEX 映射表

| 外部机制 | ARTEX 模块 | 现状 | 差距 | 建议 | 证据 |
|---|---|---|---|---|---|
| MCP 工具服务器 + 多客户端安装器 | `mcpx/`、`mcphttp/` | ARTEX 有 MCP 客户端/工具暴露 | 缺少一条命令写入多客户端配置的分发层 | 增加 `mcpx install --client` 与健康检查 | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/server.go#L94-L176` |
| 离线知识检索（片段 + 行号） | `kb/`、`knowledge/`、`knowledgeindex/` | ARTEX 有知识库与索引 | 缺少返回文件:行号 + 片段的稳定契约 | 统一检索结果为 `{file,start_line,score,content}` | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/tools_knowledge.go#L12-L46` |
| 207 个 SKILL.md 的目录契约 | `skills/` | ARTEX 有技能目录 | 缺少技能完整性/路由链接校验 | 引入 `validate_skills` 与 related routing 规范 | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:skills/401-403-bypass-techniques/SKILL.md#L1-L17` |
| smart_pipe 流式降噪 | `traffic/`、`report/` | ARTEX 有流量与报告 | 缺少高信号行打分 + 原始落盘的上下文节流 | 把工具输出先落盘，再按分数注入上下文 | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/stream/filter.go#L77-L120` |
| 报告聚合 + PDF/HTML | `report/` | ARTEX 有报告模块 | 缺少 findings/pocs/evidence 三目录契约 | 固定目录与 metadata.json/SUMMARY.md 生成 | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/report/aggregator.go#L24-L125` |
| 目标工作区与证据规范 | `evidence/`、`archivestore/` | ARTEX 有证据存储 | 缺少信息性观察不进 findings 的硬规则 | 在报告生成前校验 findings 目录 | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:AGENTS.md#L32-L59` |
| `enforceScope` 主动工具范围门 | `guard/`、`intercept/` | ARTEX 有 target gate | 缺少工具入口的统一 scope helper | 为所有主动工具提供统一 `enforceScope` | `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/helpers.go#L25-L34` |

## 采用建议

1. **先采用知识与技能契约**：207 个技能的组织方式、related routing、返回行号的检索结果，是低风险高收益的部分。
2. **smart_pipe 的先落盘再打分值得移植**：ARTEX 的 traffic/report 可以把原始输出完整保存，只把高分片段喂给模型，减少上下文爆掉。
3. **报告三目录契约直接可用**：`findings/` 只放确认漏洞、`pocs/` 放可复现脚本、`evidence/` 放原始证据，能显著降低报告噪音。
4. **不要假设 Hermes 在本仓库**：若要复现自主 CLI，需要额外安装 `hermes-agent` 并接受其不在固定 SHA 中的风险；ARTEX 不应把这块当作可审计实现。
5. **许可证**：Apache-2.0，移植需保留 NOTICE/ATTRIBUTION；`knowledge/` 下上游语料各有自己的许可证，不应整体视为 Apache-2.0。

## 证据索引

- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:README.md#L24-L29` — 项目定位与 Go 原生工具 + 200+ playbook + MCP 声明。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:README.md#L193-L241` — Hermes CLI 与 MCP 两条工作流、六阶段流水线。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:AGENTS.md#L15-L59` — 授权假设、非破坏性、零误报、工作区契约。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:.hermes/SOUL.md#L1` — Agent 人格设定。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/server.go#L94-L176` — MCP 服务器初始化、instructions、工具注册顺序。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/tools_knowledge.go#L12-L46` — 知识检索工具 schema。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/stream/filter.go#L77-L120` — 行打分与降噪规则。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/report/aggregator.go#L24-L125` — findings/pocs/evidence 聚合与 metadata/SUMMARY/HTML 生成。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:docs/tools_and_skills.md#L7-L31` — 工具链与 MCP server 清单。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:skills/401-403-bypass-techniques/SKILL.md#L1-L17` — 技能 frontmatter、加载指令与 related routing。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:setup.sh#L1-L100` — 安装流程：venv、Playwright、MCP servers、Go 构建、工具链下载。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:requirements.txt#L1` — `hermes-agent>=0.1.0`，证明 Hermes 是外部依赖。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:Dockerfile#L1-L2` — Ubuntu 24.04 基础镜像与 entrypoint。
- `Zyrexnn/Cybermes@657b5b27947cc614cc4b2f3752efa86f58317099:pkg/mcp/helpers.go#L25-L34` — `enforceScope` 读取 scope.yaml 并返回越界错误。