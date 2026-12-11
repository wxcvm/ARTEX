---
id: cyber-harness
name: "cyber-harness"
tier: A
repo: "https://github.com/chainreactors/cyber-harness"
pinned_sha: "9b0d42a64c66070bdad3fcabd48fb125f2c87332"
license: "AGPL-3.0"
status: ok
family: [harness]
capabilities:
  recon: 2
  web: 2
  api: 2
  network: 2
  ad: 0
  cloud: 0
  mobile: 1
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 2
  knowledge: 3
  sandbox: 1
  ui: 3
  benchmark: 2
  mcp: 3
  skills: 3
confidence: code_verified
---

# cyber-harness

## 结论摘要

cyber-harness 是 chainreactors 的通用 Agent harness，核心口号是“everything is an extension”。它不是单一渗透工具，而是一套 Go 运行时：宿主（CLI / Web Hub / 嵌入式应用）装载一组按依赖顺序排列的 Extension，扩展再向工具注册表、命令注册表、知识库、事件流、Provider、出口代理贡献能力。固定提交 `9b0d42a64c66070bdad3fcabd48fb125f2c87332` 下 1,626 个文件，Go 约 1,142 个，前端 TypeScript/TSX 约 206 个。

值得直接借鉴的部分：

1. **扩展生命周期有明确契约**：`extension.New(a,b,c)` 显式列出依赖，按声明顺序 Load、逆序 Close；`Provide[T]`/`Use[T]` 借用类型化能力，`Define[T]`/`Add[T]` 贡献条目；Load 失败从失败点逆序回滚。
2. **工具与命令双注册表**：模型看到的是 Tool Registry 的结构化工具；bash 里可以调用 Command Registry 注册的命令（扫描器、proxy 等）。两者共用撤销与排空机制。
3. **MCP → CLI 的桥**：`exts/mcp` 把 MCP 服务别名变成 bash 命令，把工具名变成子命令，把 inputSchema 变成 `--flag`；调用链是 AI → bash → CommandRegistry → MCP client → MCP server。
4. **技能按来源优先级覆盖**：Bundle → `.cyber/skills/` → `.agent/skills/` → CLI 路径；同名后者覆盖前者，正文按需读取，不整包塞进上下文。
5. **事件与产物分离**：AOP 事件流记录事实，`-o` 保存 canonical Event JSONL；Web 归档 Artifact/Loot/cursor，按事件 ID 去重。

局限：它默认**没有文件系统/容器级沙箱**，工具入口本身不创建容器；安全主要靠 Guardrail 工具准入、人工审批与 egress proxy。README 也明确要求只在授权目标上使用。

## 架构与执行流

### 四个产品入口

| 入口 | 产物 | 能力 |
|---|---|---|
| `cyber-scan` | `bin/cyber-scan` | Agent、扫描器、代理路由、IOA、浏览器自动化、被动侦察与爬虫 |
| `cyber-audit` | `bin/cyber-audit` | 源码/二进制审计、证据收集、报告；独立 Go module |
| `cyber-harness` | `bin/cyber-harness` | Web Hub：会话、事件、产物、节点管理 |
| `agent` | `bin/agent` | 最小本地 Agent：文件、终端、Skills、本地子 Agent |

`make`/`make standard` 构建 scan，`make full` 构建带 Web 的主程序，`make audit` 构建审计节点，`make agent` 构建最小 Agent。构建标签在 `editions.env`，步骤在 `Makefile`。

### 扩展装配

`pkg/harness/base.go` 的 `BaseExtensions` 返回固定顺序：hooks registry → events stream → eventbus → logger → CommandRegistry → ToolRegistry → Guardrail → Skill library → Prompt → Egress → Files → Terminal → tmux → Provider。注释明确“每个条目只借用它前面的条目”：注册表先发布 executor，egress provider 先发布路由端点，terminal 才能借用。

