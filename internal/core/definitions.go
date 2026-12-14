package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const EnvFile = "sbxenv.yaml"

type Definition struct {
	Name                 string
	Tenant               string
	Dir                  string
	Agent                string
	Workspace            string
	AdditionalWorkspaces []string
	Template             string
	Kits                 []string
	Identity             string
	Secrets              map[string]SecretSource
}

func (d Definition) File() string { return filepath.Join(d.Dir, EnvFile) }

type envFile struct {
	Name                 string      `yaml:"name"`
	Agent                string      `yaml:"agent"`
	Workspace            yaml.Node   `yaml:"workspace"`
	Kits                 []yaml.Node `yaml:"kits"`
	AdditionalWorkspaces []struct {
		Path string `yaml:"path"`
	} `yaml:"additionalWorkspaces"`
	SandboxOptions struct {
		Template string `yaml:"template"`
	} `yaml:"sandboxOptions"`
	Secrets map[string]SecretSource `yaml:"secrets"`
}

func workspacePath(n yaml.Node) (string, error) {
	switch n.Kind {
	case 0:
		return "", nil
	case yaml.ScalarNode:
		return n.Value, nil
	case yaml.MappingNode:
		var obj struct {
			Path string `yaml:"path"`
		}
		if err := n.Decode(&obj); err != nil {
			return "", err
		}
		return obj.Path, nil
	}
	return "", errors.New("workspace must be a path or an object with path")
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func ValidateName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("%q is not a valid sandbox name (letters, digits, '.', '_', '-')", name)
	}
	return nil
}

func Scan(reg *Registry, home string) ([]Definition, []error) {
	var defs []Definition
	var problems []error
	for _, root := range reg.Tenants {
		sbxDir := root.DefinitionsDir(home)
		entries, err := os.ReadDir(sbxDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(sbxDir, e.Name())
			def, err := loadDefinition(dir, root, reg, home)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				problems = append(problems, err)
				continue
			}
			defs = append(defs, def)
		}
	}

	byName := map[string][]Definition{}
	for _, d := range defs {
		byName[d.Name] = append(byName[d.Name], d)
	}
	var valid []Definition
	for _, d := range defs {
		if dups := byName[d.Name]; len(dups) > 1 {
			if dups[0].Dir == d.Dir {
				var dirs []string
				for _, x := range dups {
					dirs = append(dirs, x.Dir)
				}
				problems = append(problems, fmt.Errorf("duplicate sandbox name %q in %s", d.Name, strings.Join(dirs, ", ")))
			}
			continue
		}
		valid = append(valid, d)
	}
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].Tenant != valid[j].Tenant {
			return valid[i].Tenant < valid[j].Tenant
		}
		return valid[i].Name < valid[j].Name
	})
	return valid, problems
}

func kitSource(n yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	var obj struct {
		Source string `yaml:"source"`
	}
	_ = n.Decode(&obj)
	return obj.Source
}

func isLocalKit(src string) bool {
	return strings.HasPrefix(src, "/") || strings.HasPrefix(src, "./") || strings.HasPrefix(src, "../") || src == "." || src == ".."
}

func loadDefinition(dir string, root Root, reg *Registry, home string) (Definition, error) {
	path := filepath.Join(dir, EnvFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return Definition{}, err
	}
	return parseDefinition(data, dir, root, reg, home)
}

