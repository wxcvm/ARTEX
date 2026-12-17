#!/usr/bin/env python3
"""Download the pinned mihomo core into data/tools/mihomo/ for packaging.

Usage: python3 packaging/fetch-mihomo.py [windows-amd64 linux-amd64 ...]
No argument downloads every supported platform. Each release archive is
verified against its pinned SHA-256 before the binary is extracted.
"""
import gzip
import hashlib
import io
import os
import sys
import urllib.request
import zipfile

VERSION = "v1.19.35"
ASSETS = {
    "windows-amd64": ("mihomo-windows-amd64-%s.zip" % VERSION, "802bfedf75c9ae55dbf8140941467dffb38750e802a2332dc3f6ad66fc436a18"),
    "linux-amd64": ("mihomo-linux-amd64-%s.gz" % VERSION, "1230ba33f77f9da3a79583a4ebaacf12c4fb61884a4e9f178e96ced3f685f72a"),
    "linux-arm64": ("mihomo-linux-arm64-%s.gz" % VERSION, "c905e5b269be631c0b0335ea23e26693d168f01ffc6bedcd818f6e7fa86fcf94"),
    "darwin-amd64": ("mihomo-darwin-amd64-%s.gz" % VERSION, "ead02f9ad65da4d19419a28010c5b08196af80a7861bf947a8eb58682879c0b1"),
    "darwin-arm64": ("mihomo-darwin-arm64-%s.gz" % VERSION, "82964a173f0c8741e22cf361dd9b78da1e8840c02ec0a1af6b5aa849a684aed7"),
}


def main():
    targets = sys.argv[1:] or list(ASSETS)
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out_dir = os.path.join(root, "data", "tools", "mihomo")
    os.makedirs(out_dir, exist_ok=True)
    failed = False
    for target in targets:
        if target not in ASSETS:
            print("unknown target %s (choose from %s)" % (target, ", ".join(ASSETS)))
            failed = True
            continue
        asset, want = ASSETS[target]
        url = "https://github.com/MetaCubeX/mihomo/releases/download/%s/%s" % (VERSION, asset)
        out_name = "mihomo-%s%s" % (target, ".exe" if target.startswith("windows") else "")
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "ARTEX-fetch-mihomo"})
            data = urllib.request.urlopen(req, timeout=300).read()
            got = hashlib.sha256(data).hexdigest()
            if got != want:
                raise RuntimeError("sha256 mismatch: expected %s got %s" % (want, got))
            if asset.endswith(".zip"):
                with zipfile.ZipFile(io.BytesIO(data)) as zf:
                    binary = zf.read(out_name)
            else:
                with gzip.GzipFile(fileobj=io.BytesIO(data)) as gf:
                    binary = gf.read()
            dst = os.path.join(out_dir, out_name)
            tmp = dst + ".tmp"
            with open(tmp, "wb") as f:
                f.write(binary)
            os.chmod(tmp, 0o755)
            os.replace(tmp, dst)
            print("ok  %-14s %s  %.1f MB" % (target, VERSION, len(binary) / 1048576))
        except Exception as exc:
            print("FAIL %-13s %s" % (target, exc))
            failed = True
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
