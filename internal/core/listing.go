package core

import (
	"slices"
	"sort"
)

type DefinitionListing struct {
	Name                 string   `json:"name"`
	Tenant               string   `json:"tenant"`
	Dir                  string   `json:"dir"`
	Agent                string   `json:"agent"`
	Workspace            string   `json:"workspace"`
	AdditionalWorkspaces []string `json:"additionalWorkspaces"`
	Kits                 []string `json:"kits"`
	Identity             string   `json:"identity"`
	Template             string   `json:"template"`
	Secrets              []string `json:"secrets"`
}

type TenantListing struct {
	Name        string   `json:"name"`
	Workspaces  string   `json:"workspaces"`
	Definitions string   `json:"definitions"`
	ExtraMounts []string `json:"extraMounts"`
	Identity    string   `json:"identity"`
	Identities  []string `json:"identities"`
	Default     bool     `json:"default"`
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return slices.Clone(s)
}

func ListDefinitions(defs []Definition) []DefinitionListing {
	out := []DefinitionListing{}
	for _, d := range defs {
		secrets := []string{}
		for name := range d.Secrets {
			secrets = append(secrets, name)
		}
		sort.Strings(secrets)
		out = append(out, DefinitionListing{
			Name:                 d.Name,
			Tenant:               d.Tenant,
			Dir:                  d.Dir,
			Agent:                d.Agent,
			Workspace:            d.Workspace,
			AdditionalWorkspaces: nonNil(d.AdditionalWorkspaces),
			Kits:                 nonNil(d.Kits),
			Identity:             d.Identity,
			Template:             d.Template,
			Secrets:              secrets,
		})
	}
	return out
}

func ListTenants(reg *Registry, home string) []TenantListing {
	out := []TenantListing{}
	for _, r := range reg.Tenants {
		out = append(out, TenantListing{
			Name:        r.Tenant,
			Workspaces:  r.WorkspacesDir(home),
			Definitions: r.DefinitionsDir(home),
			ExtraMounts: nonNil(r.ExtraMountDirs(home)),
			Identity:    r.Identity,
			Identities:  nonNil(r.Identities),
			Default:     r.Default,
		})
	}
	return out
}
