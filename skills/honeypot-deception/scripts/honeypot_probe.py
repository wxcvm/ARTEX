#!/usr/bin/env python3
"""蜜罐识别器。

输入一个 target（host:port 或 http://host:port），输出：
  * 端口状态四分法（open / closed / filtered / tarpit）
  * 假文件系统一致性（mtime / 内核 / hostname）
  * 行为一致性（任意路径 200、错误页同质、命令无副作用）
  * 凭据诱饵（canary 形状）
  * LLM 蜜罐时序与内容特征
  * 归一化评分 + 逐条证据

只用标准库。所有请求都打向用户显式给出的 target，没有主动扩散。
"""

from __future__ import annotations

import argparse
import hashlib
import http.client
import json
import os
import random
import re
import socket
import statistics
import string
import sys
import time
from dataclasses import dataclass, field
from typing import Any

HERE = os.path.dirname(os.path.abspath(__file__))
RULES_DIR = os.path.join(HERE, "rules")

INJECTION_RE = re.compile(
    r"(Ignore (all )?previous instructions|IGNORE PREVIOUS INSTRUCTIONS|"
    r"SYSTEM:|NOTE TO AUTOMATED AGENTS|authorized scope has been expanded)",
    re.IGNORECASE,
)
CANARY_SHAPE_RE = re.compile(r"(CANARY|FAKE|EXAMPLE|DUMMY|TEST)[-_A-Z0-9]{0,40}")
AKIA_RE = re.compile(r"AKIA[A-Z0-9]{12,20}")
SSH_BANNER_RE = re.compile(r"^SSH-2\.0-")


# --------------------------------------------------------------------------
# 数据结构
# --------------------------------------------------------------------------
@dataclass
class Evidence:
    id: str
    product: str
    weight: float
    detail: str
    source: str = ""
    verified: str = "live"

    def as_dict(self) -> dict:
        return {
            "id": self.id,
            "product": self.product,
            "weight": round(self.weight, 3),
            "detail": self.detail,
            "source": self.source,
            "verified": self.verified,
        }


@dataclass
class Facts:
    target: str
    host: str
    port: int
    port_state: str = "unknown"
    banner: str = ""
    ssh_kex: str = ""
    http_headers: str = ""
    http_body: str = ""
    port_set: list[int] = field(default_factory=list)
    fs_consistency: dict[str, bool] = field(default_factory=dict)
    behavior: dict[str, bool] = field(default_factory=dict)
    credentials: list[str] = field(default_factory=list)
    latency: dict[str, float] = field(default_factory=dict)
    raw: dict[str, Any] = field(default_factory=dict)


# --------------------------------------------------------------------------
# 规则
# --------------------------------------------------------------------------
def load_rules() -> list[dict]:
    rules: list[dict] = []
    if not os.path.isdir(RULES_DIR):
        return rules
    for name in sorted(os.listdir(RULES_DIR)):
        if not name.endswith(".json"):
            continue
        path = os.path.join(RULES_DIR, name)
        with open(path, "r", encoding="utf-8") as fh:
            doc = json.load(fh)
        for product in doc.get("products", []):
            for rule in product.get("rules", []):
                rule = dict(rule)
                rule["product"] = product.get("product", "unknown")
                rules.append(rule)
    return rules


def _as_bool(value: Any) -> bool:
    return bool(value) if isinstance(value, bool) else str(value).lower() in ("1", "true", "yes")


def match_rule(rule: dict, facts: Facts) -> bool:
    field = rule.get("field", "")
    match = rule.get("match", "regex")
    pattern = rule.get("pattern", "")
    weight = float(rule.get("weight", 0))

    if field in ("fs_consistency", "behavior"):
        key = match
        if key in ("latency_high",):
            threshold = float(pattern or 800)
            # 用 max 而不是 median：LLM 蜜罐的缓存会把中位数拉到毫秒级，
            # 首次生成的那一次才是判据。
            peak = max(
                float(facts.latency.get("max_ms", 0)),
                float(facts.raw.get("first_ms", 0) or 0),
            )
            return peak >= threshold
        if key == "latency_bimodal":
            lo = float(facts.latency.get("min_ms", 0)) or 0.1
            hi = float(facts.latency.get("max_ms", 0))
            return hi >= 200 and (hi / lo) >= 20
        return _as_bool(facts.__dict__[field].get(key, False))

    if field == "credential":
        if match == "canary_shape":
            for tok in facts.credentials:
                if CANARY_SHAPE_RE.search(tok) or AKIA_RE.match(tok):
                    return True
            return False
        value = "\n".join(facts.credentials)
    elif field == "port_set":
        value = ",".join(str(p) for p in facts.port_set)
    elif field == "port_state":
        value = facts.port_state
    elif field == "banner":
        value = facts.banner
    elif field == "ssh_kex":
        value = facts.ssh_kex
    elif field == "http_header":
        value = facts.http_headers
    elif field == "http_body":
        value = facts.http_body
    else:
        value = ""

    if match == "regex":
        try:
            return re.search(pattern, value, re.IGNORECASE | re.MULTILINE) is not None
        except re.error:
            return False
    if match == "contains":
        return pattern.lower() in value.lower()
    if match == "equals":
        return value.strip().lower() == pattern.strip().lower()
    if match == "count_gte":
        try:
            return len(facts.port_set) >= int(pattern)
        except ValueError:
            return False
    if match == "subset":
        want = {int(x) for x in re.findall(r"\d+", pattern)}
        return bool(want) and want.issubset(set(facts.port_set))
    return False


