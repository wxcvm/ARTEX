# ARTEX-private（0.4.3）整合报告

本文记录把二开分支 `ARTEX-private`（0.4.3）移植回主线（0.6.0 → 0.7.0）的做法、判断与验证结果。目标是**主线为基座**：二开的能力按包接进来，主线的对外语义（流量证据、报告、知识库、外部工具、发布更新）不被替换。

## 1. 合并形状

| 角色 | 提交 | 说明 |
| --- | --- | --- |
| 基座（ours） | `origin/main` = `0ede12b` | 主线 0.6.0 |
| 共同祖先（base） | `d119685` | 上游 `Autumn-27/ARTEX` 0.3.15 顶点 |
| 另一方（theirs） | `8e2f59b` | 二开快照，父提交即 `d119685` |

base 的选择用 blob 相似度验证（与二开快照比对）：`d119685` 交集 585 / 完全相同 396，`v0.4.0` 198、`v0.4.2` 281、`0ede12b` 269，因此取 `d119685`。上游仓库现已 404，但祖先链在本地历史里完整（1031 个提交，其中 338 个署名 Autumn-27）。

合并本身是一次 103 处冲突的三方合并：**冲突一律先取主线**（`git checkout --ours`），再用「编译错误」当作待办清单逐处补齐接线。这样做的好处是每一处移植都有编译器背书，不会出现「文件合进来了但没人调用」的假整合。

## 2. 移植方式

### 2.1 新包（整包引入）

`session/`、`tunnel/`、`stage/`、`recon/`、`honeydetect/`、`c2/`、`kbclient/`、`selfupdate/`、`mcpx/`、`licensing/`、`agent/chainskel/`。

### 2.2 命名冲突：`kb` 一分为二

两个分支都有 `kb/` 但语义不同：

- 主线 `kb/`：文档/知识检索（`Open` → `*KB`，带 FTS）；
- 二开 `kb/`：SQLite 知识库客户端（`Entry` / `Client` / CVE 同步）。

处理：二开的整包移到 **`kbclient/`**（包名改为 `kbclient`），依赖它的文件保留 `kb "github.com/Autumn-27/artex/kbclient"` 别名，改动量最小；主线 `kb/` 原样不动。`db/kb_meta.go` 需要的 `kb.Meta` 单独补在 `kb/meta.go`。

### 2.3 冲突修复手法：`*_graft.go`

冲突区里「主线没有、二开有」的函数，按主题写进独立的 `*_graft.go`，而不是把主线文件改成二开的形状。这样后续 diff 主线原文件时不会看到大片无关改动：

- `server/engine_steer_graft.go`（`steerMsg`、`SteerWorkFrom`、`RunningIntentsForTask`、`PendingSteers`）
- `server/engine_routine_graft.go`（`runTaskRoutine`，panic 隔离 + 复位 running 意图）
- `server/manager_graft.go`（任务级代理、上游选择、浏览器 MCP 代理配置）
- `server/roe_wiring.go`（RoE 三态、范围规则、访问声明解析）
- `server/task_experts_graft.go`、`server/reseed_exploit_graft.go`、`server/intranet_graft.go`
- `agent/worker_rules_graft.go`、`agent/fact_confidence_graft.go`、`agent/honeypot_rules_graft.go`、`agent/confirm_fact_graft.go`、`agent/proven_finding_graft.go`
- `db/probe_graft.go`、`db/intercept_builtin_rules_graft.go`、`report/finding_reproduction_md.go`、`traffic/passthrough_list.go`、`cmd/artex/net_graft.go`

### 2.4 结构体字段并集

`Server`（23 个）、`Manager`（3 个）、`Engine`（5 个）、`Config`（4 个）的字段用脚本取并集追加，避免手抄漏字段。

### 2.5 提示词顺序

worker 系统提示的代码固定尾按二开顺序拼装（利于 prompt 缓存，稳定块在前、per-intent 易变块在后）：

```
正文 + 流量工具段 + 不可信数据规则 + 证据先行 + 工具纪律 + shell 方言
     + shell 机会规则 + 会话台账规则 + chainskel.WorkerMetaRules
     + 反陷阱红线 + 收尾语 + 中间产物规约(runDir) + 破甲段
```

