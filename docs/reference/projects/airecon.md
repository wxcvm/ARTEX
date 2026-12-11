---
id: airecon
name: "AIRecon"
tier: A
repo: "https://github.com/pikpikcu/airecon"
pinned_sha: "e5bb22b5089f21c73472461795abfe6b1f3f9b8f"
license: "MIT"
status: ok
family: [network-kill-chain, kali]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 2
  ad: 1
  cloud: 1
  mobile: 1
  c2: 0
  post_exploit: 2
  evidence: 2
  reporting: 3
  knowledge: 3
  sandbox: 2
  ui: 3
  benchmark: 1
  mcp: 2
  skills: 3
confidence: code_verified
---

# AIRecon

## 结论摘要

AIRecon 是 Python 3.12+ 的自主渗透 Agent，固定 SHA `e5bb22b5089f21c73472461795abfe6b1f3f9b8f` 下 514 个文件（302 个 `.py`、155 个 `.md`）。它把四件事绑在一起：

1. **OpenAI-compatible LLM 网关**：默认 `/v1/chat/completions`，也支持原生 Anthropic `/v1/messages`；`openai_supports_native_tools` 是硬要求，没有原生工具调用时任何工具都不会被执行。
2. **Kali Linux Docker 沙箱**：容器内预装 nmap/subfinder/httpx/nuclei/katana/ffuf/sqlmap 等，Agent 通过 `execute` 工具在容器里跑 shell。
3. **Caido 原生集成**：list、replay、automate（`§FUZZ§`）、findings、scope、sitemap、intercept。
4. **RECON → ANALYSIS → EXPLOIT → REPORT 流水线**：阶段强制是软的，Agent 可被引导但不被硬阻断；第 5/10/15 轮分别做阶段评估、自评、上下文压缩。

它的“记忆”不是微调：SQLite 存 sessions/findings/patterns/target intel/tool usage/model performance/skill usage/attack-chain discoveries；`intelligence_learn_only_verified` 默认开启，只把已验证/高置信 finding 写入跨会话 brain。

强项是 Tool→Kali→TUI 的完整闭环、技能/知识库、报告生成与 scope guard；弱项是沙箱硬化——Kali 容器使用 `--network host`、`--cap-add=NET_RAW`、`--cap-add=NET_ADMIN`，没有 `--cap-drop`/`--read-only`/非 root 的强制配置，默认边界比 LuaN1ao 弱。

## 架构与执行流

### 进程结构

| 模块 | 文件 | 职责 |
|---|---|---|
| CLI 入口 | `airecon/__main__.py`、`proxy/server.py` | 启动、配置、TUI/代理服务 |
| Agent 循环 | `proxy/agent/loop.py` | 组合 validator/formatter/workspace/executor/inference/exploration/objectives/supervision/context/state/process 等 mixin |
| 流水线 | `proxy/agent/pipeline.py` | 阶段定义、目标、推荐工具、转换条件 |
| 工具定义 | `proxy/agent/tool_defs.py` + `data/tools.json` | 工具 schema；按数据集是否安装裁剪 `dataset_search` |
| 执行器 | `proxy/agent/executors*.py` | shell、浏览器、Caido、文件、Fuzz、报告、技能加载 |
| 沙箱 | `proxy/docker.py` | Kali 容器生命周期、`execute` 工具、路径校验 |
| 范围 | `proxy/scope.py` | allow/deny、warn/block、命令与工具参数检查 |
| 记忆 | `proxy/memory.py` | SQLite schema、会话/ finding/工具统计 |
| 报告 | `proxy/reporting.py` | CVSS 3.1、finding 校验、Markdown/JSON |
| MCP | `proxy/mcp.py` | 外部 MCP server 配置、SSE/stdio、工具暴露 |
| Caido | `proxy/caido_client.py` | GraphQL 客户端、自动 bootstrap、token |
| TUI | `tui/app.py` | Textual 界面 |

### 一次运行

1. 启动时读 `~/.airecon/config.yaml`，创建工作区与 Docker 容器；`scan_profile` 选择 quick/standard/deep/stealth/ctf/bugbounty。
2. `AgentLoop` 组装工具定义：内置工具 + MCP 动态工具（`mcp_<server>`）+ 可选 `dataset_search`。
3. 每轮把 system prompt、阶段目标、记忆上下文、工具结果发给 LLM；LLM 返回原生 tool calls；执行器在 Docker 内跑命令或调用 Caido/浏览器。
4. 每 5 轮做阶段评估，每 10 轮自评，每 15 轮压缩上下文；`intelligence_memory_recall_interval` 默认 4 轮重注入学习模式，`intelligence_correlation_interval` 默认 6 轮做关联。
5. 找到 finding 后写 workspace 的 findings/evidence/pocs；最后 `reporting.py` 生成报告。

