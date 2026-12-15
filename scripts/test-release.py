#!/usr/bin/env python3
"""Offline release integration tests; all Git remotes and gh assets are temporary."""
import hashlib
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
IDENTITY = dict(GIT_AUTHOR_NAME='Test', GIT_AUTHOR_EMAIL='test@example.invalid', GIT_COMMITTER_NAME='Test', GIT_COMMITTER_EMAIL='test@example.invalid')
FAKE_GH = '''#!/usr/bin/env python3
import os, shutil, sys
from pathlib import Path
args = sys.argv[1:]
if args[:2] == ['auth','setup-git']:
    sys.exit(0)
assert args[0] == 'release', args
cmd, tag = args[1:3]
r = Path(os.environ['FAKE_GH_STATE']) / tag
state = r / 'draft'
assets = r / 'assets'
if cmd == 'create':
    assert not r.exists() and '--verify-tag' in args and '--draft' in args
    assets.mkdir(parents=True); state.write_text('true')
elif not r.exists():
    sys.exit(1)
elif cmd == 'view':
    if '.isDraft' in args: print(state.read_text())
    elif '.assets[].name' in args: print('\\n'.join(sorted(x.name for x in assets.iterdir())))
    else: print('{"url":"https://example.invalid/release"}')
elif cmd == 'download':
    src = assets / args[args.index('--pattern')+1]
    dst = Path(args[args.index('--dir')+1]) / src.name
    assert not dst.exists(); shutil.copyfile(src,dst)
elif cmd == 'upload':
    src=Path(args[3]); dst=assets/src.name
    assert not dst.exists(); shutil.copyfile(src,dst)
elif cmd == 'edit':
    assert '--draft=false' in args; state.write_text('false')
else: raise RuntimeError(args)
'''