planner 尾部追加 `不可信数据规则 + chainskel.PlannerMetaRules + 蜜罐处置纪律`；mainagent 尾部追加破甲段（recency 最高）。收尾词对 worker 追加代码固定的「结束前对照自检」。

## 3. 数据库

`db/schema.sql` 追加（全部幂等，沿用启动自动迁移）：

- 18 张新表：`pending_scope`、`skill_categories`、`skill_docs`、`kb_entry_meta`、`armor_presets`、`finding_surface_overrides`、`finding_checks`、`sessions`、`webshell_commands`、`credentials`、`tunnels`、`vps_hosts`、`c2_listeners`、`c2_sessions`、`c2_tasks`、`c2_events`、`c2_files`、`egress_proxies`；
- 19 个索引；
- 既有表的增量列：`tasks.remark` / `worker_count`、`task_templates.remark` / `worker_count`、`findings.reproduction`、`assets.honeypot_score` / `honeypot_evidence`、`intercept_rules.builtin`、`conversations.task_id` / `webshell_session_id` / `c2_session_id`、`finding_traffic_bindings.step_index`、`sessions.*`（6 列）、`vps_hosts.*`（5 列）；
- `agents_key_check` 放宽到允许点号（`worker.intranet` 这类提示词变体 key）。

`db/findings.go` 的 `findingSelectCols` 增加 `COALESCE(f.reproduction,'null'::jsonb)`，三处 scan（`scanFindings` / `ListFindingsForExport` / `GetFinding`）同步补字段——JSONB 列直接扫进 `jsontext.Value` 会在 NULL 上失败，必须 COALESCE。

## 4. 明确的分歧与取舍

| 主题 | 取舍 | 理由 |
| --- | --- | --- |
| 报告里的复现步骤 | 两套渲染并存 | 主线有「人工复现记录」表（`findingReproductionMarkdown`），二开有结构化配方（`reproductionMarkdown`）；同一漏洞可能两者都有，都渲染 |
| 流量证据开关 | 关掉流量绑定仍注入复现引导 | 主线注释记录过 task 604 的教训：两个功能被耦在一起导致 `reproduction` 永远是 NULL |
| 客串只读（guest） | 不移植 | 该特性不在本次范围，对应测试 `guest_readonly_test.go` 删除 |
| MITM 代理 Basic 认证 | 不移植 | `traffic/auth_test.go` 依赖 `tr.auth` / `ARTEX_PROXY_AUTH`，特性未接，测试删除 |
| 更新链 | 收敛为 selfupdate 一条 | 二开 `selfupdate`（minisign + apply/rollback）为主干，主线 `release_update` 的镜像回退折进它的版本查询；0.6.0 的汇总 handler 删除 |
| licensing | 保留不接线 | 与 0.3.63 起的口径一致：启动不校验、不阻断 |
| 门控默认值 | 绑非 loopback 即开启 | 用户决定；`ARTEX_GATE=off` 关闭，入口路径启动时打印，`/api/health` 与 loopback 豁免 |
| 宣传物料与运维包 | 不入库 | `poster-out/`（138）、`packaging/`（113）、`migration/`（7）已从合并中剔除；四篇乱码文件名的中文文档改名进 `docs/zh/` |

## 5. 验证

环境：Windows，Go 1.27.4，Node 24.20.0；本地临时 PostgreSQL 16 集群（端口 55432，`scram-sha-256`，库 `artextest`）。

```
go build ./...   → 0
go vet ./...     → 0
go test ./...    → 31 个包 ok，exit 0（先清空并重建测试库）
```

说明：

- 测试库按包隔离（`db.SuffixTestDatabase`），跑之前需要清空 `artextest%` / `artex_%` 并重建 `artextest`；残留数据会让 `llm_profiles` 唯一键冲突，属于测试卫生问题而非代码问题。
- `TestEnsureDatabaseConcurrentCreation` 的清理改为「先 terminate 后端再 `DROP DATABASE ... WITH (FORCE)`」——六个并发 `ensureDatabase` 的连接不关，10s 窗口在满载并行时会超时。
- 未执行的验证：前端 `next build` / `npm test`、靶场 E2E、Windows 桌面打包（按计划这三项不在本次验收范围）。

## 6. 收尾对账

