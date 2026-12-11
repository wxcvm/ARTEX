---
id: agentzero
name: "Agent Zero"
tier: A
repo: "https://github.com/agent0ai/agent-zero"
pinned_sha: "a6e41ca5330af21371f15fc62798f09f0393eedb"
license: "MIT"
status: ok
family: [general-agent, harness, web-ui]
capabilities:
  recon: 1
  web: 1
  api: 1
  network: 1
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 1
  evidence: 1
  reporting: 1
  knowledge: 2
  sandbox: 2
  ui: 3
  benchmark: 0
  mcp: 3
  skills: 3
confidence: code_verified
---

# Agent Zero

固定提交 `a6e41ca5330af21371f15fc62798f09f0393eedb`（main，2026-11-20）。许可证 MIT（`LICENSE`）。分支 6 个：main/default 1，`v3`（ahead 357、behind 0、1470 文件变更）、`development`、`testing`、`ready`、`codex/plugin-a0-version-compatibility`。仓库规模 3368 个文件。

## 结论摘要

- 定位不是渗透工具，而是**通用自主 Agent**：README 一句话——“Give your agent a full Linux computer”（`README.md#L6`）；渗透能力通过 `agents/hacker/` 这一 profile 与工具/插件注入，而不是内置。
- 骨架极薄、插件极厚：核心只有 `agent.py`（1614 行）＋ `initialize.py`/`run_ui.py`；其余由 **50 个插件**、**82 个 API handler**、**71 个 prompt 片段**、**8 个 skill** 组成。所有行为扩展都走 `extension.call_extensions_async(...)` 的命名钩子，而不是改核心。
- 执行模型是**双层 while 循环**：外层 `monologue()`（一段任务）内嵌内层 message loop（一次 LLM 调用 + 工具执行），由 `response` 工具显式 `break_loop` 收尾（`agent.py#L396-L412`）。
- 工具是**文件即工具**：`tools/*.py` 里定义 `Tool` 子类，配一份同名 `*.py.dox.md` 契约文档；插件可以带自己的 `tools/`（`tools/AGENTS.md#L10-L25`）。
- 层级 Agent 是内建能力：`call_subordinate` 工具按 profile 名创建子 Agent、注册到父上下文、共享 SSH/资源，形成“上级-下级”递归结构（`tools/call_subordinate.py#L1-L58`）。
- 记忆是**每 agent 一套 FAISS 向量库**，分 `MAIN`/`FRAGMENTS`/`SOLUTIONS` 三个 Area，配 consolidation 与 quality 模块（`plugins/_memory/helpers/memory.py#L41-L60`）。
- MCP 双向：既做客户端（stdio/SSE/streamable-http 三种 transport，`helpers/mcp_handler.py#L1-L42`），也做服务端（`helpers/mcp_server.py`），并有 `/api/mcp_*` 五个管理接口。
- 鉴权是**可选**的：`requires_auth` 在未配置凭据哈希时直接放行（`helpers/api.py#L175-L185`），配合默认 `localhost:5000`（`helpers/runtime.py#L171-L175`）；一旦对公网开放且未设密码，即等价于“任意人可操作宿主 Linux”。
- 对 ARTEX：这是最完整的“通用 Agent 宿主”参考实现——插件/扩展钩子、prompt 片段拼装、工具契约、记忆分层、Web UI 与 API 分层，几乎每一层都能对照 ARTEX 现状找差距。

## 架构与执行流

```text
run_ui.py -> UiServerRuntime(uvicorn) -> api/<handler>.py (82) -> Agent / ApiHandler 基类
                                          |
                                   AgentContext (user/task/background)
                                          |
              agent.py: monologue()  ->  message loop  ->  call_chat_model()
                                          |                     |
                                   extension hooks      tool extraction (stream)
                                          |                     |
                              plugins/*/extensions/       tools/*.py -> Response
```

一次任务的实际顺序（`agent.py#L396-L520`）：

