#!/bin/bash
set -euo pipefail
mode=$1
case "$mode" in
x64) machine=x64;cpu=x86_64;rt=x86_64;arch=x86_64;;
x86) machine=x86;cpu=i686;rt=i386;arch=i386;;
*) exit 2;;
esac
out="dist/$arch-windows/lsteamclient.dll"
dir="obj/$mode"
lib="llvm/$cpu-w64-mingw32/lib"
for f in debug stub crt_dllmain;do ./compile "$mode" "wine/dlls/winecrt0/$f.c" "$dir/wine_$f.o";done
./tools/winebuild -b "$cpu-w64-mingw32" --dll -E lsteam/lsteamclient.spec -F lsteamclient.dll -o "$dir/spec.s" --safeseh
clang -target "$cpu-w64-windows-gnu" -c "$dir/spec.s" -o "$dir/spec.o"
if [[ "$mode" == x86 ]]; then
    # Link the i386 stack helper to Wine 11's _alloca_probe (same ABI as MinGW __alloca).
    grep -q ' -arch=i386 -norelay _alloca_probe()' wine/dlls/ntdll/ntdll.spec
    printf 'LIBRARY ntdll.dll\nEXPORTS\n_alloca_probe\n' >"$dir/probe.def"
    ./llvm/bin/llvm-dlltool -m i386 -d "$dir/probe.def" -l "$dir/probe.lib"
    helpers=(-safeseh -alternatename:__alloca=__alloca_probe "$dir/probe.lib")
else
    helpers=("llvm/lib/clang/23/lib/windows/libclang_rt.builtins-$rt.a")
fi
./llvm/bin/lld-link -dll -nodefaultlib -machine:"$machine" -entry:DllMainCRTStartup -out:"$out" -subsystem:windows -timestamp:0 -opt:noref,noicf -noimplib -nxcompat -dynamicbase "$dir"/*.o "$lib"/lib{kernel32,user32,ws2_32,ntdll,ucrtbase}.a "${helpers[@]}"
./tools/winebuild --builtin "$out"
./llvm/bin/llvm-readobj --file-headers --coff-exports --coff-imports "$out" >"tmp/inspect-$mode.txt"
