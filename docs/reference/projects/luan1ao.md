---
id: luan1ao
name: "LuaN1aoAgent"
tier: A
repo: "https://github.com/SanMuzZzZz/LuaN1aoAgent"
pinned_sha: "78c1d38948c77788a89a8a49923bd200d0c6789c"
license: "AGPL-3.0"
status: ok
family: [network-kill-chain, autonomous]
capabilities:
  recon: 2
  web: 3
  api: 2
  network: 3
  ad: 1
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 3
  reporting: 2
  knowledge: 2
  sandbox: 3
  ui: 3
  benchmark: 1
  mcp: 0
  skills: 2
confidence: code_verified
---

# LuaN1aoAgent

## 结论摘要

LuaN1aoAgent v2 是 TypeScript + Pi SDK 的重写版，固定 SHA `78c1d38948c77788a89a8a49923bd200d0c6789c` 下 220 个文件。它的核心不是“让一个模型连续对话”，而是把自主渗透拆成三个显式角色和一个可回读的因果图：

1. **Planner**：读任务图/推理图/操作图的紧凑视图，创建或 patch 目标级任务，控制依赖、优先级、并发、范围与任务预算，通过 `planner_submit` 终止工具提交决策。
2. **Executor**：接收有界 `TaskEnvelope`，在隔离工作区里自主选择工具；记录 intent、工具输入输出、usage、错误与结果；大输出转成不可变 artifact；通过 `task_result_submit` 提交。
3. **Observer**：Supervisor 走热路径，检查最近动作决定 continue/checkpoint/stop/return；Projector 异步把归一化观测转成图增量，通过 `control_submit` 与 `graph_delta_submit` 提交。

关键设计是 **证据先于结论**：`Vulnerability` 与成功的 `Exploit` 节点只有带 evidence refs 才允许写入；推理图把结论挂到操作图的具体 endpoint/service 上；图增量同时写 SQLite 与 `graph-deltas.jsonl`，可回放。

强项是沙箱与网络边界（Docker executor + 独立 gateway netns + 透明代理 + bwrap/seatbelt）、图式任务规划、产物保真；弱项是 benchmark 只承诺 v2 冻结后重跑（README 明确 v1 结果不自动归因 v2），且依赖 Node 25 的 `node:sqlite`，Windows 未验证。

## 架构与执行流

### 运行时分层

| 层 | 代码 | 职责 |
|---|---|---|
| CLI/TUI | `src/cli.ts`、`src/tui/` | 参数解析、交互时间线、会话选择 |
| 控制器 | `src/controller.ts` | 组装 runtime、调度 Planner/Executor/Observer、管理 epoch 与预算 |
| Agent 会话 | `src/agents.ts` | 用 Pi SDK 创建 planner/executor/observer 会话与工具 |
| 图存储 | `src/stores/graph-store.ts` | SQLite 图、任务、决策、projection、artifact 引用 |
| 执行日志 | `src/stores/execution-log.ts` | 归一化事件、append-only JSONL |
| 沙箱 | `src/executor-sandbox-docker.ts`、`executor-sandbox.ts` | Docker/bwrap/seatbelt/workspace 四种后端 |
| 网络 | `src/connectivity/*` | 网络沙箱、gateway、路由、透明代理、重放 |
| 工具 | `src/tools/*` | Pi 工具、研究工具、浏览器、连通性工具 |
| Web | `src/web-server.ts`、`src/web-auth.ts` | 认证工作台、trace/图展示 |

### 一次运行

1. `cli.ts` 创建 `.agent-runtime/sessions/<session>/`，初始化 `state.sqlite`、`execution.jsonl`、`graph-deltas.jsonl`、`artifacts/`、`sandboxes/`、`traffic/`。
2. `controller.ts` 解析授权范围（`scope.ts`），创建 LLM runtime、图存储、执行日志、artifact store，选择沙箱后端。
3. Planner 读图视图，提交 `create_tasks`/`patch_task`/`replace_dependencies`/`set_task_status`/`set_node_status` 等命令；命令带 `reason` 与可选的 `sourceEventIds`。
4. Runtime 按依赖计算 ready wave，把任务装进 `TaskEnvelope` 交给 Executor；同一 Task 的多个 epoch 复用同一 Pi 会话 lineage 与 workspace，不同 Task 隔离。
5. Executor 的工具事件被归一化写入 execution log；大输出转 artifact；Supervisor 周期性检查，Projector 异步消费观测批次并提交图增量。
6. 任务结束后，`run-report.ts` 从 task outcomes 与 report artifact 推导 `FinalReport`。

