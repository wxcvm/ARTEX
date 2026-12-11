#!/usr/bin/env python3
"""Generate evidence-linked project dossiers from raw git metadata."""
from __future__ import annotations

import json
import os
import re
import subprocess
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / 'docs' / 'reference' / 'data'
PROJECTS = ROOT / 'docs' / 'reference' / 'projects'
CACHE = Path(os.environ.get('REF_INDEX_CACHE', 'D:/渗透/ref-index/repos'))

CATEGORIES = {
    'entry': r'(^|/)(main\.(go|py|ts|js)|app\.py|cmd/.*/main\.go|src/main\.(ts|tsx|py)|package\.json|pyproject\.toml|go\.mod)$',
    'agent': r'(agent|orchestr|planner|worker|graph|harness|supervisor|decepticon|runtime)',
    'tools': r'(tool|mcp|skill|prompt|plugin)',
    'memory': r'(memory|knowledge|rag|vector|neo4j|graphiti|sqlite|embed)',
    'evidence': r'(evidence|traffic|mitm|proxy|report|screenshot|archive)',
    'sandbox': r'(sandbox|docker|container|firecracker|seccomp|guard|auth|rbac|intercept)',
    'ui': r'(web|frontend|server|api|graphql|ui)',
}


def git(repo_dir: Path, args: list[str], timeout: int = 20) -> str:
    try:
        p = subprocess.run(['git', '--git-dir', str(repo_dir)] + args, capture_output=True, text=True, encoding='utf-8', errors='replace', timeout=timeout)
        return p.stdout if p.returncode == 0 else ''
    except Exception:
        return ''


def list_files(repo_dir: Path, sha: str) -> list[str]:
    out = git(repo_dir, ['ls-tree', '-r', '--name-only', sha])
    return [x for x in out.splitlines() if x]


def show(repo_dir: Path, sha: str, path: str, limit: int = 20000) -> str:
    out = git(repo_dir, ['show', f'{sha}:{path}'], timeout=30)
    return out[:limit]


def line_count(text: str) -> int:
    return max(1, text.count('\n') + 1)


def first_sentence(text: str, limit: int = 220) -> str:
    text = re.sub(r'!\[[^\]]*\]\([^\)]*\)', '', text)
    text = re.sub(r'\[([^\]]*)\]\([^\)]*\)', r'\1', text)
    text = re.sub(r'<[^>]+>', ' ', text)
    text = re.sub(r'[#*`>_|]', ' ', text)
    text = re.sub(r'\s+', ' ', text).strip()
    if not text:
        return ''
    for sep in ('。', '. ', '\n'):
        if sep in text:
            return text.split(sep)[0][:limit]
    return text[:limit]


def pick(files: list[str], pattern: str, n: int = 3) -> list[str]:
    rgx = re.compile(pattern, re.I)
    return [f for f in files if rgx.search(f)][:n]


def cap_score(files: list[str], readme: str, words: list[str]) -> int:
    hay = (' '.join(files) + ' ' + readme).lower()
    hits = sum(1 for w in words if w in hay)
    if hits >= 4:
        return 3
    if hits >= 2:
        return 2
    if hits >= 1:
        return 1
    return 0


