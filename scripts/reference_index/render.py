#!/usr/bin/env python3
"""Render the ARTEX reference index from collected metadata and dossiers."""
from __future__ import annotations

import argparse
import csv
import json
import re
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[2]
REF = ROOT / 'docs' / 'reference'
DATA = REF / 'data'
PROJECTS = REF / 'projects'

CAPS = ['recon', 'web', 'api', 'network', 'ad', 'cloud', 'mobile', 'c2', 'post_exploit', 'evidence', 'reporting', 'knowledge', 'sandbox', 'ui', 'benchmark', 'mcp', 'skills']


def load_index() -> dict[str, Any]:
    return json.loads((DATA / 'index.json').read_text(encoding='utf-8'))


def frontmatter(path: Path) -> dict[str, Any]:
    if not path.exists():
        return {}
    text = path.read_text(encoding='utf-8')
    if not text.startswith('---'):
        return {}
    end = text.find('\n---', 3)
    if end < 0:
        return {}
    try:
        return yaml.safe_load(text[3:end]) or {}
    except Exception:
        return {}


def fmt_sha(sha: str) -> str:
    if not sha:
        return '—'
    return sha[:12]


def render_index(index: dict[str, Any]) -> str:
    projects = index['projects']
    tiers = {'S': [], 'A': [], 'B': []}
    for p in projects:
        tiers.setdefault(p.get('tier', 'B'), []).append(p)
    lines = [
        '# ARTEX 外部项目/分支深度索引',
        '',
        f"快照日期：{index.get('as_of', '')} ｜ 生成时间：{index.get('generated_at', '')}",
        '',
        '本索引把外部自主渗透项目、ARTEX 衍生 Fork 与分支放在同一张可核查的表中。每个条目固定 `repo@commit`，代码证据以 `path#Lx-Ly` 记录；深档在 `projects/` 下，分支清单在 `branches/` 下。',
        '',
        '- 横向分析：[LANDSCAPE.md](LANDSCAPE.md)',
        '- 方法与字段：[METHOD.md](METHOD.md) / [SCHEMA.md](SCHEMA.md)',
        '',
        '## 统计',
        '',
        f"- 项目：**{len(projects)}**（Tier S {len(tiers.get('S', []))} / Tier A {len(tiers.get('A', []))} / Tier B {len(tiers.get('B', []))}）",
        f"- 分支：**{sum(p.get('branch_count', 0) for p in projects)}**",
        f"- 深档：**{len(list(PROJECTS.glob('*.md')))}** 个 Markdown 文件",
        '',
        '## 状态口径',
        '',
        '- `code_verified`：读过源码，证据可回读；`doc_claimed`：仅有 README/文档声明；`unverified`：尚未核验。',
        '- `design_ref`：只作为设计参考；`adapter`：可做适配层；`port_candidate`：值得独立移植评估；`ignore`：不采用；`security_reject`：有安全/许可阻断。',
        '- Tier S/A 项目要求深档；Tier B 先做目录级覆盖，深档按优先级排队。',
        '',
    ]
    for tier in ['S', 'A', 'B']:
        rows = sorted(tiers.get(tier, []), key=lambda x: (x.get('family', [''])[0] if isinstance(x.get('family'), list) and x.get('family') else '', x.get('name', '')))
        if not rows:
            continue
        lines += [f'## Tier {tier}', '', '| 项目 | 家族 | 主要扩展名（文件数） | 分支 | 许可证 | 固定 SHA | 深档 |', '|---|---|---|---:|---|---|---|']
        for p in rows:
            langs = p.get('languages') or {}
            lang = next(iter(langs), '—') if langs else '—'
            fam = ', '.join(p.get('family', [])) if isinstance(p.get('family'), list) else str(p.get('family', ''))
            page = f"projects/{p['id']}.md"
            page_cell = f'[{p["id"]}]({page})' if (PROJECTS / f"{p['id']}.md").exists() else f'`{p["id"]}`（待补）'
            lines.append(f"| {p.get('name', p['id'])} | {fam} | {lang} | {p.get('branch_count', 0)} | {p.get('license', 'NOASSERTION')} | `{fmt_sha(p.get('pinned_sha', ''))}` | {page_cell} |")
        lines.append('')
    errors = index.get('errors', [])
    if errors:
        lines += ['## 未取回或排除', '', '| id | 状态 | 原因 |', '|---|---|---|']
        for e in errors:
            lines.append(f"| `{e.get('id')}` | {e.get('status')} | {str(e.get('error',''))[:200]} |")
        lines.append('')
    return '\n'.join(lines) + '\n'