`core/extension/extension.go` 的 `Set.Load` 逐项调用 `Load`，全部成功后 `resources.Freeze()` 并置 `active`；任一失败则 `closeFrom` 逆序关闭已加载项。`Scope` 提供 `Init` 与 `Lifetime`：Init 用于初始化，Lifetime 管理长期工作且不继承 Load context 的取消。Close 时依次取消 Lifetime、撤销资源句柄、调用扩展 Close、最后释放借用。

### Agent 运行时

文档把运行时分成 Session → Turn → Agent Run → 模型轮次。标准循环：

1. 检查执行上下文与 Provider，解析本轮 system prompt，调用 `BeforeRun`；
2. 排空 Inbox，把追加输入放进对话；按窗口与预留空间决定是否压缩；
3. 请求 Provider，按错误类型重试或结束；
4. 校验工具调用与 token 预算，执行有效调用，按原调用顺序追加结果；
5. 检查停止条件，继续下一轮或等待后台结果。

同一响应的工具调用可并行，默认上限 16；批次内没有隐式依赖排序。输出被截断的响应不执行工具；缺失 ID/名称/合法 JSON 参数的调用被丢弃。停止原因包括 `completed`、`terminated`、`stopped`、`budget`、`canceled`、`error`。

### Inbox、Subagent 与 IOA

- 每个 Session 有 mailbox；`cyber-scan inbox` 才安装常驻 Router，跨 Run 保存路由上下文，只拥有 `inbox_route`，不获得 shell/文件/执行工具。
- Router 与执行实例都是 `proc.IOFunc`，Kind=`agent`，可用内置 `tmux` 查看/输入/取消；默认最多 4 个任务同时执行，同一任务不并发。
- 子 Agent 有 sync/async/fork 三种：sync 等待结果，async 从新对话开始，fork 使用父对话最后一个完整工具批次边界之前的历史。
- IOA 负责跨节点传输，AOP 事件流记录事实但不承担消息投递。

## Agent 角色与编排

cyber-harness 没有固定的“侦察/分类/利用/报告”角色表；角色由产品入口和扩展组合决定：

- **最小 `agent`**：一个 Session + 标准循环 + files/terminal/skills/subagent，没有扫描器与代理。
- **`cyber-scan`**：在基础扩展上加载 scanner、proxy、IOA、browser、passive、Katana 等；扫描流水线用规则与扫描事件选择工作，可选 AI 阶段。
- **`cyber-audit`**：独立 module，组合审计工具与报告能力。
- **Web Hub**：本身不跑任务，展示 scan/audit/custom AOP 节点的会话、事件与产物。

因此“编排”是扩展装配 + 循环 + Inbox 路由，而不是中心 planner。需要多 Agent 时用 subagent 贡献点；需要跨节点协作时用 IOA。

## 工具/MCP/技能

### 工具与命令

- `Tool Registry`：模型可见的结构化工具；`Command Registry`：命令行能力。`bash` 是 Tool，扫描器与 `proxy` 可作为 Command。
- `BashTool` 用 `mvdan.cc/sh/v3/interp` 处理变量、builtin、重定向、管道、条件执行；展开后的 argv 交给 `core/tool.RunCommand`。已注册 Command 优先于 PATH 同名程序；单独启动的 shell 不访问进程内注册表。
- 工作注册表统一跟踪 PTY 进程、pipe 进程、进程内函数与外部子系统；只有 OS 进程有真实 PID 与退出码。
- 文件扩展有 root 与只读 URI mount，写入用同目录临时文件 + rename，失败保留原文件。

### MCP 桥

`exts/mcp` 用 `mcp-go` 连接 stdio 或 Streamable HTTP 服务，自动把服务别名注册为命令、工具名注册为子命令、inputSchema 属性注册为参数。配置 `ida` 后可以直接在 bash 里：

```sh
ida --list
ida decompile --addr 0x401000
ida decompile --json '{"addr":"0x401000"}'
```

