#!/usr/bin/env python3
"""Update the source release version consistently and rebuild the embedded package."""
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PATTERN = r'(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)'
FILES = {
    'internal/buildinfo/info.go': rf'^(const Release\s*=\s*")({PATTERN})("\s*)$',
    'mudlet/arkadia_bot.lua': rf'^(ArkadiaBot\.version\s*=\s*")({PATTERN})("\s*)$',
}


def main():
    if len(sys.argv) != 2:
        raise SystemExit('Usage: python3 scripts/bump-version.py patch|minor|major|X.Y.Z')
    originals = {ROOT / name: (ROOT / name).read_text() for name in FILES}
    matches = [list(re.finditer(pattern, originals[ROOT / name], re.M)) for name, pattern in FILES.items()]
    if any(len(m) != 1 for m in matches) or len({m[0][2] for m in matches}) != 1:
        raise SystemExit('Go and Lua version mismatch; fix manually first')
    old = matches[0][0][2]
    major, minor, patch = map(int, old.split('.'))
    arg = sys.argv[1]
    new = {'patch': f'{major}.{minor}.{patch+1}', 'minor': f'{major}.{minor+1}.0', 'major': f'{major+1}.0.0'}.get(arg,arg)
    if not re.fullmatch(PATTERN,new) or tuple(map(int,new.split('.'))) <= (major,minor,patch):
        raise SystemExit(f'Expected a version newer than {old}')
    try:
        for name, pattern in FILES.items():
            p = ROOT / name
            p.write_text(re.sub(pattern, lambda m: m[1]+new+m[3], originals[p], flags=re.M))
        with tempfile.TemporaryDirectory(dir=ROOT/'mudlet') as work:
            package = Path(work)/'ArkadiaBot.mpackage'
            subprocess.run([sys.executable,str(ROOT/'scripts/build-mudlet-package.py'),str(package)],check=True)
            package.replace(ROOT/'mudlet/ArkadiaBot.mpackage')
    except BaseException:
        for p,text in originals.items(): p.write_text(text)
        raise
    print(f'{old} -> {new}. Commit the two sources and the generated mudlet package together.')


if __name__ == '__main__':
    main()
