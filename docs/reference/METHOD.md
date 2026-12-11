# 深度索引方法与复现

## 目标

把外部自主渗透项目、ARTEX 衍生 Fork 与分支变成可核查、可复现的参考资料，而不是一份无法回读的 README 汇编。

## 采集原则

1. 只用 `git` plumbing：`ls-remote`、`clone --bare --filter=blob:none`、`ls-tree`、`cat-file`、`for-each-ref`。
2. 不执行任何外部仓库的安装脚本、构建脚本、测试或二进制。
3. 每个项目固定 `pinned_sha`；分支单独记录 tip SHA。
4. 许可证以固定 SHA 下的 LICENSE/COPYING 正文为准，不凭徽章。
5. 外部仓库缓存在 `D:/渗透/ref-index/repos`，ARTEX 仓库只写 `docs/reference/` 与 `scripts/reference_index/`。

## 复现

```bash
cd D:/DeepSeek Harness/ARTEX/repo
python scripts/reference_index/build.py --sources docs/reference/data/sources.yaml --cache D:/渗透/ref-index/repos --out docs/reference/data --refresh --workers 6
python scripts/reference_index/assemble.py
python scripts/reference_index/render.py --skeletons
python scripts/reference_index/validate.py --strict
```

Tier S/A 项目页由人工或子代理按 `SCHEMA.md` 编写；`scripts/reference_index/generate_dossiers.py --only <ids>` 可生成元数据骨架，供没有人工页时回退。

`build.py` 失败项写入 `index.json.errors` 与 `validation-report.json`，不阻塞其余项目。

## 分支判定

- 以默认分支为基线，`merge-base` 后计算 `ahead/behind` 与变更文件。
- 无共同祖先时标 `unrelated_history`，不做差异百分比。
- 只对触及核心目录（agent/tool/memory/knowledge/evidence/traffic/report/server/web/sandbox/c2/tunnel）的分支写功能假设。

## 许可与代码引用

- AGPL/GPL：只摘要设计，不复制代码进 ARTEX。
- MIT/Apache：同样只记录设计；移植需另开变更并附测试。
- 无许可证或 `NOASSERTION`：默认不采用。

## 安全扫描

对 ARTEX 衍生 Fork 额外做静态红旗扫描，关注：`curl | sh`、`iex(irm ...)`、base64 大块、`eval`/`exec`、反弹 shell、未签名自更新、凭据外发。只记录，不执行。
