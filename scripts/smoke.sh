#!/bin/bash
# This test never opens a game session. Use only a synthetic header and a
# disposable profile; never search for an existing game or a default library.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "$PWD/build/smoke.XXXXXXXX")
id=
cleanup() {
  if [[ "$id" =~ ^[0-9a-f]{12}$ && -f ".local/plays/$id/case.json" ]]; then
    rm -rf -- ".local/plays/$id"
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
mkdir "$work/fiction"
printf 'pf8' > "$work/fiction/data.pfs"
printf 'MZ' > "$work/fiction/fiction.exe"
printf 'MZ' > "$work/fiction/game.exe"
./build/compat scan -probe "$work/fiction" | grep -q rejected
result=$(./build/compat prepare "$work/fiction")
id=$(printf '%s\n' "$result" | awk 'NR==1 {print $2}')
[[ "$id" =~ ^[0-9a-f]{12}$ ]]
test -f ".local/plays/$id/profile/library.json"
printf 'changed' > ".local/plays/$id/game/fiction/data.pfs"
test "$(cat "$work/fiction/data.pfs")" = pf8
if ./build/compat report -id v999999999 -lang ja -edition trial -patch none \
    -route native -pass title "$id" > "$work/invalid.log" 2>&1; then
  echo "未运行的副本不能生成通过记录" >&2
  exit 1
fi
grep -q '没有 native 启动记录' "$work/invalid.log"
echo 'Smoke checks passed · probe rejection, isolated profile, unchanged source'
