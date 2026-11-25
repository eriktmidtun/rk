package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Identity struct {
	Name string
	Path string
}

func ListIdentities(reg *Registry, home string) []Identity {
	dir := reg.IdentityKitsDir(home)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Identity
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() && isKit(p) {
			out = append(out, Identity{Name: e.Name(), Path: p})
		}
	}
	return out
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

func SelectableIdentities(root Root, all []Identity, secrets map[string]bool) []Identity {
	var out []Identity
	for _, i := range AllowedIdentities(root, all) {
		if secrets[i.Name] {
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

// Mirrors has_secret in sbx-claude-identity-kits.sh: the service name sits in
// the third or fourth column of `sbx secret ls`.
func ParseSecretNames(lsOutput string) map[string]bool {
	names := map[string]bool{}
	for _, line := range strings.Split(lsOutput, "\n") {
		f := strings.Fields(line)
		for _, i := range []int{2, 3} {
			if i < len(f) {
				names[f[i]] = true
			}
		}
	}
	return names
}
