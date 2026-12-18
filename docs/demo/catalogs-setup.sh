#!/bin/sh
# Run, hidden, at the start of catalogs.tape after setup.fish: a made-up team repository of kits,
# github.com/acme/sbx-kits, kept in the container. git's insteadOf sends rk's fetches there, so
# the recording needs no network and always shows the same kits.
set -eu
export HOME=/home/demo RK_HOME=/home/demo
repo=/srv/git/acme/sbx-kits.git
work=/tmp/sbx-kits

kit() { # kit <folder> <kind> <displayName> <description> [extra yaml]
  mkdir -p "$work/$1"
  cat > "$work/$1/$1.yaml" <<YAML
# syntax=docker/sandbox-kit:3
schemaVersion: "3"
kind: $2
version: "1.0.0"
displayName: $3
description: $4
${5:-}
YAML
}

git config --global user.email demo@example.com
mkdir -p "$work"
git -C "$work" init -q -b main
kit java-tools mixin "Java 21, Maven and Gradle" "JDK 21 with Maven and Gradle, and the team's Maven mirror"
kit node-tools mixin "Node 24 and pnpm" "Node.js 24 with pnpm and the team's npm registry"
kit aws-cli mixin "AWS CLI" "AWS CLI v2 with the team's SSO profiles"
kit npm-token mixin "Acme npm token" "Token for the team's private npm registry" "capabilities:
  - type: com.docker.sandbox/credential@1"
kit postgres workload "Postgres" "A sandbox running Postgres 17"
mkdir -p "$work/old-proxy"
printf 'schemaVersion: "2"\nkind: mixin\n' > "$work/old-proxy/spec.yaml"
git -C "$work" add -A
git -C "$work" commit -q -m "Team kits"

mkdir -p "$(dirname "$repo")"
git clone -q --bare "$work" "$repo"
git -C "$repo" config uploadpack.allowFilter true
git -C "$repo" config uploadpack.allowAnySHA1InWant true
git config --global url."file://$repo".insteadOf https://github.com/acme/sbx-kits.git

rk tenants new acme --yes --workspaces ~/code >/dev/null