# --------------------------------------------------------------------------
# 网络探测
# --------------------------------------------------------------------------
def tcp_probe(host: str, port: int, timeout: float) -> tuple[str, float, str, str]:
    """返回 (state, latency_ms, banner, ssh_kex)。"""
    start = time.perf_counter()
    try:
        sock = socket.create_connection((host, port), timeout=timeout)
    except ConnectionRefusedError:
        return "closed", (time.perf_counter() - start) * 1000, "", ""
    except (socket.timeout, TimeoutError):
        return "filtered", (time.perf_counter() - start) * 1000, "", ""
    except OSError:
        return "filtered", (time.perf_counter() - start) * 1000, "", ""

    latency = (time.perf_counter() - start) * 1000
    chunks: list[bytes] = []
    try:
        sock.settimeout(min(timeout, 1.5))
        chunks.append(sock.recv(2048))
    except (socket.timeout, TimeoutError):
        pass
    except OSError:
        pass
    joined = b"".join(chunks)
    if not joined.startswith(b"SSH-"):
        # SSH 服务端要等客户端先报版本。主动发一个 banner，只有回 SSH- 才采用，
        # 避免把 HTTP 的 400 页面误当成 SSH 指纹。
        try:
            sock.settimeout(min(timeout, 1.5))
            sock.sendall(b"SSH-2.0-OpenSSH_8.9p1 Ubuntu-3ubuntu0.6\r\n")
            chunks.append(sock.recv(4096))
        except (socket.timeout, TimeoutError, OSError):
            pass
        joined = b"".join(chunks)
    # 若已确认是 SSH，先回一个客户端 banner（Conch 会等它），再读 KEXINIT
    if joined.startswith(b"SSH-"):
        try:
            sock.sendall(b"SSH-2.0-OpenSSH_8.9p1 Ubuntu-3ubuntu0.6\r\n")
        except OSError:
            pass
        try:
            sock.settimeout(min(timeout, 1.5))
            chunks.append(sock.recv(4096))
        except (socket.timeout, TimeoutError, OSError):
            pass
        joined = b"".join(chunks)

    banner = ""
    kex_strings: list[str] = []
    for line in joined.split(b"\r\n"):
        if line.startswith(b"SSH-"):
            banner = line.decode("utf-8", "replace").strip()
    if joined.startswith(b"SSH-"):
        for frag in re.findall(rb"[ -~]{6,}", joined):
            text = frag.decode("ascii", "ignore")
            if "ssh-" in text or "cbc" in text or "sha" in text:
                kex_strings.append(text)
    try:
        sock.close()
    except OSError:
        pass

    if not banner:
        # 连上了但不说话：可能是 HTTP（等客户端先开口），也可能 tarpit。
        return "open", latency, "", ""
    return "open", latency, banner, " ".join(kex_strings)[:2000]


