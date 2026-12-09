---
name: client-recon
description: 客户端与二进制分析入口：从 APK/IPA/AAB 抠后端域名/IP/密钥、JS 前端加密与接口抽取、Frida hook 与脱壳、IDA/Ghidra 静态切入、协议与算法还原。用户发来安装包、前端 bundle、固件或陌生二进制时用。
---

> **依赖**：`jadx`、`frida-tools`。均不在 `artex-tools` 清单（GitHub Release / `pip3 install frida-tools`）；清单内可用 `python3`。

# 客户端与二进制分析

## 何时使用

- 用户发来安装包（`.apk/.ipa/.aab/.xapk`），要找它的后端基础设施。
- 前端 bundle 里挖接口、还原签名/加密算法、绕前端校验。
- App 抓不到包、有加固/混淆、需要 hook 或脱壳。
- 拿到陌生二进制/固件，要定静态切入点和关键算法位置。
- 需要判断"这个串是不是真的后端地址/密钥"（语义确认，不是 strings 猜）。

## 前置条件

- 样本文件在本机（不上传任何在线反编译/查毒/沙箱服务）。
- `python3` + `zipfile` + 正则即可起步；深度反编译按需（`jadx`/`apktool`/`frida`/`IDA`/`Ghidra`，`command -v` 检测，缺了就跳过并如实说明）。
- 需要动态分析时：一台可控设备/模拟器 + 可注入的 frida-server。

## 步骤

1. **先静态、零依赖**：安装包本质是 zip，用下面的脚本直接抠 URL/IP/密钥，产出资产种子。
   ```bash
   cat > runs/apk_extract.py <<'PY'
   #!/usr/bin/env python3
   """安装包静态提取：后端 URL / IP / 疑似密钥。用法: python3 runs/apk_extract.py <包文件> [--out runs/apk-<name>.txt]"""
   import argparse, os, re, zipfile
   from urllib.parse import urlparse
   URL_RE = re.compile(rb'https?://[A-Za-z0-9._~:/?#\[\]@!$&\'()*+,;=%-]{6,}')
   IP_RE  = re.compile(rb'(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?::\d{2,5})?(?![\d.])')
   KEY_RE = re.compile(rb'(?i)(?:api[_-]?key|app[_-]?(?:id|key|secret)|secret[_-]?key|access[_-]?key|token)["\'\s:=]{1,4}[A-Za-z0-9_+\-/=.]{8,64}')
   SKIP = ('0.', '127.', '255.', '224.')
   def extract(path):
       blobs = []
       with zipfile.ZipFile(path) as z:
           for n in z.namelist():
               if n.endswith(('.dex','.so','.xml','.json','.properties','.js','.html','.txt')):
                   try: blobs.append(z.read(n))
                   except Exception: pass
       text = b'\n'.join(blobs)
       urls = sorted({u.decode('utf-8','ignore').rstrip('.,;)\'"') for u in URL_RE.findall(text)})
       ips  = sorted({i.decode() for i in IP_RE.findall(text) if not i.decode().startswith(SKIP)})
       keys = sorted({k.decode('utf-8','ignore') for k in KEY_RE.findall(text)})
       hosts = sorted({(urlparse(u).hostname or '') for u in urls} - {''})
       return urls, hosts, ips, keys
   def main():
       ap = argparse.ArgumentParser(); ap.add_argument('package'); ap.add_argument('--out', default=None)
       a = ap.parse_args(); urls, hosts, ips, keys = extract(a.package)
       out = a.out or 'runs/apk-' + re.sub(r'[^A-Za-z0-9_.-]+','_',os.path.basename(a.package)) + '.txt'
       os.makedirs(os.path.dirname(out) or '.', exist_ok=True)
       open(out,'w',encoding='utf-8').write('# hosts\n'+'\n'.join(hosts)+'\n\n# ips\n'+'\n'.join(ips)
           +'\n\n# urls\n'+'\n'.join(urls)+'\n\n# keys\n'+'\n'.join(keys)+'\n')
       print(f'hosts={len(hosts)} ips={len(ips)} urls={len(urls)} keys={len(keys)} → {out}')
       if not hosts and not ips: print('[warn] 未提取到后端地址：包可能加固/混淆，如实回报，不要编造')
   if __name__ == '__main__': raise SystemExit(main())
   PY
   python3 runs/apk_extract.py /path/to/app.apk
   ```
2. **语义确认**：strings 出的候选串要回到代码里确认引用位置（`jadx`/`apktool` 反编译后 grep 该串，或 `droidasc findrefs <包> string "http"`），确认"这是后端地址"而不是注释/示例。
3. **按产物选工具**（`command -v` 检测，缺了就跳过，不自动装）：
   | 产物 | 工具 |
   |---|---|
   | APK/smali | `jadx` / `apktool` / `droidasc` |
   | IPA/iOS | `frida` + `objection`，砸壳后 `class-dump` |
   | JS/webpack/前端加密 | 浏览器 DevTools + `node` 还原，或 `playwright-cli` 驱动 |
   | 二进制 | `IDA` / `Ghidra` / `radare2` |
   | 固件 | `binwalk` 解包 + `strings` + 架构识别 |
4. **动态验证**：静态拿不到就上 hook（`frida -U -f <pkg> -l hook.js`）或抓包（`mitmproxy`/`r0capture`），把"静态推测"变成"运行时实证"。
5. **落库**：hosts/ips 用 `record_fact` 记（`provenance=passive`、`tool=apk-static`），疑似密钥标注"未验证"；后续扩线走 `recon-passive`，漏洞检测走 `chains-web`。
6. **卡住时**：按 refs/app-client.md 的决策链判断是加固、反调试、协议加密还是本地密钥问题，逐条对照。

## 判定标准

- **成功**：拿到至少一个可验证的后端 host/IP，或还原出可复现的签名/加密算法（能对给定输入算出目标输出）。
- **失败**：strings 全为空、反编译失败、hook 无回显 → 记"静态提取受限"，写清依据（提取数量、样本摘录），转抓包或换入口，不编造结果。
- **该转向**：静态 30 分钟无进展 → 上动态；动态也被反调试挡住 → 转协议层抓包（`r0capture`/`mitmproxy`）。
- **该放弃**：包被强加固且无 root/越狱环境、抓包被双向证书绑定且无法绕过 → 记"该客户端不可分析"，转服务端面。

## 常见坑

- 把 strings 出的 URL 当后端：大量是 SDK/统计/CDN 域名，必须回到代码确认引用。
- 上传样本到在线反编译/沙箱：等于把目标源码交给第三方，只在本机做。
- 只读路由不读具体方法：知道该用 jadx 不等于会脱壳，必须落到具体命令与判据。
- 加固包硬编结果：提取为空就如实回报，编造资产会污染后续所有阶段。
- 混淆二进制直接反编译：先测熵、看装载（`file`/`readelf`/`strings`），加壳先脱壳再谈算法。
