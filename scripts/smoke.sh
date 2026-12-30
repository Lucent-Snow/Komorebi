#!/bin/bash
# This test never opens a game session. Use only a synthetic header and a
# disposable profile; never search for an existing game or a default library.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "$PWD/build/smoke.XXXXXXXX")
id=
fresh=
cleanup() {
  for case_id in "$id" "$fresh"; do
    if [[ "$case_id" =~ ^[0-9a-f]{12}$ && -f ".local/plays/$case_id/case.json" ]]; then
      rm -rf -- ".local/plays/$case_id"
    fi
  done
  rm -rf -- "$work"
}
trap cleanup EXIT
mkdir "$work/fiction"
printf 'pf8' > "$work/fiction/data.pfs"
printf 'MZ' > "$work/fiction/fiction.exe"
printf 'MZ' > "$work/fiction/game.exe"
mkdir -p "$work/fiction/savedata_chs" "$work/fiction/UserData" "$work/fiction/game/saves"
for dir in savedata_chs UserData game/saves; do
  printf 'fixture' > "$work/fiction/$dir/slot"
done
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
result=$(./build/compat prepare -fresh "$work/fiction")
fresh=$(printf '%s\n' "$result" | awk 'NR==1 {print $2}')
[[ "$fresh" =~ ^[0-9a-f]{12}$ && "$fresh" != "$id" ]]
profile=".local/plays/$fresh/profile"
test -f "$profile/library.json"
for dir in savedata_chs UserData game/saves; do
  target=".local/plays/$fresh/game/fiction/$dir"
  test -d "$target"
  test ! -e "$target/slot"
  printf 'new' > "$target/slot"
  test "$(cat "$work/fiction/$dir/slot")" = fixture
  test "$(cat ".local/plays/$id/game/fiction/$dir/slot")" = fixture
done
if ./build/Komorebi.app/Contents/MacOS/Komorebi -profile "$profile" -local "$work/fiction" > "$work/import.log" 2>&1; then
  echo "不能将原件重新关联到实测书架" >&2
  exit 1
fi
grep -q '实测副本不支持重新导入' "$work/import.log"
echo 'Smoke checks passed · probe rejection, isolated profile, fresh saves, fixed association, unchanged source'
