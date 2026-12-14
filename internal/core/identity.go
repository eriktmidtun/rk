package core

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
)

type Identity struct {
	Name   string
	Path   string
	Source string
	// Agent is the agent the identity is for: from the kit's requires, or for a remote identity
	// from ~/.rk.yaml. Empty when a local kit requires no agent.
	Agent string
}

func (i Identity) Remote() bool { return i.Source != "" }

func (i Identity) Kit() string {
	if i.Remote() {
		return i.Source
	}
	return i.Path
}

func ListIdentities(reg *Registry, home string) []Identity {
	var out []Identity
	if dir := reg.IdentityKitsDir(home); dir != "" {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() && isKit(p) {
				out = append(out, Identity{Name: e.Name(), Path: p, Agent: KitAgent(p)})
			}
		}
	}
	for _, r := range reg.RemoteIdentities {
		out = append(out, Identity{Name: r.Name, Source: r.Source, Agent: r.AgentName()})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// NameClashes lists names used by both a local and a remote kit or identity; rk can't tell which one
// a tenant's identity or rk new --kit means.
func NameClashes(reg *Registry, home string) []string {
	local := map[string]bool{}
	for _, id := range ListIdentities(&Registry{IdentityKits: reg.IdentityKits}, home) {
		local[id.Name] = true
	}
	for _, r := range reg.Tenants {
		for _, k := range AvailableKits(reg, r, home) {
			local[k.Name] = true
		}
	}
	var out []string
	for _, k := range append(append([]RemoteKit{}, reg.RemoteKits...), reg.RemoteIdentities...) {
		if local[k.Name] {
			out = append(out, k.Name)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

func AllowedIdentities(root Root, all []Identity) []Identity {
	if len(root.Identities) == 0 {
		return all
	}
	var out []Identity
	for _, i := range all {
		if slices.Contains(root.Identities, i.Name) {
			out = append(out, i)
		}
	}
	return out
}

func SelectableIdentities(root Root, all []Identity, secrets map[string]bool, defaults map[string]SecretSource) []Identity {
	var out []Identity
	for _, i := range AllowedIdentities(root, all) {
		if _, ok := defaults[i.Name]; secrets[i.Name] || ok {
			out = append(out, i)
		}
	}
	return out
}

func FindIdentity(ids []Identity, name string) *Identity {
	for i := range ids {
		if ids[i].Name == name {
			return &ids[i]
		}
	}
	return nil
}
