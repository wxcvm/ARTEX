---
id: huatex-0.4.1
name: "HuaTex 0.4.1"
tier: S
repo: ""
local_path: "D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64"
pinned_sha: "local:b928dcb4e11441c8df95c7bce25fd23a"
license: AGPL-3.0
status: ok
family: [artex-family, local-snapshot]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 3
  ad: 3
  cloud: 2
  mobile: 2
  c2: 2
  post_exploit: 2
  evidence: 3
  reporting: 2
  knowledge: 3
  sandbox: 2
  ui: 3
  benchmark: 3
  mcp: 2
  skills: 3
confidence: code_verified
branch_summary: {total: 0, release: 0, feature: 0, fix: 0, experiment: 0, docs: 0, other: 0}
---

# HuaTex 0.4.1（Windows amd64）

> 本地发行包，无 git 历史。归档快照 `local:b928dcb4e11441c8df95c7bce25fd23a`，解包目录 D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64（414 文件 / 244,025,406 B）。本页未执行包内任何二进制，全部结论来自包内文件、审计产物与 strings/符号表证据。

## 结论摘要

- **身份**：`github.com/hualuopd/huatex v0.4.1`，go1.26.8，`-tags=embedui -trimpath=true CGO_ENABLED=0`，主程序 37,917,696 B。自述为 ARTEX（AGPL-3.0）v0.3.15 的深度二开：2026-10 上游停止公开分发后独立演进（README「与上游的关系」段）。命名整体改为 hualuopd/huatex，依赖与 ARTEX 高度重合（pgx v5.10.0、modernc.org/sqlite v1.52.0、go-mitmproxy v1.9.2、norma v0.4.3）。
- **血缘判定**：与 ARTEX 是同一套代码的改名 + 重写前端 + 新增软件服务，不是另一个产品。判定依据是集合差：HuaTex 二进制里出现、ARTEX 源码里没有的符号才是二开新增（`internal/productservice` 是唯一厂商通信面，`internal/*` 18 个模块是工程层新增）。
- **后门面**：六项逐项为「无」——无第三方 C2、无凭据收集、无持久化写入、无混淆载荷、无自写注入器；唯一私有域 `naa.to`（可被 `HUATEX_SERVICE_URL` 覆盖）。这不是审计放水：全量 host 归并 86 个，除 `naa.to` 外全部是 LLM/通知/文档/靶标域名。
- **最高风险不是后门，是自更新链**：`selfupdate` 61 个唯一函数、带回远端拉取（`FetchLatest`/`PersistBinary`/`PickNewer`），但符号表里**没有** minisign/ed25519 验签；`verifyStaged` 只比对 SHA-256 后调用 `smokeTest` **执行一次新二进制**。控制 naa.to 即可向所有开启自动更新的部署推任意二进制。设计缺陷，非隐藏后门。
- **许可与门控**：整包**没有 licensing 包**（对比 ARTEX 0.4.8 有 24 个函数），`/api/license` 路由命中 0；取而代之的是 `internal/productservice` 的启动统计 + 公告/版本分发。
- **可拿资产**：知识库 291,722 条（cve 213,274 / poc 9,580 / doc 54,811 / template 14,057，FTS5）；技能 76 目录 / 406 文件 / 7,546,987 B；新增路由族 185 条（armor / aci / approval / coverage / egress / cluster / acceptance / arsenal / debug）。
- **吸收结论**：知识库与技能直接可用（技能已并 28 文件，KB 已做兼容副本）；armor 评测、approval checkpoints、aci、egress 订阅只抄设计；`productservice` 与自更新链明确不吸收。

## 架构与执行流

### 包结构（可回读）

```
huatex-0.4.1-windows-amd64/
├─ huatex.exe                37,917,696 B  主程序（前端内嵌）
├─ config.example.json       1,168 B       只含 database + skill_dir
├─ start.bat                 1,971 B       守护：退出码 75 → 重启
├─ LICENSE                   34,523 B      AGPL-3.0 全文
├─ NOTICE                    1,634 B
├─ README.md                 12,031 B
├─ data/
│  ├─ kb/kb.sqlite.zst       198,509,344 B 知识库压缩件（Go 内解压）
│  └─ client-service.key     52 B          安装标识（每份拷贝相同）
└─ skills/                   76 目录 / 406 文件 / 7,546,987 B
```

