package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRegistryExpandsTilde(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `tenants:
  - name: default
    workspaces: ~/projects
    definitions: ~/sbx-projects
  - name: tenantb
    workspaces: /abs/projects-tenantb
    definitions: ~/sbx-projects-tenantb
`)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Tenants) != 2 {
		t.Fatalf("want 2 tenants, got %d", len(reg.Tenants))
	}
	if got := reg.Tenants[0].WorkspacesDir(home); got != filepath.Join(home, "projects") {
		t.Errorf("workspaces: got %s", got)
	}
	if got := reg.Tenants[1].WorkspacesDir(home); got != "/abs/projects-tenantb" {
		t.Errorf("abs workspaces: got %s", got)
	}
	if got := reg.Tenants[1].DefinitionsDir(home); got != filepath.Join(home, "sbx-projects-tenantb") {
		t.Errorf("definitions: got %s", got)
	}
}

func TestLoadRegistryDefault(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `default: acme
tenants:
  - {name: acme, workspaces: ~/projects, definitions: ~/sbx-projects}
  - {name: tenantb, workspaces: ~/work/b, definitions: ~/work/b-sbx}
`)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Get("acme").Default || reg.Get("tenantb").Default {
		t.Errorf("Default flags wrong: %+v", reg.Tenants)
	}
	if reg.DefaultRoot() == nil || reg.DefaultRoot().Tenant != "acme" {
		t.Errorf("DefaultRoot: %+v", reg.DefaultRoot())
	}

	writeFile(t, filepath.Join(home, ".rk.yaml"), "default: nobody\ntenants:\n  - {name: acme, workspaces: ~/p, definitions: ~/s}\n")
	if _, err := LoadRegistry(home); err == nil {
		t.Fatal("want error when default names an unknown tenant")
	}
}

func TestSaveKeepsDefault(t *testing.T) {
	home := t.TempDir()
	reg := &Registry{}
	if err := reg.Add(Root{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects"}, home); err != nil {
		t.Fatal(err)
	}
	reg.SetDefault("acme")
	if err := reg.Save(home); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(reg.Path())
	if !strings.Contains(string(data), "default: acme") || strings.Contains(string(data), "default: true") {
		t.Errorf("saved registry:\n%s", data)
	}
}

func TestLoadRegistryMissingFileIsEmpty(t *testing.T) {
	reg, err := LoadRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Tenants) != 0 {
		t.Fatalf("want empty registry, got %d tenants", len(reg.Tenants))
	}
}

func TestLoadRegistryRejectsDuplicateTenant(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `tenants:
  - {name: a, workspaces: ~/p1, definitions: ~/s1}
  - {name: a, workspaces: ~/p2, definitions: ~/s2}
`)
	if _, err := LoadRegistry(home); err == nil {
		t.Fatal("want error for duplicate tenant")
	}
}

func TestAddRootSavesTildePaths(t *testing.T) {
	home := t.TempDir()
	reg := &Registry{}
	if err := reg.Add(Root{Tenant: "tenantb", Workspaces: filepath.Join(home, "projects-tenantb"), Definitions: filepath.Join(home, "sbx-projects-tenantb")}, home); err != nil {
		t.Fatal(err)
	}
	if err := reg.Add(Root{Tenant: "tenantb", Workspaces: "x", Definitions: "y"}, home); err == nil {
		t.Fatal("want error when adding an existing tenant")
	}
	if err := reg.Save(home); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(reg.Path())
	if !strings.Contains(string(data), "~/projects-tenantb") {
		t.Errorf("want tilde path in saved registry, got:\n%s", data)
	}
	again, err := LoadRegistry(home)
	if err != nil || len(again.Tenants) != 1 {
		t.Fatalf("reload: %v %+v", err, again)
	}
}

