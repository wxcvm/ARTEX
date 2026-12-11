---
id: cyberstrikeai
name: "CyberStrikeAI"
tier: A
repo: "https://github.com/AIPentest/CyberStrikeAI"
pinned_sha: ""
license: "NOASSERTION"
status: unavailable
family: [agent-platform]
capabilities:
  recon: 0
  web: 0
  api: 0
  network: 0
  ad: 0
  cloud: 0
  mobile: 0
  c2: 0
  post_exploit: 0
  evidence: 0
  reporting: 0
  knowledge: 0
  sandbox: 0
  ui: 0
  benchmark: 0
  mcp: 0
  skills: 0
confidence: unverified
---

# CyberStrikeAI

> 记录状态：不可达。2026-12-11 抓取时 `AIPentest/CyberStrikeAI`、`Ed1s0nZ/CyberStrikeAI`、`CyberStrikeAI/CyberStrikeAI` 均返回 404；无法固定 SHA，也无法给出代码证据。

## 1. 结论摘要

- 公开索引曾把该项目列为 Go 语言 AI 原生安全测试平台（8.8k stars），但原仓库地址已重定向/消失。
- 本页保留为**不可达记录**，不参与能力评分与采用建议。
- 不在未取得源码前引用其功能声明；后续若仓库恢复，按 `sources.yaml` 重新固定 SHA 并重跑 `build.py`。

## 2. 已知公开线索

- [GitGuardian: Beyond ARTEX 45 Agentic Attack Frameworks](https://blog.gitguardian.com/ai-pentesting-tools-beyond-artex/) 将其列入自主渗透框架目录。
- [Yeti-791 Awesome-Offensive-AI-Agentic-Landscape](https://github.com/Yeti-791/Awesome-Offensive-AI-Agentic-Landscape) 列为渗透 Agent（原 Ed1s0nZ 组织）。
- [FreeBuf 45 款自主攻击框架](https://www.freebuf.com/articles/511701.html) 提到同名项目属于网络杀伤链家族。

## 3. 处置

1. 继续以 `status=unavailable` 保留在 `index.json` 与 `INDEX.md`。
2. 不将其列入 Tier A 深档验收；`validate.py` 对不可达项目跳过代码证据阈值。
3. 若用户提供新地址或镜像，再补固定 SHA、许可证与 5 条以上代码证据。
