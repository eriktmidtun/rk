package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const RegistryFile = ".rk.yaml"

type Root struct {
	Tenant     string   `yaml:"name"`
	Projects   string   `yaml:"projects"`
	Sbx        string   `yaml:"sbx"`
	Identity   string   `yaml:"identity,omitempty"`
	Identities []string `yaml:"identities,omitempty"`
	// ExtraMounts are folders outside Projects that this tenant's sandboxes may also mount.
	ExtraMounts []string `yaml:"extraMounts,omitempty"`
	Default     bool     `yaml:"-"`
}

type Registry struct {
	Default          string                  `yaml:"default,omitempty"`
	IdentityKits     string                  `yaml:"identityKits,omitempty"`
	Cmd              []string                `yaml:"cmd,omitempty"`
	RemoteKits       []RemoteKit             `yaml:"remoteKits,omitempty"`
	RemoteIdentities []RemoteKit             `yaml:"remoteIdentities,omitempty"`
	IdentitySecrets  map[string]SecretSource `yaml:"identitySecrets,omitempty"`
	Tenants          []Root                  `yaml:"tenants"`
}

func (reg *Registry) IdentityKitsDir(home string) string {
	if reg.IdentityKits == "" {
		return filepath.Join(home, ".sbx", "identities")
	}
	return ExpandHome(reg.IdentityKits, home)
}

func (r Root) ProjectsDir(home string) string { return ExpandHome(r.Projects, home) }
func (r Root) SbxDir(home string) string      { return ExpandHome(r.Sbx, home) }

func (r Root) ExtraMountDirs(home string) []string {
	dirs := make([]string, len(r.ExtraMounts))
	for i, m := range r.ExtraMounts {
		dirs[i] = ExpandHome(m, home)
	}
	return dirs
}

// MountDirs are the folders this tenant's sandboxes may mount: the projects folder and the extra mounts.
func (r Root) MountDirs(home string) []string {
	return append([]string{r.ProjectsDir(home)}, r.ExtraMountDirs(home)...)
}

func ExpandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return filepath.Clean(p)
}

func CollapseHome(p, home string) string {
	p = filepath.Clean(p)
	if p == home {
		return "~"
	}
	if rel, ok := within(p, home); ok {
		return "~/" + rel
	}
	return p
}

func within(path, dir string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return rel, true
}

func IsWithin(path, dir string) bool {
	_, ok := within(filepath.Clean(path), filepath.Clean(dir))
	return ok
}

func LoadRegistry(home string) (*Registry, error) {
	path := filepath.Join(home, RegistryFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Registry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var reg Registry
	if err := yaml.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, r := range reg.Tenants {
		if r.Tenant == "" || r.Projects == "" || r.Sbx == "" {
			return nil, fmt.Errorf("%s: every root needs tenant, projects and sbx", path)
		}
		if seen[r.Tenant] {
			return nil, fmt.Errorf("%s: tenant %q is listed twice", path, r.Tenant)
		}
		seen[r.Tenant] = true
		if r.Identity != "" && len(r.Identities) > 0 && !slices.Contains(r.Identities, r.Identity) {
			return nil, fmt.Errorf("%s: %s's identity %q is not in its identities list", path, r.Tenant, r.Identity)
		}
	}
	if reg.Default != "" && !seen[reg.Default] {
		return nil, fmt.Errorf("%s: default %q is not one of the tenants", path, reg.Default)
	}
	if err := reg.validateRemotes(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	reg.SetDefault(reg.Default)
	return &reg, nil
}

func (reg *Registry) Save(home string) error {
	data, err := yaml.Marshal(reg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(home, RegistryFile), data, 0o644)
}

func (reg *Registry) Add(r Root, home string) error {
	if reg.Get(r.Tenant) != nil {
		return fmt.Errorf("tenant %q is already registered", r.Tenant)
	}
	r.Projects = CollapseHome(ExpandHome(r.Projects, home), home)
	r.Sbx = CollapseHome(ExpandHome(r.Sbx, home), home)
	r.Default = r.Tenant == reg.Default
	reg.Tenants = append(reg.Tenants, r)
	return nil
}

func (reg *Registry) SetDefault(tenant string) {
	reg.Default = tenant
	for i := range reg.Tenants {
		reg.Tenants[i].Default = reg.Tenants[i].Tenant == tenant
	}
}

func (reg *Registry) DefaultRoot() *Root {
	if reg.Default == "" {
		return nil
	}
	return reg.Get(reg.Default)
}

func (reg *Registry) Get(tenant string) *Root {
	for i := range reg.Tenants {
		if reg.Tenants[i].Tenant == tenant {
			return &reg.Tenants[i]
		}
	}
	return nil
}

func (reg *Registry) RootForPath(path, home string) *Root {
	for i, r := range reg.Tenants {
		if IsWithin(path, r.ProjectsDir(home)) || IsWithin(path, r.SbxDir(home)) {
			return &reg.Tenants[i]
		}
	}
	return nil
}

var tenantRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

func ValidateRoot(reg *Registry, r Root, home string) error {
	if !tenantRe.MatchString(r.Tenant) {
		return fmt.Errorf("tenant %q must be letters, digits and '-'", r.Tenant)
	}
	p, s := r.ProjectsDir(home), r.SbxDir(home)
	if IsWithin(s, p) || IsWithin(p, s) {
		return fmt.Errorf("%s and %s must not contain each other", p, s)
	}
	for _, m := range r.ExtraMounts {
		if !strings.HasPrefix(m, "~/") && !filepath.IsAbs(m) {
			return fmt.Errorf("extra mount %q must be absolute or start with ~/", m)
		}
		if d := ExpandHome(m, home); IsWithin(s, d) || IsWithin(d, s) {
			return fmt.Errorf("extra mount %s and %s must not contain each other", d, s)
		}
	}
	for _, o := range reg.Tenants {
		if o.Tenant == r.Tenant {
			continue
		}
		for _, mine := range append([]string{s}, r.MountDirs(home)...) {
			for _, theirs := range append([]string{o.SbxDir(home)}, o.MountDirs(home)...) {
				if IsWithin(mine, theirs) || IsWithin(theirs, mine) {
					return fmt.Errorf("%s overlaps %s, which belongs to %s", mine, theirs, o.Tenant)
				}
			}
		}
	}
	return nil
}
