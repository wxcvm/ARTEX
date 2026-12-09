---
name: intranet-scan
description: 内网铺面与打点：gogo（首选，可操控内网自动化引擎）与 fscan（备用，含 MS17-010/SMBGhost 插件）的存活预扫、分档扫描、socks5 走隧道、结果二次输入与未授权复查。进入内网后做批量扫描时用，默认不爆破、不发 POC。
---

> **依赖**：`gogo`（首选）、`fscan`（备用）。未安装时执行 `ARTEX 侧工具安装（见 skills/redteam-setup） gogo fscan`。

# 内网扫描（gogo 首选 / fscan 备用）

## 何时使用

- 进入内网（跳板机 / WebShell / socks5 隧道）后做内网铺面与打点。
- 要覆盖大网段、最小发包、可复现留证。
- 需要 fscan 特有插件能力（MS17-010 / SMBGhost 检测、本地插件生态）。

## 前置条件

- **门禁**：先按 `host-enum` 完成「本机清单 + 存活清单」，清点没做完不派扫描器。
- 可达性：`tunnels` 已建好（socks5 或端口映射）。
- 二进制：`gogo`、`fscan`（`ARTEX 侧工具安装（见 skills/redteam-setup） gogo fscan`，用前 `source scripts/artex-path.sh`）；也可从 VPS 载荷目录 `http://VPS_HOST:9100/` 拉取到跳板机。
- 排除清单：办公网、打印机、工控/OT、云元数据 `169.254.169.254`。

## 步骤

1. **定位**：`ip a; ip route`（Windows：`ipconfig /all & route print`），列出可达网段；授权清单外的段不碰。
2. **存活预扫**（先圈活人，别对整段盲扫）：
   ```bash
   gogo -i 10.0.0.0/16 --ping --af
   ./fscan -h 10.0.0.0/24 -m icmp -o alive.txt -nocolor
   ```
3. **分档扫描**（网段越大越要用启发式）：
   | 场景 | gogo | fscan |
   |---|---|---|
   | 单个 C 段（≥ /24） | `gogo -i 10.0.0.0/24 -p top2,win,db --af` | `./fscan -h 10.0.0.0/24 -np -nobr -nopoc -t 100 -time 3 -o assets.txt` |
   | 大网段（< /24） | `gogo -i 10.0.0.0/16 -m s -p top2,win,db --af` | 同上，加 `-nsp` |
   | 超大网段（< /16） | `gogo -i 10.0.0.0/8 -m ss --ping -p top2,win,db --af` | 先 `-m icmp` 圈活再分段 |
   | 走隧道 | `gogo -i 10.0.0.0/24 -p top2,win,db --proxy socks5://127.0.0.1:1080 --af` | 配合 proxychains `-sT` |
4. **Web 优先**：把扫出的 web 端口交给 `recon-active` 做指纹与目录爆破。
5. **fscan 特有插件**（仍不开爆破）：
   ```bash
   ./fscan -h 10.0.0.0/24 -m ms17010,smb -nobr -nopoc
   ./fscan -h 10.0.0.0/24 -p 6379,27017,9200,11211,2181 -nobr -nopoc   # 未授权复查
   ```
6. **结果二次输入**：
   ```bash
   gogo -F result.dat                              # 格式化排序
   gogo -F result.dat -o json -f result.json       # 导出聚合 JSON
   gogo -j result.dat -p mysql --af                # 拿上次结果当输入，只补打 mysql
   ```
7. **落库**：每个存活主机/端口/服务用 `record_fact` 记（`provenance=active`、`tool=实际工具名`、命令原文）。

## 判定标准

- **成功**：产出存活主机清单 + 开放端口 + 服务指纹，且能按结果做二次输入。
- **失败**：零存活 → 先确认路由与隧道是否真的通（`curl --socks5-hostname` 测一个已知内网目标），再重扫。
- **该降速**：出现大量超时/丢包，或管理员可能在看着 → `-t` 降到 100、`-time 3`、`-rate` 限速、`-maxpkts` 限量。
- **该放弃**：同一网段两轮扫描无新增且无存活 → 该段无资产，换段。

## 常见坑

- **跳过门禁**：没有存活清单就对大网段开全端口，又慢又漏还拉满暴露面。
- **默认并发打老设备**：fscan 默认 `-t 600` 对工控/老设备很危险，内网基线用 `-t 100 -time 3`。
- **开爆破/开 POC**：第一轮固定 `-nobr -nopoc` 只做资产面；弱口令只在明确授权后对已圈定少量目标定向做，同一账号连续失败 5 次就停（打锁等于毁掉入口）。
- **隧道当高速链路**：socks5 是瓶颈，并发别按默认 4000 开。
- **用公共 DNSLog**：`-dns -domain` 用自己的域名，别用公共 DNSLog 传敏感数据。
- **不落库**：扫完不写状态，后面一定重复扫。
