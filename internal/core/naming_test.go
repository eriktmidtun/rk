package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestSandboxName(t *testing.T) {
	cases := []struct {
		pattern string
		v       NameVars
		want    string
	}{
		{DefaultNamePattern, NameVars{Agent: "claude", Folder: "billing", Tenant: "globex"}, "claude-billing-globex"},
		{"{agent}-{kind}-{tenant}", NameVars{Agent: "claude", Kind: "web"}, "claude-web"},
		{"{tenant}-{agent}-{folder}", NameVars{Agent: "claude", Folder: "My Repo"}, "claude-my-repo"},
		{"{agent}--{template}.", NameVars{Agent: "Claude", Template: "java"}, "claude-java"},
	}
	for _, c := range cases {
		if got := SandboxName(c.pattern, c.v); got != c.want {
			t.Errorf("SandboxName(%q, %+v) = %q, want %q", c.pattern, c.v, got, c.want)
		}
	}
}

func TestFreeName(t *testing.T) {
	taken := map[string]bool{"a": true, "a-2": true}
	if got := FreeName("a", func(n string) bool { return taken[n] }); got != "a-3" {
		t.Errorf("got %s", got)
	}
	if got := FreeName("b", func(n string) bool { return taken[n] }); got != "b" {
		t.Errorf("got %s", got)
	}
}

func TestRegistrySandboxName(t *testing.T) {
	reg := &Registry{}
	globex := Root{Tenant: "globex", Workspaces: "~/work/globex"}
	cases := []struct {
		kind      Kind
		workspace string
		want      string
	}{
		{KindWorkspace, "/h/work/globex/billing", "claude-billing-globex"},
		{KindWorkspace, "/h/work/globex", "claude-workspace-globex"},
		{KindWorkspace, "/h/work/globex/", "claude-workspace-globex"},
		{KindWeb, "", "claude-web-globex"},
	}
	for _, c := range cases {
		if got := reg.SandboxName(globex, "claude", c.kind, c.workspace, "/h"); got != c.want {
			t.Errorf("%s %q: got %s, want %s", c.kind, c.workspace, got, c.want)
		}
	}
	globex.NamePattern = "{tenant}-{kind}"
	if got := reg.SandboxName(globex, "claude", KindWorkspace, "/h/work/globex/api", "/h"); got != "globex-workspace" {
		t.Errorf("namePattern must override the default: got %s", got)
	}
	reg.Defaults.Name = "{agent}-{kind}-{tenant}"
	if got := reg.SandboxName(Root{Tenant: "initech"}, "claude", KindWorkspace, "/h/x/api", "/h"); got != "claude-workspace-initech" {
		t.Errorf("defaults.name: got %s", got)
	}
	acme := Root{Tenant: "acme", Workspaces: "~/code", Default: true}
	if got := (&Registry{}).SandboxName(acme, "claude", KindWorkspace, "/h/code/webshop", "/h"); got != "claude-webshop" {
		t.Errorf("default tenant leaves out {tenant}: got %s", got)
	}
}

func TestDefaultsPatterns(t *testing.T) {
	reg := &Registry{}
	if got := reg.DefinitionsFor("globex"); got != "~/sandboxes/globex" {
		t.Errorf("built-in definitions: %s", got)
	}
	if got := reg.WorkspacesFor("globex"); got != "" {
		t.Errorf("no built-in workspaces: %s", got)
	}
	if got := fmt.Sprint(reg.DefaultKitNames(KindWeb)); got != "[claude-home open-network]" {
		t.Errorf("built-in web kits: %s", got)
	}
	reg.Defaults = Defaults{
		Workspaces:  "~/code/{tenant}",
		Definitions: "~/defs/{tenant}",
		Kits:        map[string][]string{"workspace": {"hide-paths"}},
		Template:    "registry.local/{tenant}/{template}:dev",
	}
	if got := reg.WorkspacesFor("globex"); got != "~/code/globex" {
		t.Errorf("workspaces: %s", got)
	}
	if got := reg.DefinitionsFor("globex"); got != "~/defs/globex" {
		t.Errorf("definitions: %s", got)
	}
	if got := fmt.Sprint(reg.DefaultKitNames(KindWorkspace)); got != "[hide-paths]" {
		t.Errorf("workspace kits: %s", got)
	}
	if got := fmt.Sprint(reg.DefaultKitNames(KindWeb)); got != "[claude-home open-network]" {
		t.Errorf("unset kind keeps the built-in kits: %s", got)
	}
	if got := reg.TemplateRef("java", ""); got != "registry.local/java:dev" {
		t.Errorf("shared template: %s", got)
	}
	if got := reg.TemplateRef("java", "Globex"); got != "registry.local/globex/java:dev" {
		t.Errorf("tenant template: %s", got)
	}
}

func TestDefaultTemplateRef(t *testing.T) {
	reg := &Registry{}
	if got := reg.TemplateRef("java", ""); got != "rk/java:latest" {
		t.Errorf("shared: %s", got)
	}
	if got := reg.TemplateRef("java", "tenantb"); got != "rk/java-tenantb:latest" {
		t.Errorf("tenant: %s", got)
	}
}

func TestSharedFolders(t *testing.T) {
	reg := &Registry{}
	if reg.SharedKitsDir("/h") != "/h/.sbx/kits" || reg.SharedTemplatesDir("/h") != "/h/.sbx/templates" {
		t.Error("built-in shared folders")
	}
	reg.SharedKits, reg.SharedTemplates = "~/kits", "/opt/templates"
	if reg.SharedKitsDir("/h") != "/h/kits" || reg.SharedTemplatesDir("/h") != "/opt/templates" {
		t.Error("configured shared folders")
	}
}

func TestLoadRegistryRejectsOldKeys(t *testing.T) {
	home := t.TempDir()
	writeFile(t, LegacyConfigPath(home), "tenants:\n  - name: acme\n    projects: ~/code\n    sbx: ~/sbx\n")
	_, err := LoadRegistry(home)
	if err == nil || !strings.Contains(err.Error(), "rename projects: to workspaces:") {
		t.Errorf("got %v", err)
	}
}
