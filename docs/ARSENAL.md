# ARSENAL —— 军火库：能力资源目录与能力链

> 目录文件：`arsenal/catalog.json`（内嵌进二进制）；代码：`arsenal/`；命令：`artex arsenal`。
> 本文说明字段语义、校验口径、与 guard/审批的对接方式，以及维护流程。

## 1. 它解决什么问题

平台原来有两份分散的事实：`packaging/tools-manifest.json` 记录**装了什么二进制**，`skills/` 记录**怎么打**。
缺的是中间一层——**「这类能力我们有哪些资源、各自要什么授权、在这条链的哪一步」**。军火库目录补的就是这层：

- 十类能力的可检索索引（exploit / evasion / implant / credential / persistence / c2 / automate / covert / exposure / resilience）；
- 每条资源的授权档位、噪声、侧（操作机/目标侧）、集成方式；
- 九条能力链模板，把「入口 → 利用 → 落点 → 通道 → 横向」固定成可复核的阶段序列；
- 一份显式的**不收录清单**：写清楚不做什么，以及用什么替代。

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
artex arsenal exclusions               # 不收录清单与替代路径
artex arsenal list --json              # 机器可读输出
```

`check` 是 CI 与部署预检的入口：`binary` 条目对不上钉版清单就是 error（目录骗了人），
`skill` 目录缺失只是 warn（裁剪部署正常）。`artex doctor` 已内置同一套校验，只输出一行汇总。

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
4. 改完跑 `go test ./arsenal/` 与 `artex arsenal check`，两者都过再提交；
5. 升 `version`（日期-序号），CHANGELOG 里记一行。

不收录的类别不要偷偷加回来：写进 `excluded`，给原因和替代路径。测试 `TestExclusionsAreActionable`
会强制每条都有 `reason` 与 `substitute`。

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

## 8. 不收录清单

见 `artex arsenal exclusions`。当前六条：可部署勒索/擦除器、真实泄露凭据库、第三方目标无人值守攻击链、
签名窃取、供应链投毒、生产环境未授权持久化。每条都给了替代路径——不是「不做」，是**换成可复核的做法**。