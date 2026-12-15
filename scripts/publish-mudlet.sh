#!/usr/bin/env bash
# Publish the Mudlet client to its separate distribution repository.
set -Eeuo pipefail
umask 077

SOURCE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
REPO=Arkadia-RPG-MUD/arkadia-bot-mudlet
REMOTE=${MUDLET_REMOTE:-git@github.com:${REPO}.git}
DEST=${MUDLET_RELEASE_DIR:-"$(dirname "$SOURCE")/arkadia-bot-mudlet"}
BRANCH=${MUDLET_BRANCH:-master}
ASSET=ArkadiaBot.mpackage
# GitHub Actions creates Releases; the publisher only uses Git credentials.
# --no-release is accepted for compatibility with the earlier publisher.
if [[ ${1:-} == --no-release ]]; then shift; fi
[[ $# -eq 0 ]] || { echo 'Usage: publish-mudlet.sh [--no-release]' >&2; exit 2; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
for cmd in git python3 sha256sum flock; do command -v "$cmd" >/dev/null || die "Missing: $cmd"; done
WORKFLOW="$SOURCE/scripts/mudlet-release-workflow.yml"
[[ -f "$WORKFLOW" ]] || die 'Missing GitHub Actions workflow template.'
git check-ref-format --branch "$BRANCH" >/dev/null || die 'Invalid branch.'
[[ -f "$SOURCE/scripts/build-mudlet-package.py" ]] || die 'Run from the Arkadia Bot source repository.'
# Serialize publishing from this checkout; lock file is outside the distribution tree.
exec 9>"$SOURCE/.publish-mudlet.lock"
flock -n 9 || die 'Another Mudlet release is running.'
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

# Build only explicit Lua inputs using the existing package generator.
python3 "$SOURCE/scripts/build-mudlet-package.py" "$work/$ASSET"
VERSION=$(python3 - "$SOURCE" "$work/$ASSET" <<'PY'
import re, sys, zipfile
from pathlib import Path
from xml.etree import ElementTree as ET
src, pkg = Path(sys.argv[1]), Path(sys.argv[2])
version = r'(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)'
values = re.findall(r'^ArkadiaBot\.version\s*=\s*"('+version+r')"\s*$', (src/'mudlet/arkadia_bot.lua').read_text(), re.M)
if len(values) != 1: sys.exit('Invalid or ambiguous Lua version')
with zipfile.ZipFile(pkg) as z:
    if sorted(z.namelist()) != ['ArkadiaBot.xml','config.lua'] or z.testzip() is not None:
        sys.exit('Invalid package content')
    manifest = z.read('config.lua').decode()
    root = ET.fromstring(z.read('ArkadiaBot.xml'))
    code = root.findtext('./ScriptPackage/Script/script') or ''
    if not re.search(r'^mpackage\s*=\s*"ArkadiaBot"\s*$', manifest, re.M):
        sys.exit('Unexpected package name')
    if re.findall(r'^version\s*=\s*"('+version+r')"\s*$', manifest, re.M) != values:
        sys.exit('Manifest version differs from Lua version')
    if re.findall(r'^ArkadiaBot\.version\s*=\s*"('+version+r')"\s*$',code,re.M) != values:
        sys.exit('Packaged Lua version differs from source')
print(values[0])
PY
)
TAG=v$VERSION
printf '%s\n' "$VERSION" > "$work/VERSION"
(cd "$work" && sha256sum "$ASSET" > SHA256SUMS)
# The asset names stay identical for every Release (stable latest/download URL).
printf 'Publishing %s to %s (%s)\n' "$TAG" "$REPO" "$BRANCH"

# Clone once, or reuse the dedicated checkout. Never write into source repo.
if [[ ! -e "$DEST" ]]; then git clone -- "$REMOTE" "$DEST"; fi
DEST=$(cd -- "$DEST" && pwd -P)
[[ "$DEST" != "$SOURCE" && "$DEST/" != "$SOURCE/"* ]] || die 'Distribution repo must be outside source repo.'
[[ $(git -C "$DEST" rev-parse --show-toplevel) == "$DEST" ]] || die 'Destination is not a Git repository root.'
g() { git -C "$DEST" "$@"; }
[[ $(g remote get-url origin) == "$REMOTE" ]] || die 'Wrong origin URL. Set MUDLET_REMOTE to the existing correct origin.'
[[ -z $(g status --porcelain --untracked-files=all) ]] || die 'Distribution checkout has uncommitted changes. Review them first.'
g fetch --prune --tags origin
remote_branch=refs/remotes/origin/$BRANCH
if g show-ref --verify --quiet "$remote_branch"; then
  if [[ $(g symbolic-ref --quiet --short HEAD || true) != "$BRANCH" ]]; then
    if g show-ref --verify --quiet "refs/heads/$BRANCH"; then g switch "$BRANCH"; else g switch -c "$BRANCH" --track "origin/$BRANCH"; fi
  fi
  g merge --ff-only "$remote_branch"
  [[ $(g rev-parse HEAD) == $(g rev-parse "$remote_branch") ]] || die 'Local branch is ahead of origin. Review/push previous work first.'
else
  [[ -z $(g ls-remote --heads origin) ]] || die "Remote is not empty but branch $BRANCH is missing. Set MUDLET_BRANCH to the intended branch."
  if g rev-parse --verify HEAD >/dev/null 2>&1; then
    die 'Local repository has commits but remote has no branch. Review previous work first.'
  fi
  g symbolic-ref HEAD "refs/heads/$BRANCH"
fi
# Normally reject reusing a version. CI retries may accept an existing tag only
# when its immutable package contents, version and checksum match this source.
if g show-ref --verify --quiet "refs/tags/$TAG"; then
  [[ ${MUDLET_ALLOW_EXISTING:-0} == 1 ]] || die "Tag $TAG already exists. Bump ArkadiaBot.version; never overwrite a release."
  [[ $(g ls-remote --tags origin "refs/tags/$TAG" | cut -f1) == "$(g rev-parse "refs/tags/$TAG")" ]] || die "Existing tag is not the remote tag."
  g merge-base --is-ancestor "refs/tags/$TAG^{commit}" "$remote_branch" || die "Existing tag is not on distribution branch."
  mkdir -p "$work/existing"
  for file in "$ASSET" VERSION SHA256SUMS; do g show "refs/tags/$TAG:$file" > "$work/existing/$file"; done
  cmp -- "$work/VERSION" "$work/existing/VERSION" || die "Existing tag has a different VERSION."
  [[ $(cat "$work/existing/SHA256SUMS") == "$(cd "$work/existing" && sha256sum "$ASSET")" ]] || die "Existing tag checksum differs."
  python3 - "$work/$ASSET" "$work/existing/$ASSET" <<'PYZIP'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as a, zipfile.ZipFile(sys.argv[2]) as b:
    names = ['ArkadiaBot.xml', 'config.lua']
    assert sorted(a.namelist()) == sorted(b.namelist()) == names
    assert all(a.read(n) == b.read(n) for n in names), 'Existing package differs from current source; do not overwrite'
PYZIP
  echo "Distribution tag $TAG already contains this version. No duplicate publication."
  echo "Check existing Release: https://github.com/$REPO/releases/tag/$TAG"
  exit 0
fi
# A remote check also catches tags not present in the local checkout.
remote_tag=$(g ls-remote --tags origin "refs/tags/$TAG")
[[ -z "$remote_tag" ]] || die "Tag $TAG already exists on origin."
# Do not make an older client the latest release by accident.
g tag --list 'v*' | python3 -c '
import re, sys
current = tuple(map(int, sys.argv[1].split(".")))
for line in sys.stdin:
    tag = line.strip()
    if re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        if tuple(map(int, tag[1:].split("."))) >= current:
            sys.exit("New version must be greater than existing tag " + tag)
' "$VERSION"

# Publish only the package, its metadata and the managed release workflow.
# Include the workflow in the tagged commit, including the first release.
workflow_path=.github/workflows/release.yml
for file in "$ASSET" VERSION SHA256SUMS; do install -m 644 "$work/$file" "$DEST/$file"; done
mkdir -p "$DEST/.github/workflows"
install -m 644 "$WORKFLOW" "$DEST/$workflow_path"
g add -- "$ASSET" VERSION SHA256SUMS "$workflow_path"
g diff --cached --quiet && die 'No package changes to commit.'
g commit -m "Release ArkadiaBot $TAG" -- "$ASSET" VERSION SHA256SUMS "$workflow_path"
g tag -a "$TAG" -m "ArkadiaBot $TAG"
# All-or-nothing publication of branch and tag; never force push.
if ! g push --atomic origin "HEAD:refs/heads/$BRANCH" "refs/tags/$TAG:refs/tags/$TAG"; then
  printf 'Push failed. Local commit and tag retained; review them before retrying.\n' >&2
  exit 1
fi
printf 'Tag %s pushed. GitHub Actions will create the Release (check its result).\n' "$TAG"
printf 'Actions: https://github.com/%s/actions\n' "$REPO"
printf 'Release: https://github.com/%s/releases/tag/%s\n' "$REPO" "$TAG"