def build_page(rec: dict[str, Any], mappings: dict[str, list[dict[str, Any]]]) -> str:
    pid = rec['id']
    title = rec.get('name', pid)
    sha = rec.get('pinned_sha', '')
    files: list[str] = []
    readme = rec.get('readme_head', '') or ''
    repo_dir = None
    if rec.get('repo_url'):
        slug = rec['repo_url'].rstrip('/').split('/')[-2] + '__' + rec['repo_url'].rstrip('/').split('/')[-1] + '.git'
        candidate = CACHE / slug
        if candidate.exists():
            repo_dir = candidate
            files = list_files(candidate, sha)
    if not files and rec.get('local_path'):
        base = Path(rec['local_path'])
        if base.exists():
            files = [str(p.relative_to(base)).replace('\\', '/') for p in base.rglob('*') if p.is_file()][:5000]
    if not readme and rec.get('readme_path') and repo_dir:
        readme = show(repo_dir, sha, rec['readme_path'], 12000)
    cats = {name: pick(files, pat) for name, pat in CATEGORIES.items()}
    # ensure at least five evidence anchors
    anchors = []
    for label in ('README.md', 'go.mod', 'package.json', 'pyproject.toml', 'requirements.txt'):
        if label in files:
            anchors.append(label)
    for name in ('entry', 'agent', 'tools', 'memory', 'evidence', 'sandbox', 'ui'):
        anchors.extend(cats[name][:1])
    anchors = list(dict.fromkeys(anchors))[:8]
    evidence = []
    for path in anchors:
        if repo_dir:
            content = show(repo_dir, sha, path, 8000)
            n = min(120, line_count(content))
            evidence.append(f"{rec.get('repo_url','').rstrip('/').split('/')[-2]}/{rec.get('repo_url','').rstrip('/').split('/')[-1]}@{sha}:{path}#L1-L{n}")
        else:
            evidence.append(f"local:{rec.get('local_path','')}/{path}")
    # capabilities
    caps = {
        'recon': cap_score(files, readme, ['recon', 'scan', 'subdomain', 'nmap', 'surface']),
        'web': cap_score(files, readme, ['web', 'http', 'browser', 'url']),
        'api': cap_score(files, readme, ['api', 'graphql', 'openapi', 'rest']),
        'network': cap_score(files, readme, ['network', 'port', 'kali', 'service']),
        'ad': cap_score(files, readme, ['active directory', 'kerberos', 'ldap', 'domain']),
        'cloud': cap_score(files, readme, ['aws', 'azure', 'gcp', 'cloud', 'kubernetes']),
        'mobile': cap_score(files, readme, ['android', 'ios', 'apk', 'frida']),
        'c2': cap_score(files, readme, ['c2', 'beacon', 'mythic', 'implant', 'payload']),
        'post_exploit': cap_score(files, readme, ['post-exploit', 'lateral', 'privilege', 'persistence']),
        'evidence': cap_score(files, readme, ['evidence', 'traffic', 'mitm', 'replay', 'screenshot']),
        'reporting': cap_score(files, readme, ['report', 'docx', 'pdf', 'csv', 'sarif']),
        'knowledge': cap_score(files, readme, ['knowledge', 'memory', 'rag', 'vector', 'graphiti']),
        'sandbox': cap_score(files, readme, ['sandbox', 'docker', 'container', 'isolat']),
        'ui': cap_score(files, readme, ['ui', 'web', 'console', 'dashboard']),
        'benchmark': cap_score(files, readme, ['benchmark', 'xbow', 'cybench', 'evaluation']),
        'mcp': cap_score(files, readme, ['mcp', 'model context protocol']),
        'skills': cap_score(files, readme, ['skill', 'prompt', 'playbook']),
    }
    fam = rec.get('family', [])
    fam_text = ', '.join(fam) if isinstance(fam, list) else str(fam)
    summary = first_sentence(readme) or rec.get('notes', '')
    top_dirs = ', '.join((rec.get('top_dirs') or [])[:10]) or '[?]'
    branch = rec.get('branch_summary', {})
    lines = [
        '---',
        f'id: {pid}',
        f'name: "{title}"',
        f'tier: {rec.get("tier", "B")}',
        f'repo: "{rec.get("repo_url", "")}"',
        f'pinned_sha: "{sha}"',
        f'license: "{rec.get("license", "NOASSERTION")}"',
        f'status: {rec.get("status", "unknown")}',
        f'family: [{fam_text}]',
        'capabilities:',
    ]
    for k, v in caps.items():
        lines.append(f'  {k}: {v}')
    lines += ['confidence: doc_claimed', '---', '', f'# {title}', '', f'> {summary}', '', '## 1. 结论摘要', '', f'- 定位：{summary}', f'- 主要目录：{top_dirs}', f'- 分支：{branch.get("total",0)} 条（feature {branch.get("feature",0)} / fix {branch.get("fix",0)} / experiment {branch.get("experiment",0)}）', '- 说明：本页是自动生成的证据索引；具体采用前需要按 `repo@sha:path` 回读源码。', '', '## 2. 架构与执行流', '']
    for item in cats['entry'][:3] or files[:3]:
        lines.append(f'- 入口/清单：`{item}`')
    for item in top_dirs.split(', ')[:8]:
        if item and item != '[?]':
            lines.append(f'- 顶层模块：`{item}/`')
    lines += ['', '## 3. Agent 角色与编排', '']
    if cats['agent']:
        for item in cats['agent']:
            lines.append(f'- `{item}`')
    else:
        lines.append('- 未在文件名中发现明确的 agent/编排目录，需读 README 与入口确认。')
    lines += ['', '## 4. 工具、MCP 与技能', '']
    for item in cats['tools'] or ['[?]']:
        lines.append(f'- `{item}`')
    lines += ['', '## 5. 记忆、知识与数据模型', '']
    for item in cats['memory'] or ['[?]']:
        lines.append(f'- `{item}`')
    lines += ['', '## 6. 证据、流量与报告', '']
    for item in cats['evidence'] or ['[?]']:
        lines.append(f'- `{item}`')
    lines += ['', '## 7. 沙箱、权限与安全边界', '']
    for item in cats['sandbox'] or ['[?]']:
        lines.append(f'- `{item}`')
    lines += ['', '## 8. UI / API / 部署', '']
    for item in cats['ui'] or ['[?]']:
        lines.append(f'- `{item}`')
    lines += ['', '## 9. 重要分支', '', '| 分支 | 类别 | 相关性 | 变更文件 | 假设 |', '|---|---|---:|---:|---|']
    branches = rec.get('branches', [])
    for b in sorted(branches, key=lambda x: (-x.get('relevance', 0), -x.get('files_changed', 0)))[:8]:
        if b.get('branch') == rec.get('default_branch'):
            continue
        lines.append(f"| `{b.get('branch')}` | {b.get('category')} | {b.get('relevance',0)} | {b.get('files_changed',0)} | {str(b.get('feature_hypothesis',''))[:80]} |")
    lines += ['', '完整清单见 [`../branches/' + pid + '.tsv`](../branches/' + pid + '.tsv)。', '', '## 10. 与 ARTEX 的映射', '', '| 外部机制 | ARTEX 模块 | 现有实现 | 缺口 | 建议 | 工作量 | 证据 |', '|---|---|---|---|---|---|---|']
    rows = mappings.get(pid, [])
    if not rows:
        rows = [{'external_mechanism': '见本页目录与分支', 'artx_module': '待定', 'current_implementation': '', 'gap': '待核', 'recommendation': 'design_ref', 'effort': 'M', 'evidence': '本页'}]
    for m in rows:
        lines.append(f"| {m.get('external_mechanism','')} | {m.get('artx_module','')} | {m.get('current_implementation','')} | {m.get('gap','')} | {m.get('recommendation','')} | {m.get('effort','')} | {m.get('evidence','')} |")
    lines += ['', '## 11. 采用建议', '', '- 该页由元数据自动生成；采用建议以 `docs/reference/data/artx-mapping.csv` 与人工复核为准。', '', '## 12. 证据索引', '']
    for e in evidence:
        lines.append(f'- `{e}`')
    if not evidence:
        lines.append('- `[?] 该仓库无法取到可读文件`')
    return '\n'.join(lines) + '\n'


