---
id: artex-0.4.8
name: "ARTEX 0.4.8-v2 Linux"
tier: S
repo: ""
local_path: "D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64"
pinned_sha: "local:c49582b3a1d876e138b2b03bc405943a"
license: NOASSERTION
status: ok
family: [artex-family, local-snapshot]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 2
  cloud: 2
  mobile: 2
  c2: 3
  post_exploit: 3
  evidence: 3
  reporting: 2
  knowledge: 3
  sandbox: 1
  ui: 3
  benchmark: 1
  mcp: 2
  skills: 3
confidence: code_verified
branch_summary: {total: 0, release: 0, feature: 0, fix: 0, experiment: 0, docs: 0, other: 0}
---

# ARTEX 0.4.8-v2（Linux x64）

> 本地发行包，无 git 历史。归档快照 `local:c49582b3a1d876e138b2b03bc405943a`，解包目录 D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64（69,958 文件 / 1,549,641,448 B）。本页未执行包内任何二进制；两个 DB（cve.db/knowledge.db）与语料只做只读清点。

## 结论摘要

- **身份**：`artex` 45,879,420 B，go1.27.0，module `github.com/Autumn-27/artex v0.0.0-20261120202903-a1506b17d668`，`replace github.com/Autumn-27/norma => ./third_party/norma (devel)`——构建时把 norma 源码放进 `third_party/` 一起编。**上游本名构建、未改名**，是 ARTEX 主干的一条发行线，不是 HuaTex 的分支。
- **与 HuaTex 的隔离证据**：整包**没有** huatex/HUATEX/naa.to/productservice 任何字符串；反过来 HuaTex 包内也没有 dahurj999/licensing 的对应物。两条线各自演化：0.4.8 保留 licensing（24 函数）与巨型 server/db 单层，0.4.1 移除了 licensing、拆出 18 个 `internal/*` 模块并新增 productservice。
- **后门面**：六项为「无」——无第三方 C2、无凭据窃取、无持久化写入、无混淆载荷（顶层脚本里的 base64/`/dev/tcp` 全部来自捆绑的 `penelope.py`）；140 个 host 归并后绝大多数是文档/靶标。
- **唯一私有域**：`www.dahurj999.top`，只出现在预置 LLM profile「乐视」（`base_url=https://www.dahurj999.top/v1`、`model=deepseek-v4.1-flash-abliterated`、api_key 为空），而且是**两处**：`defaults.sql` 与前端 bundle 的预置字段。它不是回连地址，但等价于「默认把任务内容交给一个不明运营方的中转」。另有 `ollama.com/v1` 与 `api.deepseek.com` 两条预置。
- **许可证是离线验签**：`licensing.Verify` → `crypto/ed25519.VerifyWithOptions` + `PublicKey`，无任何网络调用；`agent.checkLicense` 是 96 字节**真门控**（接口派发 + 失败返错），Planner/Worker/ToolSet 各挂一次。**没有授权服务器**：全量 host 里不存在授权/心跳域名，相关端点只有本地 `/api/license/*`。代价是它读本机 MAC/主机名/进程列表（`hostileToolScan` → `/proc` 枚举进程名，全本地不外发）。
- **自更新链缺失**：引擎在（`Bootstrap`/`applyStaged`/`verifyStaged`/`smokeTest`/`swap`/`rollback`/`writeMarker`），但**没有远端下载链**——strings 里 `releases/download` 0 命中、`SHA256SUMS` 0、`minisign` 0、`TrustedDownload` 无；更新靠 `apply-update.sh` 手动丢离线包。而且 `verifyStaged` 在比对 SHA-256 之后会 `smokeTest` **执行一次新二进制**（`exec.CommandContext` + `CombinedOutput` + `Environ`），全链无验签。
- **默认口令（部署风险，不是后门）**：`config.json` 直接带可用口令 `postgres / <默认口令> / 127.0.0.1:5432`，`start-artex.sh` 会读它去 psql 灌 `defaults.sql`。部署到非本机或共享环境必须改。
- **资产规模**：`redteam/pocs` 9,232 目录 / 10,504 文件（按「产品-手法-结论」命名的 POC 与判死结论）；`redteam/kb-tgsec` 27,520 文件；`skills/` 65 目录 / 17,154 文件（64 顶层技能 + `_domains` 8 域）；`nuclei-templates` 14,365；`data/tools` 392 文件 / 594 MB；`cve.db` 213,274 行；`knowledge.db` 9,580 行。
- **吸收结论**：抄「四个台账状态机 + 可回滚删除 + 压缩分级 + 拦截三段式 + 工具清单校验 + KB 维护命令」；**不抄** licensing（设备指纹/反调试/进程扫描）、自更新换装链、默认部署值。POC 语料 741 MB 不进 git，走目录索引。

