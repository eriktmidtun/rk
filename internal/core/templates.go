package core

import (
	"os"
	"path/filepath"
)

type Template struct {
	Name   string
	Dir    string
	Ref    string
	Tenant string
}

func listTemplates(reg *Registry, dir string, root *Root) []Template {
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
		tenant := ""
		if root != nil {
			tenant = root.Tenant
		}
		out = append(out, Template{Name: e.Name(), Dir: p, Ref: reg.TemplateRef(e.Name(), tenant), Tenant: tenant})
	}
	return out
}

func AvailableTemplates(reg *Registry, root *Root, home string) []Template {
	var out []Template
	if root != nil {
		out = listTemplates(reg, filepath.Join(root.DefinitionsDir(home), "templates"), root)
	}
	return append(out, listTemplates(reg, reg.SharedTemplatesDir(home), nil)...)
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
