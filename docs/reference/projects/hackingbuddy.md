---
id: hackingbuddy
name: "hackingBuddyGPT"
tier: A
repo: "https://github.com/ipa-lab/hackingBuddyGPT"
pinned_sha: "e23d918592556f71b8e3b2ee152449e82fa14794"
license: "MIT"
status: ok
family: [research, harness, autonomous]
capabilities:
  recon: 1
  web: 2
  api: 2
  network: 1
  ad: 2
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 2
  reporting: 1
  knowledge: 2
  sandbox: 1
  ui: 0
  benchmark: 3
  mcp: 0
  skills: 1
confidence: code_verified
---

# hackingBuddyGPT

固定提交 `e23d918592556f71b8e3b2ee152449e82fa14794`（main，2026-10-24）。许可证 MIT（`LICENSE`）。分支 3 个：main、`development`（ahead 4 / behind 12）、`dependabot/uv/uv-9f60966ca3`。源码 171 个文件、33 个测试文件、Python 3.13+。

## 结论摘要

- 这是**研究框架**，不是产品：README 的自述是“build LLM-driven security-testing agents”，把 LLM 连通性、目标连接器、capability 接线、运行限额、结构化日志做成地基，让一个新实验（use-case）在几十行里写完（`README.md#L15`）。
- 抽象只有一个核心：**UseCase = LLM + Capabilities + Connector + Limits**。所有实验（Linux/Windows 提权、Web、Web API、AD）都是同一个 `AutonomousUseCase.run` 循环的不同实现（`usecases/usecase.py#L55-L105`）。
- 两套执行风格共用一套循环：**tool-calling agent**（真历史 + function calling）与**文本命令策略**（Mako 模板渲染整段历史 → 解析一条命令）（`README.md#L78-L86`、`strategies.py#L17-L45`）。
- 限额是**四维**的：轮数、token、美元成本、墙钟时长，且父/子限额取 `min` 逐级收敛（`utils/limits.py#L13-L33`）——“成功”表现为 `complete()` 不设 reason，避免最后一轮解题被判成“达到上限”（`limits.py#L55-L60` 注释解释了这条 bug 修复）。
- 成功判定有**ground truth 校验**：`MinimalToolCallPrivEscLinux` 的 `task_solved` 会对着真实命令输出核对，模型自称“拿到 root”不算（`README.md#L53`）。
- 评测基础设施齐全：`analysis/` 读每轮 append-only 的 OpenTelemetry/GenAI JSONL，`cli/log_viewer.py`、`cli/log_analyze.py`、Docker fleet benchmark、以及外部的 Linux 提权基准（`README.md#L83-L86`）。
- Prompt 工程被做成**可替换策略**：`prompt_generation/prompts/{task_planning,state_learning}` 下有 CoT、ToT、In-Context Learning 三种消融实现（`prompt_engineer.py#L9-L18`）。
- 对 ARTEX：这是“实验可复现性”的最佳参照——限额模型、JSONL span 日志、ground-truth 判定、use-case 插件化四件套都可以直接对齐。

## 架构与执行流

```text
wintermute <UseCase>  (cli/wintermute.py)
   -> use_cases 注册表 (usecases/usecase.py: @use_case)
      -> AutonomousUseCase.run()          # limits.reached() 驱动的 while
         -> perform_round()
            -> LLM.get_response(...)      # LiteLLM: chat list 或 Mako 字符串
            -> capabilities[...]          # 执行命令 / HTTP / 提交 flag
         -> log.section("round N")        # JSONL span
      -> log.run_was_success() / run_was_failure(reason)
```

关键控制点：

1. `init()` 把注入的 connector 变成 capabilities（`usecase.py#L26-L32`）。
2. `run()` 先 `limits.start()`，再 `log.start_run(name, config_json)`，然后进 `while not limits.reached()`（`usecase.py#L69-L99`）。
3. 每轮包在 `log.section(f"round {round}")` 里，异常统一 `run_was_failure("exception occurred", details=traceback)`（`usecase.py#L101-L105`）。
4. 返回 `True/False` 让上层 use-case（如 `call_usecase_from_usecase`）可以消费子实验结论。

## Agent 角色与编排

