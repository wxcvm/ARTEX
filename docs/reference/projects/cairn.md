---
id: cairn
name: "Cairn"
tier: A
repo: "https://github.com/oritera/Cairn"
pinned_sha: "8e7e0ea67552383851dfcabfba0c4e9c8d007878"
license: "AGPL-3.0"
status: ok
family: [blackboard, agent-harness, state-space-search]
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 2
  ad: 1
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 1
  reporting: 0
  knowledge: 2
  sandbox: 2
  ui: 2
  benchmark: 2
  mcp: 0
  skills: 1
confidence: code_verified
branch_summary: "4 个分支：feature 2、main/dev-0.3.0 2；无 fix/docs 分支"
evidence:
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:README.md#L51-L63"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docs/specs/server-protocol.md#L47-L95"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docs/specs/dispatcher-design.md#L17-L30"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/scheduler/loop.py#L287-L318"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/prompts/default/explore.md#L1-L22"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/server/app.py#L21-L40"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/config.py#L13-L38"
  - "oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docker-compose.yaml#L1-L37"
---

# Cairn

固定提交 `8e7e0ea67552383851dfcabfba0c4e9c8d007878`（main，2026-09-07）。许可证 AGPL-3.0（`LICENSE`）。仓库 101 个文件，Python ≥3.12：`cairn/src/cairn/server`（FastAPI + SQLite）、`dispatcher`（调度/容器/worker 适配器）、`container`（worker 镜像与 `tsec-actions` 技能）。

## 结论摘要

- Cairn 是一个**通用黑板搜索器**，不是渗透框架：问题被建模为“已知 origin + 目标 goal + 未知路径”的有向无环图，节点是 Fact，边是 Intent，旁注是 Hint（`README.md#L51-L63`）。
- **源码/黑盒差异**：Cairn 不读目标源码，问题只由 origin/goal 与 worker 的探索动作定义；白盒分析必须由 worker 自己在容器内完成，框架不提供。
- 三个原语足以描述全部协作：`Fact`（确认的客观事实，只增不改）、`Intent`（声明的探索方向，可为超边）、`Hint`（人工注入的策略提示）。Agent 之间**不直接通信**，只通过图（stigmergy）协调。
- 没有固定角色：同一个 Worker 可执行 `bootstrap`、`reason`、`explore` 三类任务；任务由当前图状态在运行时生成，而不是预定义岗位（`docs/specs/dispatcher-design.md#L17-L30`）。
- 控制面唯一：Dispatcher 是**唯一协议写入者**，Agent 不 claim、不 heartbeat、不直接调 Cairn API；Agent 只收 prompt、返回结构化 JSON（`docs/specs/dispatcher-design.md#L13`、`#L20`）。
- 服务端只维护图一致性，不做推理：`POST /projects` 写入 origin/goal，`/intents` 管理 claim/heartbeat/conclude，`/reason` 是项目级 lease，`/hints` 在 stopped/completed 时仍可追加（`docs/specs/server-protocol.md#L35-L95`）。
- 任务执行是 **OODA 循环**：`reason` 读全图判断“是否完成/下一步探索什么”，`explore` 认领一个 Intent 并产出**恰好一个** Fact，`bootstrap` 在项目初始态直接尝试解决整个问题（`README.md#L70-L79`）。
- 事实图没有证据附件：Fact 只有 `description` 文本；大输出要求写到文件并在描述中引用路径（`docs/specs/server-protocol.md#L47-L51`）。这意味着 Cairn 的“事实”是**声明级**，不是可回读证据。
- 沙箱有两种：默认每个项目一个 Docker 容器；`runtime.execution: local` 直接在 dispatcher 主机跑 worker CLI，**没有沙箱**，以当前用户权限执行（`README.md#L181-L195`）。
- 对本项目最重要的参考不是工具，而是**协议**：Intent 的三种状态、worker 心跳超时清空、reason lease、Fact 只增不改、Hint 可后补，这些都能直接映射到 ARTEX 的 `db.Node/db.Edge` 探索图。

## 架构与执行流

