#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -m)" == arm64 ]] || { echo "需要 Apple Silicon" >&2; exit 1; }
core="${CORE_DIR:-build/deps/core17}"
lib=libshinki_emu_art3m1s_core.dylib
test -f "$core/$lib" || { echo "请先运行 bash scripts/fetch-core.sh" >&2; exit 1; }
echo "4b04797b80a3b5322ac1ec1fab67e7143a442b3d97ea77e8ffdb1e1df5586307  $core/$lib" | shasum -a 256 --check
mkdir -p build
staging=$(mktemp -d "$PWD/build/pack.XXXXXX")
dest="$staging/Komorebi.app"
bundle="$dest/Contents"
res="$bundle/Resources"
mkdir -p "$bundle/MacOS" "$bundle/Helpers" "$res/Art3m1s"
cp assets/Info.plist "$bundle/"
bash scripts/revision.sh > "$res/REVISION"
plutil -lint "$bundle/Info.plist"
go build -trimpath -ldflags="-s -w" -o "$bundle/MacOS/Komorebi" ./cmd/komorebi
go run ./cmd/icon build/Komorebi.iconset
iconutil --convert icns build/Komorebi.iconset --output "$res/Komorebi.icns"
cp -R LICENSES "$res/Licenses"
for module in github.com/ebitengine/purego github.com/go-text/typesetting golang.org/x/image golang.org/x/text golang.org/x/net github.com/egoist/mygo; do
  root=$(go list -m -f '{{.Dir}}' "$module")
  if [[ "$module" == github.com/egoist/mygo ]]; then
    cp "$root/internal/shader/LICENSE" "$res/Licenses/MyGo-shader"
  elif [[ -s "$root/LICENSE" ]]; then
    cp "$root/LICENSE" "$res/Licenses/${module##*/}"
    if [[ -f "$root/harfbuzz/LICENSE" ]];then cp "$root/harfbuzz/LICENSE" "$res/Licenses/harfbuzz";fi
  fi
done
cp "$(go env GOROOT)/LICENSE" "$res/Licenses/Go"
cp "$core/$lib" "$core/core.json" "$res/Art3m1s/"
cp -R "$core/licenses" "$res/Art3m1s/"
bash scripts/host.sh -o "$bundle/Helpers/KomorebiPlayer"
codesign --force --sign - --identifier local.komorebi.player "$bundle/Helpers/KomorebiPlayer"
codesign --force --sign - "$dest"
codesign --verify --deep --strict --verbose=2 "$dest"
"$bundle/MacOS/Komorebi" -verify
# A previous build is only replaced after the new bundle has passed checks.
if [[ -e build/Komorebi.app ]]; then
 test "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' build/Komorebi.app/Contents/Info.plist)" = "local.komorebi.library"
 mv build/Komorebi.app "$staging/Previous.app"
fi
mv "$dest" build/Komorebi.app
if [[ -d "$staging/Previous.app" ]]; then
 python3 -c 'import sys,shutil;shutil.rmtree(sys.argv[1])' "$staging/Previous.app"
fi
rmdir "$staging"
du -sh build/Komorebi.app