func parseDefinition(data []byte, dir string, root Root, reg *Registry, home string) (Definition, error) {
	path := filepath.Join(dir, EnvFile)
	var f envFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return Definition{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.Name == "" {
		return Definition{}, fmt.Errorf("%s: no name set; rk requires an explicit name", path)
	}
	if err := ValidateName(f.Name); err != nil {
		return Definition{}, fmt.Errorf("%s: %w", path, err)
	}
	ws, err := workspacePath(f.Workspace)
	if err != nil {
		return Definition{}, fmt.Errorf("%s: %w", path, err)
	}
	resolve := func(p string) string {
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		return filepath.Clean(p)
	}
	mounts := []string{}
	if ws != "" {
		ws = resolve(ws)
		mounts = append(mounts, ws)
	}
	var additional []string
	for _, aw := range f.AdditionalWorkspaces {
		additional = append(additional, resolve(aw.Path))
	}
	mounts = append(mounts, additional...)
	for _, m := range mounts {
		allowed := slices.ContainsFunc(root.MountDirs(home), func(d string) bool { return IsWithin(m, d) })
		if !allowed && len(root.ExtraMounts) == 0 {
			return Definition{}, fmt.Errorf("%s: mount %s is outside %s's workspaces folder %s", path, m, root.Tenant, root.WorkspacesDir(home))
		}
		if !allowed {
			return Definition{}, fmt.Errorf("%s: mount %s is outside %s's workspaces folder %s and its extraMounts", path, m, root.Tenant, root.WorkspacesDir(home))
		}
	}
	var kits []string
	var identities, identityAgents []string
	idDir := reg.IdentityKitsDir(home)
	for _, n := range f.Kits {
		src := kitSource(n)
		if isLocalKit(src) {
			src = resolve(src)
			if idDir != "" && IsWithin(src, idDir) && src != idDir {
				identities = append(identities, filepath.Base(src))
				identityAgents = append(identityAgents, KitAgent(src))
			}
		} else if r := reg.RemoteIdentityFor(src); r != nil {
			identities = append(identities, r.Name)
			identityAgents = append(identityAgents, r.AgentName())
		}
		kits = append(kits, src)
	}
	account := AccountLabel(f.Agent)
	identity := ""
	switch {
	case len(identities) > 1:
		return Definition{}, fmt.Errorf("%s: uses more than one %s (%s); pick one", path, account, strings.Join(identities, ", "))
	case len(identities) == 1:
		identity = identities[0]
		if len(root.Identities) > 0 && !slices.Contains(root.Identities, identity) {
			return Definition{}, fmt.Errorf("%s: %s %q is not allowed for %s (identities: %s)", path, account, identity, root.Tenant, strings.Join(root.Identities, ", "))
		}
		if ag := identityAgents[0]; ag != "" && f.Agent != "" && ag != f.Agent {
			return Definition{}, fmt.Errorf("%s: account %q is for %s, but the agent is %s", path, identity, ag, f.Agent)
		}
	}
	return Definition{Name: f.Name, Tenant: root.Tenant, Dir: dir, Agent: f.Agent, Workspace: ws, AdditionalWorkspaces: additional, Template: f.SandboxOptions.Template, Kits: kits, Identity: identity, Secrets: f.Secrets}, nil
}

func Find(defs []Definition, name string) *Definition {
	for i := range defs {
		if defs[i].Name == name {
			return &defs[i]
		}
	}
	return nil
}

// FindDir is the definition in dir, or nil.
func FindDir(defs []Definition, dir string) *Definition {
	for i := range defs {
		if filepath.Clean(defs[i].Dir) == filepath.Clean(dir) {
			return &defs[i]
		}
	}
	return nil
}

func Which(defs []Definition, path string) *Definition {
	var best *Definition
	for i, d := range defs {
		if d.Workspace == "" || !IsWithin(path, d.Workspace) {
			continue
		}
		if best == nil || len(d.Workspace) > len(best.Workspace) {
			best = &defs[i]
		}
	}
	return best
}

func ForTenant(defs []Definition, tenant string) []Definition {
	var out []Definition
	for _, d := range defs {
		if d.Tenant == tenant {
			out = append(out, d)
		}
	}
	return out
}

func DeleteDefinition(d Definition, reg *Registry, home string) error {
	root := reg.Get(d.Tenant)
	if root == nil {
		return fmt.Errorf("tenant %q is not registered", d.Tenant)
	}
	parent := root.DefinitionsDir(home)
	if filepath.Dir(filepath.Clean(d.Dir)) != parent {
		return fmt.Errorf("%s is not a definition folder directly inside %s", d.Dir, parent)
	}
	if !DefinitionExists(d.Dir) {
		return fmt.Errorf("%s has no %s", d.Dir, EnvFile)
	}
	return os.RemoveAll(d.Dir)
}
