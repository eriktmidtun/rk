package core

import (
	"path/filepath"
	"testing"
)

func TestAvailableTemplatesPrefersTenant(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".sbx/templates/java/Dockerfile"), "FROM x\n")
	writeFile(t, filepath.Join(home, ".sbx/templates/node/Dockerfile"), "FROM x\n")
	writeFile(t, filepath.Join(home, "sbx-projects-tenantb/templates/java/Dockerfile"), "FROM y\n")
	root := &Root{Tenant: "tenantb", Workspaces: "~/projects-tenantb", Definitions: "~/sbx-projects-tenantb"}

	ts := AvailableTemplates(&Registry{}, root, home)
	if len(ts) != 3 {
		t.Fatalf("%+v", ts)
	}
	j := FindTemplate(ts, "java")
	if j.Tenant != "tenantb" || j.Ref != "rk/java-tenantb:latest" {
		t.Errorf("tenant template should win: %+v", j)
	}
	if n := FindTemplate(ts, "node"); n.Ref != "rk/node:latest" {
		t.Errorf("%+v", n)
	}
	writeFile(t, filepath.Join(home, "sbx-projects/templates/java/Dockerfile"), "FROM z\n")
	acme := &Root{Tenant: "Acme", Workspaces: "~/projects", Definitions: "~/sbx-projects", Default: true}
	if a := FindTemplate(AvailableTemplates(&Registry{}, acme, home), "java"); a.Ref != "rk/java-acme:latest" {
		t.Errorf("default tenant's template must not collide with the shared one and must be lowercase: %+v", a)
	}
	if len(AvailableTemplates(&Registry{}, nil, home)) != 2 {
		t.Error("shared only without a root")
	}
}
