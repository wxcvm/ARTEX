#!/usr/bin/env python3
"""Validate the ARTEX deep reference index."""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
REF = ROOT / 'docs' / 'reference'
DATA = REF / 'data'
PROJECTS = REF / 'projects'
BRANCHES = REF / 'branches'
SHA_RE = re.compile(r'^[0-9a-f]{40}$')
EVIDENCE_RE = re.compile(r'(@[0-9a-f]{7,40}:|@local:|D:/渗透/)')


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--strict', action='store_true')
    args = ap.parse_args()
    errors: list[str] = []
    warnings: list[str] = []
    index_path = DATA / 'index.json'
    if not index_path.exists():
        print('missing index.json; run build.py first')
        return 1
    index = json.loads(index_path.read_text(encoding='utf-8'))
    sources_path = DATA / 'sources.yaml'
    sources = yaml.safe_load(sources_path.read_text(encoding='utf-8')) if sources_path.exists() else {'projects': []}
    source_ids = {p['id'] for p in sources.get('projects', [])}
    index_ids = {p['id'] for p in index['projects']}
    for missing in sorted(source_ids - index_ids):
        errors.append(f'source project not in index: {missing}')
    for extra in sorted(index_ids - source_ids):
        warnings.append(f'index project not in sources.yaml: {extra}')
    total_evidence = 0
    deep_count = 0
    for p in index['projects']:
        pid = p['id']
        if not p.get('name'):
            errors.append(f'{pid}: missing name')
        if p.get('status') not in ('unavailable', 'missing', 'error'):
            sha = str(p.get('pinned_sha', ''))
            if not (SHA_RE.match(sha) or sha.startswith('local:')):
                errors.append(f'{pid}: invalid pinned_sha {sha!r}')
        if p.get('license') in (None, ''):
            errors.append(f'{pid}: missing license')
        tier = p.get('tier', 'B')
        if tier in ('S', 'A'):
            deep_count += 1
            page = PROJECTS / f'{pid}.md'
            if not page.exists():
                errors.append(f'{pid}: Tier {tier} dossier missing')
                continue
            text = page.read_text(encoding='utf-8')
            n = len(EVIDENCE_RE.findall(text))
            total_evidence += n
            if n < 5 and p.get('status') not in ('unavailable', 'missing', 'error'):
                errors.append(f'{pid}: only {n} evidence markers (need >=5)')
            if not (BRANCHES / f'{pid}.tsv').exists():
                warnings.append(f'{pid}: branch TSV missing')
    idx_md = REF / 'INDEX.md'
    if not idx_md.exists():
        errors.append('INDEX.md missing')
    else:
        text = idx_md.read_text(encoding='utf-8')
        for link in re.findall(r'\]\(projects/([^)]+\.md)\)', text):
            if not (PROJECTS / link).exists():
                errors.append(f'INDEX.md broken project link: {link}')
    matrix_ref = ROOT / 'REFERENCE_MATRIX.md'
    if matrix_ref.exists() and 'docs/reference/INDEX.md' not in matrix_ref.read_text(encoding='utf-8'):
        warnings.append('REFERENCE_MATRIX.md does not link to docs/reference/INDEX.md yet')
    report = {'index_projects': len(index['projects']), 'deep_projects': deep_count,
              'evidence_markers': total_evidence, 'errors': errors, 'warnings': warnings,
              'status': 'ok' if not errors else 'failed'}
    out = DATA / 'validation-report.json'
    out.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 1 if (errors and args.strict) else 0


if __name__ == '__main__':
    sys.exit(main())
