---
name: skill-ingest
description: 把外部安全仓库/知识库吸收进 skill 库的流程：克隆盘点→按攻击面归并（禁止按仓库堆叠）→注册路由→冲突审计→验证。要新增或融合外部 skill 语料时用。
---

> **依赖**：`git`（克隆外部仓库）。未安装时执行 `ARTEX 侧工具安装（见 skills/redteam-setup） git`。

# 外部知识库吸收（skill 库维护）

## 何时使用

- 要把外部安全仓库（GitHub 或本地目录）吸收进 skill 库。
- 多个来源有同名/重叠 skill，需要审计冲突。
- 要判断"该新建 skill 还是并入现有 skill"。

## 前置条件

- 源仓库可访问（`git clone --depth 1`）或本地路径。
- `python3`；冲突审计脚本 `${SKILL_DIR}/scripts/audit-skill-conflicts.py`。
- 目标 skill 目录可写。

## 步骤

1. **克隆与盘点**：`git clone --depth 1 <url> /tmp/<repo>`；一遍命令拿规模与格式：
   ```bash
   du -sh /tmp/<repo>; ls /tmp/<repo>
   find /tmp/<repo> -name SKILL.md | wc -l; find /tmp/<repo> -name '*.py' | wc -l
   ```
   读 README + 一个代表性内容文件，确认格式（SKILL.md frontmatter / YAML 卡片 / markdown 文档）。
2. **按攻击面归并，禁止按仓库堆叠**：把每个源目录映射到目标主题（recon / web-injection / api-security / ad-attack / file-vulns / cloud-security / business-logic / llm-ai-security / reverse / mobile …），用 `shutil.copytree`（跳过 `.git/`）并入对应主题目录；**不要**建 `knowledge/<repo-name>/` 这种堆叠结构（会被判"没融合"）。
3. **注册路由**：新建或更新一个 skill 的 SKILL.md，写清"何时用、读哪个文件、判据是什么"；**不要把整个知识库抄进 SKILL.md**（上下文预算）。
4. **冲突审计**：
   ```bash
   python3 ${SKILL_DIR}/scripts/audit-skill-conflicts.py <repo_dir> [<repo_dir> ...]
   ```
   脚本只解析每个 SKILL.md 的**第一个** YAML frontmatter 块（全文 grep 会把正文示例里的 `name:` 当冲突），报告跨仓库同名 skill。跨仓库同名不算冲突，只要各自用绝对路径访问；在路由条目里写明哪个胜出。
5. **验证**：新 skill 的 frontmatter 能被 YAML 解析、`name` 与目录名一致、正文有可执行步骤；抽查代表性脚本能跑。
6. **清理**：删除 staging 目录，不留独立 dump 目录。

## 判定标准

- **成功**：新 skill 能被加载（`name`/`description` 可解析），且内容按主题归并、无重复 dump。
- **失败**：frontmatter 解析失败、`name` 与目录名不一致、或正文只有索引没有可执行步骤 → 重写。
- **该合并**：新内容与现有 skill 主题重叠 > 50% → 并入现有 skill，不新建。
- **该删除**：源仓库内容全是死链/占位（指向不存在的路径）→ 不吸收，记录原因。

## 常见坑

- **按仓库堆叠**：`knowledge/<repo>/` 结构等于没融合，用户会拒绝。
- **把知识库抄进 SKILL.md**：上下文预算会爆，只写路由与判据。
- **全文 grep 查重名**：正文示例里的 `name:` 会造成误报，只解析第一个 frontmatter 块。
- **符号链接归档**：git 存的是链接不是内容，发布副本要用 `cp -rL` 解引用。
- **删用户目录**：归档只读，不删不改用户目录。
- **吸收死链仓库**：路径指向不存在的内容等于制造空壳 skill。