### 流水线

`pipeline.py` 定义 `PipelinePhase` 枚举：RECON、ANALYSIS、EXPLOIT、REPORT、COMPLETE；`_PHASE_SEQUENCE_FALLBACK` 保证顺序完整；阶段 prompt 放在 `prompts/phases/*.txt`，`_extract_phase_objective_from_prompt` 读取 `OBJECTIVE:`/`DIRECTIVE:` 段落。

## Agent 角色与编排

AIRecon 是单 Agent 循环 + 多个执行器 mixin，不是多 Agent 角色系统。`AgentLoop` 继承 11 个 mixin：`_ValidatorMixin`、`_FormatterMixin`、`_WorkspaceMixin`、`_ExecutorMixin`、`_InferenceMixin`、`_ExplorationMixin`、`_ObjectivesMixin`、`_SupervisionMixin`、`_ContextMixin`、`_StateMixin`、`_LifecycleMixin`、`_ProcessMessageMixin`。

内部有 anti-loop 与 supervision 状态：`_no_tool_iterations`、`_stagnation_iterations`、`_consecutive_same_approach`、`_recent_tool_names`、`_last_evidence_count`、`_watchdog_forced_calls`、`_consecutive_failures`、`_mentor_tool_call_count`。这些计数器驱动“强制换工具/强制观察/请求用户输入”等恢复策略。

角色分工靠 prompt 与阶段目标，不靠独立 Agent 会话；子 Agent 通过 `spawn_agent`/`run_parallel_agents` 工具实现（`scope.py` 对 `target`/`targets` 做范围检查）。

## 工具/MCP/技能

### 工具

- `execute`：在 Kali 容器跑 bash，支持管道/重定向；输出目录约定 `/workspace/<target>/output/`。
- `http_observe`：原始 HTTP 观察；`browser_action`：浏览器自动化；`advanced_fuzz`/`quick_fuzz`/`deep_fuzz`：Fuzz；`schemathesis_fuzz`：OpenAPI 模糊测试。
- `caido_*`：Caido 原生操作；`semgrep`：SAST；`dataset_search`：本地 1.09M 记录知识库（可选）。
- `payload_memory`：跳过同目标/参数反复失败的 payload。
- `tool_defs.py` 从 `data/tools.json` 读 schema；如果 `~/.airecon/datasets` 没有 `.db`，就裁掉 `dataset_search`。

### MCP

`mcp.py` 把外部 MCP server 配置到 `~/.airecon/mcp.json`，支持 SSE/stdio、API key/Basic auth、工具名规范化；`mcp_llm_tools(max_servers=10)` 把工具暴露成 `mcp_<server>` 给模型。`scope.py` 会递归检查 `mcp_*` 的 `call_tool` 参数，防止通过 MCP 绕过范围。

### 技能

`proxy/skills/` 下按 ctf、frameworks、payloads、postexploit、protocols、reconnaissance、technologies、tools、vulnerabilities 分类，固定 SHA 中可见 141 个技能 Markdown 文件；README 声称 57 个内置技能与 289 个 keyword→skill 自动映射。技能通过 `executors_skill_loader.py` 按关键词加载。另有 `airecon-dataset` 可选知识库（SQLite FTS5）。

## 记忆与知识

- **SQLite**：`~/.airecon/memory/airecon.db`，WAL + NORMAL，保存 sessions、findings、patterns、target intel、tool usage、model performance、skill usage、attack-chain discoveries。
- **全局学习**：`~/.airecon/learning/global_learning.json`，存工具性能、策略模式、观察日志、蒸馏洞察。
- **按目标记忆**：`~/.airecon/memory/by_target/`，存 endpoints、vulns、WAF bypass、敏感参数、auth endpoints。
- **payload 记忆**：`workspace/<target>/payload_memory.json`。
- **冷启动**：没有历史时用 `tech_correlations` 静态数据集注入 knowledge brief；之后每 4 轮重注入，每 6 轮关联。
- **verified-only**：只有 verified/high-confidence finding 进入跨会话 brain，避免误报自我强化。