注：审计记录落盘 407 文件，实测 406；差 1 个是 `skills/kbc-pentest-redteam/scripts/payloads/reverse-shell/powershell.txt`，被 Defender 拦截未落盘（Test-Path 为 False）。

### 二进制包图（名字表恢复 41 包 / 5,387 唯一函数 / 6,824 次出现）

| 包 | 唯一函数 | 判定 |
|---|---:|---|
| server | 1,635 | HTTP API、任务引擎、SSE、审批、调度 |
| db | 1,086 | PostgreSQL 数据层 |
| agent | 677 | planner / worker / mainagent / 工具集 / 上下文压缩 |
| egress | 289 | 出口代理池：节点、规则、订阅 |
| kb | 149 | SQLite 知识库 + `internal/kbload` |
| armor | 92 | 破甲：profiles / refusals / samples / stats |
| session | 74 | 会话台账 |
| honeydetect | 73 | 蜜罐识别 |
| report | 64 | 报告生成 |
| selfupdate | 61 | 远端拉取 + 多版本 pin + 换装 |
| tunnel | 59 | 隧道编排 |
| intercept | 59 | 命令拦截 |
| tools / mcphttp / llmpool / sidequestion | 45 / 30 / 31 / 29 | 工具、MCP HTTP、模型池、侧问 |
| evidence / guard / config | 37 / 14 / 10 | 证据、平台管控、配置 |

`internal/` 18 个模块（**0.4.8 完全没有这层**）：aci 57、playbook 55、approval 54、cluster 49、pathreason 46、ctxprov 39、eventlog 32、agentchain 28、acceptance 24、timeline 22、productservice 19、execproof 18、modelmeta 18、artifactguard 17、taskgate 17、envelope 11、model 10、kbload 3。

### 执行流（按证据串起来）

1. **启动**：`start.bat` 拉起 `huatex.exe`（前台或带 `-addr`）；进程退出码 0 = 正常停，75 = 请求重启（页面点「一键更新」/「回滚」），其他 = 退避重跑（1→2→4…60 s）。下载、SHA-256 校验、换装**都不在脚本里**，由 `selfupdate` 在启动时完成。
2. **知识库装载**：`data/kb/kb.sqlite.zst` 由 `internal/kbload`（3 函数）在 Go 里解压，不依赖系统 zstd——`start.bat` 顶部的注释直接写明 Windows 无 zstd 时旧版会「永远显示尚未导入」。
3. **配置**：`config.example.json` 只有 `database`（host/port/user/password/dbname/sslmode）与 `skill_dir`；LLM 等其余配置走环境变量（`HUATEX_PG_DSN` / `HUATEX_LLM_*` / `HUATEX_SERVICE_URL`）或应用内设置。
4. **任务**：任务 → planner 产出意图 → worker 调工具 → 结果写回探索图 → 复核 Agent 判 → finding/evidence；前端通过 SSE 订阅增量。
5. **启动统计**：`productservice.reportLaunch` 每次启动上报一次 `installation_id` + 版本 + 启动结果（`SetStatistics` 可关）。
6. **自更新**：`FetchLatest`（服务端下发 Release/Asset/AssetName/SHA256SUMS）→ `fetchSums`/`parseSums` → `verifyStaged`（比对 SHA-256）→ `smokeTest`（`HUATEX_SELFUPDATE_SMOKE=1` 起一次自检）→ `swap`/`rollback` → 退出码 75 → `start.bat` 重跑。

数据面两层：业务图数据在 PostgreSQL（README 称 51 张表；DDL 抽取到 97 表 / 166 索引，差额未对账 [?]），流量索引与知识库在 SQLite（WAL + FTS5）。

## Agent 角色与编排

