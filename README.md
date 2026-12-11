# rake (rk)

Run Docker Sandboxes per client: each tenant's sandboxes, folders and accounts stay apart.

`rk` is a thin wrapper around [Docker Sandboxes](https://docs.docker.com/ai/sandboxes/)' `sbx env`. You
group your work into **tenants**, such as one per client. Each tenant has a projects folder,
which sandboxes may mount, and a definitions folder holding one plain `sbxenv.yaml` per sandbox.
`rk` finds, creates and runs those definitions from any folder. It refuses any definition that
would mount another tenant's files or use an account the tenant isn't allowed to use. The
definitions stay ordinary sbx files: `sbx env run <folder>` works without rk.

The name: in a zen sand garden, the rake keeps the patterns apart.

[Install](#install) • [Quick start](#quick-start) • [Usage](#usage) • [Configuration](#configuration) • [Documentation](#documentation)

> [!NOTE]
> rk only sets up sandboxes for Claude Code for now. Other sbx agents are not supported yet.

## How it works

```
~/.rk.yaml                     tenants: name, projects folder, definitions folder
~/projects-<tenant>/           your code; sandboxes mount folders in here
~/sbx-projects-<tenant>/       a git repo of definitions, never mounted
  <sandbox>/sbxenv.yaml        one sbx definition per sandbox
  kits/  templates/            kits and image templates for this tenant only
~/.sbx/kits/                   kits shared by every tenant
```

- **Which tenant:** rk works out the tenant from the folder you're in, so `rk` on its own lists
  that tenant's sandboxes. Outside every tenant's folders it lists all of them, and `rk new`
  uses the `default` tenant.
- **Names:** the default tenant's sandbox names need no suffix. Every other tenant's names end
  in `-<tenant>`, such as `claude-web-globex`, so names never clash.

## Install

You need [sbx](https://docs.docker.com/ai/sandboxes/), Go 1.27 or later, and git. Docker is
only needed for `rk template build`.

```sh
git clone https://github.com/eriktmidtun/rake.git
cd rake
go install ./cmd/rk    # installs rk into $(go env GOPATH)/bin
rk setup               # links the shared kits in kits/ into ~/.sbx/kits
```

Keep the clone: `rk setup` links the kits from it, so editing a kit there changes it for every
sandbox. Then check your setup:

```console
$ rk doctor
ok   found sbx
ok   found git
ok   found docker
ok   found editor nvim ($VISUAL, $EDITOR or nvim)
ok   sbx 0.53.0 is a version rk is tested with
...
```

`rk doctor` warns if your sbx version hasn't been tested with rk.
[CONTRIBUTING.md](CONTRIBUTING.md#after-upgrading-sbx) explains how to test a new one.

## Quick start

Register a tenant. `rk init` creates its folders and two starter definitions: one that mounts
the whole projects folder, and one with no workspace and an open network for web research.
The first tenant becomes the default, and uses `~/projects`:

```console
$ rk init acme --yes
✓ Tenant      acme
✓ Projects    ~/projects
✓ Sandboxes   ~/sbx-projects
initialised git repo in ~/sbx-projects
registered acme in ~/.rk.yaml
created ~/sbx-projects/claude-projects
created ~/sbx-projects/claude-web
```

Add a sandbox for one repository. Without `--yes`, `rk new` asks each question with the
default already filled in:

```console
$ rk new --yes --path webshop
✓ Agent       claude
✓ Tenant      acme
✓ Kind        workspace
✓ Workspace   ~/projects/webshop
✓ Name        claude-webshop
✓ Kits        claude-home
✓ Account     log in inside the sandbox
✓ Template    none
created ~/sbx-projects/claude-webshop, start it with: rk run claude-webshop
```

Run it. `rk run` creates the sandbox the first time and attaches to it:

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
$ rk init globex --yes
✓ Tenant      globex
✓ Projects    ~/projects-globex
✓ Sandboxes   ~/sbx-projects-globex
...
$ rk ls
NAME                    TENANT  WORKSPACE           ACCOUNT  TEMPLATE
claude-projects         acme    ~/projects          none     -
claude-web              acme    -                   none     -
claude-webshop          acme    ~/projects/webshop  none     -
claude-projects-globex  globex  ~/projects-globex   none     -
claude-web-globex       globex  -                   none     -
```

Use `--projects` and `--sbx` to put a tenant's folders somewhere else, or edit `~/.rk.yaml`.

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
rk identity create globex --ref "op://Vault/Globex Claude/credential"   # or read it from 1Password
```

`rk new` then asks which account a sandbox uses. Pin a tenant to its accounts with
`identities:` in `~/.rk.yaml`. [docs/accounts.md](docs/accounts.md) covers secrets, accounts kept in
git, and `rk identity test`.

### Remove a sandbox

```sh
rk rm claude-webshop          # removes the sandbox, then asks whether to delete its definition
```

### Everything else

Run `rk --help`, or `rk <command> --help`. Every command is listed in
[docs/reference.md](docs/reference.md).

## Configuration

`~/.rk.yaml` lists the tenants. `rk init` writes it, and you can edit it by hand:

```yaml
default: acme
tenants:
  - name: acme
    projects: ~/projects
    sbx: ~/sbx-projects
    identity: acme-max          # account preselected in rk new
    identities: [acme-max]      # accounts this tenant may use; omit for any
  - name: globex
    projects: ~/work/globex/code
    sbx: ~/work/globex/sandboxes
    extraMounts: [~/.config/shared-tool]   # folders outside projects its sandboxes may mount
```

Every key, and the rules rk checks, are in [docs/configuration.md](docs/configuration.md).
`RK_HOME` points rk at another home folder, which is useful for tests. `~/.sbxenv.yaml` would be
merged into every tenant's sandboxes, so rk warns while that file exists.

## Shell completions

```sh
rk completion bash > ~/.local/share/bash-completion/completions/rk
rk completion zsh  > "${fpath[1]}/_rk"
rk completion fish > ~/.config/fish/completions/rk.fish
```

Sandbox, tenant and account names complete too.

## Documentation

- [docs/configuration.md](docs/configuration.md): `~/.rk.yaml`, folder layout, and the rules rk checks
- [docs/accounts.md](docs/accounts.md): accounts, secrets, accounts kept in git, `rk identity`
- [docs/kits.md](docs/kits.md): the shared kits, remote kits, and templates
- [docs/reference.md](docs/reference.md): every command, `--json` output, and exit codes
- [CONTRIBUTING.md](CONTRIBUTING.md): building, tests, and checking rk after an sbx upgrade
- `rk --help` and `rk <command> --help`: the same reference, offline

rk is pre-1.0: commands, flags and file formats may still change.

## License

No license has been chosen yet, so default copyright applies.
