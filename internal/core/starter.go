package core

import (
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

type Kind string

const (
	KindWorkspace Kind = "workspace"
	KindWeb       Kind = "web"
)

type Spec struct {
	Name      string
	Agent     string
	Dir       string
	Workspace string
	Kits      []string
	Template  string
	Cmd       []string
	Secrets   map[string]SecretSource
}

type renderedEnv struct {
	SchemaVersion  string                  `yaml:"schemaVersion"`
	Name           string                  `yaml:"name"`
	Agent          string                  `yaml:"agent"`
	Workspace      string                  `yaml:"workspace,omitempty"`
	Cmd            []string                `yaml:"cmd,omitempty"`
	Kits           []string                `yaml:"kits,omitempty"`
	SandboxOptions *sandboxOptions         `yaml:"sandboxOptions,omitempty"`
	Secrets        map[string]SecretSource `yaml:"secrets,omitempty"`
}

type sandboxOptions struct {
	Template string `yaml:"template,omitempty"`
}

func rel(from, to string) string {
	r, err := filepath.Rel(from, to)
	if err != nil {
		return to
	}
	return r
}

func Render(s Spec, home string) ([]byte, error) {
	env := renderedEnv{SchemaVersion: "1", Name: s.Name, Agent: s.Agent, Cmd: s.Cmd, Secrets: s.Secrets}
	if s.Workspace != "" {
		env.Workspace = rel(s.Dir, s.Workspace)
	}
	for _, k := range s.Kits {
		if filepath.IsAbs(k) {
			k = rel(s.Dir, k)
		}
		env.Kits = append(env.Kits, k)
	}
	if s.Template != "" {
		env.SandboxOptions = &sandboxOptions{Template: s.Template}
	}
	return yaml.Marshal(env)
}

func WriteDefinition(s Spec, home string) error {
	data, err := Render(s, home)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.Dir, EnvFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

func DefaultName(kind Kind, root Root) string {
	base := "claude-projects"
	if kind == KindWeb {
		base = "claude-web"
	}
	if root.Default {
		return base
	}
	return base + "-" + root.Tenant
}

func DefaultSpec(kind Kind, root Root, home string) Spec {
	name := DefaultName(kind, root)
	s := Spec{Name: name, Agent: "claude", Dir: filepath.Join(root.SbxDir(home), name)}
	if kind == KindWorkspace {
		s.Workspace = root.ProjectsDir(home)
	}
	return s
}

type Kit struct {
	Name     string
	Path     string
	Shared   bool
	Remote   bool
	Requires []string
}

func (k Kit) Label() string {
	switch {
	case k.Remote:
		return k.Name + " (remote)"
	case k.Shared:
		return k.Name + " (shared)"
	}
	return k.Name
}

func SharedKitsDir(home string) string      { return filepath.Join(home, ".sbx", "kits") }
func SharedTemplatesDir(home string) string { return filepath.Join(home, ".sbx", "templates") }

func listKits(dir string, shared bool) []Kit {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var kits []Kit
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if isKit(p) {
			kits = append(kits, Kit{Name: e.Name(), Path: p, Shared: shared, Requires: KitRequires(p)})
		}
	}
	return kits
}

func isKit(dir string) bool {
	for _, f := range []string{filepath.Base(dir) + ".yaml", "spec.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

func AvailableKits(root Root, home string) []Kit {
	kits := append(listKits(SharedKitsDir(home), true), listKits(filepath.Join(root.SbxDir(home), "kits"), false)...)
	return sortKits(kits)
}

func AvailableKitsWithRemote(reg *Registry, root Root, home string) []Kit {
	kits := AvailableKits(root, home)
	for _, r := range reg.RemoteKits {
		kits = append(kits, Kit{Name: r.Name, Path: r.Source, Remote: true})
	}
	return sortKits(kits)
}

func sortKits(kits []Kit) []Kit {
	sort.SliceStable(kits, func(i, j int) bool { return kits[i].Name < kits[j].Name })
	return kits
}

func DefaultKits(kind Kind, available []Kit) []string {
	want := map[string]bool{"claude-home": true}
	if kind == KindWeb {
		want["open-network"] = true
	}
	var out []string
	for _, k := range available {
		if k.Shared && want[k.Name] {
			out = append(out, k.Path)
		}
	}
	return out
}

func DefinitionExists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, EnvFile))
	return err == nil
}
