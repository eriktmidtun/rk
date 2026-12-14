# Contributing

Issues and pull requests are welcome.

## Build and test

With [mise](https://mise.jdx.dev), `mise install` gets the Go version in `mise.toml`, and
`mise tasks` lists the tasks:

| Task | Does |
| --- | --- |
| `mise run build` | builds `./rk` |
| `mise run install` | installs rk and runs `rk setup` |
| `mise run test` | checks formatting, runs `go vet` and the tests |
| `mise run fmt` | formats the Go code |
| `mise run test:contract` | the [contract test](#after-upgrading-sbx) against your sbx |
| `mise run demo` | records the README's GIF again |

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
- `kits/`: the shared kits that `rk setup` links into `~/.sbx/kits`.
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
  renders, and `sbx kit inspect` on every kit in `kits/`;
- the commands and flags rk passes on still exist, from their `--help`, such as `exec -i -t`
  and `secret rm -f`.

It changes almost nothing. It runs `sbx env rm` on a sandbox that doesn't exist, and stores and
removes a throwaway global secret, `rk-contract-<pid>`. The `env plan` definitions are for
sandboxes that don't exist, in a temporary folder.

- **If it passes:** set `MaxTested` to the version it prints.
- **If it fails:** start from the parser fixtures in `internal/sbx/sbx_test.go`.

## Documentation

- Keep the README short: what rk is, install, quick start, and the common tasks. Details go in
  `docs/`.
- When you add or rename a command, update `docs/reference.md`. A test checks that it lists
  every command.
- Examples show real output: run them against a scratch `RK_HOME`.
- The README's GIF is recorded from `docs/demo/demo.tape` with [VHS](https://github.com/charmbracelet/vhs).
  After changing the wizards, record it again with `mise run demo` or `docs/demo/record.sh`. It only needs Docker:
  it builds rk in a container and records it there, with a made-up home folder and a stand-in
  `sbx` that never starts a sandbox, so nothing from your machine ends up in the GIF.
  The captions are the `# caption:` comments in the tape; `docs/demo/captions` times them and
  burns them in with ffmpeg. Put each one just before the key that brings up its step.