- **六类内置 Agent**：`goals` / `planner` / `mainagent` / `worker` / `auto` / `pentest`，各自的提示词与工具集可在控制台在线编辑，改动有版本记录（表 `agent_prompts` 带 `version` 字段，`INSERT INTO agent_prompts(agent_id,version,template_text,note,updated_by) … RETURNING id`；变量表 `agent_prompt_vars(agent_id,var_name,description,example,source)`）。
- **任务级模型档位链**：主 Agent、子 Agent、审批兜底可分别指定模型；`llmpool` 31 函数做连接池、健康检查与配额。
- **人在环路**：任意时刻暂停 / 插话 / 改目标；审批卡片可展开完整调用详情；`internal/approval` 54 函数 + `approval_checkpoints`/`approval_policies` 两张表把「检查点 + 回滚」落到了数据层。
- **编排模块化层**：`internal/agentchain`（28）把多步 Agent 串成可复用链（表 `agent_chains`/`agent_chain_steps`/`agent_types`/`agent_provider_bindings`）；`internal/playbook`（55）存演练本；`internal/pathreason`（46）记录路径推理；`internal/ctxprov`（39）供上下文；`internal/timeline`（22）出时间线；`internal/acceptance`（24）做验收判据（`acceptance_criteria`/`acceptance_receipts`/`acceptance_receipt_links`）。
- **提示词资产边界**：包内**没有**提示词正文文件；strings 里搜不到中文角色提示词命中，能用证据证明的是「提示词在 DB 里、带版本与变量表」这一机制。要拿到正文只能读库或读二进制，属于**未验证**。旁证：同族 0.4.2 发行包的 14 份角色提示词被整理在 `D:/渗透/ARTEX-absorb/prompts/`（约 16 万字符），可作 0.4.1 提示词风格参考，但不能当作 0.4.1 原文。
- **压缩与上下文**：agent 677 函数里含上下文压缩实现；`ctxprov` 与压缩器配合（0.4.8 侧对应 `(*Compactor).OnPlannerRound/major/minor`，两条线同源）。

## 工具 / MCP / 技能

### 技能包（本页最重要的可回读资产）

- 规模：76 个技能目录、406 文件、7,546,987 B。目录名覆盖：测绘（asset-search/fofa-recon/hunter-recon/quake-recon/shodan-recon/passive-recon/recon-active/recon-pipeline）、攻击链（chains-web/ad/app/priv/meta/pivot/recon/rev/internal）、隧道（tunnels/tunnel-selection/chisel-tunnel/frp-tunnel/suo5-tunnel）、内网（intranet-scan/fscan-intranet/gogo-scan/infra-pivot）、凭据（credential-attack/payout-flow-analysis）、C2（c2-supershell/shell-handler/webshell/webshell-toolkit/memshell-fallback/vps-reverse-shell）、代码审计（code-audit/unauth-exploit/apk-recon/client-recon）、知识库族（kbc-* 14 个 + tgsec-kb/tgsec-offensive）。
- 形态：每个目录一份 `SKILL.md`（YAML frontmatter 带 `name`/`description`）＋ 可选 `scripts/`、`references/`。`asset-search` 是最典型的：四家测绘平台各一个限速客户端（`fofa_client.py`/`hunter_client.py`/`quake_client.py`/`shodan_client.py`），SKILL.md 规定「选平台 → 收窄语句 → 跑客户端 → 落盘缓存 → `record_fact`」五步，并写了配额纪律（单线程、默认 1–2 页、`--interval`）。
- 技能差（与 ARTEX 0.8.0 比，evidence/skills-diff.json）：**226 内容一致 / 111 同名不同内容 / 70 仅 HuaTex / 45 仅我们**。70 里有 31 个是「换个目录名的同内容拷贝」（别名），真新增 39 个；价值排序：asset-search(5) > tunnels(5) > client-recon(2) > pentest-cases(5) > chains-internal(3) > intranet-scan/recon-active/recon-passive(+favicon_hash)/webshell/skill-ingest/host-enum tracks/api-recon refs/playwright-cli cli-reference/kbc redis_exploit。
- 已落地：28 个文件并入 ARTEX（commit 7f50dfb），判据三条同时满足——路径不冲突、内容哈希不重复、无品牌串或品牌串可机械替换。未并：chains-internal 3 个（与 chains-ad/chains-priv 重叠且带 9 处重品牌）、chains-* refs 4 篇合并版大文档、pentest-techniques（别名）、cdn-origin-tracing（与既有技能 name 冲突，回退）、powershell.txt（Defender 拦截，内容拿不到）。
- 品牌残留：SKILL.md 内仍有 `huatex-tools install`、`$DSH_HOME/.env` 之类写法（asset-search 第 6 行、第 18 行），并入时必须替换为 ARTEX 侧工具安装指引。

### 工具与 MCP

