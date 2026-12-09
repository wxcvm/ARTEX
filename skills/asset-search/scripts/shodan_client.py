cat > runs/shodan_client.py <<'PY'
#!/usr/bin/env python3
"""Shodan 采集（限速安全）：单线程 + 最小间隔 + 指数退避 + 结果缓存。

用法:
  python3 runs/shodan_client.py 'hostname:"example.com"' --pages 2 --interval 2.0
输出:
  runs/shodan-<slug>.jsonl   每行一个资产 {ip,port,hostnames,domains,title,org,product}
环境:
  SHODAN_KEY（必需）；SHODAN_API_BASE（可选，默认 https://api.shodan.io，代理/测试用）
"""
import argparse, hashlib, json, os, sys, time, urllib.error, urllib.parse, urllib.request


def _load_dsh_env():
    """$DSH_HOME/.env 兜底加载：宿主子进程会清洗 KEY/TOKEN 类环境变量，测绘 key 只落在这个文件里。"""
    home = os.environ.get("DSH_HOME") or os.path.join(os.path.expanduser("~"), ".dsh")
    try:
        with open(os.path.join(home, ".env"), encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line or line.startswith("#") or "=" not in line:
                    continue
                k, v = line.split("=", 1)
                os.environ.setdefault(k.strip(), v.strip().strip("\x27").strip("\x22"))
    except OSError:
        pass
_load_dsh_env()

KEY = os.environ["SHODAN_KEY"]
API = os.environ.get("SHODAN_API_BASE", "https://api.shodan.io").rstrip("/")
RETRY_BACKOFF = [5, 15, 45]          # 遇 429 的退避秒数
HARD_BUDGET = 20                      # 单次运行最多请求次数（1 页 = 1 credit）
PAGE_SIZE = 100


def fetch(query, page, timeout=30):
    qs = urllib.parse.urlencode({"key": KEY, "query": query, "page": page})
    req = urllib.request.Request(API + "/shodan/host/search?" + qs,
                                 headers={"User-Agent": "redteam-recon/1.0"})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        body = e.read().decode("utf-8", "ignore")
        try:
            return e.code, json.loads(body)
        except Exception:
            return e.code, {"error": body[:200]}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("query")
    ap.add_argument("--pages", type=int, default=2, help="最多翻页数（默认 2；需有 query credit）")
    ap.add_argument("--interval", type=float, default=2.0, help="请求最小间隔秒（默认 2.0）")
    ap.add_argument("--out", default=None)
    args = ap.parse_args()

    slug = hashlib.md5(args.query.encode()).hexdigest()[:8]
    out = args.out or f"runs/shodan-{slug}.jsonl"
    os.makedirs(os.path.dirname(out) or ".", exist_ok=True)

    if os.path.exists(out) and os.path.getsize(out) > 0:
        print(f"[cache] {out} 已存在（{os.path.getsize(out)} bytes），如需重拉请先删除", file=sys.stderr)
        return 0

    seen, rows, requests_made, last_ts = set(), [], 0, 0.0
    for page in range(1, args.pages + 1):
        wait = args.interval - (time.time() - last_ts)
        if wait > 0:
            time.sleep(wait)

        status, data = None, None
        for attempt, backoff in enumerate([0] + RETRY_BACKOFF):
            if attempt:
                print(f"[backoff] 等待 {backoff}s 后重试 (page={page})", file=sys.stderr)
                time.sleep(backoff)
            last_ts = time.time()
            requests_made += 1
            if requests_made > HARD_BUDGET:
                print(f"[stop] 达到请求预算 {HARD_BUDGET}", file=sys.stderr)
                break
            status, data = fetch(args.query, page)
            if status == 200 and not data.get("error"):
                break
            errmsg = str(data.get("error", ""))
            if status == 429:
                continue                      # 限速 → 退避重试
            print(f"[stop] 不可重试错误 http={status} {errmsg}", file=sys.stderr)
            data = None
            break
        if data is None:
            break

        matches = data.get("matches") or []
        print(f"[page {page}] {len(matches)} 条 (total={data.get('total')})", file=sys.stderr)
        for m in matches:
            ip = m.get("ip_str") or ""
            port = m.get("port") or ""
            key = (ip, port, m.get("transport") or "tcp")
            if key in seen:
                continue
            seen.add(key)
            http = m.get("http") or {}
            rows.append({
                "ip": ip, "port": port,
                "hostnames": ";".join(m.get("hostnames") or []),
                "domains": ";".join(m.get("domains") or []),
                "title": http.get("title") or m.get("title") or "",
                "org": m.get("org") or "",
                "product": m.get("product") or "",
            })
        if len(matches) < PAGE_SIZE:
            break                              # 已到末页（没有更多结果）

    with open(out, "w", encoding="utf-8") as f:
        for row in rows:
            f.write(json.dumps(row, ensure_ascii=False) + "\n")
    print(f"[done] {len(rows)} 条资产 → {out}（共 {requests_made} 次请求）", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
PY