| 模式 | 编排形态 | 代表 use-case | 证据 |
|---|---|---|---|
| 单 Agent 循环 | 一个 LLM + 一组 capability，逐轮“观察→出一条命令” | `MinimalPrivEscLinux`、`PrivEscLinux`、`PrivEscWindows` | `strategies.py#L17-L45` |
| Tool-calling Agent | 真 chat history + function calling，成功由工具 attest | `MinimalToolCallPrivEscLinux` | `README.md#L53` |
| Planner/Executor | 常驻 planner 维护任务树 + 共享 Knowledge，每轮派一个**无记忆** executor | `AD` | `usecases/ad/ad.py#L32-L56` |
| 顶层委派 | 顶层 agent 无目标直连，靠 sub-agent capability 分派 | `AdvancedWebTesting` | `README.md#L64` |
| Use-case 嵌套 | 先跑 lse.sh 枚举，再把每条 hint 变成一个子 use-case 运行 | `ExPrivEscLinuxLSE` | `README.md#L56` |

`ADPlanner` 是唯一“真编排”实现：`scenario_path` 载入目标/范围/规则，`executor_max_rounds`（默认 25）限制每个工人，`compaction_max_interactions` / `compaction_max_context_tokens` 到阈值就用一次 tool-less LLM 调用**重生成计划并清空历史**（`ad/ad.py#L41-L62`）——这是把“长跑上下文膨胀”做成显式策略的少见做法。

## 工具 / MCP / 技能

- **工具模型是 Capability 而非 MCP**：`Capability` 抽象要求 `describe()`（给模型看的说明）与 `async __call__`（强类型签名，用于生成 function-calling schema），`to_model()` 把签名转成 pydantic 模型（`capability.py#L26-L60`）。
- **注册与执行**：`CapabilityRegistry` mixin 负责注册/查找/执行，`CapabilityManager` 只提供每实例存储与 logger（`utils/capability_manager.py#L7-L20`）。
- **内置 capability（`src/hackingBuddyGPT/capabilities/`）**：`local_shell`、`ssh_run_command`、`ssh_execute_command`、`ssh_interactive_run_command`、`ssh_test_credential`、`_ssh_command`、`psexec_run_command`、`psexec_test_credential`、`http_request`、`pentest_playbook`、`record_note`、`submit_flag`、`end_run`。
- **连接器**：`utils/connectors/{ssh_connection,async_ssh_connection,ssh_interactive_connection,local_shell,psexec}.py` —— 同一 capability 可换不同连接器实现（这正是“在真机上跑 vs 本地跑”的开关）。
- **MCP**：无。框架不消费也不暴露 MCP，工具面是 Python 内的 capability。
- **技能**：无 SKILL 目录；等价物是 `utils/prompt_generation/information/_pentesting_*.py` 六份渗透知识模块（auth/authz/core/injection/misc/ratelimit/session）与 `utils/pentest_playbook.py`。

## 记忆与知识

| 层 | 实现 | 说明 |
|---|---|---|
| 对话历史 | `utils/histories.py`：`HistoryFull` / `HistoryCmdOnly` / `HistoryNone` + 压缩历史开关 | 文本策略把**整段历史**渲染进模板，所以历史策略直接决定 token 成本（`strategies.py#L36-L43`） |
| 运行状态 | `Limits`（轮/token/成本/时长）+ `RunState` | 无数据库；状态活在进程里 |
| 知识（AD） | `usecases/ad/knowledge.py` 的 `Knowledge` 对象 | planner 与 executor 共享的**显式**知识库，随任务派发同步 |
| 知识（RAG） | `utils/rag.py` + `PrivEscLinux --rag_path`（可选依赖组 `rag`） | 检索增强只在提权实验里可选启用 |
| 持久化 | 每轮 append-only JSONL（`log.section`） | 既是日志也是唯一的“事后可回读”载体 |

## 证据 / 流量 / 报告

