#!/usr/bin/env python3
"""favicon mmh3 哈希（FOFA icon_hash / Shodan http.favicon.hash 反查用）。
用法: python3 runs/favicon_hash.py <站点URL | 图标URL | 本地文件>
约定: 与 Shodan/FOFA 一致——favicon 字节做 MIME base64（76 列换行）后算 mmh3 x86_32。
零依赖，纯 Python 实现，不要 pip install mmh3。
"""
import base64, os, re, subprocess, sys

def mmh3_32(data, seed=0):
    data = bytearray(data)
    length = len(data)
    h1 = seed & 0xFFFFFFFF
    c1, c2 = 0xcc9e2d51, 0x1b873593
    end = length & ~3
    for i in range(0, end, 4):
        k1 = data[i] | data[i+1] << 8 | data[i+2] << 16 | data[i+3] << 24
        k1 = k1 * c1 & 0xFFFFFFFF
        k1 = (k1 << 15 | k1 >> 17) & 0xFFFFFFFF
        k1 = k1 * c2 & 0xFFFFFFFF
        h1 ^= k1
        h1 = (h1 << 13 | h1 >> 19) & 0xFFFFFFFF
        h1 = (h1 * 5 + 0xe6546b64) & 0xFFFFFFFF
    k1 = 0
    tail = length & 3
    if tail == 3:
        k1 ^= data[end + 2] << 16
    if tail >= 2:
        k1 ^= data[end + 1] << 8
    if tail >= 1:
        k1 ^= data[end]
        k1 = k1 * c1 & 0xFFFFFFFF
        k1 = (k1 << 15 | k1 >> 17) & 0xFFFFFFFF
        k1 = k1 * c2 & 0xFFFFFFFF
        h1 ^= k1
    h1 ^= length
    h1 ^= h1 >> 16
    h1 = h1 * 0x85ebca6b & 0xFFFFFFFF
    h1 ^= h1 >> 13
    h1 = h1 * 0xc2b2ae35 & 0xFFFFFFFF
    h1 ^= h1 >> 16
    return h1 - 0x100000000 if h1 & 0x80000000 else h1

def favicon_bytes(arg):
    if os.path.isfile(arg):
        with open(arg, 'rb') as f:
            return f.read()
    url = arg if re.match(r'https?://', arg) else 'https://' + arg
    if 'favicon' not in url:
        url = url.rstrip('/') + '/favicon.ico'
    out = subprocess.run(['curl', '-fsSL', '--max-time', '20', '-o', '-', url],
                         capture_output=True)
    if out.returncode != 0 or not out.stdout:
        sys.exit(f'[error] 拉取 favicon 失败: {url}')
    return out.stdout

def main():
    if len(sys.argv) < 2:
        sys.exit('用法: python3 favicon_hash.py <站点URL | 图标URL | 本地文件>')
    raw = favicon_bytes(sys.argv[1])
    h = mmh3_32(base64.encodebytes(raw))   # encodebytes = MIME 76 列换行
    print(h)
    print(f'FOFA   icon_hash="{h}"')
    print(f'Shodan http.favicon.hash:{h}')
    return 0

if __name__ == '__main__':
    sys.exit(main())