`--list` 输出名称与描述 JSON；`<tool> --help` 生成参数说明与完整上游 schema；`--json`/`--file` 是通用回退。工具名作为独立 argv 传递，不受模型函数名 64 字节限制。Load 时验证整个配置、初始化连接、完成分页发现后一次性贡献所有服务命令；失败回滚已建立连接。

### 技能与知识

- Skill 正文由扩展 Bundle 与本地目录提供；同名按 Bundle → `.cyber/skills/` → `.agent/skills/` → CLI paths 覆盖，后面的来源覆盖前面。
- `cyber://skills/...` 是虚拟文件位置，不是 HTTP 地址；目录存在不代表全文进入模型请求，按选择与引用渐进读取。
- OKF（Open Knowledge Format）把大知识集合组织为索引、概念文档、引用与历史；`okf validate`/`okf test` 只校验格式，不执行文档里的 executor/attester。
- 内置 `cyber` 基础 Skill 通过引用展开工具说明与安全工作方法；IOA 协作组合额外提供 `cyber://skills/ioa/SKILL.md` 与 `ioa://skills/<checkpoint|handoff|swarm|team>/SKILL.md`。

## 记忆与知识

- **对话记忆**：Session 持有对话、队列、身份；Turn 是外部提交，Run 是一次 Agent 执行。压缩在“窗口减去预留空间”后触发，保留最近消息并摘要较早历史，不从未完成的 tool result 切分；空摘要/截断/未缩短估算长度时不替换原历史。
- **持久状态**：inbox 持久状态版本 2，SQLite WAL + FULL 同步保存消息、路由确认、任务历史、输入、执行记录、IOA handoff/result outbox 与游标；目录有独占所有权锁。
- **任务恢复**：执行 journal 同步写完整输入、模型消息与 ToolResult；宿主重启把未结束执行标记 `interrupted`，新执行实例恢复同一任务历史，截断到完整工具批次并注入副作用核对说明。恢复的是任务进度，不是 OS 进程或模型调用栈。
- **知识**：Skills + OKF + 扩展贡献的 scanner 知识；没有内置向量数据库或跨会话事实图（[?] 未在固定 SHA 中发现）。

## 证据/流量/报告

- **事件**：`core/events.Stream` 产生 AOP 事实事件，带 ID、时间与序号；`core/eventbus` 是领域内部类型化通知与有界异步消费。`--observe` 选择观察器，`-o` 保存实际发出的 canonical Event JSONL；未安装的观察项不会因保存日志自动产生数据。
- **流量**：`proxy` 扩展发布稳定 `egress.Endpoint`，内置客户端借用出口，外部程序通过代理与 CA 环境变量接入；单次 `proxy <url> <command>` 创建带 token 的路由租约，后台工作持有到结束。关闭 MITM 保留路由但停止解密与抓包；HTTPS 捕获需要信任 CA。
- **产物**：Web 归档原始 Artifact、Loot 与 cursor，按事件 ID 去重，通过 operation 与 `result_id` 关联证据；浏览器 CSTX WASM 把原生产物投影为资产节点，IndexedDB 保存资产、单次操作观测、关联证据与消费位置。
- **报告**：`cyber-audit` 负责源码/二进制审计的证据与报告；Web Hub 展示会话、事件与产物，不替代报告层。
- **边界**：CLI stdout、扫描器原生结果、`-o` Event JSONL 是三种不同输出；回看只渲染事件，恢复只重建对话再执行新输入，不恢复进程、浏览器、连接或调度计划。

## 沙箱/权限/安全

