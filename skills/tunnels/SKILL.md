---
name: tunnels
description: 打进入口后建内网通道：suo5（WebShell 走 HTTP，不需目标出网）/ chisel（目标能出网，HTTP-WebSocket 多路复用）/ frp（长期稳定 + 端口映射给用户）的选型、建法、实测与保活；含可达性排障决策链。拿到 WebShell/RCE 要进内网时先读本技能。
---

> **依赖**：`chisel`、`suo5`、`frps`/`frpc`。未安装时执行 `ARTEX 侧工具安装（见 skills/redteam-setup） chisel suo5 frps frpc`。

# 隧道与内网可达性

## 何时使用

- 已拿到 WebShell / RCE / C2 agent，需要进内网扫描与横向。
- 需要给用户一个可直接粘贴的浏览器入口（`socks5://…` 或映射端口）。
- 隧道建不起来、回连失败、链路不稳、多层 pivot 路由混乱。
- 只有单向 WebShell、目标不能出网、只有 DNS 出网等极限场景。

## 前置条件

- 一个可用的入口：WebShell（HTTP 通道）或命令执行（RCE）。
- 目标侧可写目录（`/tmp`、`C:\Windows\Temp`）用于落地隧道二进制。
- 走 chisel/frp 时需要一个自有公网 VPS（`VPS_HOST`、SSH 私钥或口令、安全组已放行端口）。
- 隧道二进制：`suo5` / `chisel` / `frps`+`frpc`，用 `ARTEX 侧工具安装（见 skills/redteam-setup） suo5 chisel frps frpc` 装齐（落盘在部署根下的工具目录；用前 `source scripts/artex-path.sh`）；也可从 VPS 载荷目录 `http://VPS_HOST:9100/` 拉取。

## 步骤

1. **选型**（按"手上有什么入口"选，不要凭偏好）：
   | 手上有什么 | 首选 | 理由 |
   |---|---|---|
   | WebShell（HTTP 通道） | **suo5** | 走 WebShell 的 HTTP 流量，**不需要目标出网**，最不易被出网策略拦 |
   | 只有 RCE，目标能出网 | **chisel** | HTTP/WebSocket 单端口，穿透出网限制最省事 |
   | 需要长期稳定 + 把内网端口/浏览器入口给用户 | **frp** | frps 在我方 VPS、目标跑 frpc，端口映射最稳 |
   | 已有 C2 agent | C2 自带 socks5 | 仅临时应急，不扛大流量、不做持久作业 |
2. **建隧道**：按 refs/suo5.md、refs/chisel.md、refs/frp.md 对应篇执行；服务端一律跑在 `tmux`/`nohup` 里。
3. **实测连通**（不做这步等于没建）：`curl --socks5-hostname 127.0.0.1:<port> http://<内网IP>/` 或 `proxychains4 -f runs/proxychains-<port>.conf curl -s http://<内网IP>/`，必须拿到内网目标的真实响应。
4. **登记**：用 `record_fact` 记隧道（kind、listen、entry、reach 可达网段、entry_kind、完整命令），`entry_kind` 必须说清目标侧那一端：`target-http`（经目标 WebShell）/ `target-outbound`（目标主动出网）/ `target-agent`（目标上有植入物）。只在自己 VPS 上开代理填 `self-only`，不算突破。
5. **保活与备线**：至少准备两条隧道；掉线先看进程与端口，再重建，不要留"看起来在跑其实不通"的隧道给后续步骤踩空。
6. **排障**：建不起来或链路不稳时按 refs/pivot.md 的「无法回连」「链路被阻断」「单向 webshell 建可达」「多层 pivot」逐条对照。

## 判定标准

- **成功**：经隧道能访问到至少一个内网目标的真实响应（HTTP 200/服务 banner/数据库握手），且该目标不在入口机本机。
- **失败**：只有本地监听端口在 listen，`curl` 拿不到内网响应 → 隧道未成立，不要登记为 active。
- **该换隧道**：同一隧道重建 2 次仍不通 → 换另一条（suo5 ↔ chisel ↔ frp），不要在同一协议上反复调参。
- **该放弃**：目标完全无出网、WebShell 也无法承载长连接、且无可用端口映射面 → 记"该入口无隧道价值"，转其它入口。

## 常见坑

- **代理只覆盖 TCP**：命令只在单条命令上临时用代理（`proxychains4 -f runs/…`），绝不改系统代理配置；Kerberos 的 UDP 与反连场景 socks5 盖不住，要走端口映射型隧道（frp）。
- **nmap 走 socks5 必须 `-sT`**：SYN 半连接过不了代理，`-sS` 会全部超时。
- **服务端不加认证**：公网 VPS 的 chisel/frp 端口会被全网扫，必须加 `--auth` / `auth.token`，用完 `pkill`。
- **端口选 80/443**：常被 VPS 上其它服务占用，用 9443/8443/7000 等高位端口并放行安全组。
- **非交互会话卡在提示符**：数据库/SSH 客户端把口令写进参数（`--password='…'`），不要等交互提示。
- **把"隧道通了"当"内网打通"**：必须实测访问到内网目标并记录可达网段，否则不算边界突破。