1. 外层 `while True`：`loop_data = LoopData(user_message=...)`，触发 `monologue_start`。
2. 内层 `while True`：`message_loop_start` → `prepare_prompt`（拼 system + history + extras）→ `before_main_llm_call`。
3. 流式回调 `reasoning_stream_chunk` / `response_stream_chunk` 每块都过一遍扩展链（可屏蔽、可改写），同时在流里做 `extract_tool_request(full)`。
4. 工具请求解析后进 `process_tools`，逐个 `get_tool(...)` 实例化并 `await tool.execute(...)`，回写 `hist_add_tool_result`。
5. `response` 工具返回 `break_loop=True` 时跳出内层循环；无新用户消息则退出外层。

中断/暂停是一等公民：`handle_intervention()` 在每个 LLM 调用与每个流块前调用，`wait_if_paused()` 由 UI 的暂停按钮驱动（`agent.py#L1097-L1120` 区段）。

## Agent 角色与编排

- **Agent 实例与上下文**：`AgentContext`（`AgentContextType.USER/TASK/BACKGROUND`）承载 id/name/log/agent0，`AgentContext._contexts` 是进程级注册表，带 `RLock`（`agent.py#L50-L70`）。
- **层级编排**：`call_subordinate` 是唯一“编排工具”。它校验 profile 名（不在 `subagents.get_available_agents_dict(project)` 里则抛可修复异常）、创建子 Agent、`_register_subordinate` 写入父的 `_subordinates`、并回填 `parent_context_id/parent_agent_number/parent_context_kind/subordinate_slot` 等身份键（`tools/call_subordinate.py#L12-L58`）。
- **并行**：另有 `tools/parallel.py`，让一个 Agent 分叉多个执行体并行跑子任务（[?] 未逐行阅读实现，仅确认工具存在与 `.dox.md` 契约）。
- **内置 profile**：`agents/` 下有 `agent0`、`default`、`developer`、`hacker`、`researcher`、`tiny-local`、`_example` 七个目录；`hacker` 与 `researcher` 是安全/研究向预设，说明“渗透 Agent”在本项目里是**配置**而非代码分支。
- **项目（projects）**：`prompts/agent.protocol.projects.*.md` 与 `helpers/projects.py` 支持多项目隔离；`call_subordinate` 取 profile 时按当前项目过滤（`tools/call_subordinate.py#L21-L26`）。

## 工具 / MCP / 技能

| 层 | 机制 | 规模/证据 |
|---|---|---|
| 工具 | `tools/*.py` 定义 `Tool` 子类，实现 `async execute(...)`，返回 `helpers.tool.Response(message, break_loop)`；每个 `.py` 必须有同名 `.py.dox.md` 契约 | 核心 `tools/` 含 `call_subordinate`、`parallel`、`response`、`skills_tool`、`document_query`、`vision_load`、`knowledge_tool`、`unknown` 与 `browser*` |
| 插件 | 每个插件是 `plugins/_x/` 目录，含 `plugin.yaml` + `tools/` + `prompts/` + `extensions/` + `api/` + `helpers/` + `webui/` | 50 个插件（`_memory`、`_code_execution`、`_browser`、`_desktop`、`_scheduler`、`_mcp` 相关、`_plugins_installer/scan/validator`、`_telegram_integration`、`_whatsapp_integration`、`_email_integration`、`_whisper_stt`、`_kokoro_tts`、`_a2a_chat`、`_a0_acp`、`_a0_connector`…） |
| 扩展钩子 | `extensions/python/<hook>/_NN_name.py`，命名排序即执行顺序；核心 hook 包括 `monologue_start/end`、`message_loop_start/end`、`before_main_llm_call`、`system_prompt`、`reasoning_stream_chunk`、`response_stream_chunk`、`hist_add_tool_result`、`tool_execute_before/after` | 内存插件的 `_10_memory_init`、`_50_recall_memories`、`_91_recall_wait`、`_50_memorize_fragments`、`_51_memorize_solutions` 就是靠 hook 挂进主循环 |
| MCP 客户端 | `mcp` SDK：`stdio_client` / `sse_client` / `streamablehttp_client` 三种 transport，统一进 `ClientSession` | `helpers/mcp_handler.py#L1-L42` |
| MCP 服务端 | `helpers/mcp_server.py` + `api/mcp_server_scan|get_detail|get_log`、`api/mcp_servers_apply|status` | 配置文档 `docs/developer/mcp-configuration.md`、`docs/guides/mcp-setup.md` |
| 技能 | `skills/<name>/`（8 个：a0-create-agent、a0-create-plugin、a0-development、a0-manage-plugin、build-skill、scheduled-tasks、setup-a0-cli 等）+ `tools/skills_tool.py` + `agent.system.skills*.md` 提示片段 | 技能按相关度注入（`agent.system.skills.relevant.md`） |
| Prompt | 71 个片段，`{{ include "..." }}` 递归拼装；`agent.system.main.md` 只是七个 include 的壳 | `prompts/agent.system.main.md#L1-L13` |