def run(cwd, *args, env=None, ok=True):
    p = subprocess.run(args,cwd=cwd,env={**os.environ,**IDENTITY,**(env or {})},text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    if (p.returncode == 0) != ok:
        raise AssertionError(f'Unexpected return {p.returncode}: {args}\n{p.stdout}')
    return p.stdout.strip()


def git(cwd,*args,**kwargs): return run(cwd,'git',*args,**kwargs)


def init(cwd,fmt,bare=False):
    cwd.mkdir()
    git(cwd,'init','--initial-branch=main' if not bare else '--initial-branch=master',f'--object-format={fmt}',*(['--bare'] if bare else []))


def fixture(work,fmt):
    src=work/'source'; init(src,fmt)
    for name in ['scripts','mudlet','internal/buildinfo']:
        shutil.copytree(ROOT/name,src/name,ignore=shutil.ignore_patterns('__pycache__'))
    git(src,'add','.');git(src,'commit','-m','Initial version')
    remote=work/'source.git';init(remote,fmt,True)
    git(src,'remote','add','origin',str(remote));git(src,'push','origin','main');git(src,'fetch','origin')
    return src,remote


def resolve(src,work,ref='refs/heads/main',event='push',ok=True):
    output=work/'output';output.write_text('')
    run(src,'python3','scripts/resolve-release.py',env={'GITHUB_REF':ref,'GITHUB_EVENT_NAME':event,'DEFAULT_BRANCH':'main','GITHUB_OUTPUT':str(output)},ok=ok)
    return dict(line.split('=',1) for line in output.read_text().splitlines())


def source_release(work,src,remote,version,commit):
    artifacts=work/'artifacts';artifacts.mkdir()
    (artifacts/'arkadiabot-linux-amd64').write_bytes(b'test binary, not a deliverable')
    shutil.copyfile(src/'mudlet/ArkadiaBot.mpackage',artifacts/'ArkadiaBot.mpackage')
    (artifacts/'VERSION').write_text(version+'\n')
    names=['arkadiabot-linux-amd64','ArkadiaBot.mpackage','VERSION']
    (artifacts/'SHA256SUMS').write_text(''.join(f'{hashlib.sha256((artifacts/n).read_bytes()).hexdigest()}  {n}\n' for n in names))
    bin_dir=work/'bin';bin_dir.mkdir();gh=bin_dir/'gh';gh.write_text(FAKE_GH);gh.chmod(0o755)
    mock_state=work/'gh-state'
    env={'PATH':str(bin_dir)+os.pathsep+os.environ['PATH'],'GH_TOKEN':'test-only','RELEASE_TAG':'v'+version,'RELEASE_COMMIT':commit,'RELEASE_DIR':str(artifacts),'GITHUB_REPOSITORY':'test/source','FAKE_GH_STATE':str(mock_state)}
    run(src,'bash','scripts/publish-source-release.sh',env=env)
    tag='v'+version
    assert git(remote,'rev-parse',f'{tag}^{{commit}}')==commit
    assert (mock_state/tag/'draft').read_text()=='false'
    # Retry must avoid duplicate release and asset uploads (the fake gh refuses both).
    run(src,'bash','scripts/publish-source-release.sh',env=env)
    assert set(p.name for p in (mock_state/tag/'assets').iterdir())==set(names+['SHA256SUMS'])
    # Published asset manifest protects the binary on rerun.
    binary=mock_state/tag/'assets'/'arkadiabot-linux-amd64';original=binary.read_bytes();binary.write_bytes(b'changed')
    run(src,'bash','scripts/publish-source-release.sh',env=env,ok=False);binary.write_bytes(original)


def distribution(work,src,fmt,version):
    remote=work/'distribution.git';init(remote,fmt,True)
    dest=work/'distribution'
    env={'MUDLET_REMOTE':str(remote),'MUDLET_RELEASE_DIR':str(dest),'MUDLET_BRANCH':'master','MUDLET_ALLOW_EXISTING':'1'}
    run(src,'bash','scripts/publish-mudlet.sh',env=env)
    before=git(remote,'rev-parse','refs/heads/master')
    assert git(remote,'rev-parse',f'refs/tags/v{version}^{{commit}}')==before
    run(src,'bash','scripts/publish-mudlet.sh',env=env)
    assert git(remote,'rev-parse','refs/heads/master')==before
    run(src,'bash','scripts/publish-mudlet.sh',env={**env,'MUDLET_ALLOW_EXISTING':'0'},ok=False)
    # A changed Lua content with the same version cannot overwrite existing tag.
    f=src/'mudlet/arkadia_bot.lua';original=f.read_text();f.write_text(original+'\n-- change without version bump\n')
    run(src,'bash','scripts/publish-mudlet.sh',env=env,ok=False);f.write_text(original)


def test(fmt,distfmt):
    with tempfile.TemporaryDirectory() as tmp:
        work=Path(tmp);src,remote=fixture(work,fmt)
        plan=resolve(src,work)
        version=plan['version'];commit=plan['commit'];tag=plan['tag']
        assert plan['publish']=='true'
        source_release(work,src,remote,version,commit)
        assert resolve(src,work,ref='refs/tags/'+tag)['publish']=='true'
        resolve(src,work,ref='refs/tags/v99.99.99',ok=False)
        distribution(work,src,distfmt,version)
        git(src,'commit','--allow-empty','-m','Same version');git(src,'push','origin','main');git(src,'fetch','origin')
        assert resolve(src,work)['publish']=='false'
        resolve(src,work,event='workflow_dispatch',ok=False)
        # Bump helper is consistent and builds an updated package.
        run(src,'python3','scripts/bump-version.py','patch')
        git(src,'add','internal/buildinfo/info.go','mudlet/arkadia_bot.lua','mudlet/ArkadiaBot.mpackage');git(src,'commit','-m','Next version');git(src,'push','origin','main');git(src,'fetch','origin')
        new=resolve(src,work);assert new['publish']=='true' and new['version']!=version
        f=src/'internal/buildinfo/info.go';f.write_text(f.read_text().replace(new['version'],'99.99.99',1))
        resolve(src,work,ok=False)
        print(f'Release {fmt} source / {distfmt} distribution: tag, assets, no duplicates, retry, version bump/mismatch PASS')


if __name__=='__main__':
    test('sha1','sha256')
    test('sha256','sha1')
