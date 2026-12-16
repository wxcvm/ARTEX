# Knowledge pack

Small, versioned security taxonomy pack embedded in the ARTEX binary. It gives
the planner and the workers stable identifiers to plan against and to cite in
findings and facts:

- **attack**: MITRE ATT&CK Enterprise techniques (706 entries).
- **wstg**: OWASP Web Security Testing Guide tests (133 entries).
- **cwe**: MITRE Common Weakness Enumeration weaknesses (956 entries).

Each entry carries an id, a name, a category (tactics, WSTG category or CWE
abstraction), a short description capped by the build script, a `truncated` flag
when the description was cut, and the canonical URL.

## Sources and licenses

The data files are generated from the official sources and keep their own
licenses. They are not covered by the repository's AGPL-3.0 license.

| source | license | source |
|---|---|---|
| attack | MITRE ATT&CK Terms of Use | https://github.com/mitre-attack/attack-stix-data |
| wstg | CC-BY-SA-4.0 | https://github.com/OWASP/wstg |
| cwe | MITRE CWE Terms of Use | https://cwe.mitre.org/data/csv/1000.csv |

See [NOTICE](NOTICE) and [licenses/](licenses/) for the attribution and the
license texts. The WSTG descriptions are shortened; IDs, names and references
are unchanged.

## Files

- `data/attack.json`, `data/wstg.json`, `data/cwe.json`, `data/capec.json`: the embedded entries.
- `data/sources.json`: source URL, license, retrieval date, source SHA-256 and
  entry count for each file.
- `licenses/`: the license texts.
- `../scripts/knowledge/build.py`: the generator.

## Rebuilding

```sh
python3 scripts/knowledge/build.py
```

The script downloads the official sources, rewrites the three JSON files and
`sources.json`, and refreshes the license files. The generated data is committed
so the binary needs no network at runtime. Review the diff before committing:
the result is a new pack version.

## How it is used

The read-only `knowledge_lookup` tool is available to the planner and the
workers. It accepts a `source`, a `query` (an id such as `T1190`,
`WSTG-ATHN-01`, `CWE-79`, or keywords) and an optional `limit` (default 5, max
20), and returns the matching entries. It reads the embedded pack, never the
network.

## What it is not

- Not a training corpus, not a fine-tuning dataset, not a RAG dump.
- No exploit code, no scraped lab writeups, no vendor-specific material.
- Not the place for dynamic feeds (CISA KEV, NVD, OSV). Those change daily and
  belong to a fetch-at-runtime layer, not to a committed pack.
- Descriptions are capped for tool output; open the entry URL for the full text.

# knowledge/ — 打过的经验（知识库 + 提示词 + 运维手册）

除上面的内嵌分类表（`data/`），本目录还是 fork 集成分支的知识层：`knowledge.db`
是可检索台账，`pocs/` 是逐条 PoC 原文，`prompts/` 是 Agent 角色提示词与 armor
预设，`ops/` 是发行包自带的运维手册。`knowledge.db` 有意入库版本化（见
`.gitignore`），只有 `knowledge.db.bak-*` 时间戳副本不入库。

## 怎么让 ARTEX 用上

在 `config.json` 里加一行（绝对路径），或设置环境变量 `ARTEX_KB_DIR`：

```json
{
  "knowledge_dir": "D:/path/to/ARTEX/knowledge"
}
```

优先级：`ARTEX_KB_DIR` > `config.json` 的 `knowledge_dir` > 空（功能关闭）。
启动日志出现 `[kb] knowledge base: ... (fts=true)` 即表示已经打开知识库；Agent
可按需调用只读的 `kb_search` / `kb_get` 查找记录。未设置目录或文件不存在时，
这两个工具不会注册。仅复制 `knowledge/` 目录不会自动接通 Agent。

## 目录

| 路径 | 内容 |
|---|---|
| `knowledge.db` | 台账（SQLite + FTS5 全文索引），表 `poc` |
| `pocs/` | 逐条目录（脚本 / md / http 报文） |
| `prompts/` | 角色提示词 + `armor/`（预设 + `defaults.sql`） |
| `prompts/config/` | 部署默认值（settings 与拦截规则） |
| `ops/` | 运维手册（加固 / 部署 / 故障 / 升级 / Linux 选型 / 更新日志） |
| `absorb/` | 吸收过程记录与方法论（含跨产品经验、脱敏规则） |
| `tools/` | 武器库清单（二进制不入库）+ `kb_check.py` |
| `data/` | 上游内嵌分类表（attack / wstg / cwe / capec + sources.json） |
| `INDEX.md` | 台账扁平索引 |
| `MAP.md` | 台账 ↔ 目录 一对一映射，含双侧未配对清单 |
| `QA.md` | 语料体检报告（`kb_check.py --write` 生成） |

条目数与文件数随吸收过程变化，以 `kb_check.py` 的输出为准，不要按上面的表估。

## 条目怎么读

每条 POC 的标题就是结论，格式 `<产品>-<手法>-<判定>`。看到「判死 / 负面 / 已证否」
的条目，意思是**这条路已经走死，别重复踩** —— 负面情报和成功 PoC 一样值钱。

## 来源与脱敏

- 基线：ARTEX 0.4.2 发行包 `redteam/pocs`（已脱敏）
- 增量：老魏二改包独有条目（原始包**未脱敏**，入库前处理过）
- 规则：公网 IPv4 → `203.0.113.x`；非白名单域名 → `<target>`（目录名用 `tgt`）；
  `C:\Users\<name>\...` → `<HOME>`；`knowledge.db` 的 `path` 列置空
- **未收录**：`redteam/toolkit`（武器二进制）、`redteam/patches`（含 assets.db）、
  `nuclei-templates`

## 自检

```bash
python knowledge/tools/kb_check.py           # 台账/FTS 一致性 + 语料统计
python tools/scan_sensitive.py               # 公网 IP / 本机路径 / 客户数据文件
```

## 许可

内容来自本地发行包与实战记录，随仓库按 AGPL-3.0 发布前请自行确认第三方素材
（nuclei 模板、开源 PoC 片段）的原始许可。
