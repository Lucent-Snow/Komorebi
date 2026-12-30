#!/bin/bash
# Run only under an empty, private build root. Never run Wine, Steam, or a target DLL.
set -euo pipefail
umask 077
if [[ $# != 5 ]]; then echo "usage: steam-build.sh PROTIUM_TGZ WINE_TGZ LLVM_TXZ CONFIG_H NTDLL_SO" >&2; exit 2; fi
kit=$(cd "$(dirname "$0")" && pwd -P)
[[ -z $(ls -A .) ]] || { echo "use an empty directory"; exit 1; }
mkdir downloads include tools obj obj/unix obj/x64 obj/x86 llvm home tmp lsteam wine dist dist/{x86_64-unix,x86_64-windows,i386-windows}
cp "$1" downloads/protium.tar.gz
cp "$2" downloads/wine.tar.gz
cp "$3" downloads/llvm.txz
cp "$4" include/config.h
cp "$5" obj/ntdll.so
cp "$kit/steam-sandbox.py" sandbox.py
cp "$kit/steam-isolated.sh" isolated
cp "$kit/steam-compile.sh" compile
cp "$kit/steam-compile-all.sh" compile-all
cp "$kit/steam-link-pe.sh" link-pe
cp "$kit/steam-link-unix.sh" link-unix
cp "$kit/steam-check_layout.py" check_layout.py
chmod 700 isolated compile compile-all link-pe link-unix
/usr/bin/shasum -a 256 -c - <<'HASH'
324e98c78266fa1f2a503a75c4cfc833786980621ef8237a560f19606b94e222  downloads/protium.tar.gz
f09e8153aa46a581d2b56a5b1363b04832070b9409d9244a68cf482b243ff14a  downloads/wine.tar.gz
b4351e7d29b9b0a706802a29e9006b0c617e06608d8d781d521d463c783bf46c  downloads/llvm.txz
342b6a96c60b195cc1bb29d2c4ed50b77b4a9a8edc357e3268f7d0cfd2fb1d47  include/config.h
dfb9d4d4d6e7fd3dc537c1bacd69cb3a6bb46ae98311bb5358df3c4eab470c3f  obj/ntdll.so
HASH
/usr/bin/python3 -I sandbox.py
./isolated /usr/bin/tar -xf downloads/protium.tar.gz -C lsteam --strip-components=2 protium-d6d00f58aebb5c980244a966925fe5a20f33a8e7/lsteamclient
./isolated /usr/bin/tar -xf downloads/wine.tar.gz -C wine --strip-components=1 wine-wine-11.0/{include,tools/winebuild,tools/tools.h,dlls/winecrt0,dlls/ntdll/ntdll.spec}
./isolated /usr/bin/tar -xf downloads/llvm.txz -C llvm --strip-components=1
# Extend the existing Apple client cases to the x86_64 macOS build.
for f in unixlib.cpp unix_steam_input_manual.cpp; do
    ./isolated /usr/bin/sed -i '' -E 's/^(#(if|elif) defined\(__APPLE__\) \&\& )defined\(__aarch64__\)$/\1(defined(__aarch64__) || defined(__x86_64__))/' "lsteam/$f"
done
./isolated clang -o tools/winebuild -O1 -Iinclude -Iwine/include -Iwine/tools/winebuild -D__WINESRC__ -DWINE_UNIX_LIB wine/tools/winebuild/*.c
./isolated ./compile-all x64 unix x86 >tmp/build.log 2>&1
./isolated ./link-pe x64
./isolated ./link-unix
./isolated ./link-pe x86
./isolated /Library/Developer/CommandLineTools/usr/bin/python3 -I check_layout.py 2>tmp/layout-warnings.log
for arch in x64 x86; do
    [[ $(grep -c '^Export {' "tmp/inspect-$arch.txt") == 74 ]]
done
/bin/bash "$kit/steam-verify.sh"