```text
Cairn Server (FastAPI + SQLite)
  Facts + Intents + Hints + Project.reason
        ^ read/write API
Dispatcher (Python)
  轮询项目图 -> 选任务类型/Worker -> 渲染 prompt
  -> 项目容器内启动 claude/codex/pi worker
  -> 解析 JSON -> 写回 Fact/Intent/Complete
        |
  Project Container A / B (每项目一个)
```

1. Dispatcher 启动后做 startup healthcheck：检查 docker、worker CLI、镜像/网络；失败则拒绝启动（`cairn/src/cairn/dispatcher/runtime/startup_healthcheck.py`）。
2. 主循环每 `runtime.interval` 拉取项目摘要与完整图（结构化 API + `GET /projects/{id}/export?format=yaml` 用于 prompt）。
3. 调度优先级：初始态按 `bootstrap_enabled` 决定 bootstrap 或 reason；非初始态若出现新 Fact/Hint 优先 reason，否则消费未认领的 explore Intent（`cairn/src/cairn/dispatcher/scheduler/loop.py#L287-L318`）。
4. 对 explore：先 `POST /intents/{id}/heartbeat` 认领，再在容器内启动 worker；对 reason：先 `POST /reason/claim`，单项目最多一个。
5. Worker 输出 JSON；Dispatcher 解析后调用 `/complete`、`/intents`、`/intents/{id}/conclude`、`/release` 或 `/reason/release`。
6. 项目 `stopped/deleted` 是硬停止：取消本地任务、不再派发、停止/删除容器；`completed` 可被显式 `reopen` 回 active。

## Agent 角色与编排

| 任务 | 触发 | 输入 | 输出 |
|---|---|---|---|
| `bootstrap` | 项目初始态且 `bootstrap_enabled` | origin/goal/hints | Fact + 可能的 Complete |
| `reason` | 新 Fact/Hint 或空闲 | 完整图 YAML | Complete / 新 Intent / no-op |
| `explore` | 有未认领 Intent | 图 + 当前 Intent | 恰好一个 Fact |
| `bootstrap_conclude` | bootstrap 超时/解析失败 | 同 bootstrap + 已做工作 | Fact（收尾） |
| `explore_conclude` | explore 超时/解析失败 | 同 explore + 已做工作 | Fact（收尾） |

- 没有角色表、没有子代理派生、没有 agent 间消息；所谓“专家”只由 prompt 中的领域解释产生。
- 并发：每个 Worker 是一个独立 LLM 并发配额单元，`workers[].max_running` 控制；reason 单项目互斥，bootstrap 单项目最多一个，explore 可多 Intent 并行。
- 超时策略按任务类型定义；`bootstrap`/`explore` 都支持两阶段（执行 + conclude），conclude 指令在同一 session 内覆盖原指令，要求立即停手并返回总结（`cairn/src/cairn/dispatcher/prompts/default/explore.md#L18-L22`）。
- Worker 适配器：`claudecode`、`codex`、`pi`、`mock`；每种有独立的命令构造、session 处理与健康检查（`cairn/src/cairn/dispatcher/workers/adapters/`）。

## 工具/MCP/技能

- **零 MCP**：README 明确“zero MCP tools, zero RAG, zero predefined agent roles”（`README.md#L124`）。Cairn 本身不提供工具协议。
- **工具来自 worker CLI**：容器镜像预装 Claude Code/Codex/Pi 及其工具；`container/AGENTS.md` 规定容器内 agent 的行为，`container/.agents/skills/tsec-actions/SKILL.md` 是唯一随仓库分发的技能，描述腾讯云竞赛的动作接口。
- **没有工具注册表/工具白名单**：worker 能做什么取决于 CLI 与容器镜像；`dispatch.yaml` 只描述 worker 类型、模型、并发、超时、网络与 cap_add。
- **没有技能发现机制**：prompt 以 Markdown 文件随代码分发，支持按 prompt group 切换（default/mock），但不支持用户自定义技能包。

## 记忆与知识

| 面 | 实现 | 说明 |
|---|---|---|
| 事实图 | SQLite `projects/facts/intents/hints` | 唯一知识载体；Fact 只增不改 |
| 状态变化 | 追加新 Fact | “shell 断了”作为新事实，不修改旧事实 |
| 提示 | Hint 表 | 人工策略/态势评估，不参与因果 |
| 会话 | Worker session（adapter 管理） | 用于两阶段 conclude |
| 跨项目 | 无 | 每个 project 独立图/容器 |

