#!/bin/sh
# Run, hidden, by setup.fish at the start of demo.tape: a made-up home folder, so nothing in
# the recording comes from the machine that runs it.
set -eu
export HOME=/home/demo RK_HOME=/home/demo
mkdir -p ~/code/webshop ~/code/api ~/code/docs-site ~/work/globex/billing ~/Documents ~/Downloads
git config --global user.name demo
git config --global init.defaultBranch main
rk setup --yes --from /opt/rk/kits >/dev/null
# Two accounts, each with a default secret source that sbx would resolve on the host.
rk identity create acme-max --secret-ref "op://Acme/Claude Max/credential" >/dev/null 2>&1 || true
rk identity create personal --secret-command "bw get password claude-personal" >/dev/null 2>&1 || true
