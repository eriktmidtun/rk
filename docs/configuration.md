# Configuration

rk reads one file, `~/.config/rk/rk.yaml`, plus the definitions in each tenant's definitions
folder.
`rk tenants new`, `rk identity` and `rk kit` write the file for you, and `rk config` opens it
in your editor. This page lists every key.

## Folder layout

```
~/.config/rk/rk.yaml           registry: tenants, accounts, remote kits
~/code/                        a workspaces folder: sandboxes may mount folders in here
~/sandboxes/<tenant>/          a definitions folder: a git repo, never mounted
  <sandbox>/sbxenv.yaml        one sbx definition per sandbox
  kits/<kit>/                  kits only this tenant's sandboxes can use
  kits/network/                the hosts rk network allowed for this tenant
  templates/<name>/Dockerfile  image templates for this tenant
~/.sbx/kits/                   kits shared by every tenant (sharedKits; rk setup installs rk's kits here)
~/.sbx/templates/<name>/       templates shared by every tenant (sharedTemplates)
~/.sbx/identities/<name>/      accounts, see accounts.md
~/.local/state/rk/usage.json   when each sandbox was last used, to sort the picker
~/.cache/rk/catalogs/<name>/   the kit catalogs rk fetched, see kits.md
```

The folders can be anywhere. `rk tenants new` asks for them, `--workspaces` and
`--definitions` set them, or you edit `~/.config/rk/rk.yaml`. A tenant's definitions folder
defaults to `~/sandboxes/<tenant>`; the workspaces folder has no default unless you set
`defaults.workspaces`.

## Where rk finds its config

1. `$XDG_CONFIG_HOME/rk/rk.yaml`, or `~/.config/rk/rk.yaml` when `XDG_CONFIG_HOME` is unset.
   This is where rk creates the file.
2. `~/.rk.yaml`, the old place, when the first doesn't exist. rk keeps saving there, and
   `rk doctor` shows the command that moves it.

When both exist, rk reads the first and `rk doctor` warns that `~/.rk.yaml` is ignored. The
usage file follows `$XDG_STATE_HOME` in the same way. With `RK_HOME` set, rk ignores both XDG
variables, so a scratch home never touches your real files.

## `rk.yaml`

```yaml
version: 1                     # the file's format; rk writes it
default: acme                  # tenant used outside every tenant's folders
identityKits: ~/.sbx/identities  # where local accounts live (this is the default)
sharedKits: ~/.sbx/kits        # kits shared by every tenant (this is the default)
sharedTemplates: ~/.sbx/templates  # templates shared by every tenant (this is the default)
cmd: [--permission-mode, auto] # optional: agent arguments, copied into every new definition's cmd

tenants:
  - name: acme                 # letters, digits and '-'
    workspaces: ~/code         # sandboxes mount folders in here
    definitions: ~/sandboxes/acme  # definitions folder
    identity: acme-max         # account preselected by rk new
    identities: [acme-max]     # accounts this tenant may use; omit to allow any
    extraMounts: [~/.config/shared-tool]  # folders outside workspaces its sandboxes may also mount
    namePattern: "{tenant}-{folder}"      # optional: overrides defaults.name for this tenant

defaults:                      # optional: what new tenants and sandboxes start with
  workspaces: ~/work/{tenant}  # suggested workspaces folder (no built-in default)
  definitions: ~/sandboxes/{tenant}     # definitions folder (this is the default)
  name: "{agent}-{folder}-{tenant}"     # suggested sandbox name (this is the default)
  kits:                        # kits preselected per kind (these are the defaults)
    workspace: [claude-home]
    web: [claude-home, open-network]
  template: "rk/{template}-{tenant}:latest"  # image name for rk template build (this is the default)

identitySecrets:               # default secret source per account, see accounts.md
  acme-max:
    ref: op://Vault/Acme Claude/credential

remoteKits:                    # kits sbx loads from git or a registry, see kits.md
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1

kitCatalogs:                   # git repositories to search for kits, see kits.md
  - name: contrib
    url: git+https://github.com/docker/sbx-kits-contrib.git
  - name: team                 # #ref and #dir are optional: the branch to follow, the folder to search
    url: git+ssh://git@gitlab.example.com/platform/infra.git#ref=stable&dir=sandbox/kits

remoteIdentities:              # accounts kept in git or a registry, see accounts.md
  - name: initech
    source: git+ssh://git@github.com/initech/sbx-kit-initech.git
    agent: claude
```