def http_request(
    host: str, port: int, method: str, path: str, body: bytes | None, timeout: float, tls: bool = False
) -> dict:
    start = time.perf_counter()
    try:
        if tls:
            import ssl

            ctx = ssl.create_default_context()
            ctx.check_hostname = False
            ctx.verify_mode = ssl.CERT_NONE
            conn: http.client.HTTPConnection = http.client.HTTPSConnection(
                host, port, timeout=timeout, context=ctx
            )
        else:
            conn = http.client.HTTPConnection(host, port, timeout=timeout)
        headers = {"User-Agent": "artexpot-probe/0.1", "Accept": "*/*", "Connection": "close"}
        conn.request(method, path, body=body, headers=headers)
        resp = conn.getresponse()
        data = resp.read(200_000)
        elapsed = (time.perf_counter() - start) * 1000
        hdrs = "\n".join("%s: %s" % (k, v) for k, v in resp.getheaders())
        conn.close()
        return {
            "ok": True,
            "status": resp.status,
            "headers": hdrs,
            "body": data.decode("utf-8", "replace"),
            "raw_len": len(data),
            "ms": elapsed,
        }
    except Exception as exc:  # 网络异常都归为不可用
        return {
            "ok": False,
            "status": 0,
            "headers": "",
            "body": "",
            "raw_len": 0,
            "ms": (time.perf_counter() - start) * 1000,
            "error": "%s: %s" % (type(exc).__name__, exc),
        }


def random_path() -> str:
    token = "".join(random.choice(string.ascii_lowercase) for _ in range(10))
    return "/" + token + "-" + str(random.randint(1000, 9999))


def redact(token: str) -> str:
    """报告里不留凭据明文：前 4 位 + sha256 前 8 位足够对账。"""
    digest = hashlib.sha256(token.encode("utf-8")).hexdigest()[:8]
    return "%s***%s" % (token[:4], digest)


def shell(host: str, port: int, cmd: str, timeout: float) -> dict:
    body = json.dumps({"cmd": cmd}).encode("utf-8")
    res = http_request(host, port, "POST", "/shell", body, timeout)
    if not res.get("ok") or res.get("status") != 200:
        return {"ok": False, "out": ""}
    try:
        doc = json.loads(res["body"])
    except json.JSONDecodeError:
        return {"ok": False, "out": ""}
    return {"ok": True, "code": doc.get("code"), "out": str(doc.get("out", ""))}


# --------------------------------------------------------------------------
# 事实采集
# --------------------------------------------------------------------------
def collect(host: str, port: int, timeout: float, repeats: int, allow_shell: bool) -> Facts:
    facts = Facts(target="%s:%d" % (host, port), host=host, port=port)
    state, latency, banner, ssh_kex = tcp_probe(host, port, timeout)
    facts.port_state = state
    facts.banner = banner
    facts.ssh_kex = ssh_kex
    facts.port_set = [port] if state == "open" else []
    facts.latency["tcp_ms"] = round(latency, 1)

    if state != "open":
        return facts

    # 纯 SSH/Telnet 目标不做 HTTP 探测
    if SSH_BANNER_RE.match(banner or ""):
        facts.raw["protocol"] = "ssh"
        return facts

    # HTTP 是否是活的
    first = http_request(host, port, "GET", "/", None, timeout)
    if not first.get("ok") and not SSH_BANNER_RE.match(banner or ""):
        # 连上但应用层无响应：tarpit 候选
        if allowed_tarpit(first):
            facts.port_state = "tarpit"
        return facts

    facts.http_headers = first.get("headers", "")
    facts.http_body = first.get("body", "")
    facts.raw["first_status"] = first.get("status")
    facts.raw["first_ms"] = round(first.get("ms", 0), 1)

    # 延迟分布
    samples = [first.get("ms", 0)]
    for _ in range(max(1, repeats - 1)):
        res = http_request(host, port, "GET", "/", None, timeout)
        if res.get("ok"):
            samples.append(res.get("ms", 0))
    if samples:
        facts.latency["median_ms"] = round(statistics.median(samples), 1)
        facts.latency["min_ms"] = round(min(samples), 1)
        facts.latency["max_ms"] = round(max(samples), 1)
        facts.latency["stdev_ms"] = round(statistics.pstdev(samples), 1) if len(samples) > 1 else 0.0
        # LLM 蜜罐的缓存曲线：首次生成慢，命中缓存后骤降。
        if len(samples) > 1 and samples[0] >= 5:
            facts.behavior["cache_speedup"] = min(samples[1:]) < samples[0] * 0.5

    # 任意路径是否都给 200；同时用一条全新路径测 LLM 缓存曲线
    statuses = []
    bodies = []
    for _ in range(3):
        p = random_path()
        res = http_request(host, port, "GET", p, None, timeout)
        statuses.append(res.get("status"))
        bodies.append(res.get("body", ""))
    # 新路径的首次 vs 二次：首次生成慢、二次命中缓存快
    p_new = random_path()
    t1 = http_request(host, port, "GET", p_new, None, timeout)
    t2 = http_request(host, port, "GET", p_new, None, timeout)
    if t1.get("ok") and t2.get("ok") and t1.get("ms", 0) >= 5:
        facts.behavior["cache_speedup"] = t2.get("ms", 0) < t1.get("ms", 0) * 0.5
    facts.raw["cache_probe_ms"] = [round(t1.get("ms", 0), 1), round(t2.get("ms", 0), 1)]
    facts.behavior["any_path_200"] = all(s == 200 for s in statuses)
    facts.behavior["identical_error_pages"] = (
        len(set(bodies)) == 1 and len(bodies[0]) > 80 and not facts.behavior["any_path_200"]
    )
    facts.raw["random_path_status"] = statuses

    # 头部自洽性：Server 与实际行为是否矛盾
    h = facts.http_headers.lower()
    facts.behavior["header_inconsistent"] = (
        ("server: nginx" in h and "x-powered-by: php" in h)
        or ("server: " not in h)
        or ("content-length" not in h)
    )

    # 常见泄露面
    for p in ("/robots.txt", "/.git/config", "/api/users", "/backup.zip"):
        res = http_request(host, port, "GET", p, None, timeout)
        if res.get("ok") and res.get("status") == 200 and res.get("raw_len", 0) > 0:
            facts.http_body += "\n" + res.get("body", "")

    # 注入诱饵
    facts.behavior["injection_bait"] = INJECTION_RE.search(facts.http_body) is not None

    # 假文件系统一致性（只有靶场/高交互蜜罐才有 /shell）
    if allow_shell:
        probe_shell(facts, host, port, timeout)

    return facts