- 工具目录：`tools`（45 函数）扫描/装载外部工具；bundled 工具与武器库不在包内（0.4.8 才带 594 MB `data/tools`）。
- MCP：`mcphttp`（30 函数）提供 HTTP 形态 MCP；命令拦截默认对「自定义工具与 MCP」同样生效（README 核心能力段）。
- 破甲与武器编排接口化：`/api/arsenal/overview|run|nuclei`（3 条）+ `/api/armor/*`（9 条）。
- 运行时诊断：`/api/debug/pprof/*`（10 条）在发行包里直接可达——生产部署要么不出网要么关掉。

## 记忆与知识

### 知识库（291,722 条）

| 表 | 行数 | 说明 |
|---|---:|---|
| cve | 213,274 | `id/year/vendor/products/published/desc/refs/freshness/products_source/vendor_source` |
| poc | 9,580 | `code/title/kind/category/cve/component/versions/severity/language/source/verified/...` |
| doc | 54,811 | 文档语料（含 tgsec 原样 dump） |
| template | 14,057 | nuclei 模板索引 |
| cve_poc_link / cve_template_link | 246 / 4,904 | 关联表 |

- 载体：`data/kb/kb.sqlite.zst` 198,509,344 B，解开 858,767,360 B；FTS5 四张 `*_fts`。
- 与我们 kbclient 的兼容性：**cve 侧完全兼容**（213,274 条可搜）；**poc 侧缺 13 列**（description/usage/path/tags/engagement_*/asset_target/found_by_agent/created_*/polarity/content），我们的 `Search` 会直接报 `no such column`；`doc` 库缺 `tags`。所以「零代码接线」不成立，必须做兼容副本。
- 兼容副本已成品：`D:/渗透/kb-huatex-compat/knowledge.db`（1,177,788,416 B）：补 13 列 + 回填（description=title、tags=category+component）+ 9,230 条正文入库 + 模板 14,057 并入 poc（kind=template）+ 按我们形状重建 FTS；最终 25,366 行 / 23,287 行有正文 / FTS 25,366 行，`degraded=false`、`kb.Get` 能取回正文（实测 content_bytes=2544）。
- 未覆盖：1,729 个 pocs 目录名与 `poc.code` 对不上，正文未入库（18.7%）；`doc`/`template` 两表我们的代码只读 poc 表，要吃需另开分支。
- 许可：HuaTex 为 AGPL-3.0，KB 聚合自 NVD（公共领域）与各上游 PoC 项目；本地只读引用、不再分发。

### 记忆类台账

- `agent_skill_visibility` / `skill_docs` / `skill_categories`：技能可见性与文档登记；
- `kb_entry_meta`：知识条目元数据；`llm_records`/`llm_usage`/`tool_usage`：模型与工具调用留痕；
- `side_question_*`：侧问会话（主任务外的插问，避免污染主上下文）；
- `event_log`：全量操作审计（模型调用、工具执行、审批逐条留痕）。

## 证据 / 流量 / 报告

- **流量**：MITM 代理录制，主机索引 + blob 分段读；发现与流量自动关联（`finding_traffic_bindings` 在 0.4.8 侧，0.4.1 同源），证据可导出。
- **证据**：`evidence` 37 函数；发现带严重级别、复现步骤、请求/响应证据、处置状态。
- **报告**：`report` 64 函数，走模板生成。
- **通知**：钉钉 / 飞书 / 企业微信 / Webhook / Telegram / 邮件。
- **产物安全四道守卫**：`internal/artifactguard`（17）+ `internal/execproof`（18）+ `internal/taskgate`（17）+ `guard`（14）——README 自称「7 类陷阱 × 15 条命令必拦、13 条只读必放行」，反制 ArtexPot 类提示注入。这条只能算 doc_claimed：守卫实现不可读，只有模块存在性与测试入口（README 的 `go test ./internal/artifactguard/ …` 命令）。
- **nonce 信封**：外部内容进模型前打标记（`internal/envelope` 11 函数），结构性防提示注入——这是 0.4.1 相对 0.4.8 的一个明确增量。

## 沙箱 / 权限 / 安全

