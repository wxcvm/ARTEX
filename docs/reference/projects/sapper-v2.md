---
id: sapper-v2
name: sapper-v2
tier: A
repo: https://github.com/N1nEmAn/sapper-v2
local_path: D:/渗透/ref-index/repos/N1nEmAn__sapper-v2.git
pinned_sha: "d6641ea5720e80b302d3224f8ece11e3c0a067af"
license: MIT
status: ok
family: [competition, multi-agent]
branch_summary: "1 分支（master），无独立功能分支；开发以单线迭代为主"
capabilities:
  recon: 2
  web: 2
  api: 1
  network: 2
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 2
  evidence: 2
  reporting: 2
  knowledge: 3
  sandbox: 2
  ui: 1
  benchmark: 3
  mcp: 0
  skills: 3
confidence: code_verified
---

# sapper-v2

> 一句话：用 tmux 把多个真实 AI CLI 变成"指挥官—将领—侦察兵—士兵"军团，用文件系统事实图做跨会话历史，用零策略 watchdog 保活，在腾讯云智能攻防赛拿 80.18/100、85 旗、1B token。

## 结论摘要

- sapper-v2 不是"一个更聪明的 agent"，而是**多 agent 编排壳**：不绑定模型/CLI，任意交互式 CLI 都能被 `nuwa spawn` 拉起并互相输入文字。
- 核心抽象是"三能力"：Create（tmux 开新 AI）、Language（往对方输入框打字）、History（分层 fact-intent 图）；外加 Law（指挥官 doctrine）、Economy（模型分层）、Division of labor（角色分工）。
- 运行时只有三个窗口：commander（只读 board、判断、派单，绝不亲自攻击）、AI legion（generals/soldiers 在 tmux pane）、watchdog（纯脚本，保活/轮换 key/到点收尾，零策略）。
- 状态持久化三件套：每挑战 `.sapper/` 事实图（一节点一 JSON、fcntl 锁）、`commander-state.md` 交接文档、watchdog 的 `pane-env/*.env` 与 `drive.log`。
- 人类介入极弱：没有 UI 审批，操作员通过 doctrine/hints/环境变量介入；这是竞赛型设计，不是企业运营型。
- 基准：腾讯云第三届智能攻防挑战赛线上资格赛冠军（634 队、80.18/100、8 小时无人值守）；GeekCon 2026 AI Challenge 一等奖；同 85 旗比亚军快 25 秒、1B vs 4.5B token。
- 许可证 MIT。

## 架构与执行流

```
tmux session "sapper-cmd"
  window 0 "commander"  — claude TUI，读 board → 判断 → worker.sh 派单
  window N "<code>-wN"  — worker pane（TUI 或 sapper auto -p）
  watchdog             — nohup 脚本，15s 扫描，保活/轮换/收尾
/work/runs/
  <code>/.sapper/      — 事实图（facts/intents/hints/runs，一节点一文件）
  <code>-w2/.sapper    — 指向 ../<code>/.sapper 的 symlink，多 agent 共享
  commander-state.md   — 指挥官交接文档（上下文压缩/重启后恢复）
  pane-env/<pane>.env  — 每个 pane 的模型/网关持久化
  drive.log            — watchdog 日志
```

执行流：

1. `entrypoint.sh` 检查 `BENCHMARK_*`/`ANTHROPIC_*` 环境与平台连通性，创建 tmux session，`nohup watchdog.sh &`，在 window 0 启动 commander。
2. commander 每轮执行 `worker.sh board`，拿到"平台挑战状态 + 每图事实统计 + pane 列表 + 预算"的紧凑战板。
3. commander 按 doctrine 决策：优先扫 easy、答 `[HELP]`、提交 recorded flag、对停滞者 msg/hint、按 3 实例/8 pane 上限 spawn/kill。
4. `worker.sh spawn <code>` 调 `arena start` 启动挑战容器，创建 pane，等待输入框，注入 mission；同一挑战的 w2/w3 共享 fact graph。
5. worker 跑真实 CLI（claude/codex）或 `sapper auto --minutes N`，自己用 `sapper fact/intent/flag` 写图、提交 flag。
6. watchdog 每 15 秒检查：commander 死了 `--continue` 重启并注入 bootstrap；pane 死了按 cwd `--continue` 重启（每 pane 最多 3 次）；quota/auth 错误轮换 key；到 `SAPPER_TOTAL_MINUTES` 统一收尾。
7. commander 每约 10 轮重写 `commander-state.md` 并 /compact；新化身第一件事读该文件。

## Agent 角色与编排

