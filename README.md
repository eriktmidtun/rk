# rk

*rk* is short for **rake**. In a zen sand garden the rake keeps the sand in order:
patterns stay where they belong and don't run into each other. `rk` does the same for
Docker Sandboxes. Each tenant gets its own patch of sand, and its sandboxes, folders and
accounts never run into another tenant's.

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
    identity: acme-max          # preselected account
    identities: [acme-max]      # accounts this tenant may use; omit for any
  - name: globex
    projects: ~/work/globex/code
    sbx: ~/work/globex/sandboxes
    extraMounts: [~/.config/shared-tool]  # folders outside projects its sandboxes may also mount
```

The `default` tenant's sandbox names need no suffix, and it is used when the current folder belongs to no tenant.

## Agents

`rk new` asks for the agent first, because it decides which kits and accounts fit. Only
`claude` (Claude Code) is supported for now; the other sbx agents are not yet, and
`--agent` refuses them.

The Kits step only offers kits that work with the agent: a local kit's `requires:` either
names no agent or names this one (`requires: ["claude"]`, or the older `requires: {agent: claude}`).
Remote kits are always offered, since rk can't read them.

## Accounts

Each account is an identity kit in `~/.sbx/identities/<name>/` (set
`identityKits` in `~/.rk.yaml` to use another folder). The kit pins the agent in the
sandbox to one subscription, and the token lives in sbx's secret store under the
same name.

An identity is tagged with its agent: a local kit by its `requires:`, a remote identity by
`agent:` in `~/.rk.yaml` (`--agent` on `add-remote`, default and only choice for now: `claude`;
an entry without it counts as `claude`). The wizard only offers accounts for the chosen
agent, and calls them by the agent's name, such as "Claude account". A definition whose
account is for another agent is refused. `rk doctor` warns about a local identity kit that
requires no agent, since `rk new` can't offer it. `rk identity create` makes Claude identities.

```
rk identity create work                 # asks where the token comes from (see Secrets)
rk identity create work --setup-token   # run setup-token here and store the token in sbx
rk identity create work --ref "op://Private/Claude work/credential"
rk identity add-remote initech git+ssh://github.com/initech/sbx-kit-initech.git
rk identity ls                          # agent, domain or source, secret, which definitions use it
rk identity test work                   # token from the host, and injected by the proxy in its sandboxes
rk identity rm work                     # local: kit and secret; remote: unregisters it
```

`rk identity rm` is refused while a definition uses the identity. For a remote identity it
removes the registry entry and its secret default, and asks before removing the global
`sbx secret` (default no), since something outside rk may use it.

`rk new` offers the accounts that are for the agent, allowed for the tenant and have a secret: a global
`sbx secret` or a default in `identitySecrets`. A secret sbx stored for one sandbox doesn't count. If rk can't list sbx's secrets, it stops instead of
leaving those accounts out.
If there are none, the sandbox logs in from inside. If there are any, picking one is
mandatory, because a login inside one sandbox would replace the login for all of them.
A definition with more than one account, or an account outside the tenant's
`identities`, is refused. `rk doctor` warns about a global `anthropic` secret, which
would send a second auth header next to the identity's.

### Secrets

sbx resolves secrets itself through the `secrets:` block of `sbxenv.yaml`: a `ref`
(`op://…` for 1Password) or a `command` whose output is the secret (Bitwarden, Proton Pass
or any other CLI). They are stored for that sandbox only and checked when it is created.
An identity can have a default in `~/.rk.yaml`, set by `rk identity create` or `add-remote`
(`--ref`, `--command`, `--refresh`, or the prompt):

```yaml
identitySecrets:
  initech:
    ref: op://Vault/Initech LLM proxy/credential
  work:
    command: bw get password claude-work
    refresh: 55m
```

`rk new` copies the default into the new definition's `secrets:` block, so the definition
works with plain `sbx env run` and can be edited per sandbox. Changing the default later
does not touch existing definitions; `rk doctor` lists the ones that differ. Without a
default, the global `sbx secret` with the identity's name is used.