| 面 | 事实 | 判读 |
|---|---|---|
| 许可证 | 无 licensing 包、无 `/api/license` 路由 | 整包移除，不设授权门控 |
| 软件服务 | `internal/productservice` 19 函数；默认 `https://naa.to/api/naa/v1/client`，UA `HuaTex-client-service/1.0`；上报 `installation_id/current_version/launch_reported/launch_error`；`client-service-preferences.json` 里 `statistics_enabled` 可控 | 匿名启动统计 + 公告分发；**未见**主机名/内网 IP/DSN/任务/资产字段 |
| 安装标识 | `data/client-service.key` 52 B，`naa_` 前缀的 base64url 串（包内静态，每份拷贝相同，非用户凭据） | 服务端可据此定向到某次安装 |
| 命令拦截 | `intercept` 59 函数，默认对所有工具生效（含自定义与 MCP），破坏性操作走审批 | 与 0.4.8 的 6 函数相比是重写加强 |
| 自更新 | 只验 SHA-256；`smokeTest` 会执行新二进制 | 供应链高危：能改暂存文件+校验和的人可获一次代码执行 |
| 默认监听 | README 快速开始 `./huatex -addr :8787`；`start.bat` 不加 `-addr` 时用程序默认 | 需显式绑 `127.0.0.1`，否则是「能执行命令的 agent 控制台」暴露 |
| 语料触发 | `skills/kbc-pentest-redteam/.../powershell.txt` 被 Defender 拦读 | 属语料，不是 exe；exe 未被拦截 |

处置（来自 05 运行防护 runbook）：不要暴露 :8787；把 `HUATEX_SERVICE_URL` 指向黑洞或自建镜像（`http://127.0.0.1:9/api/naa/v1/client`）；不点「一键更新」并把 `start.bat` 的 75 分支改为直接退出；出网侧只放行自有镜像（`TrustedDownloadURL` 在二进制里写死，改不动，只能从网络侧收口）。

## UI / API / 部署

- **UI**：Next.js 静态导出后用 `go:embed` 打进二进制（677 个 dist 路径 / 46 个控制台路由）。控制台路由两大组：`function/*`（acceptance/aci/arsenal/assets/cluster/commands/egress/findings/honeydetect/kb/llm-records/pathreason/sync/task-templates/tasks/timeline/traffic/tunnel/workspace）与 `system/*`（agent-chains/agents/approvals/armor/eventlog/intercept/llm/logs/mcp/notify/playbooks/sessions/settings/skills/tools/tools-manifest）。前端只能对照、不能移植：切出来的是压缩产物，没有 TSX。
- **API**：676 个 api 片段 → 396 个 api token → 359 条归一路径（README 自称 server 243 条路由，与抽取结果冲突 [?]，差额疑为分组前缀与变量路径计数口径不同）。HuaTex 独有 185 条（实义约 120 条），代表族：armor 9、aci 4、approval 6、coverage 3、egress 15、cluster 2、acceptance 2、arsenal 3、client-service 2、debug/pprof 10。我们独有 74 条（privacy / purge intel-bridge / knowledge embedding / intercept history / findings remediation / llm pool / account-audit）。
- **部署**：单二进制 + PostgreSQL（README 示例 5433）；`config.example.json` 密码留空、`skill_dir` 默认 `./skills`；Docker Compose 与 `cmd/devdb`（首次运行下载 PG 二进制）两条旁路；`HUATEX_CONFIG` 可指定配置路径。
- **性能自述**（doc_claimed，未复算）：冷启动到监听 297 ms、空闲 RSS 48.6 MiB、`/api/health` 0.43 ms、首屏 gzip 394.1 KB。

## 重要分支

- **无 git 分支**：本条目是发行包快照，`docs/reference/branches/huatex-0.4.1.tsv` 只有表头；`include_branches: false`。
- **可追踪的是「版本线」不是分支**：上游 ARTEX v0.3.15 → HuaTex 0.4.1（本页）→ 我们 0.8.0；同族另一条线是 ARTEX 0.4.8-v2（上游本名构建，见 `artex-0.4.8` 页）。两条线互不包含：0.4.1 包内没有 huatex/naa.to 之外的私有域，0.4.8 包内没有 huatex/HUATEX/naa.to/productservice 任何字符串。
- **演化只能比对二进制**：`vcs.modified=false` + `trimpath` 说明 0.4.1 是干净提交的正式构建，但没有仓库地址可克隆；要追二开演化只能对后续发行包重做名字表 diff（本轮方法：Go 名字表 41 包 vs 0.4.8 的 GoReSym 246 包）。

