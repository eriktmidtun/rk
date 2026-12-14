# Sourced, hidden, at the start of demo.tape: the made-up home folder from setup.sh, rk's
# completion, and a prompt with only the folder (fish's default adds user@host).
set -gx HOME /home/demo
set -gx RK_HOME /home/demo
sh /opt/rk/setup.sh
rk completion fish | source
set -g fish_greeting
# A fresh fish only gets its colors on its first interactive start, which this skips.
fish_config theme choose "fish default"
set -g fish_prompt_pwd_dir_length 0
function fish_prompt
    set_color $fish_color_cwd
    echo -n (prompt_pwd)
    set_color normal
    echo -n '> '
end
cd ~
clear
