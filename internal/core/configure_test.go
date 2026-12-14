package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setupConfigure(t *testing.T, env string) (string, *Registry, Definition) {
	t.Helper()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `default: acme
tenants:
  - name: acme
    workspaces: ~/projects
    definitions: ~/sbx-projects
    extraMounts: [~/.config/shared-tool]
remoteKits:
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1
remoteIdentities:
  - name: initech
    source: git+ssh://git@github.com/initech/sbx-kit-initech.git
identitySecrets:
  initech:
    ref: op://Vault/Initech/credential
`)
	for _, k := range []string{".sbx/kits/claude-home", ".sbx/kits/claude-history", ".sbx/identities/work"} {
		writeFile(t, filepath.Join(home, k, "spec.yaml"), "kind: mixin\n")
	}
	writeFile(t, filepath.Join(home, "sbx-projects/claude-repo/sbxenv.yaml"), env)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	defs, problems := Scan(reg, home)
	if len(problems) != 0 || len(defs) != 1 {
		t.Fatalf("%v %+v", problems, defs)
	}
	return home, reg, defs[0]
}

const configureEnv = `# managed by hand too
schemaVersion: "1"
name: claude-repo
agent: claude
workspace: ../../projects/repo # the repo
kits:
  - ../../.sbx/kits/claude-home
  - source: ../../.sbx/kits/hand-made
    with: param
  - ../../.sbx/identities/work
env:
  SBX_HIDE_PATHS: .env, secrets
sandboxOptions:
  template: rk/java:latest
  cpus: 4
secrets:
  work:
    command: bw get password claude-work
  other:
    ref: op://x/other
`

func reconfigure(t *testing.T, home string, reg *Registry, d Definition, c Configuration) Definition {
	t.Helper()
	data, err := Reconfigure(d, c, reg, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveDefinitionFile(d, data); err != nil {
		t.Fatal(err)
	}
	defs, problems := Scan(reg, home)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	return *Find(defs, d.Name)
}

func TestReconfigureUnchangedKeepsFile(t *testing.T) {
	home, reg, d := setupConfigure(t, configureEnv)
	data, err := Reconfigure(d, d.Configuration(), reg, home)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != configureEnv {
		t.Errorf("unchanged configuration rewrote the file:\n%s", data)
	}
}

func TestReconfigureKeepsUnmanagedFields(t *testing.T) {
	home, reg, d := setupConfigure(t, configureEnv)
	c := d.Configuration()
	c.Kits = []string{
		filepath.Join(home, ".sbx/kits/hand-made"),
		filepath.Join(home, ".sbx/kits/claude-history"),
		"docker.io/sbx/playwright:1.61.1",
		"git+ssh://git@github.com/initech/sbx-kit-initech.git",
	}
	c.Secrets = IdentitySecrets(d.Secrets, d.Identity, "initech", reg.IdentitySecrets)
	c.Template = ""
	c.Agent = "codex"
	reg.RemoteIdentities[0].Agent = "codex"
	c.AdditionalWorkspaces = []string{filepath.Join(home, ".config/shared-tool")}

	got := reconfigure(t, home, reg, d, c)
	data, _ := os.ReadFile(d.File())
	text := string(data)
	for _, want := range []string{
		"# managed by hand too", "# the repo", "SBX_HIDE_PATHS: .env, secrets", "cpus: 4", "with: param",
		"- ../../.sbx/kits/claude-history", "- docker.io/sbx/playwright:1.61.1", "- path: ../../.config/shared-tool",
		"op://x/other", "op://Vault/Initech/credential",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, gone := range []string{"claude-home", "identities/work", "template:", "bw get password"} {
		if strings.Contains(text, gone) {
			t.Errorf("%q should be gone:\n%s", gone, text)
		}
	}
	if got.Identity != "initech" || got.Agent != "codex" || got.Template != "" || got.Name != "claude-repo" {
		t.Errorf("%+v", got)
	}
	if !slices.Equal(got.Kits, c.Kits) {
		t.Errorf("kits %v", got.Kits)
	}
}

func TestReconfigureAddsMissingBlocks(t *testing.T) {
	home, reg, d := setupConfigure(t, "schemaVersion: \"1\"\nname: claude-repo\nagent: claude\nenv:\n    FOO: bar\n")
	c := d.Configuration()
	c.Workspace = filepath.Join(home, "projects/repo")
	c.Kits = []string{filepath.Join(home, ".sbx/kits/claude-home"), filepath.Join(home, ".sbx/identities/work")}
	c.Template = "rk/java:latest"
	c.Secrets = IdentitySecrets(d.Secrets, "", "work", map[string]SecretSource{"work": {Command: "bw get password w"}})
	got := reconfigure(t, home, reg, d, c)
	if got.Workspace != c.Workspace || got.Identity != "work" || got.Template != "rk/java:latest" || got.Secrets["work"].Command != "bw get password w" {
		t.Errorf("%+v", got)
	}
	data, _ := os.ReadFile(d.File())
	if !strings.Contains(string(data), "FOO: bar") || !strings.Contains(string(data), "    - ../../.sbx/kits/claude-home") {
		t.Errorf("%s", data)
	}
}

func TestReconfigureKeepsWorkspaceObjectAndPinnedRemote(t *testing.T) {
	home, reg, d := setupConfigure(t, `schemaVersion: "1"
name: claude-repo
agent: claude
workspace:
  path: ../../projects/repo
  readOnly: true
kits:
  - git+ssh://git@github.com/initech/sbx-kit-initech.git?ref=v1
`)
	c := d.Configuration()
	c.Workspace = filepath.Join(home, "projects/other")
	c.Kits = []string{"git+ssh://git@github.com/initech/sbx-kit-initech.git"}
	data, err := Reconfigure(d, c, reg, home)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "path: ../../projects/other") || !strings.Contains(text, "readOnly: true") || !strings.Contains(text, "?ref=v1") {
		t.Errorf("%s", text)
	}
}

func TestReconfigureRefusesBrokenRules(t *testing.T) {
	home, reg, d := setupConfigure(t, configureEnv)
	c := d.Configuration()
	c.AdditionalWorkspaces = []string{filepath.Join(home, "elsewhere")}
	if _, err := Reconfigure(d, c, reg, home); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("want mount outside error, got %v", err)
	}
	c = d.Configuration()
	c.Kits = append(c.Kits, "git+ssh://git@github.com/initech/sbx-kit-initech.git")
	if _, err := Reconfigure(d, c, reg, home); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Errorf("want two identities error, got %v", err)
	}
}

