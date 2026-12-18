# Contributing

Issues and pull requests are welcome.

## Build and test

With [mise](https://mise.jdx.dev), `mise install` gets the Go and GoReleaser versions in `mise.toml`, and
`mise tasks` lists the tasks:

| Task | Does |
| --- | --- |
| `mise run build` | builds `./rk` |
| `mise run install` | installs rk and runs `rk setup` |
| `mise run test` | checks formatting, runs `go vet` and the tests |
| `mise run fmt` | formats the Go code |
| `mise run test:contract` | the [contract test](#after-upgrading-sbx) against your sbx |
| `mise run demo` | records the README's GIFs again |
| `mise run release:check` | builds a release into `dist/` without publishing |

Without mise:

```sh
go build ./...
go test ./...
go install ./cmd/rk
```

The tests never call the real sbx: they use fixtures and a fake `sbx` script. Set `RK_HOME` to a
scratch folder to try rk without touching your own setup.

## Layout

- `cmd/rk/`: the commands and the interactive wizards.
- `internal/core/`: the logic, with no sbx calls: the registry, definitions, the rules, kits,
  accounts and agents.
- `internal/sbx/`: every call to the `sbx` CLI, and the parsing of its output.
- `kits/`: the shared kits, built into rk. `rk setup` copies them into `~/.sbx/kits`, or links
  them when run inside a clone.
- `internal/release/`: rk's version, and the check for a newer release.
- `docs/`: the reference documentation linked from the README.

## After upgrading sbx

All sbx calls live in `internal/sbx`:

- **Read as JSON:** `sbx ls --json` and `sbx secret ls --json`.
- **Read as text:** the list in `sbx settings get kit.allowedSources`, and the "not found"
  message of `sbx env rm`. Both are more likely to break when sbx changes.

`rk doctor` warns when the installed sbx is outside `MinTested` to `MaxTested`
(`internal/sbx/version.go`). Versions between the two count as tested.
After an upgrade, run the contract test against the real sbx:

```sh
mise run test:contract   # or: RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v
```

It checks that:

- rk still reads sbx's output: `ls`, `secret ls`, `kit.allowedSources`, and the "not found"
  message of `env rm`;
- sbx accepts what rk writes: `sbx env plan` on a workspace and a web definition that rk
  renders, and `sbx kit inspect` on every kit in `kits/` and on a network kit;
- rk still reads `sbx policy log --json` and `sbx policy ls --json`, and sbx still uses the
  values rk network relies on (the constants in `internal/sbx/policy.go`): `allow`/`deny`,
  `all`/`sandbox:<name>`, the `created_via` kinds, active default rules, and a `provisioned`
  rule for the kits of your existing sandboxes. A renamed value fails here, since rk network
  would otherwise list less without an error;
- the commands and flags rk passes on still exist, from their `--help`, such as `exec -i -t`
  and `secret rm -f`.

It changes almost nothing. It runs `sbx env rm` on a sandbox that doesn't exist, and stores and
removes a throwaway global secret, `rk-contract-<pid>`. The `env plan` definitions are for
sandboxes that don't exist, in a temporary folder.

- **If it passes:** set `MaxTested` to the version it prints, and release a patch version.
- **If it fails:** start from the parser fixtures in `internal/sbx/sbx_test.go`. Release the
  fix as a patch, or as a minor version if rk needs a newer sbx: then raise `MinTested` too,
  and say so in the release notes.

A daily workflow (`.github/workflows/sbx-release.yml`) opens an issue when sbx has a release
newer than `MaxTested`, so a new sbx doesn't go unnoticed.

## Releasing

Versions are [semantic](https://semver.org) git tags, `v0.MINOR.PATCH` until 1.0. Before 1.0, a
minor version may change flags or `rk.yaml`; a patch only fixes things or widens the tested sbx
range.

```sh
git tag v0.2.0 && git push origin v0.2.0
```

The tag starts `.github/workflows/release.yml`. It runs the tests, then GoReleaser
(`.goreleaser.yaml`) builds rk for macOS and Linux, publishes the GitHub release with notes
from the commits, and updates the cask in `eriktmidtun/homebrew-tap`. `mise run release:check`
does all of it into `dist/` without publishing.

The tap needs a fine-grained token with `contents: write` on `eriktmidtun/homebrew-tap`, stored
in this repository as the secret `HOMEBREW_TAP_GITHUB_TOKEN`.

### Changing the rk.yaml format

`rk.yaml` has a `version:` key (`ConfigVersion` in `internal/core/registry.go`). To change the
format, raise `ConfigVersion` and add a function to `configMigrations` that turns the old
version into the new one. rk migrates a file when it reads it, and writes the new version at
its next save. A file newer than rk is refused, so an old rk never overwrites a new file.

## Documentation

- Keep the README short: what rk is, install, quick start, and the common tasks. Details go in
  `docs/`.
- When you add or rename a command, update `docs/reference.md`. A test checks that it lists
  every command.
- Examples show real output: run them against a scratch `RK_HOME`.
- The README's GIFs are recorded from `docs/demo/demo.tape` and `docs/demo/catalogs.tape` with
  [VHS](https://github.com/charmbracelet/vhs). After changing the wizards, record them again with
  `mise run demo` or `docs/demo/record.sh`, or one with `docs/demo/record.sh catalogs`. It only needs Docker:
  it builds rk in a container and records it there, with a made-up home folder and a stand-in
  `sbx` that never starts a sandbox, so nothing from your machine ends up in the GIF. The
  catalogs demo searches a made-up team repository, built in the container by
  `docs/demo/catalogs-setup.sh`, so it needs no network.
  The captions are the `# caption:` comments in the tape; `docs/demo/captions` times them and
  burns them in with ffmpeg. Put each one just before the key that brings up its step.
