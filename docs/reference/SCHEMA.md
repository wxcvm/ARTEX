# 深度索引字段与证据规则

## ProjectRecord 必填字段

| 字段 | 说明 |
|---|---|
| `id` | 稳定 slug；同项目只允许一个 id |
| `name` | 展示名 |
| `repo_url` / `local_path` | 源码位置；本地快照用 `local_path` |
| `tier` | `S` 深档、`A` 代码级深档、`B` 目录级 |
| `family` | 家族标签，如 `artex-family`、`network-kill-chain`、`harness`、`c2` |
| `pinned_sha` | 40 位 git SHA；本地快照用 `local:<hash>` |
| `license` | SPDX 或 `NOASSERTION`；以 LICENSE 文件正文为准 |
| `status` | `ok` / `unavailable` / `missing` / `error` |
| `branch_summary` | 分支总数与分类计数 |
| `evidence` | `owner/repo@sha:path#Lx-Ly` 列表 |
| `confidence` | `code_verified` / `doc_claimed` / `unverified` |

## BranchRecord 必填字段

| 字段 | 说明 |
|---|---|
| `branch` | 分支名 |
| `tip_sha` | 分支 tip 的 40 位 SHA |
| `last_commit_at` | ISO-8601 时间 |
| `ahead` / `behind` | 相对默认分支的提交数 |
| `files_changed` | 相对 merge-base 的变更文件数 |
| `dirs_changed` | 变更目录 top 8 |
| `category` | `feature` / `fix` / `experiment` / `release` / `docs` / `dependabot` / `stale` / `other` |
| `relevance` | 0–5，按触及 ARTEX 相关目录的数量估算 |
| `feature_hypothesis` | 由提交标题生成的工作假设；不确定写 `[?]` |

## 证据等级

1. **code_verified**：阅读了固定 SHA 下的源码，描述可落到文件与行。
2. **doc_claimed**：只有 README、文档或 Release Note 的声明，未读对应实现。
3. **unverified**：尚未核验；不得在结论中当作事实。

## 证据格式

```
owner/repo@<40-hex>:path/to/file.go#L10-L42
owner/repo@<branch>:path/to/file.go
local:D:/渗透/pkg-audit-20261209/...
```

分支级结论使用 `repo@<branch>`；无法定位到行的文档引用可只写文件路径。

## 项目深档 frontmatter

```yaml
---
id: decepticon
name: Decepticon
tier: S
repo: https://github.com/BitterSecurity/Decepticon
pinned_sha: "<40-hex>"
license: Apache-2.0
status: ok
family: [agent-harness, red-team]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 0
  cloud: 1
  mobile: 0
  c2: 1
  post_exploit: 2
  evidence: 2
  reporting: 2
  knowledge: 2
  sandbox: 3
  ui: 2
  benchmark: 1
  mcp: 2
  skills: 3
confidence: code_verified
---
```

能力值 0–3：0 未发现；1 有提及/雏形；2 有可运行实现；3 完整且可复用。