### 图模型

`graph-store.ts` 用 `node:sqlite` 的 `DatabaseSync`，启动时 `PRAGMA journal_mode = WAL; PRAGMA busy_timeout = 5000;`。图分任务图、推理图、操作图；节点/边带版本，Planner 命令可以带 `expectedVersion`，冲突时抛 `PlannerDecisionConflict`。每次 projection commit 同时写 SQLite 与 `graph-deltas.jsonl`，保证可回放。

## Agent 角色与编排

### Planner

- 只看紧凑视图：任务、推理、操作、会话；不直接跑工具。
- 任务命令是结构化 JSON，带 `reason`/`sourceEventIds`，提交前做 schema 校验与 ref 校验。
- 不得修改正在执行的 Task：`ActiveTaskMutationError` 明确要求“为真正独立的目标创建新 Task，而不是替换当前 Task”。
- 任务预算默认 12 turns，最小 10、最大 40；全局 run time budget 默认 900,000 ms；epoch turn slice 默认 20。

### Executor

- 拿到 `TaskEnvelope` 后自主决定工具策略；工具包括 `read`/`grep`/`find`/`ls`/`bash`/`web_fetch`/`web_search`/`vulnerability_search`/`browser_render`/`artifact_read`/`artifact_write`/`route_open`/`route_status`/`route_stop`/`route_reconnect`/`task_result_submit`。
- 大输出不塞回上下文，而是 `artifact_write` 成内容寻址 artifact；后续用 `artifact_read` 按引用读取。
- 同一 Task 跨 checkpoint/resume 复用同一 workspace 与 Pi 会话 lineage；不同 Task 不共享。

### Observer

- **Supervisor**：热路径，读最近 Executor 动作，决定继续、checkpoint、停止或交回 Planner；用 `control_submit` 提交。
- **Projector**：异步，把归一化观测批次转成推理图/操作图增量；用 `graph_delta_submit` 提交；每次调用使用新的 Pi 会话，不共享隐藏历史。

## 工具/MCP/技能

### 工具

`src/tools/pi-tools.ts` 定义结构化终止工具与图工具：`createPlannerSubmitTool`、`createScopeSubmitTool`、`createTaskResultSubmitTool`、`createControlSubmitTool`、`createGraphDeltaSubmitTool`、`createGraphQueryTool`、`createGraphTraceTool`。这些工具有 JSON schema，提交后由 runtime 校验，模型不得靠自然语言“宣布完成”。

`src/tools/research-tools.ts` 提供 `web_fetch`、`web_search`（Brave，未配置 key 时退化为 HTML 搜索）、`vulnerability_search`（NVD + 公共网页，保留“没有命中”的弱否定语义）。

`src/tools/browser-tools.ts` 在 Executor 网络边界内做 JS 后 DOM 检查；Docker 模式走同一透明 gateway。

`src/tools/connectivity-tools.ts` 暴露 `route_open`/`route_status`/`route_stop`/`route_reconnect`，用于 Docker 模式下的 SSH/Chisel 可达性；进程级 SOCKS5 由操作者在运行前配置，不通过 `route_open` 暴露。

### MCP

固定 SHA 中未发现 MCP 客户端/服务器实现；扩展主要靠 Pi 的工具与技能路径（[?] 后续版本可能引入）。

### 技能

使用 Agent Skills 约定，`projectSkillsDirs` 指向 `./.agents/skills`；`install.sh` 可安装三套社区技能（pentest-skills、awesome-skills-security、ctf-skills）。Executor 的沙箱会把技能目录加入只读白名单。技能是第三方便携内容，不属于仓库许可证范围。

## 记忆与知识