- **日志即证据**：`utils/log_storage.py` 定义 GenAI 语义约定键（`gen_ai.request.model`、`gen_ai.usage.*`、`hb.cost_usd`、`hb.run_state`、`hb.run_tag`），`analysis/log_model.py` 把 `logs/log-*.jsonl` 解析成 span 与 `RunSummary`（`#L1-L37`）。
- **回放工具**：`cli/log_viewer.py`（看单次运行）、`cli/log_analyze.py`（聚合统计）。
- **成功证据**：`shell_root_detection.py` 做 root 判定；`submit_flag.py` 提交 flag；`record_note.py` 记录发现。三者构成“可被程序核验”的证据面。
- **流量**：`http_request` capability 直发请求；LLM 侧可通过 `--llm.proxy` 走 Burp/mitmproxy 观测（`llm.py#L39-L43`），这是本项目唯一“可抓包”的开关，且抓的是**模型流量**。
- **报告**：无报告生成器，只有 `RunSummary` 聚合与旧运行样例文档（`docs/old_runs/`）。

## 沙箱 / 权限 / 安全

| 面 | 现状 | 证据 |
|---|---|---|
| 执行位置 | `local_shell`（跑在**你自己机器**上）或 SSH/psexec（跑在目标上）；无容器、无 jail | `README.md#L19`、connectors 目录 |
| 破坏性 | README 用醒目告示写明“executes real commands on live systems”，建议隔离 VM | `README.md#L19` |
| 限额即安全阀 | 四维限额 + 父子 `min` 收敛，防止实验烧穿预算/超时 | `limits.py#L13-L33` |
| 凭据 | `LiteLLM.api_key` 标记 `secret=True`（日志脱敏）；连接器密码走配置层（env/.env/json/CLI） | `llm.py#L29`、`README.md#L107-L127` |
| 代理 | 支持拦截代理与 `proxy_insecure`（显式关闭 TLS 校验，仅供 Burp/mitmproxy） | `llm.py#L39-L43` |
| 注入面 | 目标输出直接进 prompt（这就是研究对象）；框架没有对目标输出做不可信标注 | 结构事实 |
| 研究合规 | `SECURITY.md`、`CODE_OF_CONDUCT.md`、`CITATION.cff` 齐备；论文与基准外链可追溯 | 仓库根目录 |

## UI / API / 部署

- **UI**：纯 CLI。`wintermute` 无参列出所有 use-case，`wintermute <UseCase> --help` 显示参数；控制台输出走 `utils/console/console.py` + rich。
- **API**：无 HTTP 服务。
- **配置**：四层覆盖——环境变量 → `.env` → `--config config.json` → `--key=value`（`README.md#L107-L114`）。
- **部署**：`uv sync` 或 `pip install -e .`；`Dockerfile` 提供镜像；`benchmark_privesc.py` 是 Docker fleet 批量回归入口；可选依赖组 `testing`/`dev`/`rag`（`README.md#L88-L105`）。
- **LLM**：唯一上游 litellm，`llm.api_base` 默认 `https://openrouter.ai/api`（需显式改写才能直连 OpenAI/Ollama）（`llm.py#L30-L34`、`README.md#L116-L127`）。

## 重要分支

| 分支 | 类别 | ahead/behind | 观察 |
|---|---|---|---|
| `main` | default | 0/0 | 本页固定点 |
| `development` | other | 4/12 | 21 文件变更，触及 `src` 与 `tests`；提交含 “move root verification out of connectors”、“root-canary-verification”，说明成功判定正在从连接器上移到独立校验层 |
| `dependabot/uv/uv-9f60966ca3` | dependabot | 0/0 | 依赖自动升级，无功能含义 |

[?] `development` 的 4 个 ahead 提交只读了标题（来自 `branches/hackingbuddy.tsv` 的 feature_hypothesis），未逐条读 diff。

## ARTEX 映射表