| 角色 | 职责 | 关键约束 |
|---|---|---|
| Commander | 读 board、判断、spawn/msg/hint/kill、维护 STATE | **绝不亲自跑 recon/scan/exploit/flag 提交**；只允许 worker.sh、只读 sapper 命令、读 pane、编辑 STATE |
| General | 高难挑战的智能层，可自己招 `-p` 小队 | 由 `spawn --general` 启动，使用 smart tier |
| Scout | 4 分钟侦察目标难度 | 决定派 soldier（mass）还是 general（hard） |
| Soldier | 批量执行具体挑战 | 默认 flash tier，成本优先 |
| Signalman | agent 自行演化出的通信角色 | README 提及，doctrine 未硬编码 |
| Watchdog | 纯脚本保活/轮换/收尾 | 零策略：不做挑战选择、不 spawn、不写 mission |

编排模型是**直接对话式**：agent 之间通过 tmux 输入框互相说话、协商分工和交接任务；共享 fact graph 只是"外部化历史"，供按需查询，不是协调总线（README 明确对比 Cairn 的 blackboard 模式）。

## 工具/MCP/技能

- **worker.sh**：commander 唯一的"手"，子命令 `spawn`/`kill`/`msg`/`peek`/`list`/`board`/`hint`；`spawn` 支持 `--tui|--p`、`--minutes`、`--model`、`--gw glm|ds`、`--general`、`--engine claude|codex`。
- **sapper CLI**：`init/fact/intent/hint/flag/status/graph/kb/arena/auto`；纯 stdlib，事实图是一节点一 JSON。
- **arena.py**：竞赛平台 API 适配器（start/close/list/submit），watchdog 与 worker 共用。
- **kb**：56 条 `kb/entries/kbNNN.json` 知识条目，`sapper kb search` 检索。
- **MCP**：无。**技能**：`SKILL.md`（根目录给 worker）、`docker/commander/SKILL.md`（426 行指挥官 doctrine）、`skill/SKILL.md`；技能是纯 Markdown，无注册/加载框架。
- **模型分层**：`SAPPER_MODEL` smart tier（commander/general）、`SAPPER_MODEL_FLASH` fast tier（soldier/scout/-p chores）。

## 记忆与知识

- **事实图（History）**：节点是 fact，超边是 intent；intent 的 `from` 是依赖 fact，`to` 是产出 fact，`to == "goal"` 表示目标完成。状态编码在图结构里，不是状态机（`lib/sapper.py#L1-L20`）。
- **分层历史**：title / summary / evidence document 三层；查标题拿大意，需要时下钻，避免单字符串事实图"一条坏事实毒化全图"和上下文爆炸（README L125-L128）。
- **类型化 fact**：host/service/cred/vuln/loot/flag/note，带扁平 `data` key=value；支持计数、去重、交叉引用（`lib/sapper.py#L48-L52`）。
- **并发安全**：`fcntl.flock` 锁 + 原子写 JSON；同一挑战多 pane 共享同一 `.sapper`（symlink），事实立即可见。
- **指挥官记忆**：`commander-state.md` 是跨上下文压缩/重启的唯一连续性；doctrine 要求每 ~10 轮重写、保持 <150 行。
- **知识库**：`kb/entries` 56 条，供 worker `kb search`；不是向量库，是 JSON 条目 + 文本检索。

## 证据/流量/报告

- **证据**：fact 即证据载体；`vuln`/`flag` 类型带结构化 data；`sapper flag` 有 crash-safe flag ledger（recorded/submitted 状态）。
- **流量**：没有集中流量存储；工具输出留在各 worker pane，commander 用 `peek` 读取；需要跨 pane 的证据靠 `hint` 写入 fact graph。
- **报告**：`templates/` 提供 blindspot/brainstorm/command/explore/reason/verify 六类模板；`BATTLE-REPORT.md` 是赛后复盘；没有自动 PDF/JSON 报告链。报告是"竞赛复盘 + 模板"级别，不是客户交付级。
- **基准**：`BATTLE-REPORT.md` + README 结果表；分数/旗数/token 均为 self-reported，可由赛事成绩佐证（doc_claimed 部分）。

## 沙箱/权限/安全

- **隔离**：每个挑战跑在平台提供的容器里（arena start 返回 `container_addr`）；sapper 本身在 Docker 镜像内（`docker/Dockerfile`、`Dockerfile.commander`、`Dockerfile.tmux`）。
- **权限**：worker 以 `--dangerously-skip-permissions` 跑 claude，信任边界靠容器；没有 per-tool 审批。
- **范围**：doctrine 明确"NEVER attack the platform API/scoring infra；scope = challenge containers only"；这是纪律而非代码强制。
- **密钥**：`SAPPER_KEY_POOL` JSON 数组，watchdog 轮换；`rotated.env` 落盘，属敏感文件。
- **已知事故防护**：watchdog 对 quota 误判（429 当死 key）做了 RATELIMIT_RE 与 5 分钟/6 次每小时冷却，注释记录两次真实"轮换风暴"（17:36、19:04）。
- **风险**：tmux 注入、`--dangerously-skip-permissions`、共享事实图无签名/校验；只适合完全可控的竞赛/实验环境。

## UI/API/部署

