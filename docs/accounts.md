# Accounts and secrets

An account pins the agent in a sandbox to one subscription, so each tenant can pay with its
own. rk calls the kit behind it an *identity*. For Claude Code, the wizard calls it a "Claude
account".

## How an account works

Each account is an identity kit in `~/.sbx/identities/<name>/`. Set `identityKits` in
`~/.config/rk/rk.yaml` to use another folder. The token is a secret that sbx's proxy injects into
requests to the agent's API, so it never sits inside the sandbox. The account name is
used three ways: as the kit name, the folder name and the sbx secret name, so they can't drift
apart.

`rk new` offers the accounts that:

- are for the chosen agent,
- the tenant allows (`identities:` in `~/.config/rk/rk.yaml`; no list means any), and
- have a secret: a global `sbx secret`, or a default in `identitySecrets`.

A secret sbx stored for a single sandbox doesn't count. If rk can't list sbx's secrets, it
stops rather than leaving accounts out.

- **No accounts:** the sandbox logs in from inside.
- **Accounts exist:** picking one is mandatory. A login inside one sandbox would replace the
  login for every sandbox.

## Commands

```sh
rk identity create work                 # asks where the token comes from
rk identity create work --setup-token   # log in here, store the token as a global sbx secret
rk identity create work --secret-ref "op://Private/Claude work/credential"   # sbx reads it from 1Password
rk identity create work --secret-command "bw get password claude-work"       # or from any CLI
rk identity add-remote initech git+ssh://git@github.com/initech/sbx-kit-initech.git
rk identity ls                          # agent, domain or source, secret, which definitions use it
rk identity test work                   # check the token from the host and through the sandbox proxy
rk identity rm work                     # a local account: its kit and secret; a remote one: unregister it
```

`rk identity` also works as `rk id`.

- **`rk identity create`** makes Claude accounts. `--setup-token` runs Claude's `setup-token`
  login, captures the token and stores it. Sign in as the account that should pay. Without a
  flag, it asks where the token comes from. It can also create a new token and copy it to the
  clipboard for you to save in a password manager.
- **`rk identity test`** sends a one-token request twice. Once from the host, with the token from
  its `ref` or `command`. Then once from each existing sandbox that uses the account, with a
  placeholder that sbx's proxy must replace. If the host passes but a sandbox fails, the secret
  sbx stored is wrong, not the token.
- **`rk identity rm`** is refused while a definition uses the account. For a remote account, it
  asks before removing the global sbx secret (default no), since something outside rk may use it.

## Secrets

sbx resolves a sandbox's secrets itself, from the `secrets:` block of its `sbxenv.yaml`:

- a `ref`: `op://…` for 1Password, or
- a `command` whose output is the secret: Bitwarden, Proton Pass, or any other CLI.

They are stored for that sandbox only, and checked when it is created.

An account can have a default in `~/.config/rk/rk.yaml`. `rk identity create` and `add-remote`
set it from `--secret-ref`, `--secret-command` and `--secret-refresh`, or from the prompt:

```yaml
identitySecrets:
  initech:
    ref: op://Vault/Initech LLM proxy/credential
  work:
    command: bw get password claude-work
    refresh: 55m              # resolve again this often, or on-demand
```

A plain `value:` is not allowed here, because anyone who can read the file could read it.

- **New definitions:** `rk new` copies the default into the definition's `secrets:` block. That
  way the definition works with plain `sbx env run`, and you can edit it per sandbox.
- **Changing the default:** existing definitions keep their copy. `rk doctor` lists the ones
  that differ from the default.
- **No default:** the global `sbx secret` with the account's name is used.

## Accounts kept in git or a registry

An identity kit can live in a git repository or a registry instead of a local folder. sbx
fetches it when it creates the sandbox, so a team can share and update it.

```sh
rk identity add-remote initech git+ssh://git@github.com/initech/sbx-kit-initech.git
```

You can paste the URL from GitHub's Clone button as it is: rk turns
`git@github.com:initech/sbx-kit-initech.git` and `https://github.com/initech/sbx-kit-initech.git`
into the `git+ssh://` and `git+https://` form sbx expects. `--ref` pins a branch, tag or
commit, and `--dir` picks the kit's folder when the repository holds more than one:

```sh
rk identity add-remote initech git@github.com:initech/sbx-kits.git --dir identities/initech --ref v1
# stored as git+ssh://git@github.com/initech/sbx-kits.git#ref=v1&dir=identities/initech
```

This adds it to `~/.config/rk/rk.yaml`:

```yaml
remoteIdentities:
  - name: initech        # must be the credential service the kit asks for
    source: git+ssh://git@github.com/initech/sbx-kit-initech.git
    agent: claude        # --agent; an entry without it counts as claude
```

`add-remote` then:

1. checks that no local kit or account uses the name,
2. checks that a git source is reachable with `git ls-remote`,
3. asks before adding the source to sbx's `kit.allowedSources`: the repository, or with
   `--allow-org` the whole owner, and
4. asks where the secret comes from.

A kit in a definition counts as this account when its source matches, ignoring `ref`, the
scheme, a trailing `.git` and a trailing `/`; a different `dir` is a different kit. Sandboxes keep the version they were created with, and
`rk recreate` fetches the current one. To pin a definition, add sbx's `ref` parameter to the
source in its `sbxenv.yaml`.

## Agents

An account is for one agent:

- **Local account:** the agent is the one its kit `requires:`, such as `requires: ["claude"]`.
- **Remote account:** the agent is set with `agent:` in `~/.config/rk/rk.yaml`.

The wizard only offers accounts for the chosen agent. rk refuses a definition whose account is
for another agent. `rk doctor` warns about a local identity kit that requires no agent, because
`rk new` can't offer it.

## Checks in `rk doctor`

- **Global `anthropic` secret:** reported, because it would send a second auth header next to
  the account's.
- **Accounts and definitions without a secret:** warned about.
- **Definitions whose `secrets:` entry differs from the account's default:** listed.
