---
name: asset-search
description: 用测绘平台 API 批量铺开互联网资产面：FOFA / 奇安信 Hunter / 360 Quake / Shodan 四家的限速客户端、凭据、配额纪律与查询语法。信息收集阶段拿到单位名/域名/证书要铺资产面时用。
---

> **依赖**：无外部 CLI，只需要测绘平台 API Key（FOFA / Hunter / Quake / Shodan）。无需 `ARTEX 侧工具安装（见 skills/redteam-setup）`；四家的限速客户端随部署自带。

# 测绘平台资产搜索（FOFA / Hunter / Quake / Shodan）

## 何时使用

- 信息收集阶段拿到单位名、域名、证书、C 段，要铺开互联网资产面。
- 需要按 favicon 哈希、body 特征、证书、标题反查同源资产。
- 一家平台查不到（配额耗尽/覆盖不足）要换另一家互备。

## 前置条件

- 至少配一家平台的 key（环境变量或 `$DSH_HOME/.env`）：`FOFA_KEY` / `HUNTER_KEY` / `QUAKE_KEY` / `SHODAN_KEY`。
- `python3` + `curl`；客户端脚本在 `scripts/`（`${SKILL_DIR}/scripts/`），**不要手写 curl 循环**。
- Hunter 接口只允许中国大陆 IP 访问：境外机器需 `CN_PROXY`（见 `cn-proxy-pool`）。

## 步骤

1. **选平台**（按覆盖维度选，不要只查一家）：
   | 平台 | 强项 | 脚本 |
   |---|---|---|
   | FOFA | 国内资产、favicon/body 指纹、`org=` 单位维度 | `scripts/fofa_client.py` |
   | Hunter | 备案/ICP 维度、国内 Web 资产 | `scripts/hunter_client.py` |
   | Quake | 服务/组件维度、与 FOFA 互备 | `scripts/quake_client.py` |
   | Shodan | 境外资产、证书、`vuln:` 维度 | `scripts/shodan_client.py` |
2. **收窄语句再跑**：先用 `domain=` / `cert=` / `org=` / `net=` 限定，再叠 `title=` / `body=` / `icon_hash=`；宽语句（单独 `body=`）返回几十万条，烧配额且不可用。
3. **跑客户端**（单线程、默认 1–2 页）：
   ```bash
   python3 ${SKILL_DIR}/scripts/fofa_client.py   'domain="example.com"' --pages 2 --size 100 --interval 2.0
   python3 ${SKILL_DIR}/scripts/hunter_client.py 'domain="example.com"' --pages 2 --interval 2.0
   python3 ${SKILL_DIR}/scripts/quake_client.py  'domain:"example.com"' --pages 2 --interval 2.0
   python3 ${SKILL_DIR}/scripts/shodan_client.py 'hostname:"example.com"' --pages 2 --interval 1.0
   ```
4. **落盘缓存**：结果写 `runs/<platform>-*.jsonl`；同一查询先看缓存，不重复拉。
5. **落库**：逐条 `record_fact`（`provenance=passive`、`tool=<平台名>`、host/port/title/product），域名写进 names。
6. **扩线**：把命中资产的指纹（favicon mmh3 / body 特征 / 证书）回灌到第 3 步做反查，直到一轮无新增（流程见 `recon-passive`）。

## 判定标准

- **成功**：`runs/<platform>-*.jsonl` 有记录且含 `host`/`ip`/`port`，落库后资产库新增 > 0。
- **失败**：返回 `{"error":true,"errmsg":"[-700] 账号无效"}`（key 错）或 `rest_quota==0`（配额耗尽）→ 换平台，不要重试。
- **限速信号**：FOFA `[45012] 请求速度过快` / HTTP 429 → 退避 ≥60s 再试，或降 `--interval`；连续两次 429 就收手。
- **该换平台**：某平台连续 2 次返回空结果而同语句在另一平台有命中 → 该平台覆盖不足，换家。

## 常见坑

- **并发/高频**：FOFA 个人版并发上限 1 次/秒，超了直接 45012；Hunter/Quake 按积分计费，间隔 ≥2s。
- **代理当配额绕过**：换出口 IP 只改网络路径，不会多给配额；`rest_quota==0` 照样收手。
- **中文检索词**：`title`/`body`/`cert` 落库都是英文形态，中文词检索不到；只有 `org=` / `icp.name=` 用中文。
- **key 写进仓库**：一律走环境变量或 `.env`，脚本只读环境变量。
- **Shodan 免费账号**：不发 query credit，`/shodan/host/search` 会报无权限，别在免费号上死磕。
- **全量翻页**：默认 1–2 页足够拿到入口，翻到底既慢又烧配额。