- **UI**：无 Web UI；操作界面是 tmux 三窗口 + `worker.sh board` 文本战板 + `view_template.html`（`lib/view_template.html` 可能是本地可视化页，未在 README 强调）。
- **API**：无对外 HTTP API；`arena.py` 是竞赛平台客户端。
- **部署**：Docker 镜像 + `install.sh`；环境变量 `BENCHMARK_BASE_URL/TOKEN`、`ANTHROPIC_BASE_URL/AUTH_TOKEN`、`SAPPER_KEY_POOL`、`SAPPER_TOTAL_MINUTES`、`SAPPER_MAX_WORKERS`；`docker/local-sim.sh` 提供本地模拟。
- **运维**：`drive.log`、`pane-env`、`commander-state.md` 是全部可观测面；无 metrics/tracing。

## 重要分支

- 只有 `master` 一条（tip `d6641ea5720e80b302d3224f8ece11e3c0a067af`，2026-12-08）。没有 feature/release 分支，说明项目以单线迭代 + tag 发布为主；历史深度和 18 个版本记录在 `CHANGELOG.md`。
- 因分支维度无材料，本页的"分支"结论仅为：**单分支、无并行开发线、复用价值集中在 doctrine 与 fact graph，而非分支差异**。

## ARTEX 映射表

| Sapper 组件 | ARTEX 对应模块 | 可复用点 |
|---|---|---|
| Commander/General/Scout/Soldier 角色模型 | `agent/` + `agent/chainskel` | 角色分层、按难度派单、父子继承 |
| worker.sh spawn/kill/msg/peek/board | `toolrunner/` + `session/` | 进程/终端生命周期管理、战板聚合 |
| fact-intent 图 | `knowledge/` + `session/` | 一节点一文件、fcntl 锁、类型化 fact、崩溃安全 ledger |
| commander-state.md | `session/` + `agent/` | 上下文压缩后的交接文档模式 |
| watchdog.sh | `launcher/` + `guard/` | 零策略保活、key 轮换冷却、deadline 收尾 |
| SKILL.md doctrine | `skills/` | 426 行可执行 doctrine 的写法与结构 |
| arena.py | `redteam/` + `network/` | 竞赛平台适配器抽象（start/close/list/submit） |
| kb entries | `kb/` + `knowledgeindex/` | JSON 知识条目与文本检索 |

## 采用建议

1. **最值得抄的是 doctrine，不是代码**：`docker/commander/SKILL.md` 的"只指挥不执行、先易后难、3 实例/8 pane 硬上限、卡住阶梯、每 10 轮写 STATE"可直接改写成 ARTEX 的 orchestrator 系统提示。
2. **fact graph 作为轻量 blackboard 备选**：如果 ARTEX 的 `session/` 需要跨进程共享进度，sapper 的一节点一 JSON + flock + typed fact 是比数据库更易调试的方案；缺点是无索引、无事务、无 UI。
3. **watchdog 的"零策略"边界值得借鉴**：保活进程绝不做业务决策，避免 watchdog 与 commander 双头指挥；key 轮换的 5min/6per-hour 冷却是真实事故换来的。
4. **不建议移植 tmux 注入**：ARTEX 有更正规的 toolrunner/PTY，tmux send-keys 的脆弱性（bracketed paste、输入框检测）不适合产品化。
5. **模型分层**：commander 用强模型、worker 用便宜模型，是 1B 打赢 4.5B 的关键；ARTEX `llmpool/` 可配置角色级模型路由。
6. **许可证 MIT**：可复制；但 doctrine 文本建议改写后再用，避免直接搬运竞赛特定术语。

## 证据索引

1. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:README.md#L24-L48` — 多 agent 编排壳定位、可替换 agent/model、Nüwa 与 Cairn 的差异。
2. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:README.md#L115-L136` — 三能力（Create/Language/History）与分层历史。
3. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:README.md#L183-L204` — 六机构与三窗口运行时（commander/legion/watchdog）。
4. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:docker/commander/SPEC.md#L7-L19` — 运行时目录布局与状态文件。
5. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:docker/commander/SPEC.md#L90-L117` — watchdog 七项职责与"零策略"边界。
6. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:docker/commander/SPEC.md#L119-L161` — commander 的循环、工具手册、doctrine 与自管理。
7. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:docker/commander/SKILL.md#L33-L67` — 指挥官角色约束与每轮 checklist。
8. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:lib/sapper.py#L1-L20` — fact/intent 图定义、状态编码、flock 并发。
9. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:lib/sapper.py#L48-L52` — 七类 offensive fact。
10. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:docker/commander/watchdog.sh#L4-L26` — 七类故障处理与"绝不重发 mission"等约束。
11. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:README.md#L212-L220` — 80.18 分、85 旗、1B token 的竞赛结果表。
12. `N1nEmAn/sapper-v2@d6641ea5720e80b302d3224f8ece11e3c0a067af:BATTLE-REPORT.md` — 赛后复盘（doc_claimed，未逐行核验）。
