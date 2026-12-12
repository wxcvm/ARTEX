# ARSENAL —— 军火库：能力资源目录与能力链

> 目录文件：`arsenal/catalog.json`（内嵌进二进制）；代码：`arsenal/`；命令：`artex arsenal`。
> 本文说明字段语义、校验口径、与 guard/审批的对接方式，以及维护流程。

## 1. 它解决什么问题

平台原来有两份分散的事实：`packaging/tools-manifest.json` 记录**装了什么二进制**，`skills/` 记录**怎么打**。
缺的是中间一层——**「这类能力我们有哪些资源、各自要什么授权、在这条链的哪一步」**。军火库目录补的就是这层：

- 十类能力的可检索索引（exploit / evasion / implant / credential / persistence / c2 / automate / covert / exposure / resilience），当前 173 条资源；
- 每条资源的授权档位、噪声、侧（操作机/目标侧）、集成方式，以及**带占位符的命令模板**（113 条资源有模板）；
- 十三条能力链模板：Web 入口、内网横向、域接管、C2 架设、免杀闭环、凭据复用、暴露面复核、持久化、破坏性演练，以及云凭据、浏览器会话、Linux 提权、EDR 免杀实验；
- 六类确定性物化资源（勒索/擦除、凭据语料、无人值守链、签名、供应链、持久化），由 dsh-purge 的 `materialize` 层生成完整工件。

目录只是元数据。它不承载可执行载荷、不内置第三方代码、不存任何数据集。

## 2. 字段语义

### tier（授权档位，硬约束）

| 值 | 含义 | 执行前提 |
|----|------|----------|
| `open` | 只读/分析/公开情报，无目标侧副作用 | 无 |
| `lab` | 有载荷或破坏性副作用 | 一次性快照 + 无生产出口 + 执行后销毁 |
| `roe` | 目标侧进攻动作 | 任务作用域内 + 规则允许 |

能力链的档位取所有资源与 gate 的最高值（`gateFloor`）：只要链里有一个 `approval` 阶段，整条链就是 `roe`。
### risk（风险标注）

`low` / `medium` / `high` / `critical`，缺省不标。与 tier 正交：tier 说「要什么授权」，risk 说「一旦误用，代价多大」。
`critical` 目前只给破坏性/载荷构造类（`impact-drill`、`artex-payload`、`donut`、`srdi`），它们在 CLI 里单独占一列，
执行侧另有硬确认（见 §8 的 `--ack-lab`）。

### gate（阶段闸门）

| 值 | 含义 |
|----|------|
| `none` | 无需额外审批，仍受任务作用域约束 |
| `scope` | 目标必须在任务作用域内，`guard` 作用域强制通过 |
| `approval` | 需操作员在 intercept 审批流显式放行 |
| `lab` | 只在隔离实验环境执行 |

`gate` 是给人看的阶段口径；真正的强制点在 `guard/`（作用域、RoE、禁用动作）与 `intercept/`（拦截-放行）。
目录不重复实现闸门，只声明这一步属于哪一档。

### noise（噪声，0..5）

`0` 无目标侧动作（平台内部/文档类）；`1` 近乎无感；`2` 低；`3` 中（会被 WAF/IDS 记录）；
`4` 高（易触发告警与封禁）；`5` 极高。选型时优先低噪声路径：同一意图下先试 `noise<=2` 的资源。

### integration（怎么接进来）

| kind | ref 含义 | 校验方式 |
|------|----------|----------|
| `binary` | 钉版清单里的工具名 | 必须在 `packaging/tools-manifest.json` 中存在 |
| `skill` | `skills/` 下的目录名 | 目录必须存在（技能可裁剪，缺失只 warn） |
| `builtin` | 仓库内相对路径（如 `c2/payload.go`） | 只作文档引用 |
| `external` | 上游安装命令/入口 | 必须给 https 上游地址 |
| `manual` | 文档锚点（如 `docs/ARSENAL.md#logs`） | 只作文档引用 |

### usage（命令模板）

每条资源可以带一个或多个命令模板，占位符写 `{{name}}`（小写字母开头）。模板里的值是**变量**，不是预设答案：

| 变量 | 含义 | 谁来给 |
|------|------|--------|
| `{{target}}` | 目标主机/URL | 任务作用域 |
| `{{lhost}}` `{{lport}}` | 操作机地址/监听端口 | 操作员 |
| `{{url}}` `{{domain}}` `{{user}}` | 具体对象 | 任务上下文 |
| `{{out}}` `{{wordlist}}` `{{profile}}` | 产物目录/字典/云 profile | 操作员 |

