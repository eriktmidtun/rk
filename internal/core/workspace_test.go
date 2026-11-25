package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceChoices(t *testing.T) {
	home := t.TempDir()
	root := Root{Tenant: "acme", Projects: "~/projects", Sbx: "~/sbx-projects", Default: true}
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

func TestSuggestName(t *testing.T) {
	home := "/h"
	acme := Root{Tenant: "acme", Projects: "~/projects", Default: true}
	b := Root{Tenant: "tenantb", Projects: "~/work/b"}
	cases := []struct {
		root Root
		ws   string
		want string
	}{
		{acme, "/h/projects", "claude-projects"},
		{acme, "/h/projects/web-app", "claude-web-app"},
		{acme, "/h/projects/My Repo", "claude-my-repo"},
		{b, "/h/work/b", "claude-projects-tenantb"},
		{b, "/h/work/b/api", "claude-api-tenantb"},
	}
	for _, c := range cases {
		if got := SuggestName(c.root, c.ws, home); got != c.want {
			t.Errorf("%s: got %s want %s", c.ws, got, c.want)
		}
	}
}