- **没有默认文件系统沙箱**：文档明确“工具入口本身不创建容器或文件系统沙箱”，外部命令按宿主权限访问文件。
- **Guardrail 工具准入**：Registry 调用经过 `core/tool/hooks.Execute`；Guardrail 在 `tool.before` 检查参数，返回 `record` 继续、`review`/`block` 在 auto 下判断后果、safe 下等待人工审批。否决、过期、取消返回错误；审批只唤醒原调用并执行一次。
- **出口治理**：proxy 扩展统一 egress，支持路由租约、MITM、CA；忽略代理环境或不支持协议的外部程序不保证被捕获。
- **审批不持久**：关闭时取消判断与待审批工作，再撤销处理器并排空调用；重启不恢复可执行审批。
- **部署边界**：容器/VM 是额外边界；README 要求只在授权目标上运行。

## UI/API/部署

- **Web Hub**：`cyber-harness --token <key>`，默认 `http://127.0.0.1:8080`；Quick Connect 生成一行命令，把 scan/audit 节点接到 Hub。
- **API**：跨连接使用 protobuf `Any` 包装的 Envelope；WebSocket 传二进制 Envelope，stdio 传逐行 ProtoJSON Envelope；CLI 历史是逐行 Event，不得直接作为 stdio 输入。`Event.seq` 是会话顺序，`delivery_cursor` 是持久投递位置，不可互换。
- **前端**：`web/frontend`，Next.js 风格构建，`make full`/`make web-build` 需要 Node.js 22 与 `npm --prefix web/frontend ci`。
- **构建**：`CGO_ENABLED=0`；`make all` 产出 scan、agent、hub；`make record` 需要 CGO 与 SDK。
- **配置**：`cyber-harness init`/`cyber-scan init` 写 `~/.cyber/cyber.yaml`，支持 `--project` 覆盖；示例 provider 为 openai-compatible。

## 重要分支

固定 SHA 下共 14 个分支：feature 7、fix 5、default 1、dependabot 1。值得关注：

| 分支 | tip | ahead/behind | 变更 | 工作假设 |
|---|---|---:|---|---|
| `feat/host-extension-points` | `869648e65e32f160597f8ffa86b4982852ed9b6d` | 1 / 2 | 17 文件；`tools`、`core`、`pkg` | 为“把工具运行时嵌入宿主”增加扩展点，直接关系 ARTEX 的嵌入式用法 |
| `feat/relay-gateway` | `aa82858f9a2b4a3a80c560c0cf0cfae7cb7b2027` | 4 / 8 | 25 文件；`exts`、`tools`、`cmd`、`pkg`、`docs` | Relay 网关与 skill 虚拟读取、连接检查，偏远程节点接入 |
| `RuoJi6/feat-skills-skill` | `7fcbea4c164936f5e6096115a7b25b9b7d87c7c2` | 1 / 9 | 31 文件；`exts`、`tools`、`cmd`、`docs`、`examples` | 未配置测绘来源时不加载 passive 命令、文档与 skill，体现“能力按配置装载” |
| `fix/scanner-workdir-and-capture` | `1d2224d040217d301bf5392bca5288b33803a7ea` | 1 / 6 | 10 文件；`tools`、`exts` | 按执行解析 scanner 文件并记录失败 CONNECT，偏扫描可靠性 |
| `feat/curl-retry` | `763042e1c24080d97883b0eda6a9e5f10051a666` | 1 / 6 | 6 文件；`tools`、`exts` | curl 支持 `--retry`/`--retry-delay`/`--retry-max-time` |
| `feat/playwright-drag-by` | `8c6a46b3b99789c2a4dc87cf4de0abd34737036d` | 1 / 6 | 6 文件；`tools`、`exts` | Playwright 增加 drag-by 与 bounding-box 命令 |

这些分支都只领先 1–4 个提交，说明主线吸收很快；`feat/host-extension-points` 与 `feat/relay-gateway` 与 ARTEX 的“embedded harness / 远程节点”最相关。

## ARTEX 映射表

