#!/usr/bin/env bash
# Status line: model · context usage · 5h / 7d rate-limit usage and time until reset.
# Reads the status line JSON from stdin. Needs jq.

input=$(cat)

model=$(jq -r '.model.display_name // "?"' <<<"$input")
ctx=$(jq -r '.context_window.used_percentage // empty' <<<"$input")
five=$(jq -r '.rate_limits.five_hour.used_percentage // empty' <<<"$input")
five_reset=$(jq -r '.rate_limits.five_hour.resets_at // empty' <<<"$input")
week=$(jq -r '.rate_limits.seven_day.used_percentage // empty' <<<"$input")
week_reset=$(jq -r '.rate_limits.seven_day.resets_at // empty' <<<"$input")

# Seconds-until-reset as "2h13m" / "3d4h"; works the same on macOS and Linux.
until_reset() {
  local left=$(( ${1%.*} - $(date +%s) ))
  (( left <= 0 )) && { echo "now"; return; }
  local d=$(( left / 86400 )) h=$(( left % 86400 / 3600 )) m=$(( left % 3600 / 60 ))
  if (( d > 0 )); then echo "${d}d${h}h"
  elif (( h > 0 )); then echo "${h}h${m}m"
  else echo "${m}m"; fi
}

# Green < 50%, yellow < 80%, red otherwise.
color() {
  local p=${1%.*}
  if (( p < 50 )); then printf '\033[32m'
  elif (( p < 80 )); then printf '\033[33m'
  else printf '\033[31m'; fi
}

reset=$'\033[0m'
dim=$'\033[2m'
out="$model"

if [[ -n $ctx ]]; then
  out+=" ${dim}│${reset} ctx $(color "$ctx")${ctx%.*}%${reset}"
fi
if [[ -n $five ]]; then
  out+=" ${dim}│${reset} 5h $(color "$five")${five%.*}%${reset}"
  [[ -n $five_reset ]] && out+=" ${dim}↻ $(until_reset "$five_reset")${reset}"
fi
if [[ -n $week ]]; then
  out+=" ${dim}│${reset} 7d $(color "$week")${week%.*}%${reset}"
  [[ -n $week_reset ]] && out+=" ${dim}↻ $(until_reset "$week_reset")${reset}"
fi

if [[ -n $SANDBOX_NAME ]]; then
  sbx=$'\033[1;36m'"🐳 ${SANDBOX_NAME}${reset}"
  if [[ -n $CLAUDE_IDENTITY_KIT ]]; then
    sbx+=" ${dim}│${reset} "$'\033[35m'"👤 ${CLAUDE_IDENTITY_KIT}${reset}"
  else
    sbx+=" ${dim}│${reset} ${dim}👤 /login${reset}"
  fi
  [[ -n $SBX_OPEN_NETWORK ]] && sbx+=" ${dim}│${reset} "$'\033[1;31m'"open network${reset}"
  # Workspaces are virtiofs mounts with source "host"; /run/sbx holds internal ones like skills-shared.
  [[ -z $SBX_OPEN_NETWORK ]] && while read -r src mnt fstype opts _; do
    [[ $src == host && $fstype == virtiofs && $mnt != /run/* ]] || continue
    mnt=$(printf '%b' "$mnt" | sed -E 's#^/(Users|home)/[^/]+#~#')
    [[ ,$opts, == *,ro,* ]] && mnt+=" ${dim}(ro)${reset}"
    sbx+=" ${dim}│${reset} "$'\033[34m'"${mnt}${reset}"
  done < /proc/mounts

  width() { sed $'s/\033\\[[0-9;]*m//g' <<<"$1" | LC_ALL=C.UTF-8 wc -L; }
  # Claude Code indents the status line, so leave some slack or the line wraps.
  pad=$(( ${COLUMNS:-0} - 4 - $(width "$out") - $(width "$sbx") ))
  if (( pad >= 2 )); then
    out+=$(printf '%*s' "$pad" '')"$sbx"
  else
    out+=$'\n'"$sbx"
  fi
fi

printf '%s\n' "$out"
