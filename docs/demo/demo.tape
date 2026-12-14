# The README demo. docs/demo/record.sh runs this in Docker, with a made-up home folder
# (setup.sh) and a stand-in sbx that never starts a sandbox, then burns in the captions.
# Each "# caption:" shows from where it stands until the next one, so put it just before the
# key that brings up the step it describes.
Output demo.mp4
Require rk

Set Shell bash
Set FontSize 16
Set Width 1000
Set Height 800
Set Padding 24
Set TypingSpeed 90ms
Set Theme "Catppuccin Mocha"

Hide
Type "source /opt/rk/setup.sh" Enter
Sleep 1s
Show

# caption: A tenant per client, with its own folders and accounts
Sleep 1.5s
Type "rk tenants new acme" Sleep 600ms
# caption: Its workspaces folder: sandboxes can only mount folders inside it
Enter Sleep 3s
Type "/" Sleep 500ms Type "code" Sleep 1.8s
# caption: Its definitions live in a git repo that no sandbox ever sees
Enter Sleep 3.5s
# caption: The first tenant becomes the default
Enter Sleep 2.8s
# caption: Two starter sandboxes: the whole folder, and one for web research
Enter Sleep 3.5s
Enter Sleep 3s

# caption: Now a sandbox for one repository
Type "clear" Enter
Sleep 1s
Type "rk new" Sleep 600ms
# caption: Every step is prefilled: Enter accepts it
Enter Sleep 1.8s
Enter Sleep 1.2s
Enter Sleep 1.2s
# caption: Type to find the repository
Enter Sleep 1.5s
Type "web" Sleep 1.5s
# caption: Names are suggested, and yours to change
Enter Sleep 1.5s
Ctrl+U Sleep 500ms Type "claude-webshop" Sleep 1.2s
# caption: Kits add settings and tools; claude-history keeps the agent’s conversations
Enter Sleep 2s
Down Sleep 800ms Type "x" Sleep 2s
# caption: Pick the Claude account this client pays for
Enter Sleep 3s
# caption: A plain sbxenv.yaml: sbx resolves the 1Password secret on the host
Enter Sleep 5s
# caption: Start it now, or later with rk run
Enter Sleep 3s
Type "n" Sleep 2.5s

# caption: rk ls: every sandbox, with its tenant and account
Type "clear" Enter
Type "rk ls" Sleep 600ms Enter
Sleep 3s
# caption: rk identity ls: each account, where its secret comes from, and who uses it
Type "rk identity ls" Sleep 600ms Enter
Sleep 5s
