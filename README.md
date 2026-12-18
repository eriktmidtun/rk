# rake (rk)

> in a zen sand garden, the rake keeps the patterns apart.

[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/), made easy, with your data kept apart.
Split your work into **tenants**, such as a client, an employer or your own projects:

- **Effortless sandboxes.** `rk new` sets one up in a few questions, and `rk run` starts it from any folder.
  `rk identity` adds an LLM account in one command, and kits are shared across tenants and picked from a list.
- **Kits from git catalogs.** Register your team's git repository of kits once, from any git
  host, then search it and tick the kits you want. rk works out each kit's `#ref` and `#dir`,
  pins it, and tells you when it changes.
- **Separated data.** Tenants never share folders, and no sandbox can mount another tenant's files.
- **Separated subscriptions.** Each tenant runs on its own Claude accounts.
- **Plain sbx.** rk writes ordinary `sbxenv.yaml` files, so `sbx env run` works without it.

![rk tenants new picks a workspaces folder; rk new writes a sandbox for one repository with its own Claude account; rk ls lists two tenants, and rk run Tab completion offers only the current tenant's sandboxes](docs/demo/demo.gif)

[Install](#install) • [Quick start](#quick-start) • [Usage](#usage) • [Configuration](#configuration) • [Documentation](#documentation)

> [!NOTE]
> rk only sets up sandboxes for Claude Code for now. Other sbx agents are not supported yet.

## How it works

```
~/.config/rk/rk.yaml           tenants: name, workspaces folder, definitions folder
~/code/                        a workspaces folder: your code; sandboxes mount folders in here
~/sandboxes/<tenant>/          a definitions folder: a git repo of definitions, never mounted
  <sandbox>/sbxenv.yaml        one sbx definition per sandbox
  kits/  templates/            kits and image templates for this tenant only
~/.sbx/kits/                   kits shared by every tenant
```

- **Which tenant:** rk works out the tenant from the folder you're in, so `rk` on its own lists
  that tenant's sandboxes. Outside every tenant's folders it lists all of them, and `rk new`
  uses the `default` tenant.
- **Names:** rk names a sandbox after the folder it mounts, as `<agent>-<folder>-<tenant>`, such
  as `claude-billing-globex`. A sandbox for the whole workspaces folder is called `workspace`
  in place of the folder, and one for the web `web`. The default tenant's names leave the
  tenant out. You can change each name, or the pattern in
  `~/.config/rk/rk.yaml`. Names only have to be unique.
- **Folders:** you choose each tenant's workspaces folder. Its definitions go in
  `~/sandboxes/<tenant>` unless you choose another folder or set another default.

## Install

You need [sbx](https://docs.docker.com/ai/sandboxes/) and git. Docker is only needed for
`rk template build`. Install rk one of these ways, then run `rk setup` to install its shared
kits into `~/.sbx/kits`:

| How | Command |
| --- | --- |
| Go 1.27 or later (recommended) | `go install github.com/eriktmidtun/rk/cmd/rk@latest` |
| From a clone, with [mise](https://mise.jdx.dev) | `git clone https://github.com/eriktmidtun/rk.git && cd rk && mise install && mise run install` |
| Homebrew, on Linux | `brew install eriktmidtun/tap/rk` |

> [!WARNING]
> Homebrew on macOS is not recommended yet. rk is not signed and notarized with an Apple
> Developer ID, so macOS blocks the Homebrew build until you remove its quarantine flag, after
> every install and upgrade. Use `go install` until rk is signed.

Built from a clone, `rk setup` links the kits instead of copying them, so editing a kit in
the clone changes it for every sandbox. Then check your setup:

```console
$ rk doctor
ok   found sbx
ok   found git
ok   found docker
ok   found editor nvim ($VISUAL, $EDITOR or nvim)
ok   sbx 0.56.0 is a version rk is tested with
...
```

`rk doctor` warns if your sbx version hasn't been tested with rk, or a newer rk is out.

### Upgrade

`rk version` shows your version, the sbx versions it's tested with, and whether a newer rk is
out, with the command that upgrades it. After upgrading, run `rk setup` to update the kits.
rk only contacts GitHub when you run `rk version` or `rk doctor`, and `--offline` skips it.

## Quick start

Register a tenant. `rk tenants new` asks for its workspaces folder, offering the folders in
your home folder (type `/` to filter), and for its definitions folder. It then writes two
starter definitions: one that mounts the whole workspaces folder, and one with no workspace
and an open network for web research. The first tenant becomes the default. With the
answers given as flags:

```console
$ rk tenants new acme --yes --workspaces ~/code
✓ Tenant      acme
✓ Workspaces  ~/code
✓ Definitions ~/sandboxes/acme
✓ Default     yes
initialised git repo in ~/sandboxes/acme
registered acme in ~/.config/rk/rk.yaml
created ~/sandboxes/acme/claude-workspace
created ~/sandboxes/acme/claude-web
```

Add a sandbox for one repository. Without `--yes`, `rk new` asks each question with the
default already filled in, and at the end asks whether to start the sandbox now. Run from
inside a repository, it picks that one:

```console
$ cd ~/code/webshop
$ rk new --yes
✓ Agent       claude
✓ Tenant      acme
✓ Kind        workspace
✓ Workspace   ~/code/webshop
✓ Name        claude-webshop
✓ Kits        claude-home
✓ Account     log in inside the sandbox
✓ Template    none
created ~/sandboxes/acme/claude-webshop
start it with: rk run claude-webshop
```

Run it, or add `--run` to `rk new`. `rk run` creates the sandbox the first time and attaches
to it:

```sh
rk run claude-webshop
rk                       # or pick from a list of this tenant's sandboxes
```

## Usage

```
rk [<sandbox>] [sbx env run flags] [-- <args>]
rk <command> [<args>]
```

### Pick and run a sandbox

```sh
rk                    # pick one of this folder's tenant's sandboxes, most recently used first
rk --all              # pick from every tenant's
rk run claude-web     # by name, from any folder
rk shell claude-web   # a login shell in a running sandbox
```

`rk run` passes extra flags, and anything after `--`, on to `sbx env run`. `rk plan`, `rk create`
and `rk exec` pass to their `sbx env` counterparts in the same way.

### Add a second tenant

```console
$ rk tenants new globex --yes --workspaces ~/work/globex
✓ Tenant      globex
✓ Workspaces  ~/work/globex
✓ Definitions ~/sandboxes/globex
✓ Default     no
...
$ rk ls
NAME                     TENANT  WORKSPACE       ACCOUNT  TEMPLATE
claude-web               acme    -               none     -
claude-webshop           acme    ~/code/webshop  none     -
claude-workspace         acme    ~/code          none     -
claude-web-globex        globex  -               none     -
claude-workspace-globex  globex  ~/work/globex   none     -
```

`--definitions` puts the definitions folder somewhere else. `rk tenants ls` lists the tenants
and their folders.

### Change a sandbox

```sh
rk configure claude-webshop   # the rk new questions, prefilled; shows a diff before saving
rk edit claude-webshop        # open its sbxenv.yaml in $VISUAL, $EDITOR or nvim
rk recreate claude-webshop    # remove and create again, for changes that apply at creation
```

Kits and templates only apply when a sandbox is created, so `rk configure` offers to recreate
it. Anything installed inside the sandbox is lost, and so is Claude's history unless the
definition uses the [`claude-history` kit](docs/kits.md#claude-history).

### Give each tenant its own Claude account

```sh
rk identity create acme-max --setup-token   # log in, and store the token as an sbx secret
rk identity create globex --secret-ref "op://Vault/Globex Claude/credential"   # or read it from 1Password
```

`rk new` then asks which account a sandbox uses. Pin a tenant to its accounts with
`identities:` in `~/.config/rk/rk.yaml`. [docs/accounts.md](docs/accounts.md) covers secrets,
accounts kept in git, and `rk identity test`.

### Add kits from a git catalog

Easily add kits from git catalogs: a git repository of kits, such as your team's or
[docker/sbx-kits-contrib](https://github.com/docker/sbx-kits-contrib), on any git host.

```sh
rk kit catalog add team git@gitlab.com:acme/sbx-kits.git   # register it once
rk kit catalog search                # tick kits to add, or to update when they changed
rk kit update                        # move every changed kit to its catalog's latest commit
```

![rk kit catalog add registers a team's repository of kits; rk kit catalog search ticks two of them, pinned to the commit it found; rk new offers them at the Kits step and writes the pinned source into sbxenv.yaml; after a kit changes in the repository, search shows the version change and rk kit update re-pins it in rk.yaml and the sandbox that uses it](docs/demo/catalogs.gif)

The added kits show up as `(remote)` at `rk new`'s and `rk configure`'s Kits step, and a ticked
one goes into the sandbox's `sbxenv.yaml` with its pinned source. rk pins each kit to the commit
it found, so a sandbox gets the same kit until you update it.
When a kit's folder changes in the catalog, search and `rk kit update` show it, and updating
re-pins the definitions that use the kit too. See [docs/kits.md](docs/kits.md#kit-catalogs).

### Let a tenant reach more hosts

sbx blocks every host it doesn't know. `rk network` lists what it blocked for the tenant you're
in, newest first, and allows the hosts you tick:

```sh
rk network                          # tick blocked hosts, then choose who may reach them
rk network allow registry.example.com '*.example.org'   # or by name
rk network ls                       # what the tenant allows
rk network rm                       # tick allowed hosts to remove
```

By default a host is allowed for every sandbox of the tenant. rk keeps the list in a `network`
kit in the tenant's definitions folder, which every definition of the tenant uses, and allows
the host in the tenant's existing sandboxes right away. You can instead allow it only for the
sandboxes that tried it, or, after a warning, for every tenant.

### Remove a sandbox

```sh
rk rm claude-webshop          # removes the sandbox, then asks whether to delete its definition
```

### Everything else

Run `rk --help`, or `rk <command> --help`. Every command is listed in
[docs/reference.md](docs/reference.md).

## Configuration

`~/.config/rk/rk.yaml` lists the tenants. `rk tenants new` writes it, and `rk config` opens it in
your editor and checks it when you close it:

```yaml
default: acme
tenants:
  - name: acme
    workspaces: ~/code
    definitions: ~/sandboxes/acme
    identity: acme-max          # account preselected in rk new
    identities: [acme-max]      # accounts this tenant may use; omit for any
  - name: globex
    workspaces: ~/work/globex
    definitions: ~/sandboxes/globex
    extraMounts: [~/.config/shared-tool]   # folders outside workspaces its sandboxes may mount
    namePattern: "{tenant}-{folder}"   # names for this tenant's new sandboxes
defaults:                       # optional: what rk tenants new and rk new suggest
  workspaces: ~/work/{tenant}
  name: "{agent}-{folder}-{tenant}"
```

rk follows `$XDG_CONFIG_HOME`, and still reads the old `~/.rk.yaml` if that's where your file
is. Every key, and the rules rk checks, are in [docs/configuration.md](docs/configuration.md).
`RK_HOME` points rk at another home folder, which is useful for tests. `~/.sbxenv.yaml` would be
merged into every tenant's sandboxes, so rk warns while that file exists.

## Shell completions

```sh
rk completion bash > ~/.local/share/bash-completion/completions/rk
rk completion zsh  > "${fpath[1]}/_rk"
rk completion fish > ~/.config/fish/completions/rk.fish
```

Sandbox, tenant and account names complete too. Inside a tenant's workspaces, sandbox names come from that tenant only; add `--all` to see every tenant's.

## Documentation

- [docs/configuration.md](docs/configuration.md): `~/.config/rk/rk.yaml`, folder layout, and the rules rk checks
- [docs/accounts.md](docs/accounts.md): accounts, secrets, accounts kept in git, `rk identity`
- [docs/kits.md](docs/kits.md): the shared kits, remote kits, kit catalogs, and templates
- [docs/reference.md](docs/reference.md): every command, `--json` output, and exit codes
- [CONTRIBUTING.md](CONTRIBUTING.md): building, tests, and checking rk after an sbx upgrade
- `rk --help` and `rk <command> --help`: the same reference, offline

rk is pre-1.0: commands, flags and file formats may still change.

## License

MIT. See [LICENSE](LICENSE).
