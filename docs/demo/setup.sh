# Sourced, hidden, at the start of demo.tape: a made-up home folder, so nothing in the
# recording comes from the machine that runs it.
export HOME=/home/demo RK_HOME=/home/demo
mkdir -p ~/code/webshop ~/code/api ~/code/docs-site ~/work/globex/billing ~/Documents ~/Downloads
git config --global user.name demo
git config --global init.defaultBranch main
rk setup --yes --from /opt/rk/kits >/dev/null
cd ~
export PS1='$ '
clear
