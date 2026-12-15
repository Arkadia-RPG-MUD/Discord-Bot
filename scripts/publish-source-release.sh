#!/usr/bin/env bash
# Publish a verified source tag and its assets. Never move a tag or overwrite assets.
set -Eeuo pipefail
umask 077
: "${RELEASE_TAG:?}" "${RELEASE_COMMIT:?}" "${RELEASE_DIR:?}" "${GITHUB_REPOSITORY:?}" "${GH_TOKEN:?}"
[[ "$RELEASE_TAG" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
[[ "$(git rev-parse HEAD)" == "$RELEASE_COMMIT" ]]
files=(arkadiabot-linux-amd64 ArkadiaBot.mpackage VERSION SHA256SUMS)
for file in "${files[@]}"; do [[ -f "$RELEASE_DIR/$file" ]]; done
[[ "$(cat "$RELEASE_DIR/VERSION")" == "${RELEASE_TAG#v}" ]]
(cd "$RELEASE_DIR" && sha256sum --check SHA256SUMS)
# The app token is not used for source writes. GITHUB_TOKEN does not recursively
# trigger tag-push workflows: this same workflow continues to the Mudlet publish step.
gh auth setup-git --hostname github.com
ref="refs/tags/$RELEASE_TAG"
if existing=$(git rev-parse --verify "$ref^{commit}" 2>/dev/null); then
  [[ "$existing" == "$RELEASE_COMMIT" ]] || { echo "Tag $RELEASE_TAG points at another commit" >&2; exit 1; }
else
  git tag "$RELEASE_TAG" "$RELEASE_COMMIT"
fi
# Pushing an existing matching tag is a no-op; a concurrent conflicting tag fails.
git push origin "$ref:$ref"
repo="$GITHUB_REPOSITORY"
if ! state=$(gh release view "$RELEASE_TAG" --repo "$repo" --json isDraft --jq .isDraft); then
  gh release create "$RELEASE_TAG" --repo "$repo" --verify-tag --draft --title "Arkadia Bot $RELEASE_TAG" --generate-notes
  state=true
fi
assets=$(gh release view "$RELEASE_TAG" --repo "$repo" --json assets --jq '.assets[].name')
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
# A completely published release can be retried without rebuilding/overwriting
# a binary that might differ because the runner/toolchain was updated.
complete=true
for file in "${files[@]}"; do
  if grep -Fxq "$file" <<< "$assets"; then
    gh release download "$RELEASE_TAG" --repo "$repo" --pattern "$file" --dir "$tmp"
  else
    complete=false
  fi
done
if [[ "$complete" == true ]]; then
  [[ "$(cat "$tmp/VERSION")" == "${RELEASE_TAG#v}" ]]
  # Verify exactly the expected checksum lines, avoiding arbitrary paths from the manifest.
  [[ "$(cat "$tmp/SHA256SUMS")" == "$(cd "$tmp" && sha256sum arkadiabot-linux-amd64 ArkadiaBot.mpackage VERSION)" ]]
  python3 - "$tmp/ArkadiaBot.mpackage" "$RELEASE_DIR/ArkadiaBot.mpackage" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as old, zipfile.ZipFile(sys.argv[2]) as new:
    names = ['ArkadiaBot.xml', 'config.lua']
    assert sorted(old.namelist()) == sorted(new.namelist()) == names
    assert all(old.read(n) == new.read(n) for n in names), 'Existing Mudlet package differs from tagged source'
PY
else
  # Incomplete release: only upload missing assets, never clobber an existing one.
  for file in "${files[@]}"; do
    if [[ -f "$tmp/$file" ]]; then
      cmp -- "$RELEASE_DIR/$file" "$tmp/$file" || { echo "Existing asset differs: $file" >&2; exit 1; }
    fi
  done
  for file in "${files[@]}"; do
    if [[ ! -f "$tmp/$file" ]]; then
      gh release upload "$RELEASE_TAG" "$RELEASE_DIR/$file" --repo "$repo"
    fi
  done
fi
if [[ "$state" == true ]]; then
  gh release edit "$RELEASE_TAG" --draft=false --repo "$repo"
fi
gh release view "$RELEASE_TAG" --repo "$repo" --json assets,url