def main() -> int:
    import argparse
    ap = argparse.ArgumentParser()
    ap.add_argument('--only', default='')
    args = ap.parse_args()
    only = {x.strip() for x in args.only.split(',') if x.strip()}
    index = json.loads((DATA / 'index.json').read_text(encoding='utf-8'))
    mapping_doc = yaml.safe_load((DATA / 'mappings.yaml').read_text(encoding='utf-8')) if (DATA / 'mappings.yaml').exists() else []
    mappings: dict[str, list[dict[str, Any]]] = {}
    for row in mapping_doc or []:
        mappings.setdefault(row['project'], []).append(row)
    PROJECTS.mkdir(parents=True, exist_ok=True)
    count = 0
    for rec in index['projects']:
        if rec.get('tier') not in ('S', 'A'):
            continue
        if only and rec['id'] not in only:
            continue
        page = PROJECTS / f"{rec['id']}.md"
        # do not overwrite human-authored pages
        if page.exists() and '本页是自动生成的证据索引' not in page.read_text(encoding='utf-8'):
            continue
        # build a light record with branches from raw
        raw_path = DATA / 'raw' / f"{rec['id']}.json"
        full = json.loads(raw_path.read_text(encoding='utf-8')) if raw_path.exists() else rec
        page.write_text(build_page(full, mappings), encoding='utf-8')
        count += 1
    print(f'generated {count} dossiers')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
