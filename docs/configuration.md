# Configuration

rk reads one file, `~/.rk.yaml`, plus the definitions in each tenant's definitions folder.
`rk init`, `rk identity` and `rk kit` write the file for you. This page lists every key.

## Folder layout

```
~/.rk.yaml                     registry: tenants, accounts, remote kits
~/projects-<tenant>/           projects folder: sandboxes may mount folders in here
~/sbx-projects-<tenant>/       definitions folder: a git repo, never mounted
  <sandbox>/sbxenv.yaml        one sbx definition per sandbox
  kits/<kit>/                  kits only this tenant's sandboxes can use
  templates/<name>/Dockerfile  image templates for this tenant
~/.sbx/kits/                   kits shared by every tenant (rk setup links the repo's kits here)
~/.sbx/templates/<name>/       templates shared by every tenant
~/.sbx/identities/<name>/      accounts, see accounts.md
~/.local/state/rk/usage.json   when each sandbox was last used, to sort the picker
```

The folders can be anywhere: `rk init --projects <dir> --sbx <dir>` sets them, or edit
`~/.rk.yaml`. The defaults are `~/projects-<tenant>` and `~/sbx-projects-<tenant>`, or
`~/projects` and `~/sbx-projects` for the first tenant.

## `~/.rk.yaml`

```yaml
default: acme                  # tenant used outside every tenant's folders
identityKits: ~/.sbx/identities  # where local accounts live (this is the default)
cmd: [--permission-mode, auto] # optional: agent arguments, copied into every new definition's cmd

tenants:
  - name: acme                 # letters, digits and '-'
    projects: ~/projects       # mounted into sandboxes
    sbx: ~/sbx-projects        # definitions folder
    identity: acme-max         # account preselected by rk new
    identities: [acme-max]     # accounts this tenant may use; omit to allow any
    extraMounts: [~/.config/shared-tool]  # folders outside projects its sandboxes may also mount

identitySecrets:               # default secret source per account, see accounts.md
  acme-max:
    ref: op://Vault/Acme Claude/credential

remoteKits:                    # kits sbx loads from git or a registry, see kits.md
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1

remoteIdentities:              # accounts kept in git or a registry, see accounts.md
  - name: initech
    source: git+ssh://git@github.com/initech/sbx-kit-initech.git
    agent: claude
```

Only `tenants` and each tenant's `name`, `projects` and `sbx` are required.

## Definitions

A definition is a folder in a tenant's definitions folder, holding an sbx `sbxenv.yaml`.
`rk new` writes one like this:

```yaml
schemaVersion: "1"
name: claude-webshop
agent: claude
workspace: ../../projects/webshop
kits:
    - ../../.sbx/kits/claude-home
```

rk reads `name`, `agent`, `workspace`, `additionalWorkspaces`, `kits`, `sandboxOptions.template`
and `secrets`, and passes the whole file to sbx unchanged. `rk configure` only rewrites the
parts it manages: it keeps comments, `env:`, other `sandboxOptions`, kit parameters and pinned
refs. rk requires an explicit `name`.

## Rules rk checks

rk checks every definition on each run. A definition that breaks a rule is skipped with a
warning, so it can't be run. `rk doctor` lists them all.

- Sandbox names are unique across tenants. Every tenant except the default must end its
  names with `-<tenant>`.
- `workspace` and `additionalWorkspaces` must be inside the tenant's projects folder or one
  of its `extraMounts`.
- An extra mount must be absolute or start with `~/`. It must not contain, or sit inside,
  the tenant's definitions folder, and must not overlap another tenant's folders or extra
  mounts.
- Tenant folders must not overlap, and no definitions folder may sit inside a projects folder.
- A definition uses at most one account. The account must be one the tenant allows, and be
  for the definition's agent.

## Environment variables

| Variable | Effect |
| --- | --- |
| `RK_HOME` | Use this folder instead of your home folder for every path above. Useful for tests. |
| `VISUAL`, `EDITOR` | Editor for `rk edit` and "edit" in the wizards; falls back to `nvim`. |
| `RK_SETUP_TOKEN_CMD` | Command `rk identity create --setup-token` runs to log in (default `npx -y @anthropic-ai/claude-code setup-token`). |
| `GITHUB_TOKEN` | Passed to `docker build` as a build secret by `rk template build`; falls back to `gh auth token`. |

## `~/.sbxenv.yaml`

sbx merges `~/.sbxenv.yaml` into every sandbox, across all tenants. That would undo the
separation, so rk warns while the file exists and `rk doctor` reports it.
