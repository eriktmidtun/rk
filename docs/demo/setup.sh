# Sourced, hidden, at the start of demo.tape: a made-up home folder, so nothing in the
# recording comes from the machine that runs it.
export HOME=/home/demo RK_HOME=/home/demo
mkdir -p ~/code/webshop ~/code/api ~/code/docs-site ~/work/globex/billing ~/Documents ~/Downloads
git config --global user.name demo
git config --global init.defaultBranch main
rk setup --yes --from /opt/rk/kits >/dev/null
# Two accounts, each with a default secret source that sbx would resolve on the host.
rk identity create acme-max --ref "op://Acme/Claude Max/credential" >/dev/null 2>&1
rk identity create personal --command "bw get password claude-personal" >/dev/null 2>&1
. /usr/share/bash-completion/bash_completion
. <(rk completion bash)
bind 'set show-all-if-ambiguous on'   # one Tab lists the matches, so the recording shows them
cd ~
export PS1='\w $ '
clear