原计划五项全部落地，逐项对账：

1. **前端**：侧边栏新增「内网作战」组；`api.ts` 吸收 106 个接口与 `taskQuery`，`types.ts` 吸收 52 个类型声明；`next build` 通过且 5 个新路由预渲染，`npm test` 135 项通过。
2. **更新链**：selfupdate 为唯一路径（主线镜像回退折进它的版本查询）；`/api/update/{check,apply,rollback,stream}` 四路由注册（此前 apply/rollback 是 404）；`start.sh` / `start.bat` 对 `ExitRestart`(75) 立即重拉并重置退避。
3. **启动自举**：`main()` 在任何监听/开库之前调 `selfupdate.Bootstrap()`——暂存件校验 + 冒烟后换装，失败则丢弃并继续跑旧版；换装后的下次启动累计尝试、超限自动回滚，结论经 `server.SetBootUpdateState` 透给 `/api/update/check`。`artex doctor` 在自举**之前**分流，保持只读承诺。
4. **运维链**：`packaging/tools-manifest.json` 与 `packaging/artex.service` 回库；doctor 端到端可用（汇总 `OK 2 · WARN 5 · FAIL 0`），清单解析 23 个工具。
5. **`worker.intranet`**：变体机制随合并带入——`renderSystemVariant("worker","intranet",…)` 取 DB 覆盖、内网期追加代码固定纪律尾、开机清理该 key 上的无效工具/技能绑定；`agents_key_check` 已允许点号。

仍明确不做（设计决策，非缺口）：`licensing` 不接线（启动不校验）；MITM 代理 Basic 认证不移植；不做跨库写入复制（见 §7）。

### 验证快照（0.7.0 收尾）

```
go build ./...                 → 0
go vet ./...                   → 0
go test ./...                  → 31 个包 ok（清空重建测试库后）
cd web && npm run build        → ok，/intranet /webshell /c2 /armor /proxy-pool 预渲染
cd web && npm test             → 135 pass / 0 fail
artex doctor                   → OK 2 · WARN 5 · FAIL 0
git diff --stat origin/main..  → 12 commits，1017 files，+213696 / -6808
```

## 7. 知识库：两库一读面

两个库的定位不同，硬做双写会互相污染，所以最终做法是**一个读取面，两个来源**：

| | 部署知识库（`kb`） | 跨靶标库（`kbclient`） |
| --- | --- | --- |
| 文件 | `<knowledge_dir>/knowledge.db` 的 `poc` 表 | DSH redteam home 的 `knowledge.db` |
| 打开方式 | **只读**（`mode=ro`）——ARTEX 不写源库 | 读写（`kb_add` 唯一写入口） |
| 条目模型 | title/category/kind/tags/verified/usage/content | + code、polarity(positive/negative/context)、hit_count、engagement |
| 检索 | FTS5（有则用）→ LIKE 兜底 | 分词打分 + 分桶（ammo/playbook/negative） |

实现要点：

- `kb_search` 先查部署库（本部署的策展条目优先），再查跨靶标库补齐到 `limit`，命中统一成 `kb.Hit` 并带 `source=deployment|cross-target`；`tier` 对跨靶标条目由桶决定（ammo / playbook / negative），`code`、`polarity` 一并带出，`sources` 给出各库命中数。
- `kb_get` 接受两种句柄：数字 `id` 走部署库，`code`（或 `key`）走跨靶标库；数字 id 在部署库未命中时回退到跨靶标库查同一个 id。
- 跨靶标正文出库前过 `goaltext.Normalize`（原有防拒答处理），部署库正文同样过一遍；库里的原文不动，UI 与导出仍是原话。
- 未做写入复制的原因写在表里：部署库是只读源，任何「写回去」都会改到上游数据；`kb_add` 继续只写跨靶标库。
- 两个库都没配时，`kb_search`/`kb_get` 根本不注册（与 0.6.0 行为一致）。
- 跨靶标库的 `poc` 表读写有包内夹具测试（`kbclient/poc_test.go`）：三件套门禁、按 code 合并与 COALESCE 保留、稳定 code 派生、FTS 重索引、分桶检索与极性过滤、`Get` 的 code/id 双寻址与 `hit_count` 复用记账、侧车 > 列 > 启发式的极性优先级。