## Remote kits

Kits and identities can come from git or a registry instead of a local folder. sbx fetches
them when it creates the sandbox, so a kit that others keep updating is current without
pulling a clone. Register them in `~/.rk.yaml`:

```
rk identity add-remote initech git+ssh://github.com/initech/sbx-kit-initech.git
rk kit add-remote playwright docker.io/sbx/playwright:1.61.1
rk kit rm playwright
```

```yaml
remoteKits:
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1
remoteIdentities:
  - name: initech        # must be the credential service the kit asks for
    source: git+ssh://github.com/initech/sbx-kit-initech.git
    agent: claude
```

- `add-remote` checks the name is not used by a local kit or identity, checks that a git
  source is reachable (`git ls-remote`), and asks before adding it to sbx's
  `kit.allowedSources`. That setting is read first and the entry appended, the repository by
  default or the whole owner with `--allow-org`.
- `rk new` and `rk configure` offer remote kits as `(remote)` at the Kits step and remote identities at the
  account step, and write the source into `sbxenv.yaml`. Sandboxes keep the version they
  were created with; `rk recreate` fetches the current one.
- A kit in a definition counts as a remote identity when its source matches the registry
  entry, ignoring the ref and a trailing `.git` or `/`. Pin a definition by adding sbx's
  `ref` parameter to the source there.
- Kits you add to `sbxenv.yaml` by hand are passed to sbx as they are, and rk does not check
  them.

## Install

```
go install ./cmd/rk      # into ~/go/bin
rk setup                 # from the repo: symlinks kits/* into ~/.sbx/kits
rk doctor
```

## After upgrading sbx

All sbx calls live in `internal/sbx`. rk reads `sbx ls --json` and `sbx secret ls --json`; the
rest is `sbx settings get`, whose list it picks out of the output, and the "not found" message
of `sbx env rm`. `rk doctor` warns when the installed sbx is not in `TestedVersions`
(`internal/sbx/version.go`). After an upgrade, run the contract test against the real sbx:

```
RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v
```

It only reads, apart from `sbx env rm` on a sandbox that doesn't exist and a throwaway global
secret `rk-contract-<pid>` that it stores and removes again. If it passes, add the
version it prints to `TestedVersions`. If it fails, the parser fixtures in
`internal/sbx/sbx_test.go` are where to start.

## Kits

`kits/` holds the shared kits. `rk setup` symlinks each one into `~/.sbx/kits`:

| Kit | What it does |
|---|---|
| `claude-home` | CLAUDE.md, settings (model, permission mode, status line), the comment-cleanup skill, git defaults so a new branch pushes to its own name |
| `claude-history` | keeps Claude conversations across `rk recreate` |
| `open-network` | allows all outbound traffic, for web research |
| `hide-paths` | hides workspace files and folders listed in `SBX_HIDE_PATHS` by mounting empty ones over them |

`hide-paths` reads a comma- or newline-separated list, relative to the workspace or absolute,
from `env:` in the definition:

```yaml
env:
  SBX_HIDE_PATHS: .env, secrets, infra/prod
```

The host files are untouched. A startup hook applies the masks on every start, alongside the
agent, so after a restart the agent may briefly see the files. The agent has
`sudo` and could unmount them, so this keeps files out of its way but is not a security
boundary. `kits/hide-paths/test.sh` checks the mechanism from inside a sandbox.

The repository is the source of truth, and edits here apply directly through the
links. Recreate sandboxes to pick them up. `rk setup` asks before replacing a kit
folder that differs from the repository, or a link that points somewhere else.
`rk doctor` reports broken links.

`rk doctor` also checks remote kits:
- A local and a remote kit or identity sharing a name is an error.
- Each source must be a `git+ssh://`, `git+https://` or registry reference.
- Each source must be covered by `kit.allowedSources`.
- Each git source must be reachable. This check runs in parallel with a 10s timeout; `--offline` skips it.

