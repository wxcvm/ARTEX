---
id: parrier
name: "Parrier"
tier: A
repo: "https://github.com/ichioda/parrier"
pinned_sha: "2f6edecca63726231fe0f463d87cc023b81c8ae0"
license: "PolyForm-Noncommercial-1.0.0"
status: ok
family: [black-box, proof-first, mobile-android, sandbox]
capabilities:
  recon: 3
  web: 3
  api: 3
  network: 2
  ad: 1
  cloud: 1
  mobile: 2
  c2: 0
  post_exploit: 1
  evidence: 3
  reporting: 3
  knowledge: 1
  sandbox: 3
  ui: 3
  benchmark: 1
  mcp: 0
  skills: 2
confidence: code_verified
---

# Parrier — proof-first 黑盒自主渗透器

## 结论摘要

Parrier（v0.1.6 alpha，PolyForm Noncommercial）是一个 Go 写的黑盒自主渗透器，定位非常克制：**「可疑只算线索，medium 及以上必须证明影响」**。整个系统围绕这条规则构建——lead agent 规划、worker 执行、reviewer 复核，`finish_scan` 在「还有未证实影响的 medium+ finding」或「还有 open lead」时直接拒绝结束。

它有三个 ARTEX 目前没有的硬能力：

1. **proof-first 的机器闸门**：`validate_finding`（lead-only）用**一次确定性 HTTP 请求**独立复现，必须给 `expect_status`/`expect_substring` 才算 reproduced，裸 200 明确「不是 proof」；`chain_propose` 只是只读规划器，链上的每一步都要用现有 probe/identity 工具实测，terminal finding 必须 `record_impact(status=proven, evidence=...)` 才能声称链成立。
2. **Android/Frida 一等公民**：APK 拉取（带 sha256）、Hermes 反编译、固定版本 frida-server（17.10.1，sha256 校验后安装）、可组合的 `frida_script`（unpin/native_unpin/flutter_unpin/bypass/trace/http_capture/crypto/storage/biometric/webview/ipc），8s 默认 / 120s 上限的单窗口 hook，配套 jadx/apktool/radare2/objection 与 Caido 代理。
3. **对 agent 不暴露凭据的代理池**：agent 只拿到不透明 ID，URL/账号密码永不进入模型上下文；健康检查是真请求（只认 2xx/3xx），连续 3 次被站点 block 自动退役，10 分钟后自动复测。

短板：无 C2、无 AD/云专项、无 MCP、无基准成绩；alpha 阶段，CLI/配置/报告格式可能破坏性变更（README 明示）。

## 架构与执行流

```
用户（console / CLI）
   │  目标 + 任务 + depth/posture/coverage
   ▼
Lead agent（规划、路由、汇总；standard/deep 下无执行工具）
   ├── recon worker      ─┐
   ├── exploit worker     ├─ exec_command / http_request / browser / probes
   ├── validate worker    │        │
   └── reviewer           │        ▼
                          │   docker-proxy（allowlist）
                          │        │
                          │   短生命周期 sandbox 容器
                          │        │
                          └──── 授权目标
   ▼
run state（leads / findings / coverage / events.ndjson） → report（md/json/csv）
```

执行单元是「一次性容器」：每个命令经 `docker-proxy` 的 allowlist 校验后创建容器，跑完即弃；宿主上不留执行环境（README「nothing runs on your machine」）。事件契约是 v2，只做增量变更（`docs/EVENTS.md`），整条运行可被 `events.ndjson` 回放。

## Agent 角色与编排

- **Lead**：唯一的规划者与汇总者。`internal/agent/prompt.go` 的系统提示写死了职责边界：standard/deep 难度下 lead **没有**执行工具（无 exec_command、recon_*、probe_*、http_request、browser、sessions、identities、captcha），第一动作必须是 `spawn_agents` 起一个 recon worker；quick 难度才允许自己做首轮侦察。
- **Worker 三种**：recon / exploit / validate，各自是一路 track；spawn 后注册为可调用工具，后台运行，`wait_for_workers` 收集结果，`finish_scan` 在所有 worker 结果回收前拒绝。
- **Reviewer**：`review_scan` 在 `finish_scan` 前检查问题（如未测表面、未证实链）。
- **控制面**：`/pause`、`/resume`、`/btw @agent`、`/steer <agent>`、`/stop-agent`、`/runmode full-auto|interactive`；interactive 模式走 `approval.go` 的审批。
- **生命周期**：`internal/agent/lifecycle.go` 维护 finding/lead 状态机（`open_proof_gap → needs_follow_up` 等），`chain.go` 做多跳链推理，`coverage` 记录每个被测表面（含 clean/ruled_out）。

## 工具/MCP/技能

