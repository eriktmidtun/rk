# Kits and templates

A kit adds files, settings, network rules or hooks to a sandbox. It's an sbx `sandbox-kit`
folder, or a git or registry reference. A template is a Docker image that sandboxes start from.
Both apply when a sandbox is created, so run `rk recreate` after changing them.

## Where rk finds kits

- `~/.sbx/kits/<kit>/`: shared by every tenant, shown as `(shared)` in the wizard. Set
  `sharedKits` in `~/.config/rk/rk.yaml` to use another folder.
- `<definitions folder>/kits/<kit>/`: only for that tenant.
- `remoteKits` in `~/.config/rk/rk.yaml`: loaded by sbx from git or a registry, shown as `(remote)`.

`rk new` only offers kits that work with the chosen agent: those whose `requires:` names no
agent, or names this one. It accepts the list form, `requires: ["claude"]`, and the older map
form, `requires: {agent: claude}`. Remote kits are always offered, because rk can't read them.

A kit you add to `sbxenv.yaml` by hand is passed to sbx as it is, and rk doesn't check it.

## The kits that come with rk

`rk setup` installs the kits in this repository's `kits/` into the shared kits folder:

- **An installed rk** copies the kits built into it. Run `rk setup` again after an upgrade.
- **Inside a clone of rk**, or with `--from <clone>/kits`, it links them instead. The clone is
  then the source of truth, so editing a kit there changes it for every sandbox at its next
  recreate.

- **Replaced folders:** `rk setup` asks before replacing a kit folder that differs, such as
  one you edited, or a link that points somewhere else.
- **Broken links:** `rk doctor` reports them.

| Kit | What it does |
| --- | --- |
| `claude-home` | Claude Code settings (model, permission mode, status line), a CLAUDE.md, the comment-cleanup skill, and git defaults so a new branch pushes to its own name |
| `claude-history` | keeps Claude's conversations across `rk recreate` |
| `open-network` | allows all outbound traffic, for web research |
| `hide-paths` | hides workspace files and folders listed in `SBX_HIDE_PATHS` |

New definitions get `claude-home` by default, and web sandboxes also get `open-network`.
`defaults.kits` in `~/.config/rk/rk.yaml` changes this per kind, see
[configuration.md](configuration.md#rkyaml).

### claude-history

The kit puts Claude's conversations, todos, edit checkpoints and plans in volumes named after
the sandbox, so `rk recreate` reattaches them. Typed-prompt history is not kept. Without this kit,
`rk recreate` warns that the history will be lost.

### hide-paths

sbx shares the whole workspace folder. `hide-paths` mounts an empty folder or file over each
path listed in `SBX_HIDE_PATHS`. Set the list in the definition's `env:`, separated by commas
or newlines, relative to the workspace or absolute:

```yaml
env:
  SBX_HIDE_PATHS: .env, secrets, infra/prod
```

The files on your machine are untouched. A startup hook applies the masks on every start,
alongside the agent, so after a restart the agent may see the files for a moment.

> [!WARNING]
> The agent has `sudo` and could unmount the masks. This keeps files out of the agent's way;
> it is not a security boundary.

`kits/hide-paths/test.sh` checks the mechanism from inside a sandbox.

## Remote kits

```sh
rk kit add-remote playwright docker.io/sbx/playwright:1.61.1
rk kit rm playwright
```

The source is a registry reference or a git repository. For git, paste the URL from GitHub's
Clone button (`git@github.com:org/repo.git` or `https://github.com/org/repo.git`) or give the
`git+ssh://`/`git+https://` form; rk stores sbx's form,
`git+ssh://git@github.com/org/repo.git#ref=v1&dir=kits/x`. `--ref` pins a branch, tag or
commit, and `--dir` picks the kit's folder in the repository. `rk doctor` points out sources that
still use `?ref=`. `add-remote` checks the source in the same way as
[for accounts](accounts.md#accounts-kept-in-git-or-a-registry):

- the name is free,
- a git source is reachable, and
- sbx's `kit.allowedSources` covers it (rk asks before adding it).

`rk kit rm` is refused while a definition uses the kit, and leaves `kit.allowedSources` alone.

`rk doctor` checks every remote kit and account:

- no local and remote kit or account share a name,
- each source is a valid reference,
- each source is covered by `kit.allowedSources`, and
- each git source is reachable. This runs in parallel with a 10-second timeout; `--offline`
  skips it.

## Templates

A template is a folder with a `Dockerfile`:

- `~/.sbx/templates/<name>/`: shared, built as `rk/<name>:latest`. Set `sharedTemplates` to
  use another folder.
- `<definitions folder>/templates/<name>/`: for one tenant, built as `rk/<name>-<tenant>:latest`.

`defaults.template` in `~/.config/rk/rk.yaml` sets another image name, such as
`registry.example.com/{tenant}/{template}:dev`; see [configuration.md](configuration.md#patterns).

```sh
rk template build java   # docker build, load the image into sbx, offer to recreate its users
rk template ls           # templates and how many sandboxes use each
```

`rk template build` looks in the current folder's tenant, or `--tenant`, then in the shared
templates. It passes `GITHUB_TOKEN`, or `gh auth token`, as a build secret named
`github_token`, so tools such as mise aren't rate limited by GitHub. The token doesn't end up
in the image.
