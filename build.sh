#!/bin/bash
# build.sh — build every day as a static linux/amd64 binary into dist/day-XX,
# ready to be uploaded to https://www.arnaudmorin.fr/d/ (the userdata scripts fetch them from there).
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p dist
for dir in day-*/; do
  day=${dir%/}
  [ -f "$day/go.mod" ] || continue
  echo "🔨 $day"
  (cd "$day" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "../dist/$day" .)
done
(cd dist && sha256sum day-* > SHA256SUMS)
echo "🎁 $(ls dist | grep -c '^day-') binaries in dist/, upload them with: rsync -av dist/ <server>:<path>/d/"