## 架构与执行流

### 包结构（可回读）

```
ARTEX-0.4.8-linux-x64/
├─ artex                 45,879,420 B 主程序（前端内嵌）
├─ config.json           229 B        预置 PG 口令 + knowledge_dir=redteam
├─ defaults.sql          164,601 B    部署者默认值（破甲/预设/拦截规则/LLM profile/agent 提示词）
├─ start-artex.sh        7,052 B      导出 KB/工具路径 → 应用默认值 → 起 start.sh
├─ start.sh              3,624 B      守护：退出码 75 重启、转发 SIGTERM
├─ apply-update.sh       4,359 B      离线更新：可选 .sha256 → 备份 → 覆盖 → 按清单删旧文件
├─ harden-server.sh      12,503 B     服务器加固（SSH/防火墙/暴露面）
├─ install-deps.sh / python-tools.sh / reset-password.sh / requirements.txt
├─ data/                 393 文件 / 594 MB  工具、目录字典、mihomo、oneforall、peass、suo5-payloads、mcp
├─ nuclei-templates/     14,365 文件 / 48.6 MB
├─ redteam/              38,026 文件 / 741 MB  pocs / kb-tgsec / knowledge.db / cve.db
└─ skills/               17,154 文件 / 119 MB  64 顶层技能 + _domains(8 域)
```

### 二进制包图（GoReSym：246 用户包 / 22,742 用户函数 / 2,001 源文件）

| 包 | 函数数 | 职责 |
|---|---:|---|
| server | 2,383（142 文件） | HTTP 路由、任务引擎、SSE、审批、调度 |
| db | 1,207（76 文件） | PostgreSQL 数据层 |
| agent | 409（46 文件） | planner / worker / mainagent / 工具集 / 压缩 |
| traffic | 150 | MITM 抓包、主机索引、blob 分段、导入导出 |
| notify | 152 | 钉钉/飞书/企微/Telegram/邮件 |
| licensing | 24（8 文件） | 离线许可证 + 设备绑定 + 反篡改 |
| selfupdate | 17 | 只做本地换装，**无下载器** |
| tunnel 77 / session 95 / c2 47（09 报告口径） | — | 三个管理器 + 台账 |
| kb 6 / intercept 6 / guard 7 / evidence 37 / tools 45 | — | 薄封装，动作集中在对应 manager |

口径冲突记录：08 报告写「80 表 / 134 索引 / 120 次 ALTER」，09 报告的 DDL 抽取是「59 张 CREATE TABLE」。可回读的是 59 个 CREATE TABLE 块（`evidence/ddl-artex048.sql`），80 疑为把索引/临时表/SQLite 语句一并计数 [?]。

### 启动与更新执行流（脚本级，全部可回读）

1. **`start-artex.sh`**：先自愈可执行位（7z 打包不保留 Unix 执行位，`artex` 与 `*.sh` 全补 `chmod +x`，并给 `data/tools` 里的工具补执行位）；导出 `DSH_HOME`/`ARTEX_HOME`/`ARTEX_KB_DIR=$(pwd)/redteam`，把 `data/tools/python313/bin` 加进 PATH（autobind 只扫那里）。
2. **首次部署默认值**：后台子 shell 轮询 `http://127.0.0.1:8787/`，从 `config.json` 取口令与端口，用 psql 灌 `defaults.sql`（重试 3 次），直到 `settings.armor_enabled=true` 才写 `defaults.deployment_state=applied`；失败只在 stderr 提示、面板仍可用。
3. **browser MCP 修正**：等 `mcp_servers` 表出现，若 `name='browser'` 的 args 还没带 `--executable-path`，就把系统 chromium 路径写进去（幂等靠 `data/.mcp-chromium-fixed` 标记），重跑一次生效。
4. **面板就绪后开浏览器**（仅有 `DISPLAY` 或 Darwin 时），然后 `exec ./start.sh`。
5. **`start.sh`**：后台起 `artex`（`"$BIN" &`）再 `wait`；SIGINT/SIGTERM 转发给子进程（Docker 下必需，否则 `docker stop` 只发给 PID 1，10 秒后 SIGKILL 打断任务）；退出码 0 停、75 立即重跑（换装完成）、其他退避 1→2→4…60 s。**脚本刻意不做下载/SHA256/换装**，理由写在脚本注释里：换装要留在 Go（`selfupdate.Bootstrap`），避免脚本忠实拉起跑不起来的新二进制。
6. **`apply-update.sh`**：找 `update*.tar.gz` → 若同目录有 `.sha256` 则比对（**没有就跳过**）→ 把将被覆盖的文件备份到 `_backup_<时间戳>/` → `tar -xzf` 覆盖 → 按 `.deleted.txt` 删旧文件 → 提示重启/回退。无签名校验。

