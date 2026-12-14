package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceChoices(t *testing.T) {
	home := t.TempDir()
	root := Root{Tenant: "acme", Workspaces: "~/projects", Definitions: "~/sbx-projects", Default: true}
	p := filepath.Join(home, "projects")
	for _, d := range []string{"web-app/.git", "api", ".hidden", "zeta/.git"} {
		if err := os.MkdirAll(filepath.Join(p, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(p, "notes.txt"), "x")

	got := WorkspaceChoices(root, home)
	want := []WorkspaceChoice{
		{Path: p, All: true},
		{Path: filepath.Join(p, "api")},
		{Path: filepath.Join(p, "web-app"), Git: true},
		{Path: filepath.Join(p, "zeta"), Git: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestPreselectWorkspace(t *testing.T) {
	p := "/h/projects"
	choices := []WorkspaceChoice{{Path: p, All: true}, {Path: p + "/api"}, {Path: p + "/web-app"}}
	cases := map[string]string{
		"/h/projects/web-app/src/x": p + "/web-app",
		"/h/projects/api":           p + "/api",
		"/h/projects":               p,
		"/h/projects/web-app.feat":  p,
		"/elsewhere":                p,
	}
	for cwd, want := range cases {
		if got := PreselectWorkspace(choices, cwd); got != want {
			t.Errorf("%s: got %s want %s", cwd, got, want)
		}
	}
}

func TestFolderCandidates(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"code/a", "code/b", ".hidden/x", "Library/x", "work/acme/repo", "notes"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	reg := &Registry{Tenants: []Root{{Tenant: "acme", Workspaces: "~/work/acme", Definitions: "~/sandboxes/acme"}}}
	var got []string
	for _, p := range FolderCandidates(reg, home) {
		rel, _ := filepath.Rel(home, p)
		got = append(got, rel)
	}
	want := []string{"code", "code/a", "code/b", "notes"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got %v want %v", got, want)
	}
}
