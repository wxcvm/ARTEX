#!/usr/bin/env python3
"""Build the ARTEX deep reference index from sources.yaml.

Collects project metadata and branch inventories with git plumbing only;
never executes code from a referenced repository.
"""
from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / 'docs' / 'reference' / 'data'
BRANCHES = ROOT / 'docs' / 'reference' / 'branches'
DEFAULT_CACHE = Path(os.environ.get('REF_INDEX_CACHE', 'D:/渗透/ref-index/repos'))
GIT_TIMEOUT = int(os.environ.get('REF_INDEX_GIT_TIMEOUT', '240'))

RELEVANT = re.compile(r'(^|/)(agent|agents|orchestr|graph|memory|knowledge|rag|tool|tools|mcp|skill|skills|sandbox|docker|evidence|traffic|report|reports|web|server|api|prompt|prompts|chain|chains|poc|exploit|recon|scan|scanner|c2|tunnel|session|credential|auth|db|database)(/|$)', re.I)


def git(args: list[str], cwd: Path | None = None) -> tuple[int, str, str]:
    try:
        p = subprocess.run(['git'] + args, cwd=str(cwd) if cwd else None,
                           capture_output=True, text=True, encoding='utf-8',
                           errors='replace', timeout=GIT_TIMEOUT)
        return p.returncode, p.stdout, p.stderr
    except Exception as exc:  # noqa: BLE001
        return 124, '', str(exc)


def must_git(args: list[str], cwd: Path | None = None) -> str:
    code, out, err = git(args, cwd)
    if code != 0:
        raise RuntimeError(f'git {' '.join(args)} failed: {err.strip() or out.strip()}')
    return out


def slug_for(project: dict[str, Any]) -> str:
    if project.get('source_type') == 'local_snapshot':
        return str(project['id'])
    repo = project['repo'].rstrip('/')
    parts = repo.split('/')
    return re.sub(r'[^a-zA-Z0-9._-]+', '__', (parts[-2] + '__' + parts[-1]) if len(parts) >= 2 else parts[-1])


def cache_dir_for(project: dict[str, Any], cache: Path) -> Path:
    return cache / (slug_for(project) + '.git')


def clone_or_update(project: dict[str, Any], cache: Path, refresh: bool) -> tuple[Path | None, dict[str, Any]]:
    repo = project['repo']
    dest = cache_dir_for(project, cache)
    meta: dict[str, Any] = {'cache_path': str(dest)}
    if dest.exists():
        code, out, err = git(['--git-dir', str(dest), 'rev-parse', '--is-bare-repository'])
        if code != 0:
            meta['fetch_status'] = 'invalid_cache'
            return None, meta
        if refresh:
            git(['--git-dir', str(dest), 'remote', 'set-url', 'origin', repo])
            code, out, err = git(['--git-dir', str(dest), 'fetch', '--prune', '--quiet', 'origin',
                                  '+refs/heads/*:refs/heads/*', '+refs/tags/*:refs/tags/*'])
            meta['fetch_status'] = 'updated' if code == 0 else 'fetch_failed'
            meta['fetch_error'] = err.strip()[:500]
        else:
            meta['fetch_status'] = 'cached'
        return dest, meta
    dest.parent.mkdir(parents=True, exist_ok=True)
    code, out, err = git(['clone', '--bare', '--filter=blob:none', '--quiet', repo, str(dest)])
    if code != 0:
        meta['fetch_status'] = 'clone_failed'
        meta['fetch_error'] = (err.strip() or out.strip())[:1000]
        return None, meta
    meta['fetch_status'] = 'cloned'
    return dest, meta


def remote_head(repo: str) -> tuple[str | None, str | None]:
    code, out, err = git(['ls-remote', '--symref', repo, 'HEAD'])
    if code != 0:
        return None, None
    default = None
    sha = None
    for line in out.splitlines():
        if line.startswith('ref:'):
            m = re.match(r'ref: refs/heads/(\S+)\s+HEAD', line)
            if m:
                default = m.group(1)
        elif line and not line.startswith('#'):
            parts = line.split()
            if len(parts) >= 2 and parts[1] == 'HEAD':
                sha = parts[0]
    return default, sha


def license_from_text(text: str) -> str:
    low = text.lower()
    if 'gnu affero general public license' in low or 'agpl' in low[:4000]:
        return 'AGPL-3.0'
    if 'gnu general public license' in low or 'gpl-3.0' in low[:4000] or 'gplv3' in low[:4000]:
        return 'GPL-3.0'
    if 'apache license' in low:
        return 'Apache-2.0'
    if 'mit license' in low or 'permission is hereby granted, free of charge' in low:
        return 'MIT'
    if 'polyform noncommercial' in low:
        return 'PolyForm-NC'
    if 'redistribution and use in source and binary forms' in low:
        return 'BSD'
    return 'NOASSERTION'