- `Fact` 描述要求“结论提炼 + 原始数据文件引用”，例如 nmap 结果放 `/tmp/scans/*.xml`，描述里写路径（`docs/specs/server-protocol.md#L49-L51`）。
- 没有 embedding、没有 RAG、没有自动摘要；图膨胀靠人工 Hint 和 reason 的 `max_intents` 控制。
- 这套模型与 ARTEX 的 `db.Node`/`db.Edge` 高度同构：ARTEX 已有 `yields: intent→fact`、`derived_from/spawns` 边与 `coldgraph.go` 的冷节点压缩；Cairn 的协议可作为“多 worker 协作写图”的外部验证。

## 证据/流量/报告

| 面 | 现状 |
|---|---|
| 证据 | Fact 只有文本，无附件/哈希/请求 ID；证据强度取决于 worker 是否把原始输出写文件 |
| 流量 | 无代理、无抓包、无 traffic store；worker 自行使用容器内工具 |
| 报告 | 无报告生成；只有 `GET /projects/{id}/export?format=yaml/json` 导出图 |
| 审计 | Intent 保留 creator/worker/heartbeat/concluded_at，天然是探索路径审计日志 |

- 这是 Cairn 最大的缺口：**事实不可回读**。如果 worker 编造一个 Fact，图无法区分“实测”与“猜测”；`reason` 只能基于文本判断。
- 对应地，Cairn 的强项是**过程审计**：每条 Intent 谁提出、谁执行、何时心跳、何时结论，形成完整因果链。

## 沙箱/权限/安全

| 面 | 现状 | 证据 |
|---|---|---|
| 容器隔离 | 每项目一个容器；镜像由 `container/Dockerfile` 构建；`network_mode`/`cap_add` 可配 | `cairn/src/cairn/dispatcher/runtime/containers.py#L24-L58` |
| 资源 | 容器创建参数由 dispatch.yaml 控制；无 CPU/内存硬限制代码 | `config.py` runtime 段 |
| 本地模式 | `runtime.execution: local` 直接跑 CLI，无沙箱、无 Docker，使用当前用户权限 | `README.md#L181-L195` |
| 认证 | Server 无认证/多租户；默认绑定 0.0.0.0:8000，任何能访问端口的人都能改图 | `docker-compose.yaml#L8-L23` |
| 协议写权限 | 只有 Dispatcher 写；但 API 本身无鉴权，绕过 Dispatcher 可直接写 | `server/app.py#L21-L40` |
| Prompt 注入 | Worker 读图内容作为 prompt，Fact/Hint 可由其他 worker 写入；恶意 Fact 可影响后续 worker | 结构事实 |

结论：Cairn 假设**可信内网 + 单租户**；Server 无鉴权是设计选择，不是遗漏。ARTEX 若复用协议，必须加 API 鉴权、租户隔离与 Fact 证据附件。

## UI/API/部署

- **UI**：FastAPI 静态页 + Cytoscape（cola/dagre/elk/klay 布局），展示 Fact/Intent 图；无独立前端构建。
- **API**：`GET/POST /projects`、`GET /projects/{id}`、`POST /intents`、`POST /intents/{id}/heartbeat|conclude|release`、`POST /reason/claim|release`、`POST /hints`、`GET /settings`、`PUT /settings`、`GET /projects/{id}/export`。
- **部署**：`docker compose up --build` 起 `cairn-server:8000` 与 `cairn-dispatcher`；dispatcher 挂载 `/var/run/docker.sock` 管理兄弟容器；数据在 `./datas/cairn/`。
- **CLI**：`cairn serve`、`cairn dispatch --config dispatch.yaml`、`--startup-healthcheck-only`。
- **成本控制**：Worker 级 `max_running`、任务级 timeout、`runtime.interval` 复用为心跳周期；无 token/费用预算。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `main` | `8e7e0ea67552383851dfcabfba0c4e9c8d007878`（2026-09-07） | 默认分支，最新为 logo 文档提交 |
| `dev-0.3.0` | `add535abc89695ffac6761f8e3cc79be3926d59a`（2026-06-30） | 0.3.0 开发线，合并了 user-auth-react 分支（含 Web 用户认证） |
| `feat/code-based-healthcheck` | `668d339d91ec51be66aef9395165b82f65533f0b`（2026-07-16） | 把 worker 健康检查从容器内 curl 改为代码实现 |
| `feat/local-execution-mode` | `233f5e8505b9b80de09fc031722a8e87209f3dd2`（2026-07-16） | 无 Docker 的本地执行模式；安全边界显著不同 |

