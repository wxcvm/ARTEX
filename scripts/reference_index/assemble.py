#!/usr/bin/env python3
"""Assemble index.json from raw project records without touching git."""
from __future__ import annotations

import json
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / 'docs' / 'reference' / 'data'


def main() -> int:
    raw_dir = DATA / 'raw'
    records = []
    for path in sorted(raw_dir.glob('*.json')):
        records.append(json.loads(path.read_text(encoding='utf-8')))
    index = {'version': 1, 'as_of': '2026-12-11', 'generated_at': time.strftime('%Y-%m-%dT%H:%M:%S%z'),
             'source_file': str(DATA / 'sources.yaml'), 'projects': [],
             'errors': [{'id': r['id'], 'status': r.get('status'), 'error': r.get('error') or r.get('fetch_error', '')}
                        for r in records if r.get('status') in ('error', 'unavailable', 'missing')]}
    for rec in sorted(records, key=lambda r: (r.get('tier', 'B'), r['id'])):
        item = {k: v for k, v in rec.items() if k != 'branches'}
        item['branch_count'] = rec.get('branch_summary', {}).get('total', 0)
        if item['branch_count'] >= 500:
            item['branch_limit_reached'] = True
        index['projects'].append(item)
    (DATA / 'index.json').write_text(json.dumps(index, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    lock = {'as_of': index['as_of'], 'generated_at': index['generated_at'],
            'projects': [{'id': r['id'], 'repo_url': r.get('repo_url', ''), 'default_branch': r.get('default_branch', ''),
                           'pinned_sha': r.get('pinned_sha', ''), 'fetched_at': r.get('fetched_at', ''), 'status': r.get('status', '')} for r in records]}
    (DATA / 'sources.lock.json').write_text(json.dumps(lock, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(f'assembled {len(records)} projects, {sum(r.get("branch_summary",{}).get("total",0) for r in records)} branches')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
