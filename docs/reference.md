# Command reference

Every command, with what `--help` doesn't say. For the flags, run `rk <command> --help`.

Notation: `<value>` is a value you fill in, `[...]` is optional, and `...` can repeat.
Commands that take `[name]` show a picker when you leave the name out: the current tenant's
sandboxes, most recently used first. Add `--all` to pick from every tenant.

## Run sandboxes

| Command | What it does |
| --- | --- |
| `rk [name]` | Same as `rk run`. |
| `rk run [name] [flags] [-- args]` | Create the sandbox if needed, and attach (`sbx env run`). |
| `rk plan [name]` | Show what `sbx env run` would change. |
| `rk create [name]` | Create the sandbox without attaching. |
| `rk exec [name] -- <cmd>` | Run a command in the sandbox. |
| `rk shell [name]` | Open a login shell in a running sandbox (`sbx exec -it <name> bash -il`). |

`run`, `plan`, `create` and `exec` pass any other flags, and everything after `--`, on to
`sbx env <command>`. If the first word of `rk <word>` is no sandbox but close to a command, rk
suggests the command (`rk lss` → `did you mean rk ls?`). This also works one level down
(`rk identity lss`).

## Manage definitions

| Command | What it does |
| --- | --- |
| `rk new` | Wizard for a new definition. Each step is prefilled; Enter accepts it. Flags answer steps up front, and `--yes` accepts every default. Ends by asking whether to start the sandbox and attach; `--run` says yes up front. |
| `rk configure [name]` | The `rk new` steps, prefilled from an existing definition. Shows a diff, saves, and offers `rk recreate`. |
| `rk edit [name]` | Open the definition's `sbxenv.yaml` in `$VISUAL`, `$EDITOR` or `nvim`. |
| `rk recreate [name]` | Remove the sandbox and create it again, for changes that only apply at creation. `--detach` creates it without attaching. |
| `rk rm [name]` | Remove the sandbox, which is fine if it never existed, then ask whether to delete the definition too. `--definition` deletes it without asking. |
| `rk ls` | List valid definitions across all tenants. `--json` for scripts. |
| `rk pick` | Pick a sandbox and print its name. `--web` prints the current tenant's web sandbox without asking: the one its name pattern gives, or else its only definition without a workspace. |
| `rk which <path>` | Print the sandbox whose workspace contains `<path>` (the deepest match). |

The `rk new` steps are agent, tenant, kind, workspace, name, kits, account and template:

- **Agent:** only Claude Code for now.
- **Kind:** `workspace` mounts a folder from the workspaces folder; `web` has no workspace and
  an open network.
