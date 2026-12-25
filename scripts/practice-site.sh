#!/bin/sh
# Build the standalone site only from fresh fictional fixtures.
set -eu
cd "$(dirname "$0")/.."
mkdir -p .cache/judge-site
out=$(mktemp -d .cache/practice.XXXXXX)
mkdir "$out/league"
go run ./cmd/practice "$out/league"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$out/league/engine.wasm" ./cmd/browser
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
cp "$(go env GOROOT)/LICENSE" "$out/GO-LICENSE.txt"
cp web/practice.js "$out/"
cp LICENSE "$out/LICENSE.txt"
touch "$out/.nojekyll"
npm --prefix web run build -- --mode practice --base ./ --outDir "../$out/ui"
cp -R "$out/ui/." "$out/"
mv "$out/ui" "$out.ui"
if grep -Eq 'Historical test on 377 games|6 calls in 294 tests' "$out"/assets/*.js; then
  echo "Historical audit unexpectedly present in practice build" >&2
  exit 1
fi
sed '/<head>/a\
    <script src="./wasm_exec.js"></script><script src="./practice.js"></script>
' "$out.ui/index.html" > "$out/index.html"
if [ -d .cache/judge-site/dist ]; then
  # Preserve the prior bundle outside the publish directory.
  mv .cache/judge-site/dist "$out.previous"
fi
mv "$out" .cache/judge-site/dist
python3 scripts/verify_practice.py
