# The README demo. Record it with docs/demo/record.sh, which runs this in Docker with a
# made-up home folder (setup.sh) and a stand-in sbx that never starts a sandbox.
Output demo.gif
Require rk

Set Shell bash
Set FontSize 16
Set Width 1000
Set Height 760
Set Padding 24
Set TypingSpeed 55ms
Set Theme "Catppuccin Mocha"

Hide
Type "source /opt/rk/setup.sh" Enter
Sleep 1s
Show

# A tenant: pick its workspaces folder, accept the rest.
Type "rk tenants new acme" Sleep 400ms Enter
Sleep 1.5s
Type "/" Sleep 300ms Type "code" Sleep 1s
Enter Sleep 1s
Enter Sleep 1s
Enter Sleep 1s
Enter Sleep 2s

# A sandbox for one repository.
Type "clear" Enter
Type "rk new" Sleep 400ms Enter
Sleep 1.5s
Enter Sleep 700ms
Enter Sleep 700ms
Enter Sleep 1s
Type "web" Sleep 800ms
Enter Sleep 1s
Ctrl+U Sleep 300ms Type "claude-webshop" Sleep 600ms
Enter Sleep 1.2s
Down Sleep 500ms Type "x" Sleep 800ms
Enter Sleep 1.5s
Sleep 1.2s
Enter Sleep 1.5s
Enter Sleep 1.5s
Type "n" Sleep 1.5s

Type "clear" Enter
Type "rk ls" Sleep 400ms Enter
Sleep 2.5s
Type "rk identity ls" Sleep 400ms Enter
Sleep 3.5s