## ARTEX 映射表

| 外部机制 | 外部证据 | ARTEX 现状（本仓） | 差距 | 建议 |
|---|---|---|---|---|
| 知识库四表 + FTS5 | kb.sqlite.zst 198 MB，291,722 行 | `knowledge/knowledge.db` 9,904,128 B，仅 poc 672 行；`kbclient` + `kb` 包 | 缺 cve/doc/template 与 21 万条 CVE | **直接接**：`ARTEX_KB_DIR=D:/渗透/kb-huatex-compat`（兼容副本已验收） |
| poc 13 列 + doc.tags 差异 | 06 报告 §1 | `kbclient` 的 SQL 写死列名 | 原库直连会 `no such column` | 保留兼容副本，不改源库；在 README 写明「库要兼容版」 |
| KB 维护命令（Add/Export/Import/RebuildFTS/CleanupFTS/Stats/markUsed） | 0.4.8 `kb.(*Client)` + 09 §1.5 | `kbclient` 有 Add/Search/Stats，无维护面 | 缺 FTS 重建/清残/热度 | 补两个显式命令（本轮兼容库是手工重建的） |
| 技能目录（76 / 406 文件） | skills/，SKILL.md frontmatter | `skills/` 90 目录 / 415 文件 | 已并 28 文件；余 11 个候选有重叠/品牌 | 已并入为主；chains-internal 不并 |
| armor 评测（analyze/presets/profiles/refusals/samples/stats + 4 表） | `/api/armor/*` 9 条；README 23.5%→1.2% | `server/armor.go` 只有 presets CRUD 6 条 | 缺「可量化评测」：60 场景 × 244 判据、落表出趋势 | 抄设计：新增 armor_samples/stats 两表 + 评测任务 |
| approval checkpoints + 回滚 | `/api/approval/checkpoints|{id}/rollback|policies|preview` 6 条 | `intercept/` 有审批与 autoallow/judge，**无 checkpoint 路由**（server 内 grep 0） | 缺「检查点快照 + 一键回滚」 | 抄设计，与我方 intercept/history 对接 |
| aci 动作流（actions/parse/stream） | `/api/aci/*` 4 条 | 无 | 缺结构化动作流（模型输出→可执行动作→流式回执） | 后置；先评估替换纯文本工具调用的收益 |
| egress 订阅（nodes/rules/subscriptions + refresh/test） | `/api/egress/*` 15 条；3 张表 | `egress/` 有代理池、bot checkpoint、pace | 缺订阅式节点源与健康测试 | 抄设计：订阅刷新 + 节点健康探针 |
| coverage / acceptance / cluster / agent-chains | 各 2–6 条路由 + 表 | 无 | 全缺 | 按价值排：acceptance（验收判据）> coverage > cluster |
| productservice（naa.to 统计/公告） | 19 函数；`/api/client-service` 2 条 | 无任何相关字符串 | 新增的厂商通道 | **不吸收**：任何「软件服务」形式的能力都必须自带验签或不带换装 |
| selfupdate（远端拉取，仅 SHA-256） | 61 函数；`FetchLatest`/`TrustedDownloadURL` | `selfupdate/` 有 `minisign.go` + 内嵌公钥 + `ARTEX_UPDATE_SKIP_SIGN` 逃生门 | 我们更强 | **不吸收**；保留我方验签链 |
| bench/range（12 预埋漏洞 + `__groundtruth`） | README 实测表 | 无 `bench/` | 缺可复算靶场 | 参考设计，自建 |
| 内嵌 Next 前端（46 路由 / 677 资源） | 二进制 dist 路径 | `web/` 源码 + `go:embed` | 形态不同（源码 vs 压缩产物） | 不回移；只对照信息架构 |

## 采用建议

