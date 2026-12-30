#!/bin/bash
# Build only. Set LLVM_MINGW_BIN to the verified llvm-mingw bin directory
# (tested with clang 23.1.8) or place its target drivers on PATH.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
export TMPDIR="$PWD/build"
for target in i686 x86_64; do
    bits=32
    if [[ $target == x86_64 ]]; then bits=64; fi
    compiler="${LLVM_MINGW_BIN:+$LLVM_MINGW_BIN/}$target-w64-mingw32-clang"
    "$compiler" -std=c17 -Os -Wall -Wextra -Werror -ffreestanding -nostdlib -mwindows \
        -Wl,--entry,steamcheck_entry,--no-insert-timestamp -s \
        host/steamcheck.c -lkernel32 -o "build/steamcheck$bits.exe"
done

compiler="${LLVM_MINGW_BIN:+$LLVM_MINGW_BIN/}x86_64-w64-mingw32-clang"
"$compiler" -std=c17 -Os -Wall -Wextra -Werror -municode -mwindows \
    -Wl,--no-insert-timestamp -s host/steam-session.c -ladvapi32 -o build/steam-session.exe