- **工具面**（`internal/tools/`，64 个文件）：`exec_command`（容器内执行）、`http_request`（策略包装的 HTTP 客户端，2 MiB 上限、20s 超时、redirect/target-ban 策略）、`browser*`、`recon_*`（crawl/openapi/js/graphql）、`probe_*`（sqli/xss/idor/ssrf/upload/jwt/graphql/race/business_logic，全部「只给证据不给结论」，ssrf 必须自带 callback、upload 只传无害标记文件、jwt 只解码不伪造）、`identity_*`（多角色重放）、`captcha`、`cve`、`apk`/`hermes`/`frida_*`。
- **技能**：`skills/` 下约 80 个 Markdown playbook，按 analysis/cloud/coordination/protocols/reconnaissance/scan_modes/technologies/tooling/vulnerabilities 分类，支持 `skills/custom/` 自定义；`search_skills` + `load_skill` 按需加载，正文不进 system prompt。
- **MCP**：无（0 分）。这是刻意的产品选择——它把自己定位成 CLI/console 工具，而不是被别的 agent 调度的能力提供方。

## 记忆与知识

弱项（knowledge=1）。没有向量库/RAG；「记忆」体现在三处：`internal/report/record.go` 的 run 记录、`leads.json`/`coverage.json` 的结构化状态、`events.ndjson` 的可回放时间线；外加 `repstate`（仓库状态自检，`internal/repostate`）这种工程性约束。技能是静态 Markdown，不做检索排序，靠 agent 主动 `search_skills`。

## 证据/流量/报告

- **证据模型**：`report.Finding` 结构体字段极完整——`description`、`impact`、`technical_analysis`、`poc_description`、`poc_script_code`、`evidence`、`assumptions`、`counterevidence`、`confidence` + `confidence_rationale`、`severity_change_conditions`、`cvss`/`cvss_vector`/`cvss_breakdown`，外加 `update_history`（审计每次字段变更、谁改的、为什么、上一版 severity/CVSS/confidence）。这种「反证 + 置信度理由 + 升级条件」的写法在开源工具里很少见。
- **复现闸门**：`validate_finding` 把 method/url/status/length/sha256/expectations/result 写进 finding 的 `validated_by`/`repro_transcript`，且**不**改状态/严重度——确认权仍归 `confirm_finding`/`record_impact`/`record_finding`。
- **流量**：不自建 MITM 存储，走外部 Caido（`internal/caido`、`PARRIER_CAIDO_URL`），Android 侧 `setup_android_proxy` 把设备流量导入 Caido 并安装 CA。
- **输出**：`~/.parrier/runs/<run-name>/` 下 `penetration_test_report.md`、`vulnerabilities/`（每洞一文件）、`vulnerabilities.json/.csv`、`leads.json`、`coverage.json`、`events.ndjson`。

## 沙箱/权限/安全

- **docker-proxy allowlist**：`internal/dockerproxy/policy.go` 对 Docker API 的 create 请求做字段级校验——只允许 Parrier 会用的顶层字段与 HostConfig 字段，非零的未知字段一律拒绝（「未来 Docker 新增字段也不能偷偷溜过」）；镜像白名单、网络名、capAdd 白名单、bind 路径（含 Windows 盘符 `C:/` 特判）逐个校验，容器名必须匹配 `^parrier-[A-Za-z0-9][A-Za-z0-9_.-]{0,126}$`。
- **目标策略**：`internal/policy` 做 target allow/ban、redirect 策略；`PARRIER_TARGET_ALLOW`/`PARRIER_TARGET_BANS` 显式授权；默认不封禁任何目标（README 提醒「Set your scope」）。
- **隐私**：`PARRIER_PRIVACY=mask` 把主机名/邮箱/IP 从模型上下文中隐去（`internal/privacy`）。
- **OPSEC**：`quiet|balanced|loud` 三档 posture 影响请求节奏与并发。
- **审批**：`PARRIER_APPROVAL_POLICY={"mode":"supervised"}`，auto/supervised/manual 三档；破坏性命令始终拒绝，风险命令可等人工批准。

## UI/API/部署

- **Console**：Ink/Bubble Tea 风格 TUI，`/model`（13 个 provider 预设、实时模型列表、按角色选模型、预算上限）、`/depth`、`/posture`、`/coverage`、`/proxy`、`/findings`、`/report`、`/extend`。
- **CLI**：`parrier -t https://shop.lab.local --scan-mode standard --max-budget 5`、`parrier -t android://com.example.app`、`parrier apk`、`parrier devices`、`parrier android setup`、`parrier --resume <run-name>`。
- **部署**：Docker Compose v2；安装器 `curl -fsSL https://parrier.udp.re/install | sh`（Windows PowerShell 版），只往 `~/.parrier` 放 launcher；镜像多架构（linux/amd64 + arm64，原生 runner 构建，因为 Rosetta 跑不了 Frida、QEMU 会崩 Go 二进制）。
- **API**：无公开 REST/GraphQL；console 与引擎通过本地事件/控制器通信，适合单机使用。

## 重要分支

单主线（`main`）+ 版本 tag，无长期实验分支。值得记录的「分支」是**产品取舍**：