func TestKitChoices(t *testing.T) {
	home, reg, d := setupConfigure(t, configureEnv)
	available := AvailableKitsWithRemote(reg, *reg.Get("acme"), home)
	opts, selected := KitChoices(d, available, reg, home)
	var names []string
	for _, o := range opts {
		names = append(names, o.Name)
	}
	if strings.Join(names, ",") != "claude-history,claude-home,playwright,hand-made (in definition)" {
		t.Errorf("options %v", names)
	}
	want := []string{filepath.Join(home, ".sbx/kits/claude-home"), filepath.Join(home, ".sbx/kits/hand-made")}
	if !slices.Equal(selected, want) {
		t.Errorf("selected %v", selected)
	}
}

func TestIdentitySecrets(t *testing.T) {
	cur := map[string]SecretSource{"work": {Command: "custom"}, "other": {Ref: "op://o"}}
	defaults := map[string]SecretSource{"work": {Ref: "op://w"}, "initech": {Ref: "op://k"}}
	if got := IdentitySecrets(cur, "work", "work", defaults); got["work"].Command != "custom" || len(got) != 2 {
		t.Errorf("unchanged identity must keep its secret: %v", got)
	}
	got := IdentitySecrets(cur, "work", "initech", defaults)
	if _, ok := got["work"]; ok || got["initech"].Ref != "op://k" || got["other"].Ref != "op://o" {
		t.Errorf("%v", got)
	}
	if got := IdentitySecrets(cur, "work", "", defaults); len(got) != 1 {
		t.Errorf("%v", got)
	}
	if cur["work"].Command != "custom" || len(cur) != 2 {
		t.Errorf("input modified: %v", cur)
	}
}