## 记忆与知识

- **向量库**：`plugins/_memory/helpers/memory.py` 继承/langchain FAISS 包了一层 `MyFaiss`（补 `get_by_ids`/`get_all_docs`），embedding 配置来自 `_model_config` 插件，索引按 `memory_subdir` 缓存于类属性 `Memory.index`（`#L41-L80`）。
- **三个 Area**：`MAIN`（长期事实）、`FRAGMENTS`（对话碎片）、`SOLUTIONS`（成功解法），由 `monologue_end` 的 `_50_memorize_fragments` / `_51_memorize_solutions` 在任务结束时写入，`message_loop_prompts_after/_50_recall_memories` 在下一轮开始时召回。
- **质量与合并**：`memory_consolidation.py`、`memory_quality.py` 两个 helper 负责去重/合并/打分，配 `prompts/memory.consolidation.{sys,msg}.md`。
- **知识库**：`knowledge/main`（文档导入，`_memory/api/knowledge_reindex.py` 重建索引）与 `knowledge/solutions`，`tools/document_query.py` 做文档检索问答。
- **对话历史**：`helpers/history.py` + `responses_history.py`，按 `agent.system.main.communication*.md` 的格式渲染；还有 `_chat_compaction`、`_context_window` 插件做压缩与上下文计量。
- **时间旅行/备份**：`_time_travel` 插件 + `api/backup_*` 六个接口，可对聊天/配置做快照与回滚。

## 证据 / 流量 / 报告

| 面 | 现状 |
|---|---|
| 证据 | 没有独立证据对象；可回读的是 `Log`（每步 `LogItem`）+ 聊天历史 + `hist_add_tool_result` 落盘的工具输出文件（`extensions.python.hist_add_tool_result._90_save_tool_call_file`） |
| 流量 | `_browser` 插件用 Playwright/浏览器（`lib/browser`、`helpers/browser.py`），`_document_query` 做 RAG；无代理/抓包层 |
| 报告 | 无报告生成器；有 `_office` 插件可产出 docx/xlsx，报告需 Agent 自己写 |
| 可观测 | `api/api_log_get.py`、`plugins/_context_window` 的 token 计量、`_notify_user` 通知 |

## 沙箱 / 权限 / 安全

- **运行隔离**：官方路径是 Docker（`docker/base`、`docker/run`、`DockerfileLocal`、`docker-compose` 相关脚本），Agent 在容器内拿到完整 Linux + 桌面；README 明说“runs in a sandbox, but you can step in”，并通过 A0 CLI Connector 把宿主文件/命令接进容器（`docs/developer/architecture.md#L18-L29`）。
- **认证**：`helpers/api.py` 的 `ApiHandler` 默认 `requires_auth = True`、`requires_csrf = requires_auth`（`#L42-L56`）；但 `requires_auth` 装饰器在**未配置凭据哈希**时直接放行（`#L175-L185`），即“开箱可用、默认无登录”。设置密码后才走 `login.get_credentials_hash()` 比对。
- **CSRF**：`csrf_protect` 校验 session token 与 `X-CSRF-Token`/`csrf_token_<runtime_id>` cookie 双值相等，缺失即 403（`#L190-L201`）。
- **默认暴露面**：`WEB_UI_HOST` 默认 `localhost`、端口默认 `5000`（`helpers/runtime.py#L171-L175`、`run_ui.py#L31-L41`）；另有 `run_tunnel.py` + `helpers/cli_tunnel.py`/`cloudflare_tunnel.py` 做内网穿透，`TUNNEL_API_PORT` 默认 55520（`runtime.py#L178-L184`）——**这条隧道是本项目最大的默认风险面**。
- **工具层约束**：`tools/AGENTS.md` 要求工具“在记录/返回/存储输出前 mask 或 sanitize 秘密”，并禁止未在契约里声明的破坏性文件/网络动作（`#L16-L20`）。这是文档约束，不是运行时强制。
- **插件治理**：`_plugin_scan`、`_plugin_validator`、`_plugin_installer` 三个插件构成插件供应链检查/安装/校验链；`docs/developer/sharing-and-safety.md` 是配套说明。
- **Agent 自身威胁面**：`_infection_check` 插件存在，暗示作者把“提示注入/被感染”当作一类需要检测的运行时风险（[?] 未读实现）。

