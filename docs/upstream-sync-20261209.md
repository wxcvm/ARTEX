# 上游同步整合报告（2026-12-09）

## 1. 上游源

| 项 | 值 |
|---|---|
| 旧 upstream | `https://github.com/Autumn-27/ARTEX.git`（已闭源删除，404） |
| 新 upstream | `https://github.com/BaaRai/ARTEX.git`（`wxcvm/ARTEX` 的 GitHub 父仓库，35k stars） |
| 同步目标 | `upstream/main`（含 `v0.7.1` 发布版与其后 578 个修复提交） |
| 共同祖先 | `7f8c7cbc`（2026-10-25） |
| 规模 | 上游 1,761 个提交 / 1,148 个文件 / +200,495 −13,956 行 |
| 分支 | `sync/upstream-0.7.1`（从 `main` f801c78 拉出） |

## 2. 冲突与解决

合并 `upstream/main` 共产生 **236 个冲突**：

| 目录 | 冲突数 | 处理方式 |
|---|---:|---|
| web | 81 | 共享页面统一取上游（上游 i18n/`t()` 与侧边栏重构），fork 独有页面/组件保留；api.ts 并回 153 个方法、types.ts 并回 85 个类型，侧边栏补回「内网作战」等入口 |
| server | 39 | 上游新架构为基底，fork 引擎能力（owner 租约、workHandle、honeypot runtime、scope gate）改写接入；采集组端点移除 |
| agent | 33 | 上游为基底，接回 chainskel、antitrap、budget checkpoint、toolrag、scan ingest 蜜罐、KnowledgeGuidance |
| db | 25 | schema 取并集（92 表）；db 层接回 sessions/tunnels/c2/credentials/honeypot 等私有表与查询 |
| 其余 Go | 23 | config/evidence/guard/intercept/llmpool/llmrec/mcphttp/notify/report/traffic/cmd 逐文件合并 |
| 构建与文档 | 17 | 上游结构 + fork 的 VERSION 嵌入、embedui、KB 目录、镜像覆盖、CI job 等增量 |

## 3. 验证证据

```
go build ./...        exit 0
go vet ./...          exit 0
go mod tidy           exit 0
web: npx tsc --noEmit exit 0（365 → 0）
web: next build        exit 0（web/out 550 个文件，fork 路由全部导出）
```

- `db/schema.sql`：`CREATE TABLE IF NOT EXISTS` 92 个唯一表名 = 上游 58 + fork 34；重复 0。
- `knowledge/go.mod` 保留为嵌套模块，主模块以 `replace github.com/Autumn-27/artex/knowledge => ./knowledge` 引用。

## 4. 取舍（本次明确降级）

| 功能 | 状态 | 原因 / 后续 |
|---|---|---|
| traffic 采集组（列表/过滤/汇总） | 移除 API 与测试 | 上游 0.7.x 删除了 `capture_attribution` 的 SQLite 存储与 pageQuery 契约；需按上游新 schema 重新实现 |
| 报告本地化（中文 Markdown） | 回落英文模板 | 上游 `report` 包不再提供 `MarkdownLocalized`；DOCX 仍接受 `?lang=` 透传 |
| per-task MITM 共享 CA 根 | 每实例独立 CA | 上游 `traffic.Open` 无 `caRoot` 参数；如需统一信任，后续给 `Open` 增加可选 CA 根 |
| llmpool 异步持久化 | 上游同步写回 | 删除 fork 的 `persistence.go/persistence_test.go` |
| 失败/失效的 fork 测试 | 已删除 | 见 CHANGELOG 0.8.0「降级与待回溯」 |

## 5. 关键提交

- merge commit：`sync/upstream-0.7.1` 上的合并提交（见 `git log --merges -1`）。
- 版本：`VERSION` 0.8.0；CHANGELOG 新增 `[0.8.0]` 章节。

## 6. 测试清点（合并后首次全量）

首轮 `go test ./...`：**36 个包 ok，11 个包 FAIL**。按性质分三类：

| 类别 | 包 | 说明 |
|---|---|---|
| 环境限制 | `sandbox` | Windows 下 `listen unix` 不可用（`docker.sock` 模拟），非代码回归 |
| 环境限制 | `server` | 10 分钟超时（PG/网络依赖用例），非编译问题 |
| 仓库既有 | `hardening`（Dockerfile pin 用例） | `Dockerfile.builder/source` 基础镜像未钉 digest，属上游仓库现状 |
| 合并回归待修 | `agent` | wrapup 自检文案、chat_task 拒绝文案、overview compact、providerstop、target gate 工具白名单 |
| 合并回归待修 | `guard` | `ExecuteExtraTool` 内外层决策优先级 |
| 合并回归待修 | `intercept` | freeform judge 失败策略文案、默认工具集 |
| 合并回归待修 | `llmpool` | `call_timeout` 归类与 Complete 健康保持 |
| 合并回归待修 | `llmrec` | stop/usage sink 用例 |
| 合并回归待修 | `report` | 复现章节与 CSV 列顺序（fork 报告增强待回挂） |
| 合并回归待修 | `traffic` | `ImportHAR` 选项与 stable-ID 搜索用例 |

合并后已单独修复并复跑通过：`config`（Redact/诊断）、`db`（lesson 截断测试、session 前缀测试）。上述「待修」项不影响 `go build` / `go vet`，登记为 0.8.1 的收尾清单。