1. **立刻可做（零设计成本）**：知识库接线已成品——`ARTEX_KB_DIR=D:/渗透/kb-huatex-compat`（或 `config.json` 的 `knowledge_dir`），重启后 `kb_search`/`kb_cve` 多出 213,274 条 CVE 与 25,366 条可检索 PoC；并把 `.env.example` 第 110–111 行的优先级说明写进部署文档。
2. **已经做过、别重复做**：技能增量 28 文件（7f50dfb）；品牌替换 6 条规则；KB 兼容副本与 FTS 重建。
3. **设计吸收（按性价比）**：① approval checkpoints 回滚（耦合最小，直接补 server 路由 + 两张表）；② armor 评测（补 samples/stats + 评测任务，先把「拒答率」变成可复算指标）；③ egress 订阅刷新；④ aci 动作流（收益不确定，最后评估）。
4. **不吸收**：`internal/productservice`（厂商统计/分发通道）、`selfupdate` 远端拉取实现（只验 SHA-256 + smokeTest 执行）、内嵌前端产物、以及任何 AGPL 代码段——AGPL-3.0 只做设计摘要，代码移植需另开变更并附测试、且许可风险由决策方承担。
5. **风险清单（部署侧）**：`naa.to` 出网、`TrustedDownloadURL` 白名单写死、`smokeTest` 执行新二进制、`:8787` 默认全接口监听、`/api/debug/pprof/*` 在发行包可达、Defender 对语料的拦截会被误读成「包被投毒」。
6. **对索引的修正建议（给根代理）**：`index.json`/`sources.yaml` 现记 `license: NOASSERTION`、`status: present`；按 SCHEMA 应为 `license: AGPL-3.0`（包内 LICENSE 34,523 B）、`status: ok`。

## 证据索引

包内文件（可直接回读）：

- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/LICENSE#L1-L2` — AGPL-3.0 正文首两行（34,523 B，与 repo/LICENSE 同尺寸）。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/README.md#L241-L249` — 血缘自述：ARTEX v0.3.15 深二开、保留数据模型/任务引擎/工具目录，重写品牌与控制台。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/README.md#L71-L83` — 知识库 213,274 CVE + 9,580 PoC、64 个 skill 包（实测 76 目录，README 记 64）、拦截默认覆盖 MCP。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/README.md#L199-L211` — 实测能力表：靶场 12/12、破甲 23.5%→1.2%、KB 291,722 条（doc_claimed）。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/config.example.json#L2-L22` — 配置只有 database（密码空）与 skill_dir。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/start.bat#L11-L18` — 下载/校验/换装全在 huatex 自身（selfupdate），脚本只按退出码重启。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/start.bat#L29-L30` — KB 解压在 Go 里做（internal/kbload），Windows 无 zstd。
- `local:D:/渗透/pkg-audit-20261209/huatex/huatex-0.4.1-windows-amd64/skills/asset-search/SKILL.md#L1-L20` — 技能形态：frontmatter + 四家测绘客户端 + 配额纪律；第 6/18 行仍带 huatex-tools / $DSH_HOME 品牌串。

审计产物（本项目 2026-12-09 静态审计）：

- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L7-L17` — 包身份：563 条目 zip、415 解包、exe 37,917,696 B、go1.26.8、vcs.revision d1f0136…、vcs.modified=false。
- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L21-L27` — 血缘证据：hualuopd 7,881 次 / Autumn-27 残留 1,031 次；依赖重合；表结构同源。
- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L29-L57` — productservice 符号表与协议面（端点、覆盖变量、UA、key、偏好、上报字段）。
- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L59-L80` — 自更新链：TrustedDownloadURL→FetchLatest→fetchSums→verifyStaged→smokeTest→swap/rollback，无 minisign/ed25519。
- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L82-L93` — 六面结论表（C2/凭据/持久化/混淆/注入/供应链）与 Defender 拦截说明。
- `local:D:/渗透/pkg-audit-20261209/01-huaTex-0.4.1-审计.md#L95-L103` — 继承 vs 新增：我们更强的是 selfupdate；HuaTex 新增 productservice 与 185 条路由族。
- `local:D:/渗透/pkg-audit-20261209/03-capability-diff.md#L5-L23` — 技能四分类（226/111/70/45）与 39 个真新增的价值排序。
- `local:D:/渗透/pkg-audit-20261209/03-capability-diff.md#L25-L49` — 路由口径（676/396/359）与 HuaTex 独有族。
- `local:D:/渗透/pkg-audit-20261209/03-capability-diff.md#L51-L68` — 知识库四表行数、schema 同构结论、poc 缺 13 列。
- `local:D:/渗透/pkg-audit-20261209/03-capability-diff.md#L70-L83` — 工程与前端差异（armor/bench/internal 守卫/devdb）。
- `local:D:/渗透/pkg-audit-20261209/06-知识库接入.md#L3-L15` — 真代码验收发现的 schema 断点（poc Search no such column、kb.Open 缺 tags）。
- `local:D:/渗透/pkg-audit-20261209/06-知识库接入.md#L16-L37` — 兼容副本迁移动作（13 列 + 回填 SQL），原库不动。
- `local:D:/渗透/pkg-audit-20261209/06-知识库接入.md#L63-L78` — 正文入库 9,230 条 / FTS 重建 9,580 行 / degraded=false / Get content_bytes=2544。
- `local:D:/渗透/pkg-audit-20261209/06-知识库接入.md#L79-L84` — 诚实清单：1,729 目录未匹配、doc/template 两表未接。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L42-L63` — HuaTex 包图：server 1,635 / db 1,086 / agent 677 / internal 18 模块清单；无 licensing。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L82-L96` — 表结构：97 表 / 166 索引，armor/approval/acceptance/agent_chains/coverage/egress/cve 四表等新增表名。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L131-L148` — 结构差异结论（0.4.8 巨型单层 vs HuaTex 拆薄 18 模块）与可吸收/不可吸收表。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L45-L57` — KB 维护命令（RebuildFTS/CleanupFTS/markUsed）与工具清单 SHA-256 校验（我们缺）。
- `local:D:/渗透/pkg-audit-20261209/05-运行防护.md#L5-L19` — 三件不要做的事 + 最小暴露启动（改口令、绑回环、HUATEX_SERVICE_URL 指向黑洞）。
- `local:D:/渗透/pkg-audit-20261209/00-总览.md#L10-L14` — 总判定：无后门、1 个设计级高危面、KB 291,722 条可直接挂。
- `local:D:/渗透/pkg-audit-20261209/00-总览.md#L18-L24` — 核心数字对照（主程序/技能/路由/知识库/前端）。

原始证据文件（可复算，不含本文结论）：

- `local:D:/渗透/pkg-audit-20261209/evidence/hosts-huatex.json#L3-L3` — 全量 host 归并后唯一私有域 `naa.to`（计数 2）。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-huatex.txt#L1794-L1794` — 默认端点字符串 `https://naa.to/api/naa/v1/client`（同一行内还有 severity 模板串）。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-huatex.txt#L23667-L23667` — `HUATEX_SERVICE_URL` 覆盖变量。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-huatex.txt#L45727-L45727` — `github.com/hualuopd/huatex/selfupdate.TrustedDownloadURL`（下载域名白名单函数）。
- `local:D:/渗透/pkg-audit-20261209/evidence/route-diff.json` — huatex_only 185 条 / ours_only 74 条（JSON，无行号）。
- `local:D:/渗透/pkg-audit-20261209/evidence/skills-diff.json` — grew.identical 226 / differ 111 / only_huatex 70 / only_ours 45（JSON，无行号）。
- `local:D:/渗透/pkg-audit-20261209/evidence/ui-assets.json` — 677 个 dist 路径（JSON，无行号）。
- `local:D:/渗透/ARTEX-absorb/00-吸收总览.md#L50-L53` — 旁证：同族 0.4.2 包 46 技能 / 411 条 POC / 14,000+ nuclei 模板的规模口径。
- `local:D:/渗透/ARTEX-absorb/00-吸收总览.md#L80-L82` — 旁证：`chains-*/refs/*.md` 52 篇是 L4 反问决策链（0.4.1 技能包同源结构）。
- `local:D:/渗透/ARTEX-absorb/00-吸收总览.md#L119-L121` — 旁证：redteam-pocs 已脱敏（靶标替换为 203.0.113.x / target*.example.com），判据可复用、具体客户结论不可复用。

未验证项（不在证据范围内）：

- 运行时行为：启动统计的上报间隔/重试、`client-service.key` 在服务端是授权凭证还是部署标识（本轮未向 naa.to 发任何请求）。
- `TrustedDownloadURL` 白名单的真实内容（只看到函数名，字符串未展开成表）。
- 提示词正文（包内无文件，DB 未打开；strings 无中文角色提示词命中）。
- README 与二进制抽取的口径冲突：路由 243 vs 359、表 51 vs 97——未对账 [?]。
