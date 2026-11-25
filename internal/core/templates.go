package core

import (
	"os"
	"path/filepath"
	"strings"
)

type Template struct {
	Name   string
	Dir    string
	Ref    string
	Tenant string
}

func listTemplates(dir string, root *Root) []Template {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Template
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(p, "Dockerfile")); err != nil {
			continue
		}
		ref := "rk/" + e.Name() + ":latest"
		tenant := ""
		if root != nil {
			tenant = root.Tenant
			ref = "rk/" + e.Name() + "-" + strings.ToLower(tenant) + ":latest"
		}
		out = append(out, Template{Name: e.Name(), Dir: p, Ref: ref, Tenant: tenant})
	}
	return out
}

func AvailableTemplates(root *Root, home string) []Template {
	var out []Template
	if root != nil {
		out = listTemplates(filepath.Join(root.SbxDir(home), "templates"), root)
	}
	return append(out, listTemplates(SharedTemplatesDir(home), nil)...)
}

func FindTemplate(ts []Template, name string) *Template {
	for i := range ts {
		if ts[i].Name == name {
			return &ts[i]
		}
	}
	return nil
}

func UsingTemplate(defs []Definition, ref string) []Definition {
	var out []Definition
	for _, d := range defs {
		if d.Template == ref {
			out = append(out, d)
		}
	}
	return out
}
