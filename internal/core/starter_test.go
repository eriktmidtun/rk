package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderWorkspaceStarterUsesRelativePaths(t *testing.T) {
	home := "/h"
	spec := Spec{
		Name:      "claude-projects-tenantb",
		Agent:     "claude",
		Dir:       "/h/sbx-projects-tenantb/claude-projects-tenantb",
		Workspace: "/h/projects-tenantb",
		Kits:      []string{"/h/.sbx/kits/claude-home", "/h/sbx-projects-tenantb/kits/vpn"},
		Template:  "rk/java:latest",
	}
	out, err := Render(spec, home)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		`schemaVersion: "1"`,
		"name: claude-projects-tenantb",
		"agent: claude",
		"workspace: ../../projects-tenantb",
		"- ../../.sbx/kits/claude-home",
		"- ../kits/vpn",
		"template: rk/java:latest",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}

func TestRenderWebStarterOmitsWorkspace(t *testing.T) {
	out, err := Render(Spec{Name: "claude-web", Agent: "claude", Dir: "/h/sbx-projects/claude-web"}, "/h")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "workspace") || strings.Contains(s, "kits") || strings.Contains(s, "sandboxOptions") {
		t.Errorf("unexpected fields in:\n%s", s)
	}
}

func TestWrittenStarterScansBack(t *testing.T) {
	home, reg := setupRoots(t)
	spec := Spec{
		Name:      "claude-projects",
		Agent:     "claude",
		Dir:       filepath.Join(home, "sbx-projects/claude-projects"),
		Workspace: filepath.Join(home, "projects"),
	}
	if err := WriteDefinition(spec, home); err != nil {
		t.Fatal(err)
	}
	if err := WriteDefinition(spec, home); err == nil {
		t.Fatal("want error when the definition already exists")
	}
	defs, problems := Scan(reg, home)
	if len(problems) != 0 || len(defs) != 1 || defs[0].Workspace != spec.Workspace {
		t.Fatalf("defs=%+v problems=%v", defs, problems)
	}
}

func TestDefaultSpecs(t *testing.T) {
	home := "/h"
	root := Root{Tenant: "tenantb", Workspaces: "~/projects-tenantb", Definitions: "~/sbx-projects-tenantb"}
	reg := &Registry{}
	ws := DefaultSpec(reg, KindWorkspace, root, home)
	if ws.Name != "claude-workspace-tenantb" || ws.Workspace != "/h/projects-tenantb" || ws.Dir != "/h/sbx-projects-tenantb/claude-workspace-tenantb" {
		t.Errorf("workspace spec: %+v", ws)
	}
	web := DefaultSpec(reg, KindWeb, Root{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects", Default: true}, home)
	if web.Name != "claude-web" || web.Workspace != "" {
		t.Errorf("web spec: %+v", web)
	}
}

func TestAvailableKitsAndDefaults(t *testing.T) {
	home := t.TempDir()
	root := Root{Tenant: "tenantb", Workspaces: "~/projects-tenantb", Definitions: "~/sbx-projects-tenantb"}
	writeFile(t, filepath.Join(home, ".sbx/kits/claude-home/claude-home.yaml"), "kind: mixin\n")
	writeFile(t, filepath.Join(home, ".sbx/kits/open-network/open-network.yaml"), "kind: mixin\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/kits/vpn/spec.yaml"), "kind: mixin\n")
	writeFile(t, filepath.Join(home, ".sbx/kits/stray/other.yaml"), "kind: mixin\n")
	if err := os.MkdirAll(filepath.Join(home, ".sbx/kits/not-a-kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg := &Registry{}
	kits := AvailableKits(reg, root, home)
	if len(kits) != 3 {
		t.Fatalf("want 3 kits, got %+v", kits)
	}
	web := DefaultKits(reg.DefaultKitNames(KindWeb), kits)
	if len(web) != 2 {
		t.Errorf("web defaults: %v", web)
	}
	ws := DefaultKits(reg.DefaultKitNames(KindWorkspace), kits)
	if len(ws) != 1 || filepath.Base(ws[0]) != "claude-home" {
		t.Errorf("workspace defaults: %v", ws)
	}
}

func TestRenderCmd(t *testing.T) {
	out, err := Render(Spec{Name: "x", Agent: "claude", Dir: "/h/s/x", Cmd: []string{"--permission-mode", "auto"}}, "/h")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "cmd:\n    - --permission-mode\n    - auto\n") {
		t.Errorf("got:\n%s", out)
	}
	out, _ = Render(Spec{Name: "x", Agent: "claude", Dir: "/h/s/x"}, "/h")
	if strings.Contains(string(out), "cmd") {
		t.Errorf("cmd should be omitted when empty:\n%s", out)
	}
}
