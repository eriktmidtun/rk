#!/bin/sh
# Hides workspace paths from the sandbox by mounting over them inside the VM.
# The host files are untouched. Run as root. Safe to run more than once.
#
# SBX_HIDE_PATHS: comma- or newline-separated paths, relative to WORKSPACE_DIR or absolute.
# A folder gets an empty read-only tmpfs over it, a file an empty read-only file.
#
# --install only installs mount(8): sbx runs install hooks in a separate container
# without CAP_SYS_ADMIN, so the mounts are made by the startup hook in the sandbox itself.
set -eu

paths=${SBX_HIDE_PATHS:-}
[ -n "$(printf %s "$paths" | tr -d ' ,\n')" ] || exit 0

if [ "${1:-}" = --install ]; then
  command -v mount >/dev/null 2>&1 && exit 0
  # A third-party source that fails to update must not stop mount from installing.
  apt-get update -qq >/dev/null 2>&1 || true
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq mount >/dev/null
  command -v mount >/dev/null
  exit 0
fi

command -v mount >/dev/null 2>&1 || { echo "hide-paths: mount is not installed; nothing hidden" >&2; exit 1; }

ws=${WORKSPACE_DIR:-$PWD}
# /dev/null would stay writable: a read-only mount does not stop writes to device nodes.
empty=/run/hide-paths-empty
[ -f "$empty" ] || { : >"$empty"; chmod 0444 "$empty"; }
failed=0
while IFS= read -r p; do
  p=$(printf %s "$p" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')
  [ -n "$p" ] || continue
  case "/$p/" in */../*) echo "hide-paths: refusing $p (contains ..)" >&2; failed=1; continue ;; esac
  case "$p" in /*) t=$p ;; *) t=${ws%/}/$p ;; esac
  t=${t%/}
  if mountpoint -q "$t" 2>/dev/null; then
    continue
  elif [ -L "$t" ]; then
    echo "hide-paths: skipping $t (symlink; hide its target instead)" >&2
  elif [ -d "$t" ]; then
    if mount -t tmpfs -o ro,size=4k,mode=0555 hide-paths "$t"; then echo "hide-paths: hid $t"; else failed=1; fi
  elif [ -f "$t" ]; then
    if mount --bind "$empty" "$t" && mount -o remount,bind,ro "$t"; then echo "hide-paths: hid $t"; else failed=1; fi
  else
    echo "hide-paths: skipping $t (does not exist)" >&2
  fi
done <<LIST
$(printf '%s\n' "$paths" | tr ',' '\n')
LIST
exit $failed