- **SQLite 图**：`state.sqlite` 保存图、任务、执行事件、projector watermark、artifact、runtime state；`graph-deltas.jsonl` 是可回放增量镜像。
- **执行日志**：`execution.jsonl` 是归一化事件的 append-only 审计镜像；工具 start/finish 保留 `toolCallId` 关联。
- **产物**：`artifacts/` 内容寻址；小输出内联，大输出带 preview 与 provenance。
- **会话**：`executor-sessions/` 保存同一 Task 的 Pi 会话 lineage；`sandboxes/` 保存每 Task 工作区与 host-only Pi 会话根。
- **知识**：外部技能集合 + `vulnerability_search` 的 NVD/网页检索；没有内置向量库或跨运行事实库（[?] 图本身是事实库，但不做语义检索）。

## 证据/流量/报告

- **证据**：每个 Pi 事件先归一化再进 ledger；public intent 与 tool call 分开；`toolCallId` 关联 start/finish；artifact 带内容哈希与来源引用。
- **图证据**：`Vulnerability`/`Exploit` 节点强制 evidence refs；projection 的节点状态变更记录 `evidenceRefs`。
- **流量**：`traffic/` 存分段 `.mitm` flow、`.net.jsonl` 遥测、公共 CA、路由/索引元数据；gateway 在任意 TCP 端口检测 HTTP/HTTPS 并透明捕获，其他 TCP 原样转发。
- **报告**：`run-report.ts` 的 `deriveFinalReport` 从 `taskOutcomes` 中找最近一个 completed 且带 report artifact 的 outcome，返回 summary、artifactRefs 与 artifacts；没有 report artifact 就没有最终报告。
- **可观测性**：TUI live trace、Web workbench 的 reasoning graph、execution log、graph delta 都可回读。

## 沙箱/权限/安全

### Docker executor

`executor-sandbox-docker.ts` 的 `createDockerRunArgs` 关键参数：

```text
--user 1000:1000
--cap-drop ALL
--security-opt no-new-privileges
--read-only
--tmpfs /tmp（nosuid,nodev,size 限制）
```

工作区是 host-visible 的持久目录，挂到 `/workspace`；executor 在私有 internal network 上，gateway 是唯一出口。

### Gateway

`network-sandbox-manager.ts` 管每 Task 的 gateway 容器与网络：gateway 先以 `NET_ADMIN`/`SETUID`/`SETGID` 启动，PID 1 配置 TUN/策略路由后启动协议感知的 Go gateway，随后清空 capability bounding set；executor 与 gateway 使用不同 netns。HTTP/HTTPS 透明捕获，其他 TCP 转发。

### 后端选择

- `auto` 优先 per-Task Docker；显式 `docker` 在 Docker/镜像不可用时 fail-closed。
- 无 Docker 时 macOS 用 Seatbelt，Linux 用 Bubblewrap；`workspace` 是显式开发回退。
- 主机路径超出允许根在强制沙箱模式下 fail-closed。
- Agent runtime state 不作为隐式上下文暴露给隔离 Executor 会话。

### 凭据与 Web

`web-auth.sqlite` 存本地 Web 工作台用户与会话；`web-security.ts`/`web-auth.ts` 负责认证。`.env` 保存 LLM key，README 要求不可提交。

## UI/API/部署

- **TUI**：`src/tui/app.ts`、`timeline.ts`；启动时打印 session 路径。
- **Web workbench**：`src/web-server.ts` + `web/`，认证后可看 live trace 与 reasoning graph。
- **API**：本地 Web HTTP；没有公开的 REST/ConnectRPC 契约（[?] 未在固定 SHA 中发现独立 API schema）。
- **部署**：Node.js 25+、macOS/Linux；`npm ci && npm run build`；`npm run build:executor-image`、`build:network-image`；`install.sh` 一键安装技能与镜像。
- **Windows**：README 明确未作为 v2 发布目标验证。

## 重要分支

固定 SHA 下共 4 个分支：default 1、other 3。

| 分支 | tip | ahead/behind | 变更 | 工作假设 |
|---|---|---:|---|---|
| `main` | `78c1d38948c77788a89a8a49923bd200d0c6789c` | 0 / 0 | — | v2 主线 |
| `v1` | `27a4310d82fc75a0fce8351ab48dba88a1ebe4cc` | 0 / 51 | 0 | Python v1 历史线，落后 51 个提交；只作对照 |
| `codex/fix-traffic-capture-permissions` | `491e59ff4084d2265b3ad64106dd5d5f6fba245f` | 0 / 7 | 0 | 修流量捕获权限，已落后，未合入 |
| `worktree-fix-gateway-tun-synack` | `425da8d98550c8ca3d28562f29827efdfb7e724f` | 0 / 9 | 0 | 修 gateway TUN SYN-ACK，已落后，未合入 |