分支少但方向清晰：健康检查与本地执行都是“降低部署门槛”的工程化分支；`dev-0.3.0` 的 user-auth 说明上游已在补 Web 认证，但未合入 main。

## ARTEX 映射表

| ARTEX 面 | Cairn 对应 | 可复用点 | 风险/结论 |
|---|---|---|---|
| `db` 的 Node/Edge（yields: intent→fact） | Fact/Intent 图、超边 `from[]` | 多父节点超边、Fact 只增不改、Intent 三态 | 高价值；ARTEX 已有同类模型，可对照补“超边”与“worker 心跳” |
| `agent/coldgraph.go` | 无 | — | Cairn 无冷热压缩；ARTEX 更成熟 |
| `agent/blackboard_inheritance_test.go` | Dispatcher 的图快照/prompt | YAML 图快照作为 prompt 上下文 | 中价值；ARTEX 可输出“图摘要”给子代理 |
| `server/` 任务编排 | Dispatcher 的 bootstrap/reason/explore | 任务类型与优先级规则 | 高价值；ARTEX planner 可借鉴“新事实优先 reason” |
| `evidence/` | 无 | — | Cairn 是反例：Fact 必须补证据引用才可回读 |
| `web/` 图可视化 | Cytoscape 静态页 | 图布局/交互 | 低中价值；ARTEX web 更完整 |
| `sandbox` | 每项目容器 / local 模式 | 容器生命周期与 warm 复用 | 中价值；注意 local 模式无沙箱 |

## 采用建议

1. **优先采用协议而非代码**：Intent 的 `from[]` 超边、`worker` 心跳超时清空、`reason` 项目级 lease、Fact 只增不改；这四项能直接补 ARTEX 多 worker 协作图。
2. **优先采用“新事实触发 reason”**：ARTEX 可在黑板变更时触发一次全局规划，而不是固定轮询；参考 `loop.py` 的 reason trigger 逻辑。
3. **必须反向处理**：Cairn 的 Fact 无证据。ARTEX 的事实节点应强制带 `evidence_id`/`traffic_id`/`tool_call_id`，否则不允许标 `confirmed`。
4. **选择性采用**：容器 per project + 本地模式；ARTEX 已有 sandbox，建议只借鉴 warm 容器与 healthcheck。
5. **不要照搬**：无鉴权 Server、0.0.0.0 绑定、无租户隔离；这些在 ARTEX 是不可接受的。

## 证据索引

- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:README.md#L51-L63` — Fact/Intent/Hint 三原语与 stigmergy。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:README.md#L70-L111` — bootstrap/reason/explore 与容器架构。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docs/specs/server-protocol.md#L35-L95` — Project/Fact/Intent/Hint 数据结构与语义。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docs/specs/server-protocol.md#L177-L300` — HTTP 接口与示例。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docs/specs/dispatcher-design.md#L17-L30` — Dispatcher 唯一写入者与调度约束。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/scheduler/loop.py#L287-L318` — 初始态/reason/explore 调度优先级。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/prompts/default/explore.md#L1-L22` — explore 输出契约与 conclude 覆盖规则。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/config.py#L13-L38` — 三种任务、四种 worker、执行模式。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/server/app.py#L21-L40` — FastAPI 路由与静态 UI 挂载。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:docker-compose.yaml#L1-L37` — server/dispatcher 部署与 docker.sock 挂载。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:cairn/src/cairn/dispatcher/runtime/containers.py#L24-L58` — 容器创建与 cap_add。
- `oritera/Cairn@8e7e0ea67552383851dfcabfba0c4e9c8d007878:container/.agents/skills/tsec-actions/SKILL.md` — 唯一随仓库分发的技能（文件级证据）。