- **Name:** from the tenant's name pattern, `<agent>-<folder>-<tenant>` unless
  [configured](configuration.md#patterns), with `-2`, `-3` added when it's taken.

`rk configure` keeps the name and tenant. A kit in the definition that rk doesn't know is shown
as `(in definition)`, so you can keep it or drop it. Changing the account swaps its `secrets:`
entry for the new account's default.

## Tenants and config

| Command | What it does |
| --- | --- |
| `rk tenants new [name]` | Wizard for a new tenant: its name, workspaces folder (a filterable list of the folders in your home folder, or any path), definitions folder, whether it's the default, and which starter sandboxes to write: one that mounts the whole workspaces folder, and a web one. Creates the folders and a git repo for the definitions, and registers the tenant. Existing folders are kept. `--yes` needs `--workspaces` or `defaults.workspaces`. |
| `rk tenants ls` | List tenants and their folders, marking missing ones. `--json` for scripts. |

| `rk config` | Open `~/.config/rk/rk.yaml` (or the old `~/.rk.yaml`) in `$VISUAL`, `$EDITOR` or `nvim`, creating it if needed, and check it when the editor closes. Works when the file is broken. `--path` prints the path instead. |

To change a registered tenant, run `rk config`.

## Accounts

| Command | What it does |
| --- | --- |
| `rk identity create [name]` | Create a Claude account and its secret. |
| `rk identity add-remote <name> <source>` | Register an account that sbx loads from git or a registry. Takes GitHub's clone URLs; `--ref` pins it, `--dir` picks the kit's folder in the repository. |
| `rk identity ls` | List accounts: agent, domain or source, secret, and which definitions use them. |
| `rk identity test [name]` | Check the token from the host and through the proxy in each sandbox that uses it. |
| `rk identity rm [name]` | Delete a local account and its secret, or unregister a remote one. |

`rk id` is short for `rk identity`. See [accounts.md](accounts.md).

## Kits and templates

| Command | What it does |
| --- | --- |
| `rk setup` | Install the kits that come with rk into the shared kits folder, `~/.sbx/kits` unless `sharedKits` says otherwise. Run it again after upgrading rk. Inside a clone of rk, or with `--from <clone>/kits`, it links them instead of copying. |
| `rk kit add-remote <name> <source>` | Register a kit that sbx loads from git or a registry. Takes GitHub's clone URLs; `--ref` pins it, `--dir` picks the kit's folder in the repository. |
| `rk kit rm <name>` | Unregister a remote kit. |
| `rk kit update [name...]` | Move the pins of remote kits and accounts that changed in their catalog to its latest commit, in `rk.yaml` and in the definitions that use them, and offer to recreate those sandboxes. `--yes` doesn't ask. |
| `rk kit catalog add <name> <url>` | Register a git repository of kits from any host, and fetch it. `--ref` sets the branch it follows, `--dir` searches one folder. Adds no kit. |
| `rk kit catalog ls` | List the catalogs, their branch, how many kits each has, and when rk last fetched them. |
| `rk kit catalog rm <name>` | Unregister a catalog and delete its cache. The kits added from it stay. |
| `rk kit catalog search [query]` | Fetch the catalogs, list their kits with whether each is new, up to date, changed or following a branch, and tick the ones to add or update. `--catalog`, `--agent` and `--offline` narrow it; `--follow` adds kits following the branch. `--list`, or no terminal, prints every kit and its status instead of the picker. |
| `rk template build <name>` | Build `templates/<name>/Dockerfile`, load it into sbx, and offer to recreate the sandboxes that use it. |
| `rk template ls` | List templates and how many sandboxes use each. |

See [kits.md](kits.md).

## Network

| Command | What it does |
| --- | --- |
| `rk network` | List the hosts sbx blocked for the tenant's sandboxes (or `--sandbox`'s), tick the ones to allow, and choose where: only the sandboxes you pick (when only one sandbox tried them, just that one; otherwise a list with the ones that tried them ticked), every sandbox of the tenant, or every tenant. |
| `rk network allow <host>...` | Allow hosts for the tenant without the list. `--sandbox` allows them for one sandbox, `--global` for every tenant. Hosts take sbx's forms: `example.com`, `*.example.com`, `example.com:443`. |
| `rk network ls` | List the hosts the tenant's sandboxes may reach beyond sbx's defaults: the tenant's network kit, the rules added for each sandbox, the hosts each sandbox's kits allowed when sbx created it (`**` means every host, as with open-network), and the global rules you added. `--sandbox` lists one sandbox. |
| `rk network rm [<host>...]` | Without hosts, tick the allowed hosts to remove, each shown with where it applies. With hosts, remove them from the tenant's network kit, from one sandbox's rules with `--sandbox`, or from every tenant's with `--global`. A sandbox created with the kit keeps its hosts until `rk recreate`. Hosts from other kits go when you drop the kit and `rk recreate`. |

A tenant's hosts are in `<definitions>/kits/network/network.yaml`, an sbx kit that rk adds to
every definition of the tenant and preselects in `rk new`. rk also allows new hosts in the
tenant's existing sandboxes with `sbx policy allow network --sandbox`, so they work without a
recreate. sbx's own lookups, such as `_https._tcp.gateway.docker.internal`, are left out of the
list, and so are hosts a rule has allowed since sbx blocked them.

## Other

| Command | What it does |
| --- | --- |
| `rk doctor` | Check tools, the sbx version, tenants, definitions, kits, accounts and secrets. `--offline` skips the network checks, including the one for a newer rk. |
| `rk version` | Show rk's version and the sbx versions it's tested with, and ask GitHub whether a newer rk is out. `--offline` skips GitHub; `rk --version` only prints the version. |
| `rk completion <shell>` | Print a completion script for bash, zsh, fish or powershell. |

## JSON output

`rk ls --json` and `rk tenants ls --json` print an array, or `[]` when there is nothing:

- Paths are absolute.
- `kits` are the sources sbx gets, with local kits as absolute paths.
- `secrets` holds the names in the definition's `secrets:` block, sorted.
- Definitions that break a rule are left out, and reported on stderr.

```json
[{"name": "claude-repo-globex", "tenant": "globex", "dir": "/home/me/sandboxes/globex/claude-repo-globex",
  "agent": "claude", "workspace": "/home/me/work/globex/repo", "additionalWorkspaces": ["/home/me/.config/shared-tool"],
  "kits": ["/home/me/.sbx/kits/claude-home", "git+ssh://git@github.com/initech/sbx-kit-initech.git"],
  "identity": "initech", "template": "", "secrets": ["initech"]}]
```

```json
[{"name": "globex", "workspaces": "/home/me/work/globex", "definitions": "/home/me/sandboxes/globex",
  "extraMounts": ["/home/me/.config/shared-tool"], "identity": "", "identities": [], "default": false}]
```

## Exit status

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | An error, a problem found by `rk doctor`, or an unknown command |
| 130 | You cancelled a prompt (Ctrl-C or Esc) |

`rk run`, `plan`, `create`, `exec`, `shell` and `edit` replace themselves with `sbx` or your
editor, so their exit status is that program's.
