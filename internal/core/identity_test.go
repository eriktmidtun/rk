package core

import (
	"path/filepath"
	"strings"
	"testing"
)

func identityHome(t *testing.T) (string, *Registry) {
	home := t.TempDir()
	for _, n := range []string{"initech", "personal", "acme-sub"} {
		writeFile(t, filepath.Join(home, "ids", n, n+".yaml"), "kind: mixin\n")
	}
	reg := &Registry{Default: "acme", IdentityKits: "~/ids", Tenants: []Root{
		{Tenant: "acme", Projects: "~/projects", Sbx: "~/sbx-projects", Default: true, Identity: "acme-sub", Identities: []string{"acme-sub", "initech"}},
		{Tenant: "tenantb", Projects: "~/projects-tenantb", Sbx: "~/sbx-projects-tenantb"},
	}}
	return home, reg
}

func names(ids []Identity) string {
	var out []string
	for _, i := range ids {
		out = append(out, i.Name)
	}
	return strings.Join(out, ",")
}

func TestIdentities(t *testing.T) {
	home, reg := identityHome(t)
	all := ListIdentities(reg, home)
	if names(all) != "acme-sub,initech,personal" {
		t.Fatalf("all: %s", names(all))
	}
	if got := names(AllowedIdentities(*reg.Get("acme"), all)); got != "acme-sub,initech" {
		t.Errorf("acme allowed: %s", got)
	}
	if got := names(AllowedIdentities(*reg.Get("tenantb"), all)); got != "acme-sub,initech,personal" {
		t.Errorf("tenantb allowed (no list = any): %s", got)
	}
	secrets := map[string]bool{"initech": true, "personal": true}
	if got := names(SelectableIdentities(*reg.Get("acme"), all, secrets, nil)); got != "initech" {
		t.Errorf("acme selectable: %s", got)
	}
	if len(ListIdentities(&Registry{}, home)) != 0 {
		t.Error("no identityKits configured means no identities")
	}
}

func TestParseSecretNames(t *testing.T) {
	out := "SCOPE   TYPE     SERVICE   CREATED\nglobal  api-key  initech   2026-11-01\nglobal  oauth    anthropic 2026-11-02\n"
	got := ParseSecretNames(out)
	if !got["initech"] || !got["anthropic"] {
		t.Errorf("%v", got)
	}
}

func TestScanChecksIdentityKits(t *testing.T) {
	home, reg := identityHome(t)
	writeFile(t, filepath.Join(home, "sbx-projects/ok/sbxenv.yaml"), "schemaVersion: \"1\"\nname: ok\nagent: claude\nkits:\n  - ../../ids/initech\n  - docker.io/sbx/playwright:1.0\n")
	writeFile(t, filepath.Join(home, "sbx-projects/two/sbxenv.yaml"), "schemaVersion: \"1\"\nname: two\nagent: claude\nkits:\n  - ../../ids/initech\n  - source: ../../ids/acme-sub\n")
	writeFile(t, filepath.Join(home, "sbx-projects/notallowed/sbxenv.yaml"), "schemaVersion: \"1\"\nname: notallowed\nagent: claude\nkits:\n  - ../../ids/personal\n")
	defs, problems := Scan(reg, home)
	if len(defs) != 1 || defs[0].Name != "ok" || defs[0].Identity != "initech" {
		t.Fatalf("defs: %+v", defs)
	}
	joined := strings.Join(problemStrings(problems), "\n")
	for _, want := range []string{"more than one Claude account", `"personal" is not allowed for acme`} {
		if !strings.Contains(joined, want) {
			t.Errorf("want %q in:\n%s", want, joined)
		}
	}
}

func TestLoadRegistryWithIdentities(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `default: acme
identityKits: ~/ids
tenants:
  - name: acme
    projects: ~/projects
    sbx: ~/sbx-projects
    identity: initech
    identities: [initech]
`)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	r := reg.Get("acme")
	if r.Identity != "initech" || len(r.Identities) != 1 || reg.IdentityKitsDir(home) != filepath.Join(home, "ids") {
		t.Errorf("%+v %s", r, reg.IdentityKitsDir(home))
	}
	writeFile(t, filepath.Join(home, ".rk.yaml"), "tenants:\n  - {name: a, projects: ~/p, sbx: ~/s, identity: x, identities: [y]}\n")
	if _, err := LoadRegistry(home); err == nil {
		t.Error("want error when the default identity is not in the allowed list")
	}
}
