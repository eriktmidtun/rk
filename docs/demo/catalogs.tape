# The kit catalogs demo, in docs/kits.md. docs/demo/record.sh catalogs runs this in Docker, with
# the made-up home folder from setup.sh, a team repository of kits from catalogs-setup.sh, and the
# stand-in sbx. Captions work as in demo.tape.
Output catalogs.mp4
Require rk

Set Shell fish
Set FontSize 16
Set Width 1280
Set Height 760
Set Padding 24
Set TypingSpeed 70ms
Set Theme "Catppuccin Mocha"

Hide
Type " source /opt/rk/setup.fish; sh /opt/rk/catalogs-setup.sh; clear" Enter
Sleep 3s
Show

# caption: Your team keeps its kits in a git repository: register it once, from any git host
Sleep 1.5s
Type "rk kit catalog add acme https://github.com/acme/sbx-kits.git" Sleep 600ms
Enter Sleep 4s

# caption: Search it, and tick the kits you want
Type "clear" Enter
Type "rk kit catalog search" Sleep 600ms
Enter Sleep 3s
Down Sleep 500ms Type "x" Sleep 700ms Down Sleep 500ms Type "x" Sleep 1.5s
# caption: rk pins each kit to the commit it found, and works out its #ref and #dir
Enter Sleep 3s
# caption: It asks before sbx may load kits from the repository
Enter Sleep 3s
Type "y" Sleep 4s

# caption: rk new offers the added kits at the Kits step
Type "clear" Enter
Type "rk new" Sleep 600ms
Enter Sleep 1.5s
Enter Sleep 1s
Enter Sleep 1s
Enter Sleep 1.2s
Type "webshop" Sleep 1.2s
Enter Sleep 1.5s
Enter Sleep 2s
# caption: Tick one, as any other kit
Down Sleep 400ms Down Sleep 400ms Down Sleep 600ms Type "x" Sleep 2s
Enter Sleep 1.5s
# caption: sbxenv.yaml gets the kit's source, pinned to the commit
Enter Sleep 6s
Enter Sleep 2s
Type "n" Sleep 2s

# Off camera: someone on the team changes java-tools in the catalog.
Hide
Type " sh /opt/rk/catalogs-change.sh; clear" Enter
Sleep 2s
Show

# caption: Later, someone moves java-tools to Java 25: search shows what changed
Type "rk kit catalog search --list" Sleep 600ms
Enter Sleep 5s
# caption: rk kit update moves the pin, in rk.yaml and in every sandbox that uses the kit
Type "rk kit update" Sleep 600ms
Enter Sleep 3s
Type "y" Sleep 5s