def detect_license(repo_dir: Path, ref: str) -> tuple[str, str]:
    code, out, _ = git(['--git-dir', str(repo_dir), 'ls-tree', '--name-only', ref])
    if code != 0:
        return 'NOASSERTION', ''
    names = [x for x in out.splitlines() if x]
    candidates = [x for x in names if re.match(r'^(LICEN[CS]E|COPYING|COPYRIGHT|NOTICE)', Path(x).name, re.I)]
    for name in candidates:
        code, content, _ = git(['--git-dir', str(repo_dir), 'cat-file', '-p', f'{ref}:{name}'])
        if code == 0:
            return license_from_text(content), name
    return 'NOASSERTION', ''


def read_ref_file(repo_dir: Path, ref: str, name: str, limit: int = 5000) -> str:
    code, content, _ = git(['--git-dir', str(repo_dir), 'cat-file', '-p', f'{ref}:{name}'])
    if code != 0:
        return ''
    return content[:limit]


def tree_stats(repo_dir: Path, ref: str) -> dict[str, Any]:
    # Do not use ls-tree -l: the size column asks a partial clone for every
    # missing blob and turns a metadata scan into a full download.
    code, out, _ = git(['--git-dir', str(repo_dir), 'ls-tree', '-r', ref])
    if code != 0:
        return {'files': 0, 'bytes': 0, 'languages': {}, 'top_dirs': []}
    files = 0
    by_ext: dict[str, int] = {}
    top: dict[str, int] = {}
    for line in out.splitlines():
        if '\t' not in line:
            continue
        path = line.split('\t', 1)[1]
        files += 1
        ext = Path(path).suffix.lower() or '(none)'
        by_ext[ext] = by_ext.get(ext, 0) + 1
        head = path.split('/')[0] if '/' in path else '.'
        top[head] = top.get(head, 0) + 1
    languages = {k: v for k, v in sorted(by_ext.items(), key=lambda kv: -kv[1])[:12]}
    return {'files': files, 'bytes': 0, 'languages': languages,
            'top_dirs': [k for k, _ in sorted(top.items(), key=lambda kv: -kv[1])[:25]]}


def branch_category(name: str) -> str:
    n = name.lower()
    if n in ('main', 'master', 'dev', 'develop'):
        return 'default'
    if re.search(r'(dependabot|renovate)', n):
        return 'dependabot'
    if re.search(r'(^|/)(feat|feature)/', n) or 'feat-' in n:
        return 'feature'
    if re.search(r'(^|/)(fix|bugfix|hotfix)/', n):
        return 'fix'
    if re.search(r'(^|/)(release|rel)/', n) or n.startswith('release'):
        return 'release'
    if re.search(r'(^|/)(docs?|doc)/', n):
        return 'docs'
    if re.search(r'(experiment|exp/|spike|checkpoint)', n):
        return 'experiment'
    return 'other'


