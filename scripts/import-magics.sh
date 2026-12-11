#!/bin/sh
set -eu
out=${MAGIC_CATALOG_FILE:-data/magics_data.json}
mkdir -p "$(dirname "$out")"
tmp=$(mktemp "${out}.XXXXXX")
trap 'rm -f "$tmp"' EXIT HUP INT TERM
if [ "$#" -gt 0 ]; then cp "$1" "$tmp"; else curl --fail --location --silent --show-error --max-time 60 https://raw.githubusercontent.com/tjurczyk/arkadia-data/master/magics_data.json -o "$tmp"; fi
python3 - "$tmp" <<'PY'
import sys,json
with open(sys.argv[1]) as f: d=json.load(f)
if d.get('version') != 2 or not isinstance(d.get('magics'),dict) or not d['magics']: raise SystemExit('Nieprawidłowy katalog magii')
print('Przedmioty magiczne:',len(d['magics']))
PY
chmod 644 "$tmp"
mv "$tmp" "$out"