func TestTenantForCwdMatchesWholeSegments(t *testing.T) {
	home := "/h"
	reg := &Registry{Tenants: []Root{
		{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects"},
		{Tenant: "tenantb", Workspaces: "~/projects-tenantb", Definitions: "~/sbx-projects-tenantb"},
	}}
	cases := map[string]string{
		"/h/projects":                    "acme",
		"/h/projects/repo/src":           "acme",
		"/h/projects-tenantb":            "tenantb",
		"/h/projects-tenantb/repo":       "tenantb",
		"/h/sbx-projects-tenantb/claude": "tenantb",
		"/h/sbx-projects":                "acme",
		"/h":                             "",
		"/h/projectsX":                   "",
	}
	for cwd, want := range cases {
		root := reg.RootForPath(cwd, home)
		got := ""
		if root != nil {
			got = root.Tenant
		}
		if got != want {
			t.Errorf("%s: want %q, got %q", cwd, want, got)
		}
	}
}

func setupRoots(t *testing.T) (string, *Registry) {
	home := t.TempDir()
	reg := &Registry{Default: "acme", Tenants: []Root{
		{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects", Default: true},
		{Tenant: "tenantb", Workspaces: "~/projects-tenantb", Definitions: "~/sbx-projects-tenantb"},
	}}
	return home, reg
}

func TestScanFindsDefinitions(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects/claude-projects/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-projects\nagent: claude\nworkspace: ../../projects\n")
	writeFile(t, filepath.Join(home, "sbx-projects/claude-web/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/claude-web-tenantb/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web-tenantb\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects/kits/somekit/spec.yaml"), "kind: mixin\n")

	defs, problems := Scan(reg, home)
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if len(defs) != 3 {
		t.Fatalf("want 3 definitions, got %d: %+v", len(defs), defs)
	}
	d := Find(defs, "claude-projects")
	if d == nil || d.Tenant != "acme" || d.Dir != filepath.Join(home, "sbx-projects/claude-projects") {
		t.Errorf("claude-workspaces: %+v", d)
	}
	if d.Workspace != filepath.Join(home, "projects") {
		t.Errorf("workspace not resolved relative to file: %s", d.Workspace)
	}
}

func TestScanReportsProblems(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects/web-b/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web-tenantb\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/claude-web-tenantb/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web-tenantb\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/claude-web/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/nameless/sbxenv.yaml"), "schemaVersion: \"1\"\nagent: claude\n")

	_, problems := Scan(reg, home)
	joined := strings.Join(problemStrings(problems), "\n")
	for _, want := range []string{"duplicate", "-tenantb", "no name"} {
		if !strings.Contains(joined, want) {
			t.Errorf("want problem mentioning %q, got:\n%s", want, joined)
		}
	}
}

func TestScanFlagsWorkspaceOutsideTenantProjects(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/claude-projects-tenantb/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-projects-tenantb\nagent: claude\nworkspace: ../../projects\n")
	_, problems := Scan(reg, home)
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "outside") {
		t.Fatalf("want one 'outside' problem, got %v", problems)
	}
}

func TestScanFlagsWorkspaceObjectForm(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects/p/sbxenv.yaml"), "schemaVersion: \"1\"\nname: p\nagent: claude\nworkspace:\n  path: ../../projects/repo\n")
	defs, problems := Scan(reg, home)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if defs[0].Workspace != filepath.Join(home, "projects/repo") {
		t.Errorf("got %s", defs[0].Workspace)
	}
}

func TestValidName(t *testing.T) {
	for name, ok := range map[string]bool{"claude-web": true, "web.tenantb_2": true, "bad name": false, "": false, "-x": false} {
		if err := ValidateName(name); (err == nil) != ok {
			t.Errorf("ValidateName(%q) = %v", name, err)
		}
	}
}

func problemStrings(ps []error) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Error()
	}
	return out
}

func TestWhichPicksDeepestWorkspace(t *testing.T) {
	defs := []Definition{
		{Name: "all", Workspace: "/h/projects"},
		{Name: "repo", Workspace: "/h/projects/repo"},
		{Name: "web"},
	}
	if d := Which(defs, "/h/projects/repo/src"); d == nil || d.Name != "repo" {
		t.Errorf("got %+v", d)
	}
	if d := Which(defs, "/h/projects/other.feature"); d == nil || d.Name != "all" {
		t.Errorf("got %+v", d)
	}
	if d := Which(defs, "/h/elsewhere"); d != nil {
		t.Errorf("got %+v", d)
	}
}

func TestScanReadsTemplate(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects/j/sbxenv.yaml"), "schemaVersion: \"1\"\nname: j\nagent: claude\nsandboxOptions:\n  template: rk/java:latest\n")
	defs, _ := Scan(reg, home)
	if len(defs) != 1 || defs[0].Template != "rk/java:latest" {
		t.Fatalf("%+v", defs)
	}
}

func TestValidateRoot(t *testing.T) {
	home := "/h"
	reg := &Registry{Tenants: []Root{{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects"}}}
	r := func(c, p, s string) Root { return Root{Tenant: c, Workspaces: p, Definitions: s} }
	cases := []struct {
		root Root
		ok   bool
	}{
		{r("tenantb", "~/projects-tenantb", "~/sbx-projects-tenantb"), true},
		{r("TenantB", "~/work/b/code", "~/work/b/sandboxes"), true},
		{r("tenantb", "~/projects/tenantb", "~/sbx-projects-tenantb"), false},
		{r("tenantb", "~/projects-tenantb", "~/projects-tenantb/sbx"), false},
		{r("tenantb", "~/projects-tenantb", "~/sbx-projects"), false},
		{r("Tenant B", "~/x", "~/y"), false},
		{r("acme", "~/projects", "~/sbx-projects"), true},
	}
	for _, c := range cases {
		if err := ValidateRoot(reg, c.root, home); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.root, err)
		}
	}
}

func TestScanFlagsAdditionalWorkspaceOutsideTenantProjects(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/a-tenantb/sbxenv.yaml"), "schemaVersion: \"1\"\nname: a-tenantb\nagent: claude\nworkspace: ../../projects-tenantb\nadditionalWorkspaces:\n  - path: ../../projects-tenantb/lib\n  - path: ../../projects/secret\n")
	_, problems := Scan(reg, home)
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "projects/secret") {
		t.Fatalf("want one problem about projects/secret, got %v", problems)
	}
}

