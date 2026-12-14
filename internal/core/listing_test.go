package core

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestListDefinitionsJSON(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `default: acme
tenants:
  - name: acme
    workspaces: ~/projects
    definitions: ~/sbx-projects
  - name: tenantb
    workspaces: ~/projects-tenantb
    definitions: ~/sbx-projects-tenantb
    extraMounts: [~/.config/shared-tool]
remoteKits:
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1
`)
	writeFile(t, filepath.Join(home, ".sbx/identities/work/spec.yaml"), "kind: mixin\n")
	writeFile(t, filepath.Join(home, "sbx-projects/claude-web/sbxenv.yaml"), "schemaVersion: \"1\"\nname: claude-web\nagent: claude\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/repo-tenantb/sbxenv.yaml"), `schemaVersion: "1"
name: repo-tenantb
agent: claude
workspace: ../../projects-tenantb/repo
additionalWorkspaces:
  - path: ../../.config/shared-tool
kits:
  - ../../.sbx/kits/claude-home
  - docker.io/sbx/playwright:1.61.1
  - ../../.sbx/identities/work
sandboxOptions:
  template: rk/java-tenantb:latest
secrets:
  work:
    ref: op://x/y
  anthropic:
    command: echo hi
`)
	writeFile(t, filepath.Join(home, "sbx-projects/broken/sbxenv.yaml"), "schemaVersion: \"1\"\nname: broken\nagent: claude\nworkspace: ../../projects-tenantb\n")

	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	defs, problems := Scan(reg, home)
	if len(problems) != 1 {
		t.Fatalf("want the broken definition reported, got %v", problems)
	}
	data, err := json.Marshal(ListDefinitions(defs))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"claude-web","tenant":"acme","dir":"H/sbx-projects/claude-web","agent":"claude","workspace":"","additionalWorkspaces":[],"kits":[],"identity":"","template":"","secrets":[]},` +
		`{"name":"repo-tenantb","tenant":"tenantb","dir":"H/sbx-projects-tenantb/repo-tenantb","agent":"claude","workspace":"H/projects-tenantb/repo","additionalWorkspaces":["H/.config/shared-tool"],` +
		`"kits":["H/.sbx/kits/claude-home","docker.io/sbx/playwright:1.61.1","H/.sbx/identities/work"],"identity":"work","template":"rk/java-tenantb:latest","secrets":["anthropic","work"]}]`
	if got := string(data); got != strings.ReplaceAll(want, "H/", home+"/") {
		t.Errorf("got\n%s", got)
	}
}

func TestListDefinitionsEmptyIsArray(t *testing.T) {
	data, _ := json.Marshal(ListDefinitions(nil))
	if string(data) != "[]" {
		t.Errorf("got %s", data)
	}
	data, _ = json.Marshal(ListTenants(&Registry{}, "/h"))
	if string(data) != "[]" {
		t.Errorf("got %s", data)
	}
}

func TestListTenantsJSON(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".rk.yaml"), `default: acme
tenants:
  - name: acme
    workspaces: ~/projects
    definitions: /abs/sbx-projects
    identity: acme-max
    identities: [acme-max, other]
  - name: tenantb
    workspaces: ~/projects-tenantb
    definitions: ~/sbx-projects-tenantb
    extraMounts: [~/.config/shared-tool, /opt/shared]
`)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(ListTenants(reg, home))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"acme","workspaces":"H/projects","definitions":"/abs/sbx-projects","extraMounts":[],"identity":"acme-max","identities":["acme-max","other"],"default":true},` +
		`{"name":"tenantb","workspaces":"H/projects-tenantb","definitions":"H/sbx-projects-tenantb","extraMounts":["H/.config/shared-tool","/opt/shared"],"identity":"","identities":[],"default":false}]`
	if got := string(data); got != strings.ReplaceAll(want, "H/", home+"/") {
		t.Errorf("got\n%s", got)
	}
}