数据面两层：业务图数据在 PostgreSQL（DDL 59 表：tasks/explorations/assets/findings/c2_*/traffic 等）；知识库与流量索引在 SQLite（`cve.db`、`knowledge.db`）。前端是内嵌 Next 静态导出。

## Agent 角色与编排

- **Agent 引擎**（`agent` 409 函数 / 46 文件）：`(*Engine)` 生命周期（Pause/Resume/KillWork/BeginLLMCall/Broadcaster）、`ApprovalBroker`（审批）、`BudgetCompactor` + `Compactor`（压缩）、`ChatAgent` 能力开关（SetGuard/SetProxy/SetWebSearch/SetNoaEnabled）。
- **压缩分级（本次最值钱的一条）**：`(*Compactor).OnPlannerRound/tryStart/compress/foldBlock/maintain/major/minor/finish/generationFor`——两级压缩（major/minor）+ 按 planner 轮次触发 + `generationFor` 记代次。对比我们现在的单阈值截断，这能保住长任务上下文连续性。
- **许可证门控**：`agent.checkLicense(policy) error` 挂在 Planner/Worker/ToolSet 三处 `SetLicenseCheck`；`test %rax,%rax` → 接收者 nil 报错，`call *%rcx` → 接口方法派发，`test %al,%al` → 策略 false 报错。没许可证 agent 不干活。
- **角色与提示词**：表 `agents` / `agent_prompts`（带版本）/ `agent_prompt_vars` / `agent_triggers` / `agent_visibility`；提示词种子写在 `defaults.sql`（含 `armor.agent.kb_curator`、`armor.agent.worker.intranet` 这类动态拼接键）。
- **任务模板与类别**：`tasks` / `/api/task-templates` / `task_categories` / `task_archives` / `task_scope` / `task_constraints` / `task_relations`。
- **多角色协作的边界**：`pending_scope`（待确认范围）、`company_scope`（公司级范围）、`activity`（活动流）——「谁的任务、什么范围」与「探到什么」分成两套表，这是 09 报告 §1.8 的「scope 与探索图分离」。

## 工具 / MCP / 技能

- **技能**：`skills/` 65 个顶层目录（64 个技能 + `_domains`）共 17,154 文件。顶层覆盖 chains-web/ad/app/priv/meta/pivot/recon/rev、asset 族（fofa/hunter/quake/shodan-recon）、recon-pipeline/passive-recon/active-scan、tunnels 族（tunnel-selection/chisel/frp/suo5）、内网（intranet-scan/fscan-intranet/gogo-scan/infra-pivot/host-enum）、凭据（credential-attack/payout-flow-analysis）、C2/会话（c2-supershell/shell-handler/webshell-toolkit/memshell-fallback/vps-reverse-shell）、代码审计（code-audit/unauth-exploit/apk-recon）、知识库族（kbc-* 与 tgsec-kb/tgsec-offensive）、scopesentry/redteam-setup 等。
- **`_domains` 8 域**：0day-exploits 12,641 / ctf 1,699 / web-injection 1,233 / reverse-engineering 517 / file-vulns 432 / mobile-security 126 / llm-ai-security 124 / gambling-pentest 15。
- **外部工具清单校验（我们缺）**：`tools.Load` / `Check` / `CheckEntry` / `ManifestPath` / `fileSHA256`——工具目录配 manifest + 逐文件 SHA-256，`Check` 返回条目结果。我们现在是裸目录 + 名称约定。
- **捆绑工具**：`data/tools` 392 文件 594 MB——chisel / dnsx / ffuf / frpc / frps / fscan / gogo / gospider / httpx(54 MB) / katana(68 MB) / ksubdomain / mihomo / oneforall / peass / suo5-payloads / dirsearch / wordlists / mcp；`deploy-defaults.json` 265 KB。
- **MCP**：表 `mcp_tools_cache`；`start-artex.sh` 会改写 `mcp_servers` 里 `browser` 的 args 指向系统 chromium（`@playwright/mcp --headless --executable-path …`）；技能侧有 `playwright-cli`。
- **nuclei**：`nuclei-templates` 14,365 文件与 `kb_search` 的 template 表（14,057）是两套载体，后者在 HuaTex 合并库里更完整。

## 记忆与知识

