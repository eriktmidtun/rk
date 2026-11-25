# rk

*rk* is short for **rake**. In a zen sand garden the rake keeps the sand in order:
patterns stay where they belong and don't run into each other. `rk` does the same for
Docker Sandboxes. Each tenant gets its own patch of sand, and its sandboxes, folders and
Claude accounts never run into another tenant's.

It's a thin wrapper around `sbx env`: definitions are plain `sbxenv.yaml` files, and
`rk` finds, creates and runs them from anywhere.

```
~/.rk.yaml                       registry: tenant -> projects folder + definitions folder
~/projects-<tenant>/             mounted into sandboxes
~/sbx-projects-<tenant>/         git repo, never mounted
  <sandbox>/sbxenv.yaml
  kits/  templates/<name>/Dockerfile
~/.sbx/kits/  ~/.sbx/templates/    shared, tenant-neutral
```

`~/.rk.yaml` names each tenant and its two folders, which can be anywhere:

```yaml
default: acme
tenants:
  - name: acme
    projects: ~/projects
    sbx: ~/sbx-projects
    identity: acme-max          # preselected Claude account
    identities: [acme-max]      # accounts this tenant may use; omit for any
  - name: globex
    projects: ~/work/globex/code
    sbx: ~/work/globex/sandboxes
```

The `default` tenant's sandbox names need no suffix, and it is used when the current folder belongs to no tenant.

## Claude accounts

Each Claude account is an identity kit in `~/.sbx/identities/<name>/` (set
`identityKits` in `~/.rk.yaml` to use another folder). The kit pins Claude in the
sandbox to one subscription, and the token lives in sbx's secret store under the
same name.

```
rk identity create work                 # paste the token from claude setup-token
rk identity create work --setup-token   # run setup-token here and capture the token
rk identity ls                          # domain, secret stored, which definitions use it
rk identity rm work                     # kit and secret; refused while a definition uses it
```

`rk new` offers the accounts that are allowed for the tenant and have an `sbx secret`.
If there are none, the sandbox logs in from inside. If there are any, picking one is
mandatory, because a login inside one sandbox would replace the login for all of them.
A definition with more than one account, or an account outside the tenant's
`identities`, is refused. `rk doctor` warns about a global `anthropic` secret, which
would send a second auth header next to the identity's.

## Install

```
go install ./cmd/rk      # into ~/go/bin
rk setup                 # from the repo: symlinks kits/* into ~/.sbx/kits
rk doctor
```

## Kits

`kits/` holds the shared kits. `rk setup` symlinks each one into `~/.sbx/kits`:

| Kit | What it does |
|---|---|
| `claude-home` | CLAUDE.md, settings (model, permission mode, status line), the comment-cleanup skill |
| `claude-history` | keeps Claude conversations across `rk recreate` |
| `open-network` | allows all outbound traffic, for web research |

The repository is the source of truth, and edits here apply directly through the
links. Recreate sandboxes to pick them up. `rk setup` asks before replacing a kit
folder that differs from the repository, or a link that points somewhere else.
`rk doctor` reports broken links.

## Use

```
rk                       pick a sandbox for the tenant you're in, then run it
rk run claude-web        works from any folder
rk edit [name]           open the sbxenv.yaml in nvim
rk new                   wizard; flags skip steps, --yes takes every default
rk init tenantb          folders + git + registry + claude-projects/claude-web definitions (--default)
rk template build java   docker build -> sbx template load -> offer to recreate users
rk recreate [name]       sbx env rm + sbx env run, for changes that only apply at creation
rk shell [name]          login shell in a running sandbox (sbx exec -it <name> bash -il)
rk rm [name]             remove the sandbox (fine if it never existed), then offer to delete the definition
rk ls | tenants | plan | create | exec | which <path>
```

`rk run` passes extra flags and anything after `--` on to `sbx env run`.

## Keeping Claude history across recreate

Add the shared `claude-history` kit (Kits step in `rk new`). It puts Claude's
conversations, todos, edit checkpoints and plans in volumes that belong to the
sandbox name, so `rk recreate` reattaches them. Typed-prompt history is not kept.

## Rules rk enforces

- Sandbox names are unique across tenants. Every tenant except the default must end its names with `-<tenant>`.
- `workspace` and `additionalWorkspaces` must be inside the tenant's projects folder.
- Tenant folders must not overlap, and no definitions folder may sit inside a projects folder.
- A definition that breaks a rule is skipped with a warning, so it can't be run.
- `~/.sbxenv.yaml` gets merged into every sandbox, across all tenants, so rk warns while it exists.

Set `RK_HOME` to point rk at another home folder (useful for tests).