def skeleton(p: dict[str, Any]) -> str:
    fam = ', '.join(p.get('family', [])) if isinstance(p.get('family'), list) else str(p.get('family', ''))
    return f'''---
id: {p['id']}
name: "{p.get('name', p['id'])}"
tier: {p.get('tier', 'B')}
repo: "{p.get('repo_url', '')}"
pinned_sha: "{p.get('pinned_sha', '')}"
license: "{p.get('license', 'NOASSERTION')}"
status: {p.get('status', 'unknown')}
family: [{fam}]
capabilities: {{}}
confidence: unverified
---

# {p.get('name', p['id'])}

> 待补深档。当前只有 git 元数据与分支清单。

## 基本信息

- 仓库：{p.get('repo_url', '')}
- 固定提交：`{p.get('pinned_sha', '')}`
- 许可证：{p.get('license', 'NOASSERTION')}
- 默认分支：{p.get('default_branch', '')}
- 分支数：{p.get('branch_count', 0)}

## 分支概览

见 [`../branches/{p['id']}.tsv`](../branches/{p['id']}.tsv)。
'''


def write_skeletons(index: dict[str, Any]) -> None:
    PROJECTS.mkdir(parents=True, exist_ok=True)
    for p in index['projects']:
        if p.get('tier') not in ('S', 'A'):
            continue
        path = PROJECTS / f"{p['id']}.md"
        if not path.exists():
            path.write_text(skeleton(p), encoding='utf-8')


def render_feature_matrix(index: dict[str, Any]) -> None:
    rows = []
    for p in index['projects']:
        fm = frontmatter(PROJECTS / f"{p['id']}.md")
        caps = fm.get('capabilities') or {}
        row = {'id': p['id'], 'name': p.get('name', p['id']), 'tier': p.get('tier', 'B'),
               'license': p.get('license', 'NOASSERTION'), 'pinned_sha': p.get('pinned_sha', '')}
        for c in CAPS:
            row[c] = caps.get(c, '') if isinstance(caps, dict) else ''
        rows.append(row)
    path = DATA / 'feature-matrix.csv'
    with path.open('w', encoding='utf-8', newline='') as f:
        w = csv.DictWriter(f, fieldnames=['id', 'name', 'tier', 'license', 'pinned_sha'] + CAPS)
        w.writeheader()
        w.writerows(rows)


def render_mappings() -> None:
    src = DATA / 'mappings.yaml'
    dst = DATA / 'artx-mapping.csv'
    if not src.exists():
        dst.write_text('project,external_mechanism,artx_module,current_implementation,gap,recommendation,effort,license_risk,evidence\n', encoding='utf-8')
        return
    data = yaml.safe_load(src.read_text(encoding='utf-8')) or []
    fields = ['project', 'external_mechanism', 'artx_module', 'current_implementation', 'gap', 'recommendation', 'effort', 'license_risk', 'evidence']
    with dst.open('w', encoding='utf-8', newline='') as f:
        w = csv.DictWriter(f, fieldnames=fields)
        w.writeheader()
        for row in data:
            w.writerow({k: row.get(k, '') for k in fields})


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--skeletons', action='store_true')
    args = ap.parse_args()
    index = load_index()
    if args.skeletons:
        write_skeletons(index)
    (REF / 'INDEX.md').write_text(render_index(index), encoding='utf-8')
    render_feature_matrix(index)
    render_mappings()
    print(f"rendered {len(index['projects'])} projects to {REF / 'INDEX.md'}")
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