| 外部机制 | ARTEX 模块 | 现状 | 差距 | 建议 | 证据 |
|---|---|---|---|---|---|
| 显式扩展装配与逆序关闭 | `extension/`、`agent/` | ARTEX 有插件/扩展机制，但依赖顺序多为隐式 | 缺少 Provide/Use 类型化借用与 Load 失败逆序回滚 | 引入 `extension.Set` 式生命周期契约，冻结资源表 | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:pkg/harness/base.go#L42-L83` |
| Tool Registry + Command Registry 双轨 | `tools/`、`toolrunner/` | ARTEX 工具体系以 toolrunner 为中心 | 缺少“模型结构化工具”和“bash 命令”共用撤销/排空 | 把扫描器注册为 Command，模型仍走 Tool；共享生命周期 | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L153-L159` |
| MCP 工具映射为 CLI 子命令 | `mcpx/`、`mcphttp/` | ARTEX 有 MCP 客户端与工具暴露 | 缺少“按需发现、不把整个目录塞进函数列表”的 CLI 桥 | 让 Agent 通过 bash 调 `server tool --flag`，按需 `--help` | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/mcp.md#L1-L46` |
| AOP 事件流 + 产物归档 | `evidence/`、`traffic/`、`report/` | ARTEX 有事件/证据/流量存储 | 缺少统一 canonical Event 与 operation/result_id 关联 | 用事件 ID 串起工具调用、流量与 finding | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L197-L222` |
| Skill 来源优先级与 OKF | `skills/`、`knowledge/`、`kb/` | ARTEX 有技能与知识库 | 缺少 Bundle/项目/CLI 多来源覆盖规则 | 定义来源优先级与按需读取，不整包注入 | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/user/knowledge.md#L40-L52` |
| 无默认沙箱的 Guardrail 准入 | `guard/`、`intercept/`、`sandbox/` | ARTEX 有 intercept 审批与沙箱 | ARTEX 的审批/沙箱更重，需避免双重语义 | 保留 intercept 为主，Guardrail 只做参数级前置 | `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L163-L167` |

> 表中证据均为固定 SHA 下的可回读行号；完整列表见下节。

## 采用建议

1. **优先移植扩展生命周期契约**：ARTEX 的 `extension/` 可以借 `Provide/Use` + 声明顺序 + 逆序回滚，减少插件初始化半失败留下的脏状态。
2. **MCP 桥值得单独做一层**：不是把 MCP 工具直接塞进模型函数列表，而是注册成 bash 命令，让模型按需 `--list`/`--help`，这与 ARTEX 的 `mcpx` 方向一致，但 cyber-harness 的 schema→argv 规则更完整。
3. **事件与产物关联**：ARTEX 已有 `evidence` 与 `traffic`，可以借 `operation` + `result_id` 把一次工具调用、抓包、finding 串起来；这比新增一张“事实表”更轻。
4. **不要把“无沙箱”当成默认**：cyber-harness 明确工具入口不建沙箱；ARTEX 已有 sandbox/guard，应保留自己的边界，只借它的审批语义。
5. **许可证**：AGPL-3.0。按 METHOD.md，只摘要设计，不复制代码进 ARTEX；若要移植，必须另开变更并评估 AGPL 传染范围。

## 证据索引

- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:README.md#L21-L31` — 四个入口与定位。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L5-L40` — 宿主/扩展/运行时分离与装配生命周期。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L42-L56` — Session/Turn/Run 与标准循环。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L153-L167` — 工具/命令执行链与 Guardrail 准入。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L197-L222` — 事件、记录、恢复与 Web 归档。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:pkg/harness/base.go#L42-L83` — BaseExtensions 的固定装载顺序。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:core/extension/extension.go#L33-L92` — Set.Load/Close 与逆序回滚。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/mcp.md#L1-L46` — MCP→CLI 映射与调用链。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/user/knowledge.md#L40-L52` — Skill 来源优先级与 OKF。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L58-L98` — Inbox/Router、持久状态与 Subagent。
- `chainreactors/cyber-harness@9b0d42a64c66070bdad3fcabd48fb125f2c87332:docs/architecture.md#L175-L195` — 上下文压缩、知识、Provider 容错。