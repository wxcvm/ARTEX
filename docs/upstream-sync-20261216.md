# 上游同步整合报告（2026-12-16）

## 1. 合入范围

| 项 | 值 |
|---|---|
| upstream | `BaaRai/ARTEX` `upstream/main` |
| 固定提交 | `f90fb235d8664a83a96008f2a0d53eb3e93f0cb5`（0.7.2） |
| fork | `wxcvm/ARTEX` `sync/upstream-0.7.2-fork` |
| 合入方式 | `git merge --no-ff --no-commit upstream/main`，交付为已解决、已暂存/工作树内的合并结果，不提交 |
| fork 版本 | `0.10.0` |

## 2. 冲突处理

- 57 个冲突全部解决；`db/schema.sql` 与迁移取并集，上游 `0030–0038` 保持原样，fork 新表由保留迁移管理。
- `server/auth.go` 采用上游 principal/会话模型，同时保留 fork 的隐私/取证只读桥精确路径放行，并让按公司配对的 purge bridge 令牌在中间件放行、由处理器校验令牌与公司头。
- `server/logsink.go` 采用上游连续 seq/历史保留区/异步持久化/溢出断流与恢复，保留 fork 脱敏并补齐数据库历史读取的用户名保留掩码；移除已废弃的负序号 `prependRestored`。
- `llmpool` 采用上游语义：上下文取消或截止不故障转移；原子调用的确定性 400/422 非转移错误清除健康状态。
- `llmrec` 保留提前停止消费的 abandon 状态判定，包括仅交付元数据事件时；provider-attempt journal 要求 durable owner，直接执行入口补齐 owner 获取/复用。
- `sandbox` 的 Docker bind/capture 测试限定 Linux 执行（Windows 无 Unix socket/POSIX mode），生产代码未删减。
- `report` 增加本地化任务报告（显式 `lang=zh-CN/zh-TW`），默认 `GET /api/report` 仍为英文以兼容上游；报告快照的 POST 保存分支与归档/恢复接线恢复，历史证据清理回归修复。

## 3. 测试实测（本次环境）

- 本地 PostgreSQL 16 便携集群 `127.0.0.1:55433`，scram 密码认证；按二进制派生的 `artex_<包名>` 测试库运行。网络代理环境变量在测试前清除。
- `go build ./...`、`go test ./... -run '^$'` 通过。
- 定向及分块：`go test ./config ./report ./db ./llmpool ./llmrec ./cmd/artex -count=1`、`go test ./sandbox -count=1`、`go test ./agent -count=1`、`go test ./server -count=1` 通过（最终以本轮全量结果为准）。
- Web：`npx tsc --noEmit`、`npm test`（239）、全部 `test:*`、`npm run test:i18n`、`NEXT_EXPORT=1 npx next build` 通过；355 个静态导出文件已复制到 `server/webui/dist`（含 `/system/knowledge`、`/system/kb`、`/system/cve`、`/system/cleanup`、`internet/webshell/proxy-pool/c2` 等 fork 路由）。
- 桌面：`dotnet build desktop/windows/ARTEX.Desktop.csproj -c Release --nologo` 成功，0 错误、3 个既有警告（WebView2/WindowsBase 版本冲突与两处可空解引用）；未执行安装器/实机 GUI 冒烟。
- `go vet ./...` 通过。
- 增强收尾复跑（2026-12-16）：`go vet ./...` 通过；`go test ./readiness ./cmd/artex ./db ./agent ./server ./kbclient ./arsenal ./intercept ./report ./config ./llmpool ./llmrec ./sandbox -count=1 -timeout 20m` 全通过（`server` 558.8s、`db` 209.2s、`agent` 91.6s、`intercept` 41.4s、`sandbox` 29.5s，其余包均 `ok`）；嵌套模块 `knowledge`：`go test . -count=1` 通过（含 CAPEC 558 条加载/检索）；`artex doctor --json` 实测输出共用报告（`ready:true,status:"degraded"`，4 OK/4 WARN，无 DSN）。
- Web 复验：修改 API 前缀与 CVE freshness UI 后 `npx tsc --noEmit`、`npm test`（239/239）通过；`NEXT_EXPORT=1 npx next build` 成功并重新复制 355 个文件至 `server/webui/dist`，确认 `system/cve/index.html` 与包含“本地威胁情报源”的导出 chunk 存在。
- 顺序全量 `go test -p 1 ./... -count=1`：`server` 473.5s、`db` 139.5s、`traffic` 103.8s、`intercept` 39.6s、`sandbox` 29.9s 及其余包通过；唯一失败为 `TestDomainToolsDeclareNoTarget` 发现新 `cve_match` 未加入目标门禁的无目标工具白名单。已将 `cve_match` 与 `cve_search` 同列（输入是包名/生态/版本，不触发目标提取），复跑 `go test ./intercept ./agent -run 'TestDomainToolsDeclareNoTarget|TestExtractSkipsNoTargetTools'` 与完整 `go test ./agent -count=1`（91.4s）通过。Windows 上需 Linux Docker 守护进程/Unix socket 的 runner 与 extrabind 测试按 build tag 仅在 Linux 执行，未在本机验证。
- **未验证**：Docker Compose/runner 全栈与隔离冒烟（需 Linux Docker 守护进程）、Kubernetes/Helm、真实 ADB/设备、Windows 安装器打包与安装后运行。