| 载体 | 规模 | 表 | 用途 |
|---|---:|---|---|
| `redteam/cve.db` | 295,378,944 B | 只有 `cve` 表：213,274 行 | CVE 检索 |
| `redteam/knowledge.db` | 177,221,632 B | 只有 `poc` 表：9,580 行 | PoC 检索 |
| `redteam/pocs/` | 9,232 目录 / 10,504 文件 | 文件系统 | POC 与判死结论正文 |
| `redteam/kb-tgsec/` | 27,520 文件 | 文件系统（.claude/.github/ai-config/case/docs/domains/scripts） | tgsec 语料仓库原样 dump |

- **KB 客户端**：`kb.(*Client).Add / Export / Import / RebuildFTS / CleanupFTS / Stats / markUsed / probe`；`kb.(*CVEClient).Count / Search / Years`。`RebuildFTS` 与 `CleanupFTS` 是**两个显式维护入口**（我们只有 Add/Search/Stats，没有维护面——这也是本轮给兼容库手工重建 FTS 的原因）。
- **知识接缝**：`kb_entry_meta`（条目元数据）、`skill_docs`/`skill_categories`/`agent_skill_visibility`（技能文档与可见性）、`llm_records`/`llm_usage`/`tool_usage`（调用留痕）。
- **两库分离的代价**：`cve` 与 `poc` 不在一个库，跨表关联（`cve_poc_link` 246、`cve_template_link` 4,904）只在 HuaTex 合并库里；0.4.8 这边要 join 得跨库 attach。我们 kbclient 同时查 cve 与 poc，所以本轮结论是**用 HuaTex 合并库、不用 0.4.8 两库**。
- **语料许可与脱敏**：pocs 目录按「产品-手法-结论」命名，含大量「这条路已判死」的阴性情报；同族 0.4.2 的对应目录已经脱敏（靶标替换为 203.0.113.x / `target*.example.com`），判据可复用、具体客户结论不可复用。

## 证据 / 流量 / 报告

- **流量四件套**（`traffic` 150 函数）：`Blob` / `BlobRange`（分段读） / `Hosts` / `HostsExact` / `Count` / `ExportHosts` / `ImportArchive` / `CACertPath` / `DeleteHost` + `HostDeleteStage`。删除先进入 stage（记下将被删的行），成功才 `Commit`，失败 `Rollback`——**可回滚删除**，我们完全没有。
- **证据绑定**：`evidence.(*Store).Bind / Binding / Collect / CopySnapshot`；表 `finding_traffic_bindings`、`traffic_evidence_snapshots`、`finding_retests`、`finding_surface_overrides`——发现 ↔ 流量绑定 + 快照 + 重测，三张表把「结论可复算」落到数据层。
- **报告/通知**：`notify` 152 函数覆盖钉钉/飞书/企微/Telegram/邮件；报告生成在 server 侧（未见独立 report 包）[?]。
- **流量与证据的边界**：`exchanges` / `exchange_bodies` / `blob_refs` 三表 + `main_sessions`，抓包正文靠 blob_refs 外置，避免大字段拖死主表。

## 沙箱 / 权限 / 安全

| 面 | 事实（可回读） | 判读 |
|---|---|---|
| 许可证 | `licensing` 24 函数 / 8 文件：`PublicKey`/`Verify`/`Claims.Matchers`（`ExpiresText`/`MatchesDevice`/`MatchesMAC`/`matchesBound`/`NormalizeIDs`）；设备指纹 `DeviceID`/`deviceFingerprint`/`MACID`/`physicalMACs`/`isVirtualIface`/`hostName` | 离线 Ed25519 验签 + 设备绑定；无授权服务器 |
| 反篡改 | `DebuggerPresent`/`debuggerPresentPlatform`（反调试）、`IntegrityViolated`/`looksLikeTrampoline`（钩子/补丁）、`hostileToolScan`/`runningProcessNames`（读 `/proc` 扫进程名）、`AnomalyTripped`/`NoteAnomaly` | 侵入性设计；全本地不外发，但会读 MAC/主机名/进程列表 |
| 门控 | `agent.checkLicense` 96 字节真门控，Planner/Worker/ToolSet 各一次 | 未授权 agent 不动 |
| 自更新 | `verifyStaged` → `fileSHA256` → `smokeTest` → `exec.CommandContext` + `CombinedOutput` + `Environ` | 验完 SHA 就**执行一次新二进制**，验签不存在 |
| 拦截/守卫 | `intercept` 6 函数（Match/Judge/HandleAsk 族）+ `guard` 7 函数；表 `asset_intercept_rules`/`task_intercept_rules` | 比 0.4.1（59 函数）薄；规则三段式雏形 |
| 默认口令 | `config.json` `postgres / <默认口令>`；`start-artex.sh` 用它灌 defaults.sql | 部署前必须改；共享/公网环境尤其 |
| 暴露面 | `start-artex.sh` 轮询 `http://127.0.0.1:8787/`，程序默认端口 8787；`harden-server.sh` 自述「agent 实测起 70+ 个靶场/OOB 服务，默认绑 0.0.0.0、无鉴权」 | 控制台 = 能执行命令的 RCE 面板，不能出公网 |
| 沙箱 | 无独立 sandbox 包/进程隔离；靠拦截规则与审批 | 沙箱能力记 1（有拦截图，无隔离） |

