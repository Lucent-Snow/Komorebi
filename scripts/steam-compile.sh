#!/bin/bash
set -euo pipefail
export LC_ALL=C
mode=$1
src=$2
dest=$3
common=(-Iinclude -Iwine/include -Ilsteam -D__WINESRC__ -DSTEAM_API_EXPORTS -Dprivate=public -Dprotected=public -O1 -g0 -fno-strict-aliasing)
if [[ $mode == unix ]]; then
    exec clang++ -arch x86_64 -std=c++17 -include wchar.h -DNOMINMAX -DWINE_UNIX_LIB -fvisibility=hidden -fPIC -fasynchronous-unwind-tables "${common[@]}" -c "$src" -o "$dest"
else
    case "$mode" in
      x64) target=x86_64-w64-windows-gnu ;;
      x86) target=i686-w64-windows-gnu ;;
      *) exit 2 ;;
    esac
    exec clang -target "$target" -std=gnu11 -isystem wine/include/msvcrt -D__WINE_PE_BUILD -D__WINE__ -D__WINE_USE_MSVCRT -D_UCRT -fno-stack-protector -fno-builtin "${common[@]}" -c "$src" -o "$dest"
fi