func TestLoadRegistryCmd(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), "cmd: [--permission-mode, auto]\ntenants:\n  - {name: a, workspaces: ~/p, definitions: ~/s}\n")
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(reg.Cmd, " ") != "--permission-mode auto" {
		t.Errorf("%v", reg.Cmd)
	}
}

func TestDeleteDefinition(t *testing.T) {
	home, reg := setupRoots(t)
	writeFile(t, filepath.Join(home, "sbx-projects/old/sbxenv.yaml"), "schemaVersion: \"1\"\nname: old\nagent: claude\n")
	defs, _ := Scan(reg, home)
	d := Find(defs, "old")
	if err := DeleteDefinition(*d, reg, home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.Dir); !os.IsNotExist(err) {
		t.Fatal("definition folder still exists")
	}

	outside := Definition{Name: "x", Tenant: "acme", Dir: filepath.Join(home, "projects")}
	writeFile(t, filepath.Join(home, "projects/sbxenv.yaml"), "x")
	if err := DeleteDefinition(outside, reg, home); err == nil {
		t.Error("must refuse a folder outside the tenant's definitions folder")
	}
	root := Definition{Name: "x", Tenant: "acme", Dir: filepath.Join(home, "sbx-projects")}
	if err := DeleteDefinition(root, reg, home); err == nil {
		t.Error("must refuse the definitions folder itself")
	}
	empty := Definition{Name: "y", Tenant: "acme", Dir: filepath.Join(home, "sbx-projects/kits")}
	os.MkdirAll(empty.Dir, 0o755)
	if err := DeleteDefinition(empty, reg, home); err == nil {
		t.Error("must refuse a folder without sbxenv.yaml")
	}
}

func TestScanAllowsExtraMounts(t *testing.T) {
	home, reg := setupRoots(t)
	reg.Get("tenantb").ExtraMounts = []string{"~/.config/shared-tool"}
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/a-tenantb/sbxenv.yaml"), "schemaVersion: \"1\"\nname: a-tenantb\nagent: claude\nworkspace: ../../projects-tenantb\nadditionalWorkspaces:\n  - path: ../../.config/shared-tool\n  - path: ../../.config/shared-tool/scripts\n  - path: ../../.config/other\n")
	_, problems := Scan(reg, home)
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), ".config/other") || !strings.Contains(problems[0].Error(), "extraMounts") {
		t.Fatalf("want one problem about .config/other, got %v", problems)
	}
}

func TestValidateRootExtraMounts(t *testing.T) {
	home := "/h"
	reg := &Registry{Tenants: []Root{
		{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects", ExtraMounts: []string{"~/.config/acme"}},
	}}
	r := func(extra ...string) Root {
		return Root{Tenant: "tenantc", Workspaces: "~/code-c", Definitions: "~/sbx-c", ExtraMounts: extra}
	}
	cases := []struct {
		root Root
		ok   bool
	}{
		{r("~/.config/shared-tool"), true},
		{r("/opt/shared"), true},
		{r(".config/shared-tool"), false},
		{r("~"), false},
		{r("~/sbx-c/kits"), false},
		{r("~/projects/repo"), false},
		{r("~/sbx-projects"), false},
		{r("~/.config"), false},
	}
	for _, c := range cases {
		if err := ValidateRoot(reg, c.root, home); (err == nil) != c.ok {
			t.Errorf("%v: %v", c.root.ExtraMounts, err)
		}
	}
}

func TestRegistryPath(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(home, ".config/rk/rk.yaml")
	if p := RegistryPath(home, ""); p != xdg {
		t.Errorf("neither exists: want %s, got %s", xdg, p)
	}
	writeFile(t, LegacyConfigPath(home), "tenants: []\n")
	if p := RegistryPath(home, ""); p != LegacyConfigPath(home) {
		t.Errorf("legacy only: got %s", p)
	}
	writeFile(t, xdg, "tenants: []\n")
	if p := RegistryPath(home, ""); p != xdg {
		t.Errorf("both: the XDG file wins, got %s", p)
	}
	other := t.TempDir()
	writeFile(t, filepath.Join(other, "rk/rk.yaml"), "tenants: []\n")
	if p := RegistryPath(home, other); p != filepath.Join(other, "rk/rk.yaml") {
		t.Errorf("XDG_CONFIG_HOME: got %s", p)
	}
	if p := ConfigPath(home, "relative"); p != xdg {
		t.Errorf("a relative XDG_CONFIG_HOME is ignored: got %s", p)
	}
}

func TestSaveCreatesConfigFolder(t *testing.T) {
	home := t.TempDir()
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	reg.Default = ""
	if err := reg.Save(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/rk/rk.yaml")); err != nil {
		t.Fatal(err)
	}
	legacy := t.TempDir()
	writeFile(t, LegacyConfigPath(legacy), "tenants: []\n")
	reg, _ = LoadRegistry(legacy)
	if err := reg.Save(legacy); err != nil || reg.Path() != LegacyConfigPath(legacy) {
		t.Errorf("a legacy file is saved in place: %v %s", err, reg.Path())
	}
}