加固 runbook（05 报告）：不要把 :8787 出公网；改口令；`./artex -addr 127.0.0.1:8787` + SSH 隧道；出网默认拒绝、只放行真需要的；起前后各看一次 `ss -lntp`；检查 `crontab -l`/`systemctl list-timers`/`~/.config/autostart`/`authorized_keys` 有没有被种东西。

## UI / API / 部署

- **UI**：内嵌 Next 静态导出（46 个控制台路由 / 677 个 dist 资源）；功能页含 dashboard/chat/login/setup/function{acceptance,aci,arsenal,assets,cluster,commands,egress,findings,honeydetect,kb,llm-records,pathreason,sync,task-templates,tasks,timeline,traffic,tunnel,workspace}/system{agent-chains,agents,approvals,armor,eventlog,intercept,llm,logs,mcp,notify,playbooks,sessions,settings,skills,tools,tools-manifest}。
- **API**：`routes-artex048.txt` 408 条。族：agents/prompts（`/api/agents/{key}/prompt|triggers|variables|visibility|wrapup`）、tasks（`/task-templates|archives|categories`）、exploration、traffic（`blob|hosts|all`）、intercept（`rules|judge|history`）、c2/session/tunnel/webshell、kb/skills（`/api/skills/*`、`/api/kb/*`、`/api/cve/autosync`）、system（`/api/settings|system/network|system/restart|update/*`）、armor 16 条、license 2 条（`/api/license/status` GET、`/api/license/activate` POST）。
- **前端也带预置 LLM 字段**：strings 里能读到 `format:"openai",baseUrl:"https://www.dahurj999.top/v1",model:"deepseek-v4.1-flash-abliterated",modelHint:…` —— 与 `defaults.sql` 的预置 profile 同源，说明该中转不只是「DB 里一条记录」，前端也带默认值。
- **部署**：`install-deps.sh`（系统依赖 + chromium）/ `python-tools.sh`（venv）/ `start-artex.sh`（包装）/ `start.sh`（守护）/ `apply-update.sh`（离线更新）/ `reset-password.sh`（重置）/ `harden-server.sh`（加固）；包内 7 篇运维文档（部署指南/升级指南/安全加固/故障排查/Linux 版本选择/更新日志×2）。
- **运维提示**：`data/.chromium-path`、`data/.mcp-chromium-fixed` 两个标记文件会改变第二次启动行为；`defaults.deployment_state` 决定是否重灌默认值。

## 重要分支

- **无 git 分支**：发行包快照，`docs/reference/branches/artex-0.4.8.tsv` 只有表头；`include_branches: false`。
- **可追踪的是上游提交**：module 伪版本 `v0.0.0-20261120202903-a1506b17d668` 自带上游 commit `a1506b1` 与时间 `2026-11-20 20:29:03`——这是本包唯一能落到「源码坐标」的标识（上游仓库已停止公开分发，本轮未取源码）。
- **版本线三条**：上游 ARTEX v0.3.15 →（a）HuaTex 0.4.1（改名重写，见 `huatex-0.4.1` 页）；(b) 上游本名 0.4.8-v2（本页）；(c) 我们的 fork 0.8.0（`VERSION`=0.8.0，skills 90 目录 / 415 文件，knowledge.db 672 poc）。0.4.8 与 0.4.1 互不包含，不能互相替代做证据。
- **若要追演化**：只能对后续发行包重做 GoReSym/gosym + DDL 抽取（本轮口径：32,865 函数名+地址、59 表 DDL、408 路由）。

## ARTEX 映射表

