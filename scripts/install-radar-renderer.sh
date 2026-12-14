#!/usr/bin/env bash
# Download upstream prebuilt ES modules, without npm, Node or a build step.
set -Eeuo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
mkdir -p vendor
if [[ -e vendor/radar ]]; then
  echo 'vendor/radar already exists; move it aside explicitly to reinstall.' >&2
  exit 1
fi
work=$(mktemp -d "$PWD/vendor/.radar.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
fetch() {
  local name=$1 version=$2 entry=$3
  local url="https://registry.npmjs.org/$name/-/$name-$version.tgz"
  mkdir -p "$work/modules/$name"
  curl --fail --silent --show-error --location --proto '=https' --max-time 120 --retry 2 "$url" -o "$work/package.tgz"
  tar -xzf "$work/package.tgz" -C "$work/modules/$name" --strip-components=1 --no-same-owner --no-same-permissions
  test -s "$work/modules/$name/$entry"
  printf '%s@%s\n' "$name" "$version"
}
fetch mudlet-map-renderer 3.3.0 dist/index.mjs
fetch mudlet-map-binary-reader 2.0.0 dist/index.js
fetch konva 10.2.4 lib/index.js
fetch qtdatastream-web 0.0.1 dist/index.js
test -s "$work/modules/qtdatastream-web/dist/src/types.js"
# Do not overwrite an existing working installation implicitly.
if [[ -e vendor/radar ]]; then
  echo 'vendor/radar already exists; move it aside explicitly to reinstall.' >&2
  exit 1
fi
mv "$work/modules" vendor/radar
printf 'Renderer installed in vendor/radar (no npm or Node.js required).\n'
