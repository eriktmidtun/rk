#!/bin/bash
# Runs hide-paths.sh against a scratch folder in the workspace and checks what the
# sandbox sees. Run inside a sandbox from a workspace folder; needs sudo.
# Usage: kits/hide-paths/test.sh [folder inside the workspace mount]
set -u

script=$(cd "$(dirname "$0")" && pwd)/content/hide-paths.sh
command -v mount >/dev/null || { echo "mount is not installed; run: sudo SBX_HIDE_PATHS=x sh $script --install" >&2; exit 1; }
ws=$(mktemp -d "${1:-$PWD}/.hide-paths-test.XXXXXX")
pass=0 fail=0

cleanup() {
  for m in secret .env nested/deep "with space"; do
    mountpoint -q "$ws/$m" 2>/dev/null && sudo umount "$ws/$m"
  done
  rm -rf "$ws"
}
trap cleanup EXIT

check() {
  if eval "$2"; then pass=$((pass + 1)); echo "ok   $1"
  else fail=$((fail + 1)); echo "FAIL $1"; fi
}

mkdir -p "$ws/secret/sub" "$ws/nested/deep" "$ws/visible" "$ws/with space"
echo hemmelig >"$ws/secret/sub/key.txt"
echo TOKEN=abc >"$ws/.env"
echo dyp >"$ws/nested/deep/f"
echo synlig >"$ws/visible/f"
echo mellomrom >"$ws/with space/f"

hide() { sudo env SBX_HIDE_PATHS="$1" WORKSPACE_DIR="$ws" sh "$script"; }

check "empty SBX_HIDE_PATHS does nothing" 'hide "" && ! mountpoint -q "$ws/secret"'

hide "secret, .env
nested/deep/,with space,missing" >/dev/null 2>&1
rc=$?
check "unknown path does not fail the run" '[ $rc -eq 0 ]'

check "hidden folder is empty"        '[ -z "$(ls -A "$ws/secret")" ]'
check "hidden file is unreadable"     '[ ! -e "$ws/secret/sub/key.txt" ]'
check "agent cannot write into it"    '! touch "$ws/secret/new" 2>/dev/null'
check "root cannot write into it"     '! sudo touch "$ws/secret/new" 2>/dev/null'
check "hidden .env reads empty"       '[ -z "$(cat "$ws/.env")" ]'
check "hidden .env is read-only"      '! sudo sh -c "echo x > \"$ws/.env\"" 2>/dev/null'
check "trailing slash and nesting"    '[ -z "$(ls -A "$ws/nested/deep")" ]'
check "path with a space"             '[ -z "$(ls -A "$ws/with space")" ]'
check "other folders still visible"   '[ "$(cat "$ws/visible/f")" = synlig ]'
check "masks survive a new shell"     'bash -c "[ -z \"\$(ls -A \"$ws/secret\")\" ]"'

check "running again is a no-op"      'hide "secret,.env" >/dev/null 2>&1 && [ "$(grep -c " $ws/secret " /proc/mounts)" -eq 1 ]'
check ".. is refused"                 '! hide "visible/../secret" 2>/dev/null'

sudo umount "$ws/secret" "$ws/.env"
check "host files untouched"          '[ "$(cat "$ws/secret/sub/key.txt")" = hemmelig ] && [ "$(cat "$ws/.env")" = TOKEN=abc ]'

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