## UI / API / 部署

- **Web UI**：`webui/` 是原生 JS 单页（`index.js`、`components/`、`js/`、`vendor/`、`safe.html`、`splash.html`、`sw.js`），支持 PWA；插件可注入 `webui/` 资源（如 `_memory` 的 dashboard、sidebar 入口）。
- **API**：82 个 handler，全部 `ApiHandler` 子类，一个文件一个端点（`api/chat_create.py`、`api/api_message.py`、`api/mcp_servers_apply.py`…），配 `.dox.md` 契约。路由与 WS 由 `helpers/ui_server.py` 注册（`run_ui.py#L31-L41`）。
- **WebSocket**：`docs/developer/websockets.md`；流式 token 通过 `streaming_agent` 广播（`agent.py#L411`）。
- **部署**：Docker 优先（`install.sh`/`setup.sh`、`docker-compose`），桌面端走 A0 Launcher；也可 `run_ui.py` 直跑。模型层经 `conf/model_providers.yaml` 与 litellm 风格的 provider 抽象配置。
- **外部通道**：Telegram/WhatsApp/Email 三个集成插件 + A2A（`_a2a_chat`、`helpers/fasta2a_server.py`）+ ACP（`_a0_acp`）——Agent 可以被远端消息驱动，这同时是能力也是攻击面。

## 重要分支

| 分支 | ahead/behind | 变更规模 | 观察 |
|---|---|---|---|
| `v3` | 357/0 | 1470 文件，dirs: plugins/tests/helpers/webui/docs/docker/api/extensions | 下一代主线：几乎重写插件、API、Web UI 与上下文窗口；`#1917` 合入 context-window 输出提速 |
| `codex/plugin-a0-version-compatibility` | 1/1 | 25 文件（plugins/skills/docs/tests/helpers） | 安装前对旧版插件做版本兼容告警 |
| `development` | 0/835 | 0 | 已完全落后于 main，无法直接 rebase |
| `testing` | 0/1291 | 0 | 同上，历史遗留 |
| `ready` | 0/1 | 0 | 发布前同步点 |
| `main` | 0/0 | — | 本页固定点 |

[?] `v3` 的 1470 个变更文件未逐目录比对；上表的“下一代主线”判断来自分支名、提交标题与 dirs_changed 分布。

## ARTEX 映射表

| ARTEX 关注点 | Agent Zero 对应物 | 可迁移度 | 说明 |
|---|---|---|---|
| 通用 Agent 主循环 | `monologue()` 双层循环 + `response` 收尾 | 高 | 结构简单可读，适合作为 ARTEX 循环的对照基线 |
| 扩展机制 | `extensions/python/<hook>/_NN_*.py` + `call_extensions_async` | 高 | “文件名即钩子即顺序”的零注册表设计，比事件总线更易审计 |
| Prompt 拼装 | 71 片段 + `{{ include }}` 递归 + 环境/协议/工具分区 | 高 | ARTEX 可直接采用“片段 + include”而不是长字符串模板 |
| 工具契约 | `Tool` 基类 + `*.py.dox.md` 双文件 | 高 | 每个工具强制一份契约文档，正合 ARTEX 的“可回读”要求 |
| 层级 Agent | `call_subordinate` + profile 校验 + 父子身份键 | 高 | 与 ARTEX 的 Team/子代理模型同构，可直接借鉴身份字段命名 |
| 记忆 | FAISS + MAIN/FRAGMENTS/SOLUTIONS + consolidation | 中 | 分层记忆思路可用；FAISS 依赖与并发（类级 index 缓存）需重写 |
| MCP | 客户端三种 transport + 服务端 + 管理 API | 高 | 现成的 MCP 双向实现参考 |
| 插件/技能 | `plugin.yaml` + tools/prompts/extensions + `skills/` | 高 | 插件与技能的边界划分可直接映射 ARTEX 的模块分层 |
| 安全 | 可选登录 + CSRF + 隧道 + 插件扫描 | 中 | 默认无登录 + 隧道默认开启，必须反向处理 |
| UI | 原生 JS Web UI + WS 流式 + PWA | 中 | 只作交互范式参考 |