## 证据/流量/报告

- **证据**：每个 finding 要求 title、description、target、poc_description、poc_script_code；缺一项就校验失败。
- **CVSS**：`reporting.py` 用 `cvss` 库构造 CVSS:3.1 向量，计算 base score/severity；库缺失时返回 `unknown`，不伪造分数。
- **流量**：Caido 作为原生代理，支持 list/replay/automate/findings/scope/sitemap/intercept；HTTP 观察工具补充原始请求/响应。
- **审计**：`audit_log_enabled` 默认 true，命令/请求写 `~/.airecon/audit/audit.jsonl`；`scope_enforcement` 可选 off/warn/block。
- **报告**：Markdown/JSON，含 CVSS、PoC、证据；`notify_webhook_url` 可 POST 摘要，`COMPLETE.json` 标记完成。

## 沙箱/权限/安全

### Docker

`docker.py` 的 `start_container` 参数：

```text
docker run -d --name <name>
  --network host
  -v <workspace>:/workspace
  --cap-add=NET_RAW
  --cap-add=NET_ADMIN
  --memory=<limit> --memory-swap=<limit>
  <kali-image>
```

镜像基于 `kalilinux/kali-rolling:latest`，容器内用户为 `pentester`。注意：固定 SHA 中没有 `--cap-drop`、`--read-only`、`--pids-limit`、`--security-opt no-new-privileges`；`--network host` 让容器与宿主共享网络栈。这适合“本机 Kali 工具链”场景，但不是强隔离边界。

### 范围

`ScopeGuard` 支持 allowlist/denylist、`*` 通配、warn/block 两种模式；`check_host` 先查 deny 再查 allow；`check_command` 从命令行提取 host/URL；`check_tool` 对 `schemathesis_fuzz`、`http_observe`、`browser_action`、`advanced_fuzz`、`caido_send_request`、`caido_automate`、`spawn_agent`、`run_parallel_agents` 的特定字段做检查；`mcp_*` 的 `call_tool` 参数递归检查。

### 权限

- `allow_destructive_testing` 默认 false；`command_timeout` 默认 900 秒。
- `tool_health_probe_binaries` 默认探测 nuclei/nmap/ffuf/httpx/katana/subfinder/sqlmap。
- 审计日志默认开启；scope 默认 `warn`，不是 `block`。
- 容器以 `pentester` 运行，但 Docker 参数允许 `NET_RAW`/`NET_ADMIN` 与 host 网络，能进行原始包与端口扫描。

## UI/API/部署

- **UI**：Textual TUI（`tui/app.py`），带 chat、workspace、file preview、status、path completer。
- **API**：无公开 REST API；内部 `proxy/server.py` 提供 Agent/工具服务；Caido 通过 GraphQL 访问。
- **部署**：`scripts/install.sh` 一键安装（Poetry、wheel、`~/.local/bin`）；`pyproject.toml` + `requirements.txt`；Docker 镜像 `airecon/containers/Dockerfile`。
- **配置**：`~/.airecon/config.yaml`，首次运行自动生成；支持 `llm_provider: openai|anthropic`、`scan_profile`、`scope_*`、`audit_log_enabled`、`docker_memory_limit`、`proxy_host/port`。
- **离线**：本地 gateway + Ollama/vLLM 可完全离线；reasoning 支持运行时自动探测，后端对 `reasoning_effort` 返回 400 时剥离并记住。

## 重要分支

固定 SHA 下共 4 个分支：default 1、other 3。

| 分支 | tip | ahead/behind | 变更 | 工作假设 |
|---|---|---:|---|---|
| `main` | `e5bb22b5089f21c73472461795abfe6b1f3f9b8f` | 0 / 0 | — | v1.7.1-beta 主线 |
| `airecon-openai` | `020ac8dd8129c698873da5d7eb7a9f66a0476a34` | 0 / 1 | 0 | OpenAI 适配分支，落后 1 个提交，可能已合入 |
| `gh-pages` | `992ff4b662e358d90782fba417a2817c38fb1d03` | 0 / 0 | 0 | 文档站点 |
| `pikpikcu/airecon` | `b9539a99ad7adb82d9efbda166db9f423ba91185` | 0 / 34 | 0 | 个人旧线，落后 34 个提交 |

分支信息量低；`airecon-openai` 只有 1 个提交差距，说明 OpenAI 适配已进主线。

## ARTEX 映射表

