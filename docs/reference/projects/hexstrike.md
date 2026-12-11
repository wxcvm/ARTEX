---
id: hexstrike
name: "HexStrike AI"
tier: A
repo: "https://github.com/0x4m4/hexstrike-ai"
pinned_sha: "d689933ff579d839c676c82b231f8e98326c5f04"
license: "MIT"
status: ok
family: [mcp, tool-bridge, automation]
capabilities:
  recon: 3
  web: 3
  api: 2
  network: 3
  ad: 2
  cloud: 2
  mobile: 1
  c2: 0
  post_exploit: 1
  evidence: 1
  reporting: 2
  knowledge: 1
  sandbox: 0
  ui: 1
  benchmark: 0
  mcp: 3
  skills: 0
confidence: code_verified
---

# HexStrike AI

固定提交 `d689933ff579d839c676c82b231f8e98326c5f04`（master，2026-08-03）。许可证 MIT（`LICENSE`）。分支仅 1 个（master）。

## 结论摘要

- 结构极简：仓库只有 **14 个文件**，真正的系统是两份巨型单文件——`hexstrike_server.py`（17289 行，156 个 Flask 路由）与 `hexstrike_mcp.py`（4741 行，151 个 `@mcp.tool()`）。没有包结构、没有测试、没有迁移。
- 它不是 Agent，是**工具桥**：AI 客户端 → MCP 客户端进程（`hexstrike_mcp.py`）→ HTTP → 工具服务器（`hexstrike_server.py`）→ 宿主 shell 上的安全工具。
- `MCP 工具面` = 151 个函数工具，命名一律 `<tool>_scan`/`<tool>_workflow` 风格（`nmap_scan`、`gobuster_scan`、`nuclei_scan`、`prowler_scan`…），参数普遍带一个 `additional_args` 透传位。
- `默认无认证`是结构性事实而非配置疏漏：`hexstrike_server.py` 全文没有任何鉴权层，`app.run(host="0.0.0.0", port=API_PORT, debug=DEBUG_MODE)`（`#L17289`）直接对外。
- 任意命令执行是**一等能力**：`POST /api/command` 把请求体里的 `command` 原样交给 `execute_command()`（`#L9137-L9152`），后者走 `EnhancedCommandExecutor`，异步执行器用 `subprocess.Popen(shell=True)`（`#L5272-L5276`）。
- 除工具外还有三类“编排式”接口：`/api/intelligence/*`（triage→选工具→优化参数→建攻击链→smart-scan）、`/api/bugbounty/*`（侦察/漏洞狩猎/业务逻辑/OSINT/文件上传/综合评估工作流）、`/api/processes/*`（列出/暂停/恢复/终止宿主进程）。
- 151 个工具里绝大多数只是“拼命令行 + 调 shell”：参数校验薄、无 scope 概念、无证据模型；`/api/telemetry`、`/api/cache/stats` 是仅有的观测面。
- 对 ARTEX：适合当**工具适配层参考**（命令拼接模板、超时/恢复包装、工具分类目录），不适合当架构范本；其“无认证 + 任意命令 + 0.0.0.0”组合必须在移植时反向处理。

## 架构与执行流

```text
AI 客户端(Claude/Cursor/...) --MCP stdio--> hexstrike_mcp.py --HTTP--> hexstrike_server.py --shell--> 目标/本机工具
```

1. 客户端按 `hexstrike-ai-mcp.json` 启动 `python3 hexstrike_mcp.py --server http://IPADDRESS:8888`（`#L1-L15`）。
2. `hexstrike_mcp.py` 用 `FastMCP` 暴露 151 个工具；每个工具把参数打包成 `POST /api/tools/<name>` 或 `/api/<domain>/<verb>`，然后 `requests` 打到服务端（`hexstrike_mcp.py#L1-L29`）。
3. 服务端 Flask 路由取出参数、拼命令、调 `execute_command()`（`hexstrike_server.py#L8636-L8662`），失败时进入 `execute_command_with_recovery()` 的恢复路径（`#L8664`）。
4. 结果以 JSON 返回，MCP 侧格式化（含 ANSI 彩色分块）后交给模型。

没有队列、没有会话、没有持久化：所有状态都在进程内存里的 `cache`（命令级 LRU）与 `telemetry`（计数）中。

## Agent 角色与编排

HexStrike 自身**没有 Agent 循环**；“Agent 角色”是 README 声明的营销层（“12+ autonomous AI agents”，`README.md#L17`），代码里对应的是 `/api/intelligence/*` 的规则函数与 `/api/bugbounty/*` 的工作流模板：

| 声明角色 | 实际实现 | 位置 |
|---|---|---|
| 决策引擎（分析目标→选工具） | `analyze-target` + `select-tools` + `optimize-parameters` 三个纯函数路由 | `hexstrike_server.py#L9539`、`#L9566`、`#L9601` |
| 攻击链编排 | `create-attack-chain` 返回步骤列表，不执行 | `#L9637` |
| 自动化扫描 | `smart-scan` 把上面几步串成一次调用 | `#L9672` |
| 侦察/狩猎/业务逻辑/OSINT Agent | `bugbounty_*_workflow` 六个路由，各自返回阶段化步骤 | `#L10098`、`#L10136`、`#L10172`、`#L10203`、`#L10233`、`#L10264` |