两个 fix 分支的 tip 都落后 main 且 0 files changed，说明修复已通过其他提交进入主线；`v1` 只适合读旧版设计。

## ARTEX 映射表

| 外部机制 | ARTEX 模块 | 现状 | 差距 | 建议 | 证据 |
|---|---|---|---|---|---|
| Planner/Executor/Observer 三角色 | `agent/`、`session/` | ARTEX 有 mainagent/planner/worker/retester | 缺少独立 Observer 与结构化终止工具 | 先加 Supervisor 检查点，不急着拆 Projector | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L44-L50` |
| 因果图 + 证据引用强制 | `db/exploration`、`evidence/` | ARTEX 有 exploration/finding_assets | 缺少 hypothesis/vulnerability/exploit 分层与 evidence refs 强制 | 在 finding 写入前校验 evidence 外键 | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L114-L130` |
| Plan-on-Graph 任务图 | `agent/`、`db/` | ARTEX 有 goals/intents | 缺少依赖图 patch 与 expectedVersion 冲突检测 | 把 intent 依赖显式化，加版本冲突 | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L132-L157` |
| Docker executor + 独立 gateway netns | `sandbox/`、`traffic/`、`egress/` | ARTEX 有沙箱与透明代理设计 | 缺少 per-task gateway 与 capability 清理顺序 | 先做 per-task netns，再做 capability drop | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/executor-sandbox-docker.ts#L124-L151` |
| artifact 内容寻址 + 大输出外置 | `archivestore/`、`evidence/` | ARTEX 有归档存储 | 缺少内容哈希 + preview + provenance 的统一契约 | 统一 artifact record | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/stores/graph-store.ts#L129-L140` |
| 最终报告从 outcome 推导 | `report/` | ARTEX 报告由 DB 查询生成 | 缺少“报告 artifact 即完成凭证”的语义 | 要求 report artifact 才能标记任务完成 | `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/run-report.ts#L11-L35` |

> 表中证据均为固定 SHA 下的可回读行号；完整列表见下节。

## 采用建议

1. **先借三角色的“边界”而不是实现**：Planner 不跑工具、Executor 只拿 TaskEnvelope、Observer 用新会话避免共享隐藏历史，这三条能直接约束 ARTEX 的角色膨胀。
2. **因果图的 evidence refs 强制最值得移植**：ARTEX 已有 finding_assets 与 traffic evidence，补一层“没有证据不得写 Vulnerability/Exploit”的写入校验，成本低。
3. **Plan-on-Graph 的版本冲突检测**：`expectedVersion` + `PlannerDecisionConflict` 能避免并发 planner 互相覆盖，适合 ARTEX 的多 worker。
4. **沙箱顺序值得抄**：executor `--cap-drop ALL` + `no-new-privileges` + `--read-only`，gateway 先给最小 capability、配置完再清 bounding set；这是可复用的硬化顺序。
5. **许可证**：AGPL-3.0。只摘要设计，不复制代码；如要移植沙箱脚本，需单独评估。

## 证据索引

- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L44-L50` — Planner/Executor/Observer 三角色。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L114-L130` — 因果图与 evidence refs 强制。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L132-L157` — Plan-on-Graph 命令与依赖调度。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:README.md#L228-L251` — 沙箱、gateway、持久状态目录。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/controller.ts#L153-L168` — 任务预算/运行预算/epoch slice 常量。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/agents.ts#L92-L150` — 三个 Agent 会话与工具装配。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/stores/graph-store.ts#L129-L140` — SQLite WAL 图存储。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/executor-sandbox-docker.ts#L124-L151` — Docker run 硬化参数。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/connectivity/network-sandbox-manager.ts#L79-L137` — gateway 与网络管理。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/tools/pi-tools.ts#L165-L261` — 结构化提交工具族。
- `SanMuzZzZz/LuaN1aoAgent@78c1d38948c77788a89a8a49923bd200d0c6789c:src/run-report.ts#L11-L35` — 最终报告推导。