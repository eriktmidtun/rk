package core

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKitRequires(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "list/list.yaml"), "kind: mixin\nrequires: [\"claude\", \"claude-identity-x@1.0.0\"]\n")
	writeFile(t, filepath.Join(dir, "spec/spec.yaml"), "kind: mixin\nrequires:\n  agent: codex\n")
	writeFile(t, filepath.Join(dir, "none/none.yaml"), "kind: mixin\n")
	for kit, want := range map[string]string{"list": "claude,claude-identity-x", "spec": "codex", "none": "", "missing": ""} {
		if got := strings.Join(KitRequires(filepath.Join(dir, kit)), ","); got != want {
			t.Errorf("%s: got %q want %q", kit, got, want)
		}
	}
	if KitAgent(filepath.Join(dir, "list")) != "claude" || KitAgent(filepath.Join(dir, "none")) != "" {
		t.Error("KitAgent")
	}
}

func TestForAgent(t *testing.T) {
	kits := []Kit{
		{Name: "claude-home", Requires: []string{"claude"}},
		{Name: "open-network"},
		{Name: "codex-home", Requires: []string{"codex"}},
		{Name: "needs-other-kit", Requires: []string{"claude-home"}},
		{Name: "playwright", Remote: true},
	}
	var got []string
	for _, k := range ForAgent(kits, "claude") {
		got = append(got, k.Name)
	}
	if !slices.Equal(got, []string{"claude-home", "open-network", "needs-other-kit", "playwright"}) {
		t.Errorf("%v", got)
	}
}

func TestIdentityAgents(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "ids/work/work.yaml"), "kind: mixin\nrequires: [\"claude\"]\n")
	writeFile(t, filepath.Join(home, "ids/bare/bare.yaml"), "kind: mixin\n")
	reg := &Registry{IdentityKits: "~/ids", RemoteIdentities: []RemoteKit{
		{Name: "old", Source: "git+ssh://git@github.com/a/old.git"},
		{Name: "cx", Source: "git+ssh://git@github.com/a/cx.git", Agent: "codex"},
	}}
	agents := map[string]string{}
	for _, id := range ListIdentities(reg, home) {
		agents[id.Name] = id.Agent
	}
	want := map[string]string{"work": "claude", "bare": "", "old": "claude", "cx": "codex"}
	for n, a := range want {
		if agents[n] != a {
			t.Errorf("%s: got %q want %q", n, agents[n], a)
		}
	}
	if got := names(IdentitiesForAgent(ListIdentities(reg, home), "claude")); got != "old,work" {
		t.Errorf("claude identities: %s", got)
	}
}

func TestScanRejectsAccountForAnotherAgent(t *testing.T) {
	home, reg := identityHome(t)
	writeFile(t, filepath.Join(home, "ids/cx/cx.yaml"), "kind: mixin\nrequires: [\"codex\"]\n")
	reg.Tenants[0].Identities = nil
	writeFile(t, filepath.Join(home, "sbx-projects/mixed/sbxenv.yaml"), "schemaVersion: \"1\"\nname: mixed\nagent: claude\nkits:\n  - ../../ids/cx\n")
	writeFile(t, filepath.Join(home, "sbx-projects/ok/sbxenv.yaml"), "schemaVersion: \"1\"\nname: ok\nagent: claude\nkits:\n  - ../../ids/initech\n")
	defs, problems := Scan(reg, home)
	if len(defs) != 1 || defs[0].Name != "ok" {
		t.Fatalf("defs: %+v", defs)
	}
	if joined := strings.Join(problemStrings(problems), "\n"); !strings.Contains(joined, `account "cx" is for codex, but the agent is claude`) {
		t.Errorf("problems:\n%s", joined)
	}
}

func TestCheckAgent(t *testing.T) {
	if CheckAgent("claude") != nil {
		t.Error("claude is supported")
	}
	if err := CheckAgent("codex"); err == nil || !strings.Contains(err.Error(), "not supported by rk yet") {
		t.Errorf("codex: %v", err)
	}
	if AccountLabel("claude") != "Claude account" || AccountLabel("codex") != "account" {
		t.Error("AccountLabel")
	}
}
