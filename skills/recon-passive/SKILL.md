---
name: recon-passive
description: 被动信息收集与同源扩线：不碰目标主机，只用 crt.sh/DNS/whois/测绘平台铺资产面，再用 favicon 哈希、证书、body 特征反查同源基础设施、穿透 CDN 找真实 IP、旁站反查。只有域名或单位名时从这里起步。
---

> **依赖**：`subfinder`、`dnsx`（清单内，`ARTEX 侧工具安装（见 skills/redteam-setup） subfinder dnsx`）+ 系统 `curl`/`dig`。

# 被动信息收集与同源扩线

## 何时使用

- 只拿到域名/单位名，还没主动发包。
- 按单位名查不到更多关联资产，需要从单个站点种子扩出同一主体的全部基础设施。
- 站点在 CDN 后面，需要找真实 IP。
- 已收集到多条域名/IP/C 段/证书线索，要做阶段性收口与关联。

## 前置条件

- 目标标识（域名 / 单位名 / 证书 / IP 段）在手。
- `curl`、`dig`、`openssl`、`python3`；测绘平台 key 见 `asset-search`。
- 反查脚本：`${SKILL_DIR}/scripts/favicon_hash.py`（零依赖，纯 Python 实现 mmh3）。

## 步骤

1. **铺被动面**（不向目标发包）：
   ```bash
   curl -s "https://crt.sh/?q=%25.example.com&output=json" | jq -r '.[].name_value' | sort -u   # 证书透明
   dig +short example.com A; dig +short example.com MX; dig +short example.com TXT; dig +short example.com NS
   whois example.com | grep -Ei 'registrant|netname|origin|country'
   ```
2. **提指纹**（种子站点，用于反查）：
   ```bash
   python3 ${SKILL_DIR}/scripts/favicon_hash.py https://example.com        # → FOFA icon_hash / Shodan http.favicon.hash
   curl -s https://example.com | grep -oE '<title>[^<]*' | head -1        # title
   echo | openssl s_client -connect example.com:443 2>/dev/null | openssl x509 -noout -subject -issuer -fingerprint -sha256
   ```
   body 特征优先取跨站复用的强特征：版权行、统计代码 ID（51la/百度统计/GA 站点 ID）、内嵌的客服/支付/推送 SDK 域名。
3. **反查同源**：同一组指纹在**每个已配置的平台都跑一遍**（覆盖面不同，不许查一家就收工），语法见 `asset-search`：
   | 指纹 | FOFA | Quake | Shodan |
   |---|---|---|---|
   | favicon mmh3 | `icon_hash="<h>"` | `favicon:"<h>"` | `http.favicon.hash:<h>` |
   | body 特征 | `body="<pattern>"` | `body:"<pattern>"` | `http.html:"<pattern>"` |
   | 标题 | `title="<t>"` | `title:"<t>"` | `http.title:"<t>"` |
   | 证书 | `cert="<c>"` | `cert:"<c>"` | `ssl:"<c>"` |
4. **穿透 CDN 找真实 IP**（站点在 CDN 后时）：
   - 历史 DNS：`https://securitytrails.com/domain/<域名>/history/a`、`https://viewdns.info/iphistory/?domain=<域名>`
   - 裸域/子域差异：www 上了 CDN 而裸域或 mail/dev/test 常没上，逐个 `dig +short`
   - SPF/MX/TXT 常直接带 origin：`dig +short <域名> TXT`、`dig +short <域名> MX`
   - 全球解析比对：`dig +short <域名> @8.8.8.8` 与 `@223.5.5.5` 不一致即 CDN，少数派可能是真实 IP
   - **验证候选真实 IP（三选二才算数）**：`curl -sk --resolve <域名>:443:<候选IP> https://<域名>/` 出同页；证书一致；favicon 哈希一致
5. **旁站与同 NS 反查**：真实 IP 上的全部站点（`ip="<IP>"` / `net:"<IP>/32"`、`https://rapiddns.io/sameip/<IP>`、`https://viewdns.info/reverseip/?host=<IP>`）；同 NS 域名簇（`https://viewdns.info/reversens/?ns=<NS>`）。
6. **迭代收口**：新发现的每个域名回第 2 步再提指纹再反查，**直到一轮没有新增为止**；每轮用 `record_fact` 记新增数。
7. **关联成图**：域名→IP 记 `resolves`、C 段→资产记 `contains`、资产→端口记 `exposes`、证书 SAN 共享记 `shares_cert`；同 C 段内比对 title/页脚版权/备案号/favicon 哈希，命中特征但未被公开解析的 IP 就是隐藏资产。

## 判定标准

- **成功**：新增资产 > 0 且至少一条能进入下一步（有域名可探活、有真实 IP 可直连、有证书可反查）。
- **失败**：一轮迭代后新增为 0，且所有指纹反查都无命中 → 该种子已榨干，换种子或转主动探测。
- **该收窄**：指纹命中几十万条 → 换更长的 body 特征串或叠加 title/域名限定，不要用宽特征圈进无关第三方。
- **该放弃**：CDN 穿透三选二验证全部失败 → 记"源站不可得"，转打 CDN 边缘或换资产。

## 常见坑

- **主动探测混进被动阶段**：本阶段不向目标主机发包，探活/端口扫描是 `recon-active` 的活。
- **只查一家平台**：FOFA/Hunter/Quake/Shodan 覆盖不同，同一指纹要逐家跑。
- **中文检索词**：`title`/`body`/`cert` 落库是英文形态，中文词检索不到；只有 `org=` / `icp.name=` 用中文。
- **把 CDN 边缘 IP 当源站**：必须三选二验证（同页/证书/favicon），否则直连打的是 CDN。
- **重复劳动**：已查过的指纹记进 `runs/pivot-seen.txt`，同一查询先看缓存。
- **宽泛指纹**：`body="login"` 这类会圈进几十万无关站点，必须叠加域名/IP 限定。
