#!/bin/bash
# Integration test with the same three arguments as install, using a disposable HOME.
set -euo pipefail
[[ $# == 3 ]]
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
export HOME="$sandbox/test home"
base="$HOME/Library/Application Support/Komorebi"
runtime="$base/Runtimes/wow32"
dll="lib/wine/x86_64-windows/wow64cpu.dll"
original="$1/Contents/Resources/wine/$dll"
before=$(shasum -a 256 "$original")
run() { /usr/bin/python3 scripts/wine32.py "$@"; }
reject() { if run "$@"; then echo "Unexpected success: $1" >&2; exit 1; fi; }
mkdir -p "$base/Wine/wow32" "$base/Wine/default"
echo fixture > "$base/Wine/wow32/save"
echo other > "$base/Wine/default/save"
reject install "$1" /dev/null "$3"
[[ ! -e "$runtime" ]]
run install "$@"
run verify
reject install "$@"
mkdir "$runtime.disabled"
reject disable
rmdir "$runtime.disabled"
run disable
reject verify
mv "$runtime.disabled" "$runtime"
run verify
echo damaged >> "$runtime/$dll"
reject verify
[[ "$(shasum -a 256 "$original")" == "$before" ]]
[[ "$(cat "$base/Wine/wow32/save")" == fixture ]]
[[ "$(cat "$base/Wine/default/save")" == other ]]
