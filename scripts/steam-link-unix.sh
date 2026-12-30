#!/bin/bash
set -euo pipefail
out=dist/x86_64-unix/lsteamclient.so
count=$(awk '$1 ~ /^[[:alnum:]_]+\.cpp$/ {n++} END{print n}' lsteam/Makefile.in)
files=(obj/unix/*.o)
[[ ${#files[@]} -eq $count ]]
clang++ -arch x86_64 -dynamiclib -Wl,-install_name,@rpath/lsteamclient.so -Wl,-headerpad_max_install_names -Wl,-exported_symbol,___wine_unix_call_funcs -Wl,-exported_symbol,___wine_unix_call_wow64_funcs -o "$out" "${files[@]}" obj/ntdll.so
install_name_tool -change ntdll.so @loader_path/ntdll.so "$out"
otool -L "$out"
nm -gU "$out"
# dyld requires LC_UUID. Preserve ld's deterministic UUID in the unsigned module.
otool -l "$out" >tmp/macho.txt
grep -q 'cmd LC_UUID$' tmp/macho.txt
if grep -q 'cmd LC_CODE_SIGNATURE$' tmp/macho.txt; then
    echo "expected an unsigned x86_64 Unix module" >&2
    exit 1
fi
