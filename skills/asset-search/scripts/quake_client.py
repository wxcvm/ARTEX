cat > runs/quake_client.py <<'PY'
#!/usr/bin/env python3
"""Quake 采集（限速安全）：单线程 + 最小间隔 + 缓存 + 可选代理。

用法:
  python3 runs/quake_client.py 'domain:"example.com"' --pages 2
  CN_PROXY=http://127.0.0.1:7890 python3 runs/quake_client.py 'org:"示例科技有限公司"'
输出:
  runs/quake-<slug>.jsonl   每行一个资产 {ip,port,host,title,service,transport}
"""
import argparse, hashlib, json, os, subprocess, sys, time, urllib.error, urllib.request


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

KEY = os.environ["QUAKE_KEY"]
PROXY = os.environ.get("CN_PROXY", "")        # 可选：http(s):// 或 socks5(h)://
API = "https://quake.360.cn/api/v3/search/quake_service"
INTERVAL = 2.0
HARD_BUDGET = 20
INCLUDE = ["ip", "port", "transport", "service.name", "service.host", "service.http.title", "service.http.server"]


def fetch(query, start, size, timeout=30):
    body = json.dumps({"query": query, "start": start, "size": size, "include": INCLUDE, "latest": True}).encode()
    if PROXY.startswith(("socks5://", "socks5h://")):
        # urllib 不支持 socks：交给 curl（mac/Linux/Win10+ 自带）
        r = subprocess.run(
            ["curl", "-sS", "--proxy", PROXY, "--max-time", str(timeout),
             "-H", f"X-QuakeToken: {KEY}", "-H", "Content-Type: application/json",
             "-d", body.decode(), API],
            capture_output=True, text=True)
        if r.returncode != 0:
            return None, {"code": -1, "message": r.stderr.strip()[:200]}
        return 200, json.loads(r.stdout)
    req = urllib.request.Request(API, data=body, method="POST", headers={
        "X-QuakeToken": KEY, "Content-Type": "application/json", "User-Agent": "redteam-recon/1.0",
    })
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({"http": PROXY, "https": PROXY}) if PROXY else urllib.request.ProxyHandler({}))
    try:
        with opener.open(req, timeout=timeout) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read().decode("utf-8", "ignore"))
        except Exception:
            return e.code, {"code": -1, "message": "http error"}
    except Exception as e:
        return None, {"code": -1, "message": str(e)[:200]}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("query")
    ap.add_argument("--pages", type=int, default=2)
    ap.add_argument("--size", type=int, default=100)
    ap.add_argument("--out", default=None)
    args = ap.parse_args()

    slug = hashlib.md5(args.query.encode()).hexdigest()[:8]
    out = args.out or f"runs/quake-{slug}.jsonl"
    os.makedirs(os.path.dirname(out) or ".", exist_ok=True)
    if os.path.exists(out) and os.path.getsize(out) > 0:
        print(f"[cache] {out} 已存在，如需重拉请先删除", file=sys.stderr)
        return 0

    if PROXY:
        print(f"[proxy] 走 {PROXY.split('://')[0]} 代理访问 Quake", file=sys.stderr)

    seen, rows, made, last_ts = set(), [], 0, 0.0
    for page in range(args.pages):
        wait = INTERVAL - (time.time() - last_ts)
        if wait > 0:
            time.sleep(wait)
        last_ts = time.time()
        made += 1
        if made > HARD_BUDGET:
            print(f"[stop] 达到请求预算 {HARD_BUDGET}", file=sys.stderr)
            break
        status, data = fetch(args.query, page * args.size, args.size)
        if status != 200 or data.get("code") != 0:
            print(f"[stop] http={status} code={data.get('code')} {str(data.get('message', ''))[:120]}", file=sys.stderr)
            break
        arr = data.get("data") or []
        total = ((data.get("meta") or {}).get("pagination") or {}).get("total")
        print(f"[page {page + 1}] {len(arr)} 条，总命中 {total}", file=sys.stderr)
        for item in arr:
            key = (item.get("ip"), item.get("port"))
            if key in seen:
                continue
            seen.add(key)
            svc = item.get("service") or {}
            http = svc.get("http") or {}
            rows.append({
                "ip": item.get("ip", ""), "port": item.get("port", ""),
                "host": svc.get("host", ""), "title": http.get("title", ""),
                "service": svc.get("name", ""), "server": http.get("server", ""),
                "transport": item.get("transport", ""),
            })
        if len(arr) < args.size:
            break

    with open(out, "w", encoding="utf-8") as f:
        for row in rows:
            f.write(json.dumps(row, ensure_ascii=False) + "\n")
    print(f"[done] {len(rows)} 条资产 → {out}（共 {made} 次请求）", file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
PY