## 采用建议

1. **照抄扩展钩子设计**：`extensions/python/<hook>/_NN_*.py` 的“目录名即钩子、文件名前缀即顺序、无注册表”方案，是 ARTEX 加功能时最省心的扩展点；配合每个 hook 的 `EventHandler` 签名文档即可。
2. **工具双文件契约**：`tools/x.py` + `tools/x.py.dox.md` 强制成对，等价于 ARTEX 的“工具必须有契约与验证指引”。可写脚本在 CI 校验配对。
3. **Prompt 片段化**：把 ARTEX 的系统提示拆成 `role/specifics/environment/communication/solving/tips` 六段 + `include`，比单文件长提示更易 diff 与复用。
4. **层级 Agent 身份键**：直接借 `parent_context_id`/`parent_agent_number`/`parent_context_kind`/`subordinate_slot` 这组字段，能让“子 Agent 属于谁、在哪一层”在日志与审计里自解释。
5. **记忆分层可借、实现需重做**：MAIN/FRAGMENTS/SOLUTIONS 三分法与 consolidation 触发器值得保留；`Memory.index` 类级缓存 + FAISS 单机存储不适合 ARTEX 的多租户/多任务并发，建议改为按 run 隔离的向量库 + 显式 TTL。
6. **安全反向处理**：ARTEX 若内嵌 Web UI，必须做到“默认要求登录 + 隧道显式开关 + MCP 服务端默认只绑 loopback”，不要复刻 Agent Zero 的“未配置即放行”。

## 证据索引

1. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:agent.py#L396-L412` —— `monologue()` 外层/内层双层循环与 `monologue_start`、`message_loop_start` 钩子。
2. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:agent.py#L50-L70` —— `AgentContextType`（user/task/background）与 `AgentContext` 进程级注册表。
3. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:tools/AGENTS.md#L10-L25` —— 工具必须继承 `helpers.tool.Tool`、返回 `Response(break_loop=...)`、每个 `.py` 配 `.py.dox.md`。
4. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:tools/call_subordinate.py#L1-L58` —— 层级 Agent：profile 校验、`_subordinates` 注册、父子身份键。
5. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:plugins/_memory/helpers/memory.py#L41-L80` —— `MyFaiss` 封装、`Memory.Area` 三分类、按 `memory_subdir` 的索引缓存。
6. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:plugins/_memory/plugin.yaml#L1-L8` —— 插件清单与 `per_project_config`/`per_agent_config` 开关。
7. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:helpers/api.py#L42-L56` —— `ApiHandler` 默认 `requires_auth=True`、`requires_csrf=requires_auth`。
8. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:helpers/api.py#L175-L203` —— `requires_auth` 未配置凭据即放行；`csrf_protect` 双值校验。
9. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:helpers/runtime.py#L171-L184` —— `WEB_UI_PORT` 默认 5000；`TUNNEL_API_PORT` 默认 55520。
10. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:run_ui.py#L1-L45` —— uvicorn + `UiServerRuntime` 注册 HTTP 路由与 transport。
11. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:helpers/mcp_handler.py#L1-L42` —— MCP 客户端三 transport（stdio/sse/streamable-http）。
12. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:prompts/agent.system.main.md#L1-L13` —— 系统提示由七个片段 `include` 组成。
13. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:docs/developer/architecture.md#L1-L32` —— 架构文档为 DeepWiki 指针 + 实用入口表（本页结构与结论均以源码为准）。
14. `agent0ai/agent-zero@a6e41ca5330af21371f15fc62798f09f0393eedb:README.md#L6-L8` —— 定位声明“a full Linux computer”，沙箱内运行、可接入宿主文件。
15. `local:D:/渗透/ref-index/repos/agent0ai__agent-zero.git` —— 分支 tip 与计数（`docs/reference/branches/agentzero.tsv`）来自该 bare 缓存的 `ls-tree`/`for-each-ref`，未执行仓库代码。