| 取舍 | 决策 | 依据 |
| --- | --- | --- |
| 执行后端 | 只保留 Docker，删除 host backend | `docs/CONTAINER.md`，安全边界优先 |
| 自定义 Frida JS | 必须先做离线 frodo 查询（`frida_search`/`frida_get_script`/`frida_api_doc`），首查前拒绝、脚本抛错后拒绝 | STATE.md 2026-12-05，UnCrackable3 运行证明「提示词劝说无效」 |
| `adb backup` | `exec_command` 直接拒绝 | 设备端确认弹窗会卡死后续 UI 步骤 |
| 报告导出 | SysReptor 导出未开始 | STATE.md「Next」 |

## ARTEX 映射表

| ARTEX 模块 | Parrier 对应 | 差距 | 建议 |
| --- | --- | --- | --- |
| `agent/planner.go` + `agent/worker.go` | Lead + recon/exploit/validate workers | Parrier 把「验证」独立成 worker 角色，并有 lead 工具分区 | 给 ARTEX worker 增加 validate 角色与 `validate_finding` 工具 |
| `agent/finding_workflow.go`（ARTEX 已有） | `lifecycle.go` + `chain.go` | Parrier 的「lead vs finding」二分与 `finish_scan` 闸门更硬 | 引入 `open_lead` 阻塞结束、`record_impact(proven)` 才能声称链 |
| `report/` | `internal/report`（md/json/csv + 每洞一文件 + update_history） | Parrier 的审计轨迹字段更全 | 给 ARTEX finding 增加 `assumptions`/`counterevidence`/`severity_change_conditions`/`update_history` |
| 无 | `internal/proxy`（不透明 ID 代理池） | Parrier 独有 | 若 ARTEX 需要绕 WAF/封禁，这是最干净的实现 |
| 无 | `internal/frida` + `internal/android` | Parrier 独有 | 移动端评测可直接复用 frida 驱动（driver.py 单 JSON 边界） |
| `guard/` | `internal/policy` + `dockerproxy` | Parrier 把策略下沉到容器创建 API 层 | ARTEX 可在容器/命令执行层加同级别白名单 |
| 无 | Caido 集成 | Parrier 不自建 MITM，复用 Caido | ARTEX 已有 traffic，不必换 |

## 采用建议

1. **抄「proof-first 三件套」**：`validate_finding`（一次确定性请求 + 显式预期）、`record_impact(status=proven|not_exploitable)`、`finish_scan` 拒绝未证实 medium+。这三条能直接把 ARTEX 的误报率压下去。
2. **抄 finding 的「反证字段」**：`counterevidence` + `confidence_rationale` + `severity_change_conditions` + `update_history`。成本极低（几个字段 + 一次审计写入），但对交付可信度提升很大。
3. **抄代理池的「不透明 ID」设计**：agent 永远拿不到代理 URL/凭据，只拿 ID，由工具层解析。这是防止模型把凭据写进报告/日志的简单有效手段。
4. **抄 docker-proxy 的「未知字段即拒绝」**：比「黑名单禁止 privileged」更安全，能挡住未来 Docker API 新增的逃逸面。
5. **移动端可整段复用**：`internal/frida/driver.py` 的设计（一次子进程 = 一个有界会话，边界只过一个 JSON）非常适合嵌入 ARTEX 的 Go 引擎。

## 证据索引

1. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:README.md#L27-L37` — proof-first、Web/API/host、Android、代理池、报告五件事。
2. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:README.md#L111-L129` — Lead→recon/exploit/validate/reviewer 的执行图与约 80 个 playbook。
3. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:README.md#L133-L161` — Android 工具表（frida_script 可组合动作、8s/120s 窗口）与代理池退役/复测规则。
4. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/agent/validate.go#L46-L57` — `validate_finding` 的语义：lead-only、单次确定性请求、裸 200 不是 proof、不改状态/严重度。
5. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/agent/prompt.go#L39-L42` — medium+ 必须 validate、未证实 impact 阻止 finish_scan、chain 不得无证据声称。
6. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/agent/chain.go#L289-L298` — 链的 required_tests：identity replay + terminal finding 的 impact proof。
7. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/report/vulnerabilities.go#L20-L60` — Finding 结构（assumptions/counterevidence/confidence/CVSS/update_history）。
8. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/proxy/pool.go#L1-L38` — 代理池：URL 不出包、maxFailures=3、10 分钟冷却、ipinfo 健康检查。
9. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/frida/frida.go#L1-L41` — Frida 驱动边界（一次子进程一个有界会话、单 JSON）、frida-server 17.10.1 sha256 校验。
10. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:internal/dockerproxy/policy.go#L17-L50` — Docker API 字段级 allowlist 与容器名/镜像/网络/能力校验。
11. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:README.md#L165-L177` — 运行产物目录结构（report/vulnerabilities/leads/coverage/events）。
12. `ichioda/parrier@2f6edecca63726231fe0f463d87cc023b81c8ae0:docs/STATE.md#L1-L25` — 版本 0.1.6、alpha 状态、Frida 自定义脚本的前置查询决策。