| 外部机制 | ARTEX 模块 | 现状 | 差距 | 建议 | 证据 |
|---|---|---|---|---|---|
| RECON→ANALYSIS→EXPLOIT→REPORT 软阶段 | `agent/`、`goaltext/` | ARTEX 有 goals/intents 与阶段概念 | 缺少阶段目标注入与周期性阶段评估 | 把阶段目标做成可注入 prompt，不硬阻断 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/agent/pipeline.py#L36-L50` |
| 单 Agent + mixin 状态机 | `agent/` | ARTEX 有 mainagent/worker | 缺少 anti-loop/supervision 计数器族 | 先加 stagnation/no-tool 计数器与恢复策略 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/agent/loop.py#L108-L120` |
| Kali Docker `execute` | `sandbox/`、`toolrunner/` | ARTEX 有 sandbox 与 toolrunner | 缺少“预装工具链容器”分发 | 可做可选 Kali 镜像，但必须补 cap-drop/read-only | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/docker.py#L437-L461` |
| ScopeGuard allow/deny + 工具参数检查 | `guard/`、`intercept/` | ARTEX 有 target gate | 缺少对 MCP 参数的递归范围检查 | 复用其 `mcp_*` 递归检查 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/scope.py#L47-L74` |
| SQLite 记忆 + verified-only | `session/`、`knowledge/` | ARTEX 有 session 与知识库 | 缺少工具性能/目标画像的 SQLite 表 | 先做 tool usage + target intel 两张表 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/memory.py#L13-L99` |
| Caido 原生代理工具 | `traffic/`、`intercept/` | ARTEX 有 recording proxy 与 intercept | 缺少 Caido GraphQL 适配 | 不必接 Caido，借其 replay/automate 语义 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/caido_client.py#L22-L91` |
| MCP 动态工具 `mcp_<server>` | `mcpx/`、`mcphttp/` | ARTEX 有 MCP 客户端 | 缺少工具名前缀与最多 server 数限制 | 统一命名与配额 | `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/mcp.py#L17-L104` |

> 表中证据均为固定 SHA 下的可回读行号；完整列表见下节。

## 采用建议

1. **阶段目标注入 + 周期评估**最容易借：不需要重写 Agent，只要把 RECON/ANALYSIS/EXPLOIT/REPORT 的目标做成可注入 prompt，并在固定轮次做自评。
2. **anti-loop 计数器族**值得移植：`_no_tool_iterations`、`_stagnation_iterations`、`_consecutive_same_approach`、`_last_evidence_count` 能直接减少“反复跑同一个工具”的浪费。
3. **ScopeGuard 的 MCP 递归检查**是 ARTEX 可以立即补的：`mcp_*` 的 `call_tool` 参数是常见绕过点。
4. **Kali 镜像可选，但不要照搬默认参数**：`--network host` + `NET_RAW`/`NET_ADMIN` 适合本机实验，不适合作为 ARTEX 默认沙箱；至少补 `--cap-drop ALL`、`--read-only`、`no-new-privileges`、非 root。
5. **许可证**：MIT，允许移植；但 `proxy/skills/` 与数据集有独立来源，移植前要逐项确认。

## 证据索引

- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:README.md#L17-L19` — OpenAI-compatible + Kali + Caido + pipeline + TUI 定位。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:README.md#L66-L92` — 四阶段流水线与记忆/学习机制。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:README.md#L294-L300` — MCP 动态工具 `mcp_<server>`。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/agent/pipeline.py#L36-L50` — PipelinePhase 与阶段顺序。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/agent/loop.py#L108-L120` — AgentLoop 的 mixin 组合。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/docker.py#L18-L46` — `execute` 工具 schema 与 Kali 沙箱说明。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/docker.py#L437-L461` — `docker run` 参数：host network、NET_RAW/NET_ADMIN、memory limit。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/scope.py#L47-L74` — ScopeGuard allow/deny 与命令检查。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/memory.py#L13-L99` — SQLite 记忆库路径与 schema 初始化。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/caido_client.py#L22-L91` — Caido GraphQL 客户端与 guest login。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/mcp.py#L17-L104` — MCP 配置路径、服务名规范化、服务器添加。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/reporting.py#L23-L55` — CVSS 3.1 计算与降级。
- `pikpikcu/airecon@e5bb22b5089f21c73472461795abfe6b1f3f9b8f:airecon/proxy/agent/tool_defs.py#L18-L30` — 工具定义组装与 dataset 裁剪。