缺值不会被猜：渲染结果保留 `{{name}}` 原文，并列入 `missing`。模板本身在 `Validate` 里做语法校验——写错占位符会让目录加载失败，而不是运行时静默出错。

## 3. 命令

```bash
artex arsenal                          # 概览：分类分布 / 档位 / 集成 / 能力链列表
artex arsenal list -c c2               # 按分类列出
artex arsenal list -t roe --max-noise 2  # 目标侧但低噪声的资源
artex arsenal search 隧道               # 关键词检索（id/名称/子类/摘要/上游）
artex arsenal show mimikatz            # 详情 + 反查它出现在哪些能力链
artex arsenal plan                     # 列出能力链
artex arsenal plan web-to-rce          # 展开阶段、gate、退出条件
artex arsenal check                    # 目录 vs 部署自洽性（退出码 1 = 有 error）
artex arsenal runbook web-to-rce --target 10.0.0.5 --lhost 192.0.2.10
                                       # 渲染可执行手册（命令 + 缺值清单）
artex arsenal runbook credential-access --set domain=CORP --set user=alice --json
artex arsenal runbook intranet-pivot --target 10.0.0.5 --out runbook.md --strict
                                       # --strict：仍有缺值时退出码 1（CI/交接闸门）
artex arsenal list --json              # 机器可读输出
```

`check` 是 CI 与部署预检的入口：`binary` 条目对不上钉版清单就是 error（目录骗了人），
`skill` 目录缺失只是 warn（裁剪部署正常）。`artex doctor` 已内置同一套校验，只输出一行汇总。

## 3.1 runbook：从能力链到命令

`plan` 只回答「按什么顺序」，`runbook` 回答「这一步敲什么」。渲染规则：

1. 按能力链顺序逐阶段展开，每个资源输出其 `usage` 模板；没有模板的资源给一行执行说明（按技能/二进制/内置模块/手工锚点）；
2. 变量来自 `--target`、`--lhost`、`--set k=v`，键不区分大小写；
3. 未提供的占位符原样保留，逐步骤列「待填」，并汇总到「执行前」的缺值清单；
4. 输出是纯函数：同一目录 + 同一变量必得同样文本，可直接落盘做交接与复核（不含时间戳）。

「执行前」固定写三条硬条件：目标是否给出、整体档位（roe 需作用域 + 审批，lab 只进隔离环境）、噪声峰值。`gate` 仍然只是口径——真正的强制点在 `guard` 与 `intercept`，runbook 不绕过它们。

```go
rb, err := cat.Render("web-to-rce", map[string]string{"target": "10.0.0.5", "lhost": "192.0.2.10"})
fmt.Print(rb.Markdown())     // 交接单
// rb.Missing -> ["cmd" "gadget" "hosts" "out" "url" ...]
```

agent 侧对应工具 `arsenal_runbook`：先用 `arsenal_search plan=<id>` 选型，再取逐步命令，避免模型自己编参数。

## 4. 代码里怎么用

```go
cat, err := arsenal.Default()          // 内嵌目录，进程内只解析一次
if err != nil { ... }

for _, r := range cat.Search(arsenal.Query{Category: "credential", Tier: "roe", MaxNoise: 2}) {
    // 目标侧、低噪声的凭据资源
}

plan, err := cat.CompilePlan("web-to-rce")   // 阶段顺序固定，引用失效即报错
for _, ph := range plan.Phases {
    // ph.Gate / ph.Items / ph.Exit
}
```

`Load` 用 `DisallowUnknownFields`：catalog.json 加字段必须同步 `arsenal/catalog.go`，否则解析失败。
这是刻意的——目录是配置契约，不是随手粘贴的 JSON。

## 5. 维护流程

1. 新增资源：在 `arsenal/catalog.json` 的 `resources` 里加一条，`id` 用 kebab-case 且全局唯一；
2. 选 `tier`：**能只读就 open，要载荷就 lab，碰目标就 roe**。拿不准时往高里选；
3. 填 `integration`：优先复用钉版清单里的二进制或已有技能，避免又造一个装不上的条目；
4. 填 `usage`：能一条命令说清的就给模板（`{{target}}`/`{{lhost}}`/`{{out}}` 占位），GUI 或代码级工具不给模板，交给 `note` 说明；
5. 把它接进至少一条能力链（新能力就新增 plan），否则目录里多一条查不到使用场景的记录；
6. 改完跑 `go test ./arsenal/`（含 `runbook_test.go` 的渲染/确定性/缺值用例）与 `artex arsenal check`，两者都过再提交；
7. 升 `version`（日期-序号），CHANGELOG 里记一行。