## 4. 增强与保留的取舍

- 采用上游覆盖前沿/证据来源/健康与认证安全模型；fork 的内网作战、WebShell、C2、IP 代理池、知识库/CVE 检索、报告与归档能力保留。
- **覆盖感知能力选择**（`arsenal`）：资源可声明 `covers/requires/observables/falsifiers`，加载时规范化并校验条数与长度；检索可按能力/前提/信号/证伪条件过滤与加权，提供 `MatchCapabilities(need,maxNoise)`；`arsenal_search` 暴露元数据和新过滤参数，`arsenal_runbook`/Markdown 保留元数据。这是确定性检索与手册增强，不替换现有 planner 调度器，也未改变资源执行门禁。
- **CVE/知识情报**（`kbclient`）：新增离线本地 feed 导入 NVD API 2.0 JSON、CISA KEV JSON、FIRST EPSS CSV、OSV JSON/JSONL；KEV/EPSS 整表事务替换，OSV 按 ecosystem 局部替换，NVD upsert 并维护 FTS；记录来源 checksum/游标/更新时间/计数。`cve_match` 只读工具与认证 `POST /api/cve/match` 给出 `candidate/not_affected/unknown`，KEV/EPSS/OSV 仅作为情报，不修改 finding 或证据状态；`GET /api/cve/status` 增加来源与新鲜度摘要（7 天 stale）。
- **情报边界**：未捆绑任何真实 feed 快照或第三方源码；只实现格式导入，不新增 KEV/EPSS/OSV 在线下载；NVD 在线同步仍为原 `SyncCVE`，本地 NVD 仅支持 API 2.0 结构。版本比较支持常见 SemVer/PEP 440/RubyGems/点分数字，GIT range、Maven 复杂 qualifier、无法可靠排序的生态保守返回 `unknown`，不会猜测为安全。未新增 feed 上传/管理 UI，仅在 CVE 页面只读展示来源新鲜度。
- **共享就绪度诊断**：新增只读 `readiness` 采集器，`artex doctor`（文本/`--json`）与认证 `GET /api/system/readiness` 共用报告。检查 PostgreSQL/模型配置、data 目录可写、工具清单、军火库集成、门控（仅 CLI 提供监听地址时）与回连地址；DB 错误经 `config.Redact` 脱敏，报告不含 DSN/令牌/密钥，硬失败返回 HTTP 503，不访问目标、不调用模型。
- **动态 IP 池与候选池统一**：fork 动态池迁到认证前缀 `/api/ip-proxy-pool/*`（`web/src/lib/api.ts` 同步），上游 `/api/proxy-pool*` 仍专用于候选条目。`Manager.EnableForkProxyPool`/`DisableForkProxyPool` 与上游候选激活、手动写入共用 `globalProxyMu`；启用时事务内记录原候选 ID 或手动值并停用候选，停用时若动态池仍拥有 `global_proxy` 则恢复原候选为 active（候选被删除/禁用则回退直连）或恢复手动值，若已被更新的手动/候选写入取代则保留新值；对应数据库事务与 Manager 所有权测试覆盖以上分支。
- **CAPEC 与情报 UI**：知识包新增 MITRE CAPEC STIX 2.1 的 558 个非废弃攻击模式（描述裁剪到 400 字符，保留 id/name/domain/status/url），`knowledge_lookup` 新增 `source=capec`；来源、固定 URL、SHA-256、日期、条款与 NOTICE 同步更新。CVE 页面展示本地情报源总数、可用/异常/过期状态、各源条目数、更新日期与悬停 checksum/error。
- 报告默认语言回落英文，显式 `lang` 才启用本地化标题；这保持上游 API 兼容。
- 动态池 `mihomo` 进程启停未在无该二进制的 Windows 环境实跑；已验证数据库/Manager 所有权、恢复与覆盖保护分支，Linux 运行链路待宿主机验证。