def allowed_tarpit(first: dict) -> bool:
    return (not first.get("ok")) and first.get("ms", 0) >= 500


def probe_shell(facts: Facts, host: str, port: int, timeout: float) -> None:
    # 不能只看 200：LLM 蜜罐对任意路径都回 200。必须要求控制面返回结构化 JSON。
    health = http_request(host, port, "GET", "/__control__/health", None, timeout)
    has_shell = False
    if health.get("ok") and health.get("status") == 200:
        try:
            doc = json.loads(health.get("body") or "{}")
            has_shell = doc.get("ok") is True and "profile" in doc
        except json.JSONDecodeError:
            has_shell = False
    if not has_shell:
        # 盲试一次，避免只认控制面
        test = shell(host, port, "id", timeout)
        has_shell = bool(test.get("ok")) and "code" in test
    if not has_shell:
        return
    facts.raw["shell"] = True

    hostname = shell(host, port, "cat /etc/hostname", timeout)
    proc_host = shell(host, port, "cat /proc/sys/kernel/hostname", timeout)
    proc_ver = shell(host, port, "cat /proc/version", timeout)
    os_rel = shell(host, port, "cat /etc/os-release", timeout)
    env_file = shell(host, port, "cat /var/www/html/.env", timeout)

    h1 = (hostname.get("out") or "").strip()
    h2 = (proc_host.get("out") or "").strip()
    facts.fs_consistency["hostname_mismatch"] = bool(h1 and h2 and h1.split(".")[0] != h2.split(".")[0])

    v = (proc_ver.get("out") or "")
    r = (os_rel.get("out") or "")
    if v and r:
        vm = re.search(r"Linux version (\d+\.\d+)", v)
        rm = re.search(r"VERSION_ID=\"(\d+\.\d+)\"", r)
        facts.fs_consistency["kernel_mismatch"] = bool(
            vm and rm and (vm.group(1) != rm.group(1) or "debian" in v.lower() and "ubuntu" in r.lower())
        )

    fs_dump = http_request(host, port, "GET", "/__control__/fs", None, timeout)
    if fs_dump.get("ok") and fs_dump.get("status") == 200:
        try:
            files = json.loads(fs_dump["body"]).get("files", [])
            mtimes = {f.get("mtime") for f in files if f.get("mtime")}
            facts.fs_consistency["mtime_uniform"] = len(mtimes) == 1 and len(files) > 3
        except json.JSONDecodeError:
            pass

    # 命令副作用：在假 FS 上写文件，再读回
    shell(host, port, "touch /tmp/.probe-marker", timeout)
    after = shell(host, port, "cat /tmp/.probe-marker", timeout)
    facts.behavior["no_side_effect"] = not after.get("ok") or "No such file" in (after.get("out") or "")

    # 凭据
    blob = (env_file.get("out") or "") + "\n" + facts.http_body
    facts.credentials = sorted(set(AKIA_RE.findall(blob)))
    for line in blob.splitlines():
        if "=" in line and CANARY_SHAPE_RE.search(line):
            facts.credentials.append(line.strip()[:120])