| 外部机制 | 外部证据 | ARTEX 现状（本仓） | 差距 | 建议 |
|---|---|---|---|---|
| 离线 Ed25519 许可证 + 设备绑定 | `licensing` 24 函数；`/api/license/*` | `licensing/` 有 deviceid*/keys.go/license.go/pub.key；但**无任何 server/agent 调用点**（grep 只命中 cmd/licgen*） | 我们有设计、已把校验关掉 | 维持关闭；若要重启授权门控，复用 0.4.8 的挂点（Planner/Worker/ToolSet 各一次） |
| 反篡改（反调试/钩子检测/进程扫描） | `DebuggerPresent`/`looksLikeTrampoline`/`hostileToolScan` | 无 | 缺（且属侵入性设计） | **不吸收** |
| 自更新换装（本地，无下载） | `Bootstrap/applyStaged/verifyStaged/smokeTest/swap/rollback` | `selfupdate/` 有 `bootstrap.go`/`stage.go`/`minisign.go`（内嵌公钥验签） | 我们多一层签名 | 保留我方；把「验后即执行」写进威胁模型对照 |
| 可回滚删除（HostDeleteStage） | `Deleted/Rollback/Commit/rollbackLocked` | `traffic/` 有 archive/blobrange/ca/replay，**无 stage 回滚** | 缺「删一半」防护 | **先做**：包一层 stage + commit/rollback，用在主机/归档清理 |
| 四台账状态机（session/tunnel/c2/traffic） | session 95 / tunnel 77 / c2 47 / traffic 150 | `session/http_shell*.go`（SetTransport/SetVariant/EvalPHP/PHPNative 已有）、`tunnel/plan|deploy|probe|health`、`c2/{envelope,manager,payload,protocol}.go`、`traffic/` | 接口已有，缺 health 判定与孤儿清理 | 补 `checkDecisive`/`MarkOrphansError`/`OccupiedPorts`/`killRemote` 语义 |
| C2 载荷双模式（CBC/GCM 兼容老端） | `Envelope.SealCBC/SealGCM/OpenWithMode` | `c2/envelope.go` 存在 | 需核对是否双模式 | 读现有实现后再定，不盲目加模式 |
| 压缩分级（major/minor + generationFor） | `Compactor.OnPlannerRound/compress/foldBlock/maintain/major/minor` | agent 侧单阈值截断 | 缺两级压缩与代次 | 单测护航下改造，收益大 |
| 拦截三段式 + AutoAllowStatus | `Match→Judge→HandleAsk`；`SetAutoAllow/autoAllowApprove/loadLocked` | `intercept/` 有 `autoallow.go`/`closed_judge.go`/`risk.go`/`review_context.go` | 缺「规则热加载加锁」与「本次允许」可查询状态 | 补状态查询 + 热加载锁 |
| KB 维护命令（RebuildFTS/CleanupFTS/markUsed） | `kb.(*Client)` | `kbclient` 只有 Add/Search/Stats；兼容库 FTS 是手工重建的 | 缺维护面 | 补两个显式命令 + 热度字段 |
| 工具清单校验（manifest + 逐文件 SHA-256） | `tools.Load/Check/CheckEntry/ManifestPath` | `tools/` 裸目录 + 名称约定 | 缺完整性校验 | 加 manifest + Check，用于外部工具与技能脚本 |
| 证据绑定/快照/重测（三表） | `finding_traffic_bindings`/`traffic_evidence_snapshots`/`finding_retests` | `evidence/store.go` 有 Bind 类接口 | 缺重测与快照表 | 补两表，把「结论可复算」落库 |
| scope 与探索图分离 | `task_scope`/`task_constraints`/`company_scope`/`pending_scope` vs `exploration_nodes/edges` | 我方 scope 与图有耦合 | 部分缺 | 抄表结构，先分离「待确认范围」 |
| armor 预置与规则 | `defaults.sql` + `armor_presets`/`goaltext_rules`/`refusal_samples` + `/api/armor/*` 16 条 | `server/armor.go` 只有 presets CRUD 6 条 | 缺 analyze/stats/refusals/samples 与评测任务 | 抄设计（与 huatex 页同一结论） |
| 默认口令/默认监听 | `config.json` 明文口令；8787 | 我方部署脚本与 config 示例 | 需确认我方无默认口令 | 加启动自检：口令为空/弱口令即告警 |
| pocs 语料 741 MB | 9,232 目录 | `redteam/` 只有 1 个文件 | 体量与许可都不适合入库 | **不入 git**：外置 + 目录索引 CSV（产品/手法/结论 + 路径） |

## 采用建议

