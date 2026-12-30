#!/bin/bash
# Called from the project root after scripts/steamcheck.sh. Never overwrite an installed version.
set -euo pipefail
umask 077
dst="${1:?new directory for Steam sidecar}"
src="${2:?absolute root of a verified offline reproduction}"
here="$(cd "$(dirname "$0")" && pwd -P)"
[[ "$src" == /* && "$dst" == /* && ! -e "$dst" && ! -L "$dst" ]] || exit 1
(cd "$src" && /bin/bash "$here/steam-verify.sh")
mkdir -m 700 "$dst"
for name in x86_64-windows i386-windows x86_64-unix; do
    mkdir -m 700 "$dst/$name"
    file=lsteamclient.dll
    if [[ "$name" == x86_64-unix ]]; then file=lsteamclient.so; fi
    /usr/bin/install -m 700 "$src/dist/$name/$file" "$dst/$name/$file"
done
/usr/bin/codesign --sign - --timestamp=none --identifier local.komorebi.lsteamclient "$dst/x86_64-unix/lsteamclient.so"
/usr/bin/codesign --verify --strict "$dst/x86_64-unix/lsteamclient.so"
ln -s "../../wow32/lib/wine/x86_64-unix/ntdll.so" "$dst/x86_64-unix/ntdll.so"
for name in steam-session.exe steamcheck32.exe steamcheck64.exe; do
    /usr/bin/install -m 700 "build/$name" "$dst/$name"
done
(cd "$dst" && /usr/bin/shasum -a 256 steam*.exe */lsteamclient.*)
