#!/usr/bin/env bash
# Publish the Mudlet client to its separate distribution repository.
set -Eeuo pipefail
umask 077

SOURCE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
REPO=Arkadia-RPG-MUD/arkadia-bot-mudlet
REMOTE=${MUDLET_REMOTE:-git@github.com:${REPO}.git}
DEST=${MUDLET_RELEASE_DIR:-"$(dirname "$SOURCE")/arkadia-bot-mudlet"}
BRANCH=${MUDLET_BRANCH:-master}
sources=(mudlet/arkadia_bot.lua mudlet/arkadia_radar.lua mudlet/arkadia_mob.lua
         mudlet/arkadia_registry.lua mudlet/arkadia_bp.lua mudlet/arkadia_lg.lua
         mudlet/arkadia_updater.lua mudlet/arkadia_calendar.lua mudlet/arkadia_config.lua scripts/build-mudlet-package.py)
workflow_path=.github/workflows/release.yml
# GitHub Actions creates Releases; the publisher only uses Git credentials.
# --no-release is accepted for compatibility with the earlier publisher.
if [[ ${1:-} == --no-release ]]; then shift; fi
[[ $# -eq 0 ]] || { echo 'Usage: publish-mudlet.sh [--no-release]' >&2; exit 2; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
for cmd in git python3 flock; do command -v "$cmd" >/dev/null || die "Missing: $cmd"; done
WORKFLOW="$SOURCE/scripts/mudlet-release-workflow.yml"
[[ -f "$WORKFLOW" ]] || die 'Missing GitHub Actions workflow template.'
git check-ref-format --branch "$BRANCH" >/dev/null || die 'Invalid branch.'
[[ -f "$SOURCE/scripts/build-mudlet-package.py" ]] || die 'Run from the Arkadia Bot source repository.'
# Serialize publishing from this checkout; lock file is outside the distribution tree.
exec 9>"$SOURCE/.publish-mudlet.lock"
flock -n 9 || die 'Another Mudlet release is running.'
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

# Resolve the source version without building any binary package.
VERSION=$(python3 - "$SOURCE" <<'PYVERSION'
import re, sys
from pathlib import Path
src = Path(sys.argv[1])
v = r'(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)'
lua = re.findall(r'^ArkadiaBot\.version\s*=\s*"('+v+r')"\s*$', (src/'mudlet/arkadia_bot.lua').read_text(), re.M)
go = re.findall(r'^const Release\s*=\s*"('+v+r')"\s*$', (src/'internal/buildinfo/info.go').read_text(), re.M)
if len(lua) != 1 or lua != go:
    sys.exit('Invalid or different Go and Lua versions')
print(lua[0])
PYVERSION
)
TAG=v$VERSION
for file in "${sources[@]}"; do [[ -f "$SOURCE/$file" ]] || die "Missing source: $file"; done
printf '%s\n' "$VERSION" > "$work/VERSION"
printf 'Publishing sources for %s to %s (%s)\n' "$TAG" "$REPO" "$BRANCH"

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
# Retry only if the immutable tag contains exactly the same sources.
if g show-ref --verify --quiet "refs/tags/$TAG"; then
  [[ ${MUDLET_ALLOW_EXISTING:-0} == 1 ]] || die "Tag $TAG already exists. Bump ArkadiaBot.version; never overwrite a release."
  [[ $(g ls-remote --tags origin "refs/tags/$TAG" | cut -f1) == "$(g rev-parse "refs/tags/$TAG")" ]] || die "Existing tag is not the remote tag."
  g merge-base --is-ancestor "refs/tags/$TAG^{commit}" "$remote_branch" || die "Existing tag is not on distribution branch."
  g show "refs/tags/$TAG:VERSION" > "$work/existing-version"
  cmp -- "$work/VERSION" "$work/existing-version" || die "Existing tag has a different VERSION."
  for file in "${sources[@]}"; do
    g show "refs/tags/$TAG:$file" > "$work/existing-file" || die "Existing tag lacks source: $file"
    cmp -- "$SOURCE/$file" "$work/existing-file" || die "Existing tag differs: $file"
  done
  g show "refs/tags/$TAG:$workflow_path" > "$work/existing-workflow"
  cmp -- "$WORKFLOW" "$work/existing-workflow" || die "Existing tag has a different workflow."
  if g cat-file -e "refs/tags/$TAG:ArkadiaBot.mpackage" 2>/dev/null || g cat-file -e "refs/tags/$TAG:SHA256SUMS" 2>/dev/null; then
    die "Existing tag contains legacy generated files; use a new version."
  fi
  echo "Distribution tag $TAG already contains these sources. No duplicate publication."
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

# Publish source files and version metadata, never a package or its checksum.
# Remove old generated files in a normal commit, preserving historical tags.
for file in "${sources[@]}"; do
  mkdir -p "$DEST/$(dirname "$file")"
  install -m 644 "$SOURCE/$file" "$DEST/$file"
done
install -m 644 "$work/VERSION" "$DEST/VERSION"
mkdir -p "$DEST/.github/workflows"
install -m 644 "$WORKFLOW" "$DEST/$workflow_path"
for pattern in '*.mpackage' '/SHA256SUMS'; do
  if ! grep -Fxq "$pattern" "$DEST/.gitignore" 2>/dev/null; then
    printf '\n%s\n' "$pattern" >> "$DEST/.gitignore"
  fi
done
g rm --ignore-unmatch -- ArkadiaBot.mpackage SHA256SUMS
g add -- "${sources[@]}" VERSION "$workflow_path" .gitignore
g diff --cached --quiet && die 'No source changes to commit.'
g commit -m "Release ArkadiaBot $TAG (sources)"
g tag -a "$TAG" -m "ArkadiaBot $TAG"
# All-or-nothing publication of branch and tag; never force push.
if ! g push --atomic origin "HEAD:refs/heads/$BRANCH" "refs/tags/$TAG:refs/tags/$TAG"; then
  printf 'Push failed. Local commit and tag retained; review them before retrying.\n' >&2
  exit 1
fi
printf 'Tag %s pushed. GitHub Actions will build the package and create the Release (check its result).\n' "$TAG"
printf 'Actions: https://github.com/%s/actions\n' "$REPO"
printf 'Release: https://github.com/%s/releases/tag/%s\n' "$REPO" "$TAG"