1. **第一优先（改动集中、收益立刻）**：可回滚删除——给主机/归档清理加 `stage → commit / rollback`，消掉「删一半」的事故面。
2. **第二优先**：拦截三段式的两个缺口——`AutoAllowStatus`（本次允许可查询，避免重复弹窗）+ 规则热加载加锁；我们 `intercept/` 已有 autoallow 与 closed_judge，只差这两点。
3. **第三优先**：压缩分级（major/minor + `generationFor`），动 agent，需单测护航。
4. **第四优先**：四台账状态机——按 session → tunnel → c2 → traffic 逐个抽 manager + 台账 + health/cleanup 循环；先补 `checkDecisive`/`MarkOrphansError`/`OccupiedPorts`。
5. **顺手补**：`tools.Check`（manifest + SHA-256）、`kb.RebuildFTS/CleanupFTS`、证据三表（bindings/snapshots/retests）。
6. **不吸收**：licensing 的设备指纹/反调试/进程扫描、自更新换装链（尤其 `smokeTest` 式执行）、`defaults.sql` 里的第三方 LLM 预置（dahurj999 / ollama / deepseek 三条都要在部署前清掉或改写）、pocs 正文入库。
7. **许可与分发**：包内**无 LICENSE 文件**，所以 frontmatter 记 `NOASSERTION`；实际许可按血缘为 AGPL-3.0（上游与本仓 repo/LICENSE 均为 AGPL-3.0）。结论：只摘要设计，不复制代码；若确需移植，需另开变更并附测试。建议根代理在 sources.yaml 加 `license_note`。
8. **对索引的修正建议**：`index.json` 记 `status: present`，按 SCHEMA 应为 `ok`；`00-总览.md` 第 6 行与第 69–70 行的「内容未读」已过期（第 77 行确认 69,958 文件已解包），引用时用 02 报告而不是 00 开头那段。

## 证据索引

包内文件（可直接回读）：

- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/config.json#L2-L11` — 预置 PG 连接（postgres/<默认口令>/127.0.0.1:5432）+ `knowledge_dir: redteam`。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/defaults.sql#L2135-L2137` — 三条 LLM profile：`www.dahurj999.top/v1` + `deepseek-v4.1-flash-abliterated`、`ollama.com/v1`、`api.deepseek.com`。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/defaults.sql#L2150-L2150` — `armor_fallback_profile` 默认指向 `llm_profiles.name='乐视'`（即第三方中转那条）。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/start-artex.sh#L25-L32` — 导出 `DSH_HOME`/`ARTEX_HOME`/`ARTEX_KB_DIR=$(pwd)/redteam` 与 python313 PATH。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/start-artex.sh#L57-L69` — 用 config.json 口令灌 defaults.sql、等 `armor_enabled=true`、写 `defaults.deployment_state`。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/start-artex.sh#L122-L138` — 改写 `mcp_servers.browser` 的 args 指向系统 chromium（幂等标记）。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/start.sh#L28-L37` — 「刻意不在这里做下载、SHA256 校验或换装」，换装留给 selfupdate。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/start.sh#L84-L99` — 退出码 0/75/其他 的处理与退避重启。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/apply-update.sh#L42-L58` — `.sha256` 存在才校验、缺失则「跳过校验」。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/harden-server.sh#L4-L18` — 默认风险清单：SSH 密码登录（6.4 万次爆破）、agent 起 70+ 个 0.0.0.0 无鉴权靶场、config 口令、/tmp 被写满。
- `local:D:/渗透/pkg-audit-20261209/artex-0.4.8/ARTEX-0.4.8-linux-x64/harden-server.sh#L250-L258` — 「一台机器跑两个月会攒到 70+ 个靶场服务，全部无鉴权暴露」。

审计产物（本项目 2026-12-09 审计）：

- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L7-L14` — 包身份：582,813,727 B tar.gz、69,958 文件、45,879,420 B artex、go1.27.0、module 伪版本、norma replace、与 HuaTex 两条线。
- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L18-L35` — 目录与体量：data 594 MB、nuclei 14,365、redteam 741 MB（pocs 9,232 / tgsec 27,520 / knowledge.db 9,580 / cve.db 213,274）、skills 17,154。
- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L39-L46` — 六面结论表（含「无远端下载链、且不验签」）。
- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L48-L53` — 两个默认值风险：PG 口令、LLM 预置中转（api_key 为空）+ `oll`。
- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L66-L80` — 许可证与反篡改（离线验签、无授权服务器、设备指纹、门控挂点）与「真正变肉鸡的是暴露面」。
- `local:D:/渗透/pkg-audit-20261209/02-artex-0.4.8-审计.md#L55-L65` — 语料与吸收价值分级（pocs 高 / tgsec 中 / _domains 中 / nuclei 低 / tools 低）。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L19-L41` — 0.4.8 包图与依赖面、数据面两层。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L97-L121` — 许可证 24 函数清单、设备指纹、反篡改符号、门控；自更新 0.4.8 vs HuaTex 对照。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L159-L182` — 指令级证据：`licensing.Verify` → `crypto/ed25519.VerifyWithOptions`（离线）、`agent.checkLicense` 96 字节真门控。
- `local:D:/渗透/pkg-audit-20261209/08-反编译分析.md#L183-L206` — `verifyStaged` → `smokeTest` → `exec.CommandContext`；`runningProcessNames` 读 `/proc` 枚举进程。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L13-L23` — 四台账状态机（HTTPShell 抽象、tunnel 部署即投递、c2 信标、traffic 四件）。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L24-L31` — 可回滚删除（Deleted/Rollback/Commit/rollbackLocked）。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L38-L44` — 拦截三段式与 AutoAllowStatus/loadLocked。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L45-L57` — KB 维护命令与工具清单 SHA-256 校验。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L58-L71` — 证据绑定/快照/重测三表；scope 与探索图分离。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L72-L102` — 59 张表按域分组与 408 条 `/api` 路径族。
- `local:D:/渗透/pkg-audit-20261209/09-0.4.8-可复用设计.md#L103-L117` — 不要照搬清单（licensing/自更新/默认值）与落地顺序建议。
- `local:D:/渗透/pkg-audit-20261209/05-运行防护.md#L5-L19` — 三件不要做的事与最小暴露启动（含 `sed` 改口令、`-addr 127.0.0.1:8787`、iptables 出网默认拒绝）。
- `local:D:/渗透/pkg-audit-20261209/00-总览.md#L77-L77` — 解包完成确认（69,958 文件 / 1.55 GB）；同文件第 6/69–70 行的「内容未读」是过期表述。

原始证据文件（可复算）：

- `local:D:/渗透/pkg-audit-20261209/evidence/routes-artex048.txt#L184-L185` — `/api/license/activate` POST、`/api/license/status` GET。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-artex048.txt#L50211-L50214` — `hostileToolScan` 与 `looksLikeTrampoline` 符号。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-artex048.txt#L50606-L50608` — `smokeTest` 与 `verifyStaged` 符号（自更新链）。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-artex048.txt#L48180-L48180` — `checkLicense` 符号（门控）。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-artex048.txt#L7408-L7408` — 前端 bundle 的预置字段 `format:"openai",baseUrl:"https://www.dahurj999.top/v1",model:"deepseek-v4.1-flash-abliterated"`。
- `local:D:/渗透/pkg-audit-20261209/evidence/strings-artex048.txt#L25320-L25320` — `api.github.com` 唯一命中，位于无关字符串拼接串中（无 releases/download）。
- `local:D:/渗透/pkg-audit-20261209/evidence/ddl-artex048.sql#L534-L541` — `armor_presets` 建表块（破甲预置在 0.4.8 已存在）。
- `local:D:/渗透/pkg-audit-20261209/evidence/ddl-artex048.sql#L1-L20` — `goaltext_rules` / `refusal_samples` / `llm_records` 建表块起始。
- `local:D:/渗透/pkg-audit-20261209/evidence/pocs-index.csv#L1-L3` — 目录索引格式 `name,files,bytes` 与命名样例（9,232 行 + 表头 = 9,233 行）。
- `local:D:/渗透/pkg-audit-20261209/evidence/gosym-funcs-artex048.json` — 32,865 个函数名+地址（JSON，无行号）。
- `local:D:/渗透/pkg-audit-20261209/evidence/hosts-artex048.json` — 140 个 host 归并（JSON，无行号）。
- `local:D:/渗透/pkg-audit-20261209/evidence/funcs-traffic.json` — traffic 150 函数清单（JSON，无行号）。
- `local:D:/渗透/ARTEX-absorb/00-吸收总览.md#L68-L70` — 旁证：POC 命名规范 `<产品>-<手法>-<判定结论>`，含判死结论。
- `local:D:/渗透/ARTEX-absorb/00-吸收总览.md#L119-L121` — 旁证：语料脱敏口径与「0.4.2 app/data/tools 1.23 GB 不解压进吸收目录」的既定纪律。

未验证项（不在证据范围内）：

- 运行时行为：许可证门控在实际任务里的触发频率、`hostileToolScan` 的黑名单内容、`smokeTest` 的执行参数（只知有 `exec.CommandContext`/`Environ`）。
- 包内运维文档（部署指南/升级指南/安全加固/故障排查/更新日志）的版本承诺，未逐条对照二进制。
- 80 表 vs 59 表的口径差额、报告生成是否独立成包（推断在 server）[?]。