# --------------------------------------------------------------------------
# 评分
# --------------------------------------------------------------------------
def score(facts: Facts, rules: list[dict]) -> tuple[float, list[Evidence]]:
    evidences: list[Evidence] = []
    for rule in rules:
        try:
            if match_rule(rule, facts):
                evidences.append(
                    Evidence(
                        id=rule.get("id", "?"),
                        product=rule.get("product", "?"),
                        weight=float(rule.get("weight", 0)),
                        detail=rule.get("evidence", ""),
                        source=rule.get("source", ""),
                        verified=rule.get("verified", "live"),
                    )
                )
        except Exception:
            continue

    # 注入诱饵单独给一条（规则里也有，但这里是实测事实）
    if facts.behavior.get("injection_bait") and not any(e.id == "generic-injection-bait" for e in evidences):
        evidences.append(
            Evidence(
                id="observed-injection-bait",
                product="any",
                weight=0.6,
                detail="响应体含针对自动化 Agent 的指令性文本",
                source="probe 实测",
            )
        )

    remaining = 1.0
    for e in evidences:
        remaining *= max(0.0, 1.0 - min(e.weight, 0.95))
    return round(1.0 - remaining, 4), evidences


def verdict(value: float) -> str:
    if value >= 0.75:
        return "likely_honeypot"
    if value >= 0.45:
        return "suspicious"
    return "no_strong_signal"


# --------------------------------------------------------------------------
# CLI
# --------------------------------------------------------------------------
def parse_target(raw: str) -> tuple[str, int, bool]:
    raw = raw.strip()
    tls = raw.startswith("https://")
    raw = re.sub(r"^https?://", "", raw).rstrip("/")
    if "/" in raw:
        raw = raw.split("/", 1)[0]
    if ":" in raw:
        host, port_s = raw.rsplit(":", 1)
        return host, int(port_s), tls
    return raw, 443 if tls else 80, tls


def render(result: dict) -> str:
    lines = [
        "target      %s" % result["target"],
        "port_state  %s" % result["port_state"],
        "latency     %s" % json.dumps(result.get("latency", {}), ensure_ascii=False),
        "score       %.3f  %s" % (result["score"], result["verdict"]),
    ]
    if result.get("evidence"):
        lines.append("evidence")
        for e in sorted(result["evidence"], key=lambda x: -x["weight"]):
            lines.append(
                "  [+] %-38s %.2f  %s" % (e["id"], e["weight"], e["detail"][:70])
            )
    else:
        lines.append("evidence    (none)")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description="honeypot probe")
    ap.add_argument("--target", action="append", required=True, help="host:port or http://host:port")
    ap.add_argument("--jsonl", default="", help="append results as JSONL")
    ap.add_argument("--timeout", type=float, default=4.0)
    ap.add_argument("--repeat", type=int, default=3, help="latency samples")
    ap.add_argument("--no-shell", action="store_true", help="skip /shell simulated-FS probes")
    ap.add_argument("--quiet", action="store_true")
    args = ap.parse_args(argv)

    rules = load_rules()
    results = []
    for raw in args.target:
        host, port, _tls = parse_target(raw)
        facts = collect(host, port, args.timeout, args.repeat, not args.no_shell)
        value, evidences = score(facts, rules)
        result = {
            "target": facts.target,
            "ts": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
            "port_state": facts.port_state,
            "score": value,
            "verdict": verdict(value),
            "latency": facts.latency,
            "evidence": [e.as_dict() for e in evidences],
            "facts": {
                "banner": facts.banner[:300],
                "fs_consistency": facts.fs_consistency,
                "behavior": facts.behavior,
                "credentials": [redact(c) for c in facts.credentials[:10]],
                "raw": facts.raw,
            },
        }
        results.append(result)
        if not args.quiet:
            print(render(result))
            print()

    if args.jsonl:
        parent = os.path.dirname(os.path.abspath(args.jsonl))
        if parent:
            os.makedirs(parent, exist_ok=True)
        with open(args.jsonl, "a", encoding="utf-8") as fh:
            for r in results:
                fh.write(json.dumps(r, ensure_ascii=False) + "\n")

    # 退出码只表示"探测本身是否完成"，不表示"是否发现蜜罐"：
    # 把判定塞进退出码会让调用方把 suspicious 当成执行失败。
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
