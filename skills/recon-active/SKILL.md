---
name: recon-active
description: 主动探测三件套：端口与服务扫描（nmap）、Web 指纹识别（框架/中间件/CMS/版本）、nuclei 模板化漏洞检测、目录与敏感文件爆破（ffuf）。已确认存活、要找入口或验证 Nday 时用。
---

> **依赖**：`nmap`、`nuclei`、`ffuf`。`nmap` 为系统包；`nuclei`/`ffuf` 执行 `ARTEX 侧工具安装（见 skills/redteam-setup） nuclei ffuf`。

# 主动探测：端口 / 指纹 / 模板扫描 / 目录爆破

## 何时使用

- 已有存活主机或域名，要确认开放端口与服务版本。
- 已发现 HTTP 服务，要识别框架/中间件/CMS/组件与版本。
- 拿到存活资产清单，要做 Nday/1day 批量检测。
- 指纹无直接线索，要找后台入口、备份、配置、源码、上传点等隐藏路径。

## 前置条件

- 目标在授权清单内；扫描前先有存活清单（内网落地后先跑 `host-enum` 的门禁）。
- 本机工具：`nmap`（**系统包，本环境未装**）、`nuclei`（模板走知识库 14,057 条，用 `arsenal_run`；手工跑先 `source scripts/artex-path.sh`）、`ffuf`、`httpx`（ProjectDiscovery 版；`pip install httpx` 会装成同名 Python CLI，先 `source scripts/artex-path.sh` 再 `command -v httpx` 确认）。
- 需要组件漏洞背景时先 `kb_search` / `kb_cve` 查本地知识库，不要凭记忆写 CVE。

## 步骤

1. **端口与服务**（限速起步，别对整段开激进档）：
   ```bash
   nmap -sn 203.0.113.0/24 -oX runs/nmap-alive.xml                      # 存活
   nmap -sS -p- --min-rate 300 -T4 203.0.113.10 -oX runs/nmap-full.xml  # 全端口
   nmap -sV -sC -p 22,80,443,3306,6379,8080 203.0.113.10 -oX runs/nmap-svc.xml
   ```
   排除办公网、打印机、工控/OT、云元数据 `169.254.169.254`。
2. **Web 指纹**：
   ```bash
   source scripts/artex-path.sh   # 下面三条命令的裸名依赖这一步
   curl -sI https://target.example.com | grep -Ei 'server|x-powered-by|set-cookie'
   httpx -l runs/alive-urls.txt -tech-detect -title -status-code -web-server -silent -json -o runs/fingerprint.jsonl
   nuclei -u https://target.example.com -tags tech -rl 20
   ```
   版本拿不到就记"组件已知、版本未知"；favicon 哈希与证书特征一并纳入判断。
3. **模板化检测**（先查知识库再打，禁止重复劳动）：
   ```bash
   kb_search "CVE-2021-44228"                       # 先查本地知识库有没有现成 POC/模板
   nuclei -u http://target:8080 -t http/cves/2021/CVE-2021-44228.yaml
   nuclei -l runs/alive-urls.txt -tags seeyon,weaver,panel,exposure -severity critical,high -rl 20 -jsonl -o runs/nuclei-$(date +%m%d).jsonl
   nuclei -l runs/alive-urls.txt -tags cve -tl      # 只列会跑的模板，不发包
   ```
   **默认禁止无筛选全模板扫**（不带 `-t`/`-tags` 就是全库对每个 URL 轰一遍）；全库 severity 扫只在明确下令时对小目标用。
4. **目录与敏感文件爆破**（实战里大部分入口是扫出来的）：
   ```bash
   WL=/path/to/wordlists    # 字典自备（本环境不带 0.4.8 的 wordlists 目录）
   ffuf -u https://target/FUZZ -w "$WL/dir-common.txt" \
     -mc 200,204,301,302,307,401,403,500 -fc 404 -t 20 -rate 40 -o runs/ffuf-dir.json -of json
   ffuf -u https://target/FUZZ -w "$WL/dir-common.txt" \
     -e .php,.asp,.aspx,.jsp,.html,.js,.zip,.tar.gz,.bak,.sql,.txt,.xml,.json,.config \
     -mc 200,204,301,302,307,401,403,500 -fc 404 -t 20 -rate 40 -o runs/ffuf-dir-ext.json -of json
   ffuf -u https://target/ -H "Host: FUZZ.example.com" -w "$WL/subdomain.txt" \
     -fs 0 -mc all -t 20 -o runs/ffuf-vhost.json -of json
   ```
   先请求一个随机路径看软 404 的状态码与长度，用它做 `-fs` 降噪；命中目录后再对目录做第二轮。
5. **跟到底**：`/admin`→`credential-attack`；`.git/`/`.env`/`www.zip`→拉下来找连接串与密钥→`code-audit`；`swagger-ui.html`/`/v2/api-docs`→`unauth-exploit`；`actuator`/`druid`→未授权监控台；上传点→`chains-web`。
6. **落库**：每条命中 `record_fact`（host/port/product/version/路径/证据），跑完立刻回写资产状态，不写状态后面一定重复扫。

## 判定标准

- **成功**：拿到 `open` 端口 + 服务版本，或指纹出 `product+version`，或 nuclei 命中 `critical/high`，或 ffuf 命中后台/备份/接口文档。
- **失败**：只有 404/403 且无长度差异、nuclei 零命中且 `-tl` 确认模板跑过 → 该资产无该面，记 `no_surface`。
- **该降速**：出现大量 429/403 或 WAF 拦截页 → `-rl` 降到 5、`-c` 到 1、`-rate` 降到 5–10；换 UA；必要时走 `cn-proxy-pool`。
- **该放弃**：同一目标累计被封 >3 次 → 标 `abandoned` + `blocked=true`，转下一个资产。

## 常见坑

- **无筛选全模板扫**：慢、吵、易被封，且命中一堆 low/info 淹没真实结果；有指纹线索时优先 `-t`/`-tags`。
- **去掉 nuclei 的危险标签忽略**：`dos`/`fuzz`/`bruteforce` 类模板会打死生产系统，`~/.config/nuclei/.nuclei-ignore` 不要动。
- **`httpx` 用错**：Python 库的 httpx CLI 与 ProjectDiscovery 版同名，参数完全不同；先 `source scripts/artex-path.sh` 再用 `command -v httpx` 核对路径。
- **爆破危险路径**：`/logout`、`/reboot`、`/delete*`、`/reset*` 会改状态，字典里遇到也要排除。
- **nmap 走 socks5 用 `-sS`**：SYN 半连接过不了代理，必须 `-sT` + proxychains。
- **只记信息泄露当成果**：版本暴露、CORS/CSRF、SSL 与响应头类问题最多记一行排除结论，不深挖。