Only `tenants` and each tenant's `name`, `workspaces` and `definitions` are required.

### Patterns

`defaults` and `namePattern` take these placeholders:

| Placeholder | Becomes | Used in |
| --- | --- | --- |
| `{tenant}` | the tenant's name; empty for the default tenant's sandbox names and for shared templates | all |
| `{agent}` | the agent, such as `claude` | `name` |
| `{kind}` | `workspace` or `web` | `name` |
| `{folder}` | the mounted folder's name; `workspace` for the whole workspaces folder, `web` for a web sandbox | `name` |
| `{template}` | the template's folder name | `template` |

A sandbox name is lowercased, characters other than letters, digits, `.`, `_` and `-` become
`-`, and a `-` left by an empty placeholder is dropped. So for the default tenant
`{agent}-{folder}-{tenant}` gives `claude-webshop` for `~/code/webshop`, and `claude-web` for a
web sandbox. When the name is taken, rk suggests `-2`, `-3`
and so on. The pattern only suggests a name: you can type any other.

A kit in `defaults.kits` that doesn't exist is skipped, and `rk doctor` reports it.

### Upgrading from `projects:` and `sbx:`

Older versions called the tenant keys `projects:` and `sbx:`. rk stops with an error until you
rename them to `workspaces:` and `definitions:`. Sandbox names and definitions don't change.

## Definitions

A definition is a folder in a tenant's definitions folder, holding an sbx `sbxenv.yaml`.
`rk new` writes one like this:

```yaml
schemaVersion: "1"
name: claude-webshop
agent: claude
workspace: ../../../code/webshop
kits:
    - ../../../.sbx/kits/claude-home
```

rk reads `name`, `agent`, `workspace`, `additionalWorkspaces`, `kits`, `sandboxOptions.template`
and `secrets`, and passes the whole file to sbx unchanged. `rk configure` only rewrites the
parts it manages: it keeps comments, `env:`, other `sandboxOptions`, kit parameters and pinned
refs. rk requires an explicit `name`.

## Rules rk checks

rk checks every definition on each run. A definition that breaks a rule is skipped with a
warning, so it can't be run. `rk doctor` lists them all.

- Sandbox names are unique across tenants, and use only letters, digits, `.`, `_` and `-`.
- `workspace` and `additionalWorkspaces` must be inside the tenant's workspaces folder or one
  of its `extraMounts`.
- An extra mount must be absolute or start with `~/`. It must not contain, or sit inside,
  the tenant's definitions folder, and must not overlap another tenant's folders or extra
  mounts.
- Tenant folders must not overlap, and no definitions folder may sit inside a workspaces folder.
- A definition uses at most one account. The account must be one the tenant allows, and be
  for the definition's agent.

## Environment variables

| Variable | Effect |
| --- | --- |
| `RK_HOME` | Use this folder instead of your home folder for every path above. Useful for tests. |
| `XDG_CONFIG_HOME` | Read the config from `$XDG_CONFIG_HOME/rk/rk.yaml`. Ignored when `RK_HOME` is set. |
| `XDG_STATE_HOME` | Keep the usage file in `$XDG_STATE_HOME/rk/`. Ignored when `RK_HOME` is set. |
| `VISUAL`, `EDITOR` | Editor for `rk edit` and "edit" in the wizards; falls back to `nvim`. |
| `RK_SETUP_TOKEN_CMD` | Command `rk identity create --setup-token` runs to log in (default `npx -y @anthropic-ai/claude-code setup-token`). |
| `GITHUB_TOKEN` | Passed to `docker build` as a build secret by `rk template build`; falls back to `gh auth token`. |

## `~/.sbxenv.yaml`

sbx merges `~/.sbxenv.yaml` into every sandbox, across all tenants. That would undo the
separation, so rk warns while the file exists and `rk doctor` reports it.