def branch_inventory(repo_dir: Path, default: str, include: bool, limit: int = 500) -> list[dict[str, Any]]:
    if not include:
        return []
    code, out, _ = git(['--git-dir', str(repo_dir), 'for-each-ref',
                        "--format=%(refname:short)%09%(objectname)%09%(committerdate:iso-strict)%09%(authorname)",
                        'refs/heads'])
    if code != 0:
        return []
    rows = []
    for line in out.splitlines()[:limit]:
        parts = line.split('\t')
        if len(parts) < 4:
            continue
        name, sha, date, author = parts[0], parts[1], parts[2], parts[3]
        rows.append({'branch': name, 'tip_sha': sha, 'last_commit_at': date,
                     'author': author, 'category': branch_category(name),
                     'ahead': 0, 'behind': 0, 'files_changed': 0,
                     'dirs_changed': [], 'commits_preview': [], 'relevance': 0,
                     'feature_hypothesis': '', 'unrelated_history': False,
                     'detail_status': 'metadata_only'})
    detail_limit = int(os.environ.get('REF_INDEX_BRANCH_DETAIL_LIMIT', '25'))
    candidates = [r for r in rows if r['branch'] != default and r['category'] in ('feature', 'fix', 'experiment', 'other')]
    candidates.sort(key=lambda r: r.get('last_commit_at', ''), reverse=True)
    chosen = {r['branch'] for r in candidates[:max(1, detail_limit)]}
    for row in rows:
        name = row['branch']
        if name == default:
            row['detail_status'] = 'default'
            continue
        if name not in chosen:
            continue
        row['detail_status'] = 'detailed'
        mb = git(['--git-dir', str(repo_dir), 'merge-base', f'refs/heads/{default}', f'refs/heads/{name}'])
        if mb[0] != 0 or not mb[1].strip():
            row['unrelated_history'] = True
            row['detail_status'] = 'unrelated'
            continue
        base = mb[1].strip()
        cnt = git(['--git-dir', str(repo_dir), 'rev-list', '--left-right', '--count',
                   f'refs/heads/{default}...refs/heads/{name}'])
        if cnt[0] == 0 and cnt[1].strip():
            a, b = cnt[1].split()
            row['behind'], row['ahead'] = int(a), int(b)
        diff = git(['--git-dir', str(repo_dir), 'diff', '--no-renames', '--name-status', base, f'refs/heads/{name}'])
        changed = []
        for dl in diff[1].splitlines():
            fields = dl.split('\t')
            if len(fields) >= 2:
                changed.append(fields[-1])
        row['files_changed'] = len(changed)
        dirs: dict[str, int] = {}
        for p in changed:
            head = p.split('/')[0] if '/' in p else '.'
            dirs[head] = dirs.get(head, 0) + 1
        row['dirs_changed'] = [k for k, _ in sorted(dirs.items(), key=lambda kv: -kv[1])[:8]]
        row['relevance'] = min(5, len([p for p in changed if RELEVANT.search(p)]) // 2)
        log = git(['--git-dir', str(repo_dir), 'log', '--format=%s', '-10',
                   f'refs/heads/{default}..refs/heads/{name}'])
        row['commits_preview'] = [x for x in log[1].splitlines() if x][:10]
        row['feature_hypothesis'] = ' / '.join(row['commits_preview'][:2]) if row['commits_preview'] else '[?]'
    return rows


def local_snapshot_record(project: dict[str, Any]) -> dict[str, Any]:
    path = Path(project['local_path'])
    rec: dict[str, Any] = {'id': project['id'], 'name': project['name'], 'tier': project['tier'],
                           'family': project.get('family', []), 'aliases': project.get('aliases', []),
                           'source_type': 'local_snapshot', 'local_path': str(path),
                           'license': project.get('license', 'NOASSERTION'), 'status': 'present' if path.exists() else 'missing',
                           'pinned_sha': '', 'default_branch': '', 'branches': [], 'branch_summary': {},
                           'files': 0, 'bytes': 0, 'languages': {}, 'top_dirs': [],
                           'readme_head': '', 'notes': project.get('notes', ''), 'stars_snapshot': project.get('stars_snapshot'),
                           'fetched_at': time.strftime('%Y-%m-%dT%H:%M:%S%z')}
    if path.exists():
        files = 0
        total = 0
        by_ext: dict[str, int] = {}
        for p in path.rglob('*'):
            if p.is_file():
                files += 1
                try:
                    size = p.stat().st_size
                except OSError:
                    size = 0
                total += size
                ext = p.suffix.lower() or '(none)'
                by_ext[ext] = by_ext.get(ext, 0) + size
        rec['files'] = files
        rec['bytes'] = total
        rec['languages'] = {k: v for k, v in sorted(by_ext.items(), key=lambda kv: -kv[1])[:12]}
        rec['pinned_sha'] = 'local:' + hashlib.sha256(str(path).encode() + str(total).encode()).hexdigest()[:32]
    return rec


def project_record(project: dict[str, Any], cache: Path, refresh: bool) -> dict[str, Any]:
    if project.get('source_type') == 'local_snapshot':
        return local_snapshot_record(project)
    rec: dict[str, Any] = {'id': project['id'], 'name': project['name'], 'repo_url': project['repo'],
                           'tier': project['tier'], 'family': project.get('family', []),
                           'aliases': project.get('aliases', []), 'notes': project.get('notes', ''),
                           'stars_snapshot': project.get('stars_snapshot'), 'status': 'unknown',
                           'pinned_sha': '', 'default_branch': '', 'license': 'NOASSERTION',
                           'license_path': '', 'branches': [], 'branch_summary': {},
                           'files': 0, 'bytes': 0, 'languages': {}, 'top_dirs': [], 'readme_head': '',
                           'fetched_at': time.strftime('%Y-%m-%dT%H:%M:%S%z')}
    default, head_sha = remote_head(project['repo'])
    repo_dir, meta = clone_or_update(project, cache, refresh)
    rec.update(meta)
    if repo_dir is None:
        rec['status'] = 'unavailable'
        rec['default_branch'] = default or ''
        rec['pinned_sha'] = head_sha or ''
        return rec
    rec['default_branch'] = default or 'main'
    rec['pinned_sha'] = head_sha or must_git(['--git-dir', str(repo_dir), 'rev-parse', f"refs/heads/{rec['default_branch']}"]).strip()
    rec['status'] = 'ok'
    rec['license'], rec['license_path'] = detect_license(repo_dir, f"refs/heads/{rec['default_branch']}")
    stats = tree_stats(repo_dir, f"refs/heads/{rec['default_branch']}")
    rec.update(stats)
    for name in ('README.md', 'README.en.md', 'README_KO.md', 'README.zh-CN.md', 'readme.md'):
        text = read_ref_file(repo_dir, f"refs/heads/{rec['default_branch']}", name, 8000)
        if text:
            rec['readme_head'] = text
            rec['readme_path'] = name
            break
    branches = branch_inventory(repo_dir, rec['default_branch'], bool(project.get('include_branches', True)))
    rec['branches'] = branches
    summary: dict[str, int] = {}
    for b in branches:
        summary[b['category']] = summary.get(b['category'], 0) + 1
    rec['branch_summary'] = {'total': len(branches), **summary}
    return rec


def write_branch_tsv(project_id: str, branches: list[dict[str, Any]]) -> None:
    p = BRANCHES / f'{project_id}.tsv'
    cols = ['branch', 'tip_sha', 'last_commit_at', 'author', 'category', 'ahead', 'behind', 'files_changed', 'dirs_changed', 'relevance', 'feature_hypothesis']
    lines = ['\t'.join(cols)]
    for b in branches:
        vals = []
        for c in cols:
            v = b.get(c, '')
            if isinstance(v, list):
                v = ','.join(str(x) for x in v)
            vals.append(str(v).replace('\t', ' ').replace('\n', ' '))
        lines.append('\t'.join(vals))
    p.write_text('\n'.join(lines) + '\n', encoding='utf-8')


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--sources', default=str(DATA / 'sources.yaml'))
    ap.add_argument('--cache', default=str(DEFAULT_CACHE))
    ap.add_argument('--out', default=str(DATA))
    ap.add_argument('--refresh', action='store_true')
    ap.add_argument('--only', default='')
    ap.add_argument('--workers', type=int, default=6)
    args = ap.parse_args()
    source_path = Path(args.sources)
    doc = yaml.safe_load(source_path.read_text(encoding='utf-8'))
    projects = doc['projects']
    only = {x.strip() for x in args.only.split(',') if x.strip()}
    if only:
        projects = [p for p in projects if p['id'] in only]
    cache = Path(args.cache)
    cache.mkdir(parents=True, exist_ok=True)
    out = Path(args.out)
    raw_dir = out / 'raw'
    raw_dir.mkdir(parents=True, exist_ok=True)
    BRANCHES.mkdir(parents=True, exist_ok=True)
    records: list[dict[str, Any]] = []
    errors: list[dict[str, Any]] = []
    def work(p: dict[str, Any]) -> dict[str, Any]:
        try:
            return project_record(p, cache, args.refresh)
        except Exception as exc:  # noqa: BLE001
            return {'id': p['id'], 'name': p.get('name', p['id']), 'tier': p.get('tier', 'B'),
                    'repo_url': p.get('repo', ''), 'status': 'error', 'error': str(exc)[:1000],
                    'pinned_sha': '', 'branches': [], 'branch_summary': {}}
    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, args.workers)) as ex:
        for rec in ex.map(work, projects):
            records.append(rec)
            (raw_dir / f"{rec['id']}.json").write_text(json.dumps(rec, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
            write_branch_tsv(rec['id'], rec.get('branches', []))
            if rec.get('status') in ('error', 'unavailable', 'missing'):
                errors.append({'id': rec['id'], 'status': rec.get('status'), 'error': rec.get('error') or rec.get('fetch_error', '')})
            print(f"[{rec.get('status','?'):11}] {rec['id']:24} branches={rec.get('branch_summary',{}).get('total',0):4} sha={rec.get('pinned_sha','')[:12]}")
    index = {'version': 1, 'as_of': doc.get('as_of', ''), 'generated_at': time.strftime('%Y-%m-%dT%H:%M:%S%z'),
             'source_file': str(source_path), 'projects': [], 'errors': errors}
    for rec in records:
        item = {k: v for k, v in rec.items() if k != 'branches'}
        item['branch_count'] = rec.get('branch_summary', {}).get('total', 0)
        index['projects'].append(item)
    (out / 'index.json').write_text(json.dumps(index, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    lock = {'as_of': doc.get('as_of', ''), 'generated_at': index['generated_at'],
            'projects': [{'id': r['id'], 'repo_url': r.get('repo_url', ''), 'default_branch': r.get('default_branch', ''),
                           'pinned_sha': r.get('pinned_sha', ''), 'fetched_at': r.get('fetched_at', ''), 'status': r.get('status', '')} for r in records]}
    (out / 'sources.lock.json').write_text(json.dumps(lock, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(f'wrote {len(records)} project records, {sum(r.get("branch_summary",{}).get("total",0) for r in records)} branches, {len(errors)} errors')
    return 0 if not errors else 2


if __name__ == '__main__':
    sys.exit(main())
