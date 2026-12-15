#!/bin/sh
# Regenerates internal/parser/regionwords.go from models/wilayah/wilayah.csv.
# The region name words feed the generic word-space restoration in
# internal/parser/normalize.go (restoreSpaces). Run from the repo root:
#   tools/gen-parser-words.sh
set -e
python3 - "$@" <<'PY'
import csv, sys
csv_path = sys.argv[1] if len(sys.argv) > 1 else 'models/wilayah/wilayah.csv'
out_path = sys.argv[2] if len(sys.argv) > 2 else 'internal/parser/regionwords.go'
words = set()
prefixes = {'PROVINSI', 'KABUPATEN', 'KAB', 'KOTA', 'ADMINISTRASI', 'ADM'}
for row in csv.DictReader(open(csv_path)):
    for w in row['nama'].replace('"', '').split():
        w = w.upper()
        if w not in prefixes:
            words.add(w)
lines = []
cur = '\t'
for w in sorted(words):
    tok = '"%s", ' % w
    if len(cur) + len(tok) > 96:
        lines.append(cur.rstrip())
        cur = '\t' + tok
    else:
        cur += tok
lines.append(cur.rstrip())
body = '\n'.join(lines)
src = '''// Code generated from models/wilayah/wilayah.csv by tools/gen-parser-words.sh;
// DO NOT EDIT by hand. Regenerate with that script.
package parser

// regionNameWords are the words of the official wilayah names (province,
// regency/city, district and village names), excluding the administrative
// prefixes, from the owner-approved source dataset used by the validation
// package. Only place names: never person data.
var regionNameWords = []string{
%s
}
''' % body
open(out_path, 'w').write(src)
PY
