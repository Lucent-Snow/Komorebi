#!/bin/bash
set -euo pipefail
modes=("$@")
for mode in "${modes[@]}"; do
    case "$mode" in
      unix) ext=cpp ;;
      x64|x86) ext=c ;;
      *) exit 2 ;;
    esac
    files=( $(awk -v suffix="$ext" '$1 ~ ("^[[:alnum:]_]+\\." suffix "$") { print $1 }' lsteam/Makefile.in) )
    echo "start $mode ${#files[@]} files"
    for src in "${files[@]}"; do
        dest="obj/$mode/${src%.*}.o"
        if [[ -s "$dest" && "$dest" -nt "lsteam/$src" && "$dest" -nt compile ]]; then continue; fi
        printf '%s %s\n' "$mode" "$src"
        ./compile "$mode" "lsteam/$src" "$dest" 2>>"tmp/$mode.log" || { tail -50 "tmp/$mode.log"; exit 1; }
    done
    if [[ "$mode" != unix ]]; then ./compile "$mode" wine/dlls/winecrt0/unix_lib.c "obj/$mode/wine_unix_lib.o"; fi
    echo "done $mode"
done