It also warns about identities and definitions with no secret source, and lists
definitions whose `secrets` entry differs from the identity's default.

## Use

```
rk                       pick a sandbox for the tenant you're in, then run it
rk run claude-web        works from any folder
rk edit [name]           open the sbxenv.yaml in $VISUAL, $EDITOR or nvim
rk new                   wizard; flags skip steps, --yes takes every default
rk configure [name]      the same wizard for an existing definition, then offers rk recreate
rk init tenantb          folders + git + registry + claude-projects/claude-web definitions (--default)
rk template build java   docker build -> sbx template load -> offer to recreate users
rk recreate [name]       sbx env rm + sbx env run, for changes that only apply at creation
rk shell [name]          login shell in a running sandbox (sbx exec -it <name> bash -il)
rk rm [name]             remove the sandbox (fine if it never existed), then offer to delete the definition
rk ls | tenants | plan | create | exec | which <path>
rk ls --json             every valid definition, for scripts
rk tenants --json        every tenant, for scripts
```

`rk run` passes extra flags and anything after `--` on to `sbx env run`. A first word that is no
sandbox but close to a command (`rk lss`) gets a "did you mean rk ls?" instead.

`rk configure` starts from the definition as it is: agent, workspace and additional workspaces
(within the projects folder and `extraMounts`), kits, account and template. The
name and tenant stay. Kits rk doesn't know about are offered as `(in definition)` so they can be
kept or dropped. Changing the account swaps its entry in `secrets:` for the new account's
default; keeping it leaves `secrets:` alone. Everything else in `sbxenv.yaml` (`env:`, other
`sandboxOptions`, kit parameters, pinned refs, comments) is kept, and the result must pass the
same rules as `rk ls`. Before saving it shows the changes to `sbxenv.yaml` as a colored diff,
like `git diff`. Kits and templates apply at creation, so it then
offers `rk recreate` if the sandbox exists.

`--json` prints an array (`[]` when empty). Paths are absolute, kits are the sources sbx gets
(local kits as absolute paths), and `secrets` holds the names from the definition's `secrets:`
block, sorted. Definitions that break a rule are left out and reported on stderr.

```json
[{"name": "claude-repo-globex", "tenant": "globex", "dir": "/home/me/work/globex/sandboxes/claude-repo-globex",
  "agent": "claude", "workspace": "/home/me/work/globex/code/repo", "additionalWorkspaces": ["/home/me/.config/shared-tool"],
  "kits": ["/home/me/.sbx/kits/claude-home", "git+ssh://git@github.com/initech/sbx-kit-initech.git"],
  "identity": "initech", "template": "", "secrets": ["initech"]}]

[{"name": "globex", "projects": "/home/me/work/globex/code", "sbx": "/home/me/work/globex/sandboxes",
  "extraMounts": ["/home/me/.config/shared-tool"], "identity": "", "identities": [], "default": false}]
```

## Keeping Claude history across recreate

Add the shared `claude-history` kit (Kits step in `rk new`). It puts Claude's
conversations, todos, edit checkpoints and plans in volumes that belong to the
sandbox name, so `rk recreate` reattaches them. Typed-prompt history is not kept.

## Rules rk enforces

- Sandbox names are unique across tenants. Every tenant except the default must end its names with `-<tenant>`.
- `workspace` and `additionalWorkspaces` must be inside the tenant's projects folder or one of its `extraMounts`.
- An extra mount must be absolute or start with `~/`, must not contain or sit inside the tenant's definitions folder,
  and must not overlap another tenant's folders or extra mounts.
- Tenant folders must not overlap, and no definitions folder may sit inside a projects folder.
- A definition that breaks a rule is skipped with a warning, so it can't be run.
- `~/.sbxenv.yaml` gets merged into every sandbox, across all tenants, so rk warns while it exists.

Set `RK_HOME` to point rk at another home folder (useful for tests).