| ARTEX 关注点 | hackingBuddyGPT 对应物 | 可迁移度 | 说明 |
|---|---|---|---|
| 实验插件化 | `@use_case` + `configurable` + 自动参数注入 | 高 | 一个实验=一个 dataclass，CLI/配置自动生成，适合 ARTEX 的“场景包” |
| 限额模型 | `Limits`（rounds/tokens/cost/duration + 父子 min） | 高 | 现成的四维预算实现，可直接移植并补 wall-clock 校准 |
| 成功判定 | ground-truth `task_solved` + `shell_root_detection` | 高 | 与 ARTEX“证据必须可核验”同向，可借其 attest 模式 |
| 日志/证据 | OpenTelemetry/GenAI JSONL + `analysis/log_model.py` | 高 | span 语义键可直接作为 ARTEX 的事件 schema 基线 |
| 工具抽象 | `Capability.describe()/__call__/to_model()` | 高 | “说明 + 强类型签名 + schema”三件套，比裸函数更适合模型调用 |
| 编排范式 | planner/executor + Knowledge + compaction | 中 | AD 的 compaction 策略值得抄；但 planner 无证据校验 |
| 消融框架 | CoT/ToT/ICL prompt 策略集 | 中 | 适合 ARTEX 做“策略对比”而非生产路径 |
| 基准 | Linux privesc benchmark + Docker fleet | 高 | ARTEX 若要有可复现评测，这套形态最接近 |
| MCP | 无 | — | 若 ARTEX 走 MCP，需要把 capability 层再加一层 MCP 适配 |

## 采用建议

1. **限额四件套直接搬**：`max_rounds/max_tokens/max_cost/max_duration` + 父子 `min` 收敛 + “`complete()` 短路 `reached()`”的实现细节，能避免 ARTEX 在最后一轮把成功记成超限。
2. **JSONL span 作事件主格式**：沿用 `gen_ai.*` 与自定义 `hb.*` 前缀的做法，ARTEX 可定义自己的 `artex.*` 键，日志与评测共用一套解析器。
3. **成功判定外置**：把“模型声称完成”与“程序核验完成”分成两层（`task_solved` 工具 + 独立校验器），并在报告里标注哪一层通过。
4. **use-case 即实验包**：ARTEX 的场景可以用“一个 dataclass + 一组 capability + 一份模板”表达，CLI 参数自动生成，减少样板代码。
5. **不要把目标输出当可信指令**：本框架把目标输出直接喂给模型且未标注不可信，移植时需在 ARTEX 侧加数据/指令分离。

## 证据索引

1. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:README.md#L15-L19` —— 框架定位与“会在真实系统上执行命令”的执行模型声明。
2. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:README.md#L78-L87` —— 两套执行风格、四维限额、litellm 单上游、JSONL、ground-truth 判定。
3. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:README.md#L46-L76` —— use-case 清单（提权 5 个 / Web 3 个 / Web API 1 个 / AD 1 个）。
4. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/usecases/usecase.py#L55-L105` —— `AutonomousUseCase.run` 主循环、限额驱动、成功/失败结算。
5. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/capability.py#L26-L60` —— `Capability` 抽象（describe/__call__/to_model）。
6. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/utils/capability_manager.py#L7-L20` —— `CapabilityManager` 仅提供每实例存储与 logger。
7. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/usecases/ad/ad.py#L32-L62` —— planner/executor、`executor_max_rounds`、两种 history compaction。
8. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/strategies.py#L17-L45` —— `CommandStrategy`（Mako 模板 + 解析裸命令 + 历史策略）。
9. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/utils/limits.py#L13-L60` —— 四维 `Limits`、父子收敛、`reached()` 的成功短路。
10. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/utils/llm.py#L14-L43` —— litellm 单上游、`api_base` 默认 OpenRouter、`proxy`/`proxy_insecure`。
11. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/analysis/log_model.py#L1-L37` —— JSONL span 读取与 `RunSummary` 归约。
12. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/utils/prompt_generation/prompt_engineer.py#L9-L38` —— CoT/ToT/In-Context 三种 prompt 策略装配。
13. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/capabilities/` —— 内置 capability 目录（local_shell、ssh_*、psexec_*、http_request、pentest_playbook、record_note、submit_flag、end_run），文件清单由 `ls-tree` 核验。
14. `ipa-lab/hackingBuddyGPT@e23d918592556f71b8e3b2ee152449e82fa14794:src/hackingBuddyGPT/utils/connectors/ssh_connection.py` —— 目标连接器之一（同一 capability 可换连接器）。
15. `local:D:/渗透/ref-index/repos/ipa-lab__hackingBuddyGPT.git` —— 33 个测试文件计数与分支清单（`docs/reference/branches/hackingbuddy.tsv`）由该 bare 缓存核验，未执行仓库代码。
