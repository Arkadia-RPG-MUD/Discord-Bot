#!/usr/bin/env python3
"""Resolve an immutable release from the current source checkout (no network)."""
import os
import re
import subprocess
import sys
from pathlib import Path

PATTERN = r'(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)'


def git(*args, optional=False):
    p = subprocess.run(['git', *args], text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if p.returncode and not optional:
        raise SystemExit(p.stderr.strip() or f'git {args[0]} failed')
    return p.stdout.strip() if p.returncode == 0 else None


def version_from(path, pattern):
    matches = re.findall(pattern, Path(path).read_text(), re.M)
    if len(matches) != 1:
        raise SystemExit(f'Missing or ambiguous version in {path}')
    return matches[0]


def main():
    lua = version_from('mudlet/arkadia_bot.lua', rf'^ArkadiaBot\.version\s*=\s*"({PATTERN})"\s*$')
    go = version_from('internal/buildinfo/info.go', rf'^const Release\s*=\s*"({PATTERN})"\s*$')
    if go != lua:
        raise SystemExit(f'Version mismatch: Go {go}, Lua {lua}')
    tag = 'v' + lua
    ref = os.environ['GITHUB_REF']
    event = os.environ['GITHUB_EVENT_NAME']
    default = os.environ['DEFAULT_BRANCH']
    branch_ref = 'refs/heads/' + default
    head = git('rev-parse', 'HEAD')
    print(f'Source version: {tag}; ref: {ref}; commit: {head}; default branch: {default}')
    if event not in ('push', 'workflow_dispatch'):
        raise SystemExit('Unsupported release event')
    if ref != branch_ref and not (event == 'push' and ref == 'refs/tags/' + tag):
        raise SystemExit('Release must come from the default branch or the matching source tag')
    ancestor = subprocess.run(['git', 'merge-base', '--is-ancestor', head, 'refs/remotes/origin/' + default])
    if ancestor.returncode:
        raise SystemExit('Release commit must belong to default branch history')
    tagged = git('rev-parse', '--verify', f'refs/tags/{tag}^{{commit}}', optional=True)
    publish = True
    if tagged and tagged != head:
        if ref == branch_ref and event == 'push':
            publish = False
            print(f'{tag} already points to {tagged}; no new release (bump both source versions).')
        else:
            raise SystemExit(f'{tag} already points to a different commit; never move a release tag. Rerun its original run or bump both versions.')
    if ref.startswith('refs/tags/') and tagged != head:
        raise SystemExit('Checked out commit does not match the release tag')
    if publish:
        current = tuple(map(int, lua.split('.')))
        for existing in git('tag', '--list', 'v*').splitlines():
            if re.fullmatch('v' + PATTERN, existing) and tuple(map(int, existing[1:].split('.'))) > current:
                raise SystemExit(f'Refusing to publish {tag} after newer tag {existing}')
    with open(os.environ['GITHUB_OUTPUT'], 'a', encoding='utf-8') as f:
        f.write(f'version={lua}\ntag={tag}\ncommit={head}\npublish={str(publish).lower()}\n')


if __name__ == '__main__':
    main()