真正的“编排”发生在客户端模型侧：MCP 只给它 151 个按钮，没有状态机、没有依赖图、没有任务 lease。

## 工具 / MCP / 技能

- **规模**：`@mcp.tool()` × 151（`hexstrike_mcp.py`）；Flask 路由 × 156（`hexstrike_server.py`）。
- **命名与形态**：`nmap_scan`、`gobuster_scan`、`nuclei_scan`、`prowler_scan`、`zap_scan`、`netexec_*`、`hydra_*`、`hashcat_*`、`wpscan_*`、`bugbounty_authentication_bypass_testing` 等；工具函数签名普遍是 `(target, ..., additional_args="")`，最后一段直接拼进命令行。
- **分类**（README 自述，`README.md#L264-L400`）：网络侦察 25+、Web 40+、认证/口令 12+、二进制 25+、云与容器 20+、CTF 20+、OSINT 20+。
- **非工具类接口**：`/api/files/{create,modify,delete,list}`（宿主文件读写）、`/api/payloads/generate`（生成反弹/注入 payload）、`/api/visual/*`（漏洞卡片/汇总报告/工具输出视图）、`/api/processes/*`（进程控制）、`/api/cache/*`、`/api/telemetry`。
- **技能**：无。没有 SKILL、没有 playbook 文件；工作流知识硬编码在路由函数里（例如 `bugbounty_authentication_bypass_testing` 内嵌 form/jwt/oauth/saml 四类 bypass 技术表，`#L5092-L5140`）。

## 记忆与知识

- 无持久化记忆：`cache` 是进程内命令结果缓存，`CACHE_SIZE`/`CACHE_TTL` 由环境变量控制；重启即失忆。
- “知识”体现为两张内嵌表：工具参数优化规则（`optimize-parameters`）、按目标技术改造路径（`technology-detection`→`select-tools`）。都不可学习、不可扩展。
- 没有观测/证据对象：结果就是命令的 stdout/stderr/return_code 字典（`#L8646-L8662`）。

## 证据 / 流量 / 报告

| 面 | 现状 |
|---|---|
| 证据 | 无独立证据模型；`/api/command` 返回 `{stdout, stderr, return_code, ...}`，是否可回读取决于客户端是否保存 |
| 流量 | 不做代理、不落包；工具自己决定是否写文件（如 sqlmap 的 `output_file`） |
| 报告 | `/api/visual/vulnerability-card`、`/api/visual/summary-report`、`/api/visual/tool-output` 生成可视化片段（`#L9467`、`#L9488`、`#L9510`）；没有正式报告产物 |
| 遥测 | `/api/telemetry` 暴露命令计数/缓存/运行时长（`#L9282`） |

## 沙箱 / 权限 / 安全

这是本页最需要注意的部分，全部为代码事实：

| 面 | 现状 | 证据 |
|---|---|---|
| 服务端鉴权 | **无**。全文无 API key / token / session 校验；`app.run` 绑 `0.0.0.0` | `hexstrike_server.py#L17289` |
| 任意命令 | `POST /api/command` 直接把 `params["command"]` 交给执行器 | `#L9137-L9152` |
| shell 语义 | 异步执行器 `subprocess.Popen(..., shell=True)`；管道/重定向/串联全部生效 | `#L5272-L5276` |
| 宿主文件面 | `/api/files/*` 在服务器进程权限下创建/修改/删除文件 | `#L9162-L9225` |
| 进程面 | `/api/processes/terminate/<pid>`、`pause`、`resume` 可操作宿主进程 | `#L9348`、`#L9370`、`#L9392` |
| 客户端配置 | `alwaysAllow: []` 默认空，但 README 明确提示“Turn off alwaysAllow if you dont want autonomous execution” | `hexstrike-ai-mcp.json#L10-L12` |
| 隔离 | 无容器、无 chroot、无 seccomp；工具以服务进程身份运行 | 结构事实（14 文件仓库内无 Dockerfile/compose） |
| 依赖面 | 服务端在代码里 `pip install <package>` 动态装包（`#L5726`），等于把依赖变更权交给远程调用者 | `hexstrike_server.py#L5720-L5730` |

结论：把 HexStrike 服务器放到任何可被他人访问的网络上，等于把宿主的 shell、文件系统与进程控制面板一并暴露。ARTEX 若复用，必须前置鉴权 + 出网白名单 + 容器化，且把 `/api/command`、`/api/files/*`、`/api/processes/*` 从对外路由里摘掉。

## UI / API / 部署

