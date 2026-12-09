# 第三方包吸收记录（2026-12）

来源：HuaTex 0.4.1（ARTEX v0.3.15 的深度二开）、ARTEX 0.4.8-v2（Linux 包，本机被 Defender 锁死，未读内容）。

完整审计与差异表：

- D:\渗透\pkg-audit-20261209\00-总览.md
- D:\渗透\pkg-audit-20261209\01-huaTex-0.4.1-审计.md
- D:\渗透\pkg-audit-20261209\02-artex-0.4.8-审计.md
- D:\渗透\pkg-audit-20261209\03-capability-diff.md
- D:\渗透\pkg-audit-20261209\04-absorb-decisions.md

## 本次并入

28 个技能文件（commit 7f50dfb）：asset-search（四家测绘客户端）、tunnels（suo5/chisel/frp 决策链）、client-recon、pentest-cases、intranet-scan、recon-active/recon-passive(+favicon_hash.py)、webshell、skill-ingest、host-enum/references/tracks.md、api-recon 两篇 references、playwright-cli/cli-reference.md、kbc redis_exploit.py。

判据：路径不冲突 + 内容哈希不重复 + 去品牌（huatex-tools → ARTEX 工具安装指引）。未被并入的候选与原因写在 04 报告第 1 节。

## 知识库（可选，零代码）

HuaTex 的 kb.sqlite（291,722 条：CVE 213,274 / PoC 9,580 / doc 54,811 / template 14,057）与我们 kbclient 的 cve/poc/FTS schema 同构，可直接作为部署用只读库：

```powershell
Copy-Item D:\渗透\pkg-audit-20261209\huatex-kb\kb.sqlite D:\渗透\kb-huatex\knowledge.db
$env:ARTEX_KB_DIR = 'D:\渗透\kb-huatex'   # 或 config.json 的 knowledge_dir
```

沿用「两库一读面」：部署库只读，不做跨库写入复制。


## ARTEX 0.4.8-v2（Linux，2026-12-09 解包）

- 上游本名构建（module github.com/Autumn-27/artex，go1.27.0，norma 用 replace ./third_party/norma），与 HuaTex 是两条线。
- 无第三方 C2；唯一私有域 www.dahurj999.top 只出现在 defaults.sql 预置 LLM profile（第三方中转，api_key 为空）。
- 许可证是**离线验签**（内嵌公钥 + 设备指纹 + 反调试/反篡改/进程扫描），没有授权服务器，不上报。
- 更新引擎在但无远端下载链（无 api.github.com / releases / SHA256SUMS），靠 apply-update.sh 手动离线包，且不验签。
- 自带 postgres/Artex#2026 默认口令，部署前必须改。
- 语料：redteam/pocs 9,232 目录（索引见 D:\渗透\pkg-audit-20261209\evidence\pocs-index.csv）、kb-tgsec 27,520 文件、nuclei 模板 14,365。

## 合并知识库已就位

D:\渗透\kb-huatex-compat\knowledge.db（858,767,360 B，291,722 条：cve/poc/doc/template 四表 + FTS）。
这是 HuaTex 合并库的兼容副本：补了 13 列（description/usage/path/tags/engagement_*/asset_target/found_by_agent/created_*/polarity/content），description 回填 title、tags 回填 category+component，原始库保持未改。
真代码验收：poc stats 9,580（verified 9,411）、poc search 命中、cve 213,274 可搜、kb.Search 走真 FTS（degraded=false）、kb.Get 能取回正文。最终库 1.18 GB / 25,366 条可检索（HuaTex PoC 9,580 + 0.4.8 目录补建 1,729 + nuclei 模板 14,057），23,287 条带正文。
设 ARTEX_KB_DIR 指向该目录、或 config.json 的 knowledge_dir 即可只读使用。详见 D:\渗透\pkg-audit-20261209\06-知识库接入.md。
## 不吸收的部分

client-service 软件服务与自更新链：对方只做 SHA-256 自证校验、无签名，控制其服务端即可向所有部署推二进制。我们保留自己的 GitHub + minisign 验签链，任何以「软件服务」形式引入的换装能力都必须自带验签。