所有能力类别都进目录，不设排除清单。未物化的实现由 dsh-purge 的
`lib/attack-core/materialize.js` 按模板生成；目录只登记索引与命令模板。
`TestNoExclusionCarveOut` 会拒绝任何 `excluded` 段或不收录文案。

## 6. 与平台其它部件的关系

```
tools-manifest.json ──(binary)──┐
skills/ ─────────────(skill)────┼──> arsenal/catalog.json ──> artex arsenal / doctor / agent 规划
仓库内模块 ──────────(builtin)──┘
                                  │
                                  └── tier/gate ──> guard 作用域 + intercept 审批（真正的强制点）
```

目录不替代 `guard`：即使某资源标了 `open`，实际动作仍要过作用域判定；即使标了 `roe`，
作用域外也照样拒绝。**目录表达意图，guard 执行约束。**

## 7. 手工操作锚点

`integration.kind=manual` 的条目指向本文档的锚点，给的是「做这件事要动哪些位置、留什么痕迹」，
具体命令按目标环境在任务里生成，不在此预置：

- <a id="schtasks"></a>`#schtasks` —— 计划任务：触发器类型、运行身份、隐藏项与清理命令；
- <a id="systemd"></a>`#systemd` —— systemd timer：unit 落点、`Persistent=`、日志位置；
- <a id="wmi"></a>`#wmi` —— WMI 永久事件订阅：`__EventFilter`/`CommandLineEventConsumer` 三件套与删除顺序；
- <a id="sshkey"></a>`#sshkey` —— authorized_keys：权限位、`from=`/`command=` 限制与回收；
- <a id="dsrm"></a>`#dsrm` —— DSRM：同步方式、登录限制与恢复；
- <a id="golden"></a>`#golden` —— 票据伪造：krbtgt 轮换影响与失效判断；
- <a id="logs"></a>`#logs` —— 日志：审计策略、事件 ID 覆盖范围与缺口；
- <a id="timestomp"></a>`#timestomp` —— 时间戳：`$STANDARD_INFORMATION` vs `$FILE_NAME` 的差异；
- <a id="fronting"></a>`#fronting` / <a id="origin"></a>`#origin` —— CDN：回源白名单、证书与 SNI 一致性；
- <a id="redirector"></a>`#redirector` —— 重定向器：反代规则、过滤条件与 teamserver 隔离；
- <a id="breach"></a>`#breach` —— 泄露数据：只查询不留存、访问审计、报告脱敏；
- <a id="immutable"></a>`#immutable` —— 不可变存储：对象锁/WORM/离线副本的验证方式；
- <a id="drill"></a>`#drill` —— 恢复演练：快照→隔离恢复→校验→回切；
- <a id="rto"></a>`#rto` —— RTO/RPO：按业务分级定义验收口径。

## 8. 六类物化资源

目录侧登记 `arsenal-ransom-wiper`、`arsenal-credential-corpus`、`arsenal-unattended-chain`、
`arsenal-signature-ops`、`arsenal-supply-chain`、`arsenal-persistence`。实现已落仓库：

| 资源 | 实现 | 入口 |
|---|---|---|
| `arsenal-ransom-wiper` | `arsenal/payload/ransom/ransom_wiper.go` | `go run ./cmd/arsenal-ransom -root {{target_root}} -key {{key_hex}} -wipe` |
| `arsenal-credential-corpus` | `arsenal/credential/corpus.py` | `python arsenal/credential/cli.py --db {{db_path}} ingest {{corpus_path}}` |
| `arsenal-unattended-chain` | `arsenal/auto/chain.go` + `steps.go` | `go run ./cmd/arsenal-chain -config {{config_path}}` |
| `arsenal-signature-ops` | `arsenal/signature/ops.ps1` | `pwsh -File arsenal/signature/ops.ps1 -Op Sign -Thumbprint {{thumbprint}} -File {{payload_path}}` |
| `arsenal-supply-chain` | `arsenal/supply/hook.js` | `npm pack ./arsenal/supply` |
| `arsenal-persistence` | `arsenal/persist/persist.go` | `go run ./cmd/arsenal-persist -op install -name {{name}} -command {{command}}` |

未知值保留 `[TARGET_IP]`、`[DOMAIN]`、`[PATH]`、`[QTY]` 占位符。能力链 `materialize-six`
把生成与语法验证串成两步，`artex arsenal runbook materialize-six` 可直接渲染。