- UI：无 Web UI。视觉层是服务端返回带 ANSI 颜色的文本块（`ModernVisualEngine.COLORS`），由 MCP 客户端在终端渲染。
- API：Flask 单进程，156 路由，分五组——`/api/tools/<tool>`（工具）、`/api/intelligence/*`（决策）、`/api/bugbounty/*`（工作流）、`/api/files|payloads|visual|processes|cache|telemetry`（系统）、`/health`。
- 部署：README 的路径是 `python3 -m venv` + `pip3 install -r requirements.txt` + 直接 `python3 hexstrike_server.py`（`README.md#L117-L130`）；工具需自行 apt/装包（`README.md#L153-L190`）。没有官方镜像。
- 客户端接入：任何支持 MCP 的 IDE/CLI，配置文件见 `hexstrike-ai-mcp.json`，`timeout` 建议 300s。

## 重要分支

| 分支 | tip | 说明 |
|---|---|---|
| `master` | `d689933ff579d839c676c82b231f8e98326c5f04`（2026-08-03） | 唯一分支；无 tag 差异可比较 |

仓库没有 feature/release 分支，也没有 GitHub Actions 工作流文件——所有演进都在 master 上线性提交（[?] 未逐条阅读提交历史，仅据分支清单）。

## ARTEX 映射表

| ARTEX 关注点 | HexStrike 对应物 | 可迁移度 | 说明 |
|---|---|---|---|
| 工具适配层 | 151 个 `*_scan` MCP 工具 | 中 | 命令模板、参数默认值、`additional_args` 透传位可直接抄；但需补参数白名单 |
| 工具分类 | README 的七类工具目录 + `category_stats` | 高 | 现成的分类枚举，可用于 ARTEX 的工具能力矩阵 |
| 命令执行/恢复 | `EnhancedCommandExecutor` + `execute_command_with_recovery` | 中 | 超时/重试/失败恢复的形状可参考，但实现是 shell 拼接 |
| MCP 服务端 | `FastMCP` 151 工具注册范式 | 高 | 与 ARTEX 的 MCP 工具面同构，可直接对照实现 |
| 决策引擎 | `/api/intelligence/*` | 低 | 纯规则函数，无学习、无证据 |
| 工作流模板 | `/api/bugbounty/*` 六工作流 | 中 | 阶段化步骤清单可作 playbook 素材 |
| 可视化/报告 | `/api/visual/*` | 低 | 只有文本卡片 |
| 安全模型 | 无 | — | 反例：鉴权、scope、隔离必须由 ARTEX 侧提供 |

## 采用建议

1. **只取工具目录与命令模板**：把 151 个工具整理成 ARTEX 的“工具能力表”（名称/类别/必填参数/超时/是否写盘），命令拼接改为参数数组，不再用 `shell=True`。
2. **复用 MCP 注册范式，不复用其安全姿态**：`FastMCP` + 单文件 tools 注册可以照搬；但每个工具入口都要加 scope 校验与审计日志，`/api/command` 这类通用执行口不要对外暴露。
3. **超时/恢复包装值得抄**：`execute_command_with_recovery`、`smart-scan` 的“失败换参数再试一次”结构，与 ARTEX 的 retry 语义可对齐。
4. **工作流模板做素材库**：`bugbounty_*_workflow` 的阶段划分（侦察→狩猎→业务逻辑→OSINT→上传→综合）可直接转成 ARTEX 的 playbook 骨架，但需补证据要求。
5. **不要引入其依赖模型**：动态 `pip install` + 无版本锁 = 供应链不可控。

## 证据索引

1. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L17289` —— `app.run(host="0.0.0.0", port=API_PORT, debug=DEBUG_MODE)`，无鉴权直接对外。
2. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L9137-L9152` —— `POST /api/command` 把用户 `command` 原样交执行器。
3. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L8636-L8662` —— `execute_command()` 缓存 + `EnhancedCommandExecutor` 执行路径。
4. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L5236-L5276` —— 异步执行器 `subprocess.Popen(..., shell=True)`。
5. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L94` —— `app = Flask(__name__)`，单进程无分层。
6. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_mcp.py#L1-L29` —— MCP 客户端 + `FastMCP` 依赖，架构定位“MCP client for AI agent communication”。
7. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_mcp.py#L283-L284` —— `@mcp.tool()` + `def nmap_scan(target, scan_type="-sV", ports, additional_args)` 工具签名范式。
8. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike-ai-mcp.json#L1-L15` —— 客户端配置、`timeout: 300`、`alwaysAllow: []`。
9. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:README.md#L13-L17` —— “150+ security tools / 12+ autonomous AI agents”（doc_claimed）。
10. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:README.md#L105-L109` —— 五步工作模型（连接→分析→执行→适应→报告）。
11. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:README.md#L264-L400` —— 工具分类清单（网络 25+ / Web 40+ / 认证 12+ / 二进制 25+ / 云 20+ / CTF / OSINT）。
12. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L9467-L9510` —— `/api/visual/*` 三个可视化产物路由。
13. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L9539-L9720` —— `/api/intelligence/*` 决策路由族（analyze/select/optimize/chain/smart-scan）。
14. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L9162-L9225` —— `/api/files/*` 宿主文件读写删列。
15. `0x4m4/hexstrike-ai@d689933ff579d839c676c82b231f8e98326c5f04:hexstrike_server.py#L9348-L9410` —— `/api/processes/*` 终止/暂停/恢复宿主进程。
