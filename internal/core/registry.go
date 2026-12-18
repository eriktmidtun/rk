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

// ConfigFile is how messages name the config file before rk knows which one is in use.
const ConfigFile = "~/.config/rk/rk.yaml"

// ConfigPath is where rk keeps its config: $XDG_CONFIG_HOME/rk/rk.yaml, or ~/.config/rk/rk.yaml.
// xdg is $XDG_CONFIG_HOME, ignored unless absolute.
func ConfigPath(home, xdg string) string {
	if !filepath.IsAbs(xdg) {
		xdg = filepath.Join(home, ".config")
	}
	return filepath.Join(xdg, "rk", "rk.yaml")
}

// LegacyConfigPath is ~/.rk.yaml, read when ConfigPath doesn't exist.
func LegacyConfigPath(home string) string { return filepath.Join(home, ".rk.yaml") }

// RegistryPath is the config file in use: ConfigPath if it exists, else ~/.rk.yaml if that
// exists, else ConfigPath, where a new one is created.
func RegistryPath(home, xdg string) string {
	p := ConfigPath(home, xdg)
	if _, err := os.Stat(p); err != nil {
		if _, err := os.Stat(LegacyConfigPath(home)); err == nil {
			return LegacyConfigPath(home)
		}
	}
	return p
}

type Root struct {
	Tenant      string   `yaml:"name"`
	Workspaces  string   `yaml:"workspaces"`
	Definitions string   `yaml:"definitions"`
	Identity    string   `yaml:"identity,omitempty"`
	Identities  []string `yaml:"identities,omitempty"`
	// ExtraMounts are folders outside Workspaces that this tenant's sandboxes may also mount.
	ExtraMounts []string `yaml:"extraMounts,omitempty"`
	// NamePattern overrides defaults.name for this tenant's new sandboxes.
	NamePattern string `yaml:"namePattern,omitempty"`
	Default     bool   `yaml:"-"`

	// The keys before workspaces and definitions, read only to point at the rename.
	OldProjects string `yaml:"projects,omitempty"`
	OldSbx      string `yaml:"sbx,omitempty"`
}

// Defaults are the starting points rk offers for new tenants, sandboxes and templates.
type Defaults struct {
	Workspaces  string              `yaml:"workspaces,omitempty"`
	Definitions string              `yaml:"definitions,omitempty"`
	Name        string              `yaml:"name,omitempty"`
	Kits        map[string][]string `yaml:"kits,omitempty"`
	Template    string              `yaml:"template,omitempty"`
}

// ConfigVersion is the rk.yaml format this rk reads and writes. A file without version: is 1.
// To change the format, raise it and add a migration for the old version to configMigrations.
const ConfigVersion = 1

// configMigrations[v] turns a version-v rk.yaml, decoded as plain YAML, into version v+1.
var configMigrations = map[int]func(doc map[string]any) error{}

type Registry struct {
	path             string
	Version          int                     `yaml:"version"`
	Default          string                  `yaml:"default,omitempty"`
	IdentityKits     string                  `yaml:"identityKits,omitempty"`
	SharedKits       string                  `yaml:"sharedKits,omitempty"`
	SharedTemplates  string                  `yaml:"sharedTemplates,omitempty"`
	Defaults         Defaults                `yaml:"defaults,omitempty"`
	Cmd              []string                `yaml:"cmd,omitempty"`
	RemoteKits       []RemoteKit             `yaml:"remoteKits,omitempty"`
	RemoteIdentities []RemoteKit             `yaml:"remoteIdentities,omitempty"`
	KitCatalogs      []KitCatalog            `yaml:"kitCatalogs,omitempty"`
	IdentitySecrets  map[string]SecretSource `yaml:"identitySecrets,omitempty"`
	Tenants          []Root                  `yaml:"tenants"`
}

func (reg *Registry) IdentityKitsDir(home string) string {
	if reg.IdentityKits == "" {
		return filepath.Join(home, ".sbx", "identities")
	}
	return ExpandHome(reg.IdentityKits, home)
}

func (reg *Registry) SharedKitsDir(home string) string {
	if reg.SharedKits == "" {
		return filepath.Join(home, ".sbx", "kits")
	}
	return ExpandHome(reg.SharedKits, home)
}

func (reg *Registry) SharedTemplatesDir(home string) string {
	if reg.SharedTemplates == "" {
		return filepath.Join(home, ".sbx", "templates")
	}
	return ExpandHome(reg.SharedTemplates, home)
}

func (r Root) WorkspacesDir(home string) string  { return ExpandHome(r.Workspaces, home) }
func (r Root) DefinitionsDir(home string) string { return ExpandHome(r.Definitions, home) }

func (r Root) ExtraMountDirs(home string) []string {
	dirs := make([]string, len(r.ExtraMounts))
	for i, m := range r.ExtraMounts {
		dirs[i] = ExpandHome(m, home)
	}
	return dirs
}

// MountDirs are the folders this tenant's sandboxes may mount: the workspaces folder and the extra mounts.
func (r Root) MountDirs(home string) []string {
	return append([]string{r.WorkspacesDir(home)}, r.ExtraMountDirs(home)...)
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

// LoadRegistry reads the config in home, ignoring $XDG_CONFIG_HOME.
func LoadRegistry(home string) (*Registry, error) {
	return LoadRegistryFrom(RegistryPath(home, ""))
}

// LoadRegistryFrom reads the config at path. A missing file is an empty registry, saved to path.
func LoadRegistryFrom(path string) (*Registry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Registry{path: path}, nil
	}
	if err != nil {
		return nil, err
	}
	data, err = migrateConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var reg Registry
	if err := yaml.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, r := range reg.Tenants {
		if r.OldProjects != "" || r.OldSbx != "" {
			return nil, fmt.Errorf("%s: tenant %s uses the old keys; rename projects: to workspaces: and sbx: to definitions:", path, r.Tenant)
		}
		if r.Tenant == "" || r.Workspaces == "" || r.Definitions == "" {
			return nil, fmt.Errorf("%s: every tenant needs name, workspaces and definitions", path)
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
	if err := reg.validateCatalogs(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	reg.SetDefault(reg.Default)
	reg.path = path
	return &reg, nil
}

// migrateConfig brings an rk.yaml up to ConfigVersion. The file itself changes at the next save.
func migrateConfig(data []byte) ([]byte, error) { return migrateTo(data, ConfigVersion) }

func migrateTo(data []byte, target int) ([]byte, error) {
	var head struct {
		Version int `yaml:"version"`
	}
	if err := yaml.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	v := max(head.Version, 1)
	if v > target {
		return nil, fmt.Errorf("it is version %d, and this rk only knows up to version %d; upgrade rk (see rk version)", v, target)
	}
	if v == target {
		return data, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	for ; v < target; v++ {
		migrate, ok := configMigrations[v]
		if !ok {
			return nil, fmt.Errorf("rk can't migrate version %d", v)
		}
		if err := migrate(doc); err != nil {
			return nil, fmt.Errorf("migrating from version %d: %w", v, err)
		}
	}
	doc["version"] = target
	return yaml.Marshal(doc)
}

// Path is the file the registry was read from, and is saved to.
func (reg *Registry) Path() string { return reg.path }

// Save writes the registry back to its file, or to ConfigPath in home for one that wasn't loaded.
func (reg *Registry) Save(home string) error {
	if reg.path == "" {
		reg.path = ConfigPath(home, "")
	}
	reg.Version = ConfigVersion
	data, err := yaml.Marshal(reg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(reg.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(reg.path, data, 0o644)
}

func (reg *Registry) Add(r Root, home string) error {
	if reg.Get(r.Tenant) != nil {
		return fmt.Errorf("tenant %q is already registered", r.Tenant)
	}
	r.Workspaces = CollapseHome(ExpandHome(r.Workspaces, home), home)
	r.Definitions = CollapseHome(ExpandHome(r.Definitions, home), home)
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
		if IsWithin(path, r.WorkspacesDir(home)) || IsWithin(path, r.DefinitionsDir(home)) {
			return &reg.Tenants[i]
		}
	}
	return nil
}

var tenantRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

func ValidateTenantName(name string) error {
	if !tenantRe.MatchString(name) {
		return fmt.Errorf("tenant %q must be letters, digits and '-'", name)
	}
	return nil
}

func ValidateRoot(reg *Registry, r Root, home string) error {
	if err := ValidateTenantName(r.Tenant); err != nil {
		return err
	}
	p, s := r.WorkspacesDir(home), r.DefinitionsDir(home)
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
			for _, theirs := range append([]string{o.DefinitionsDir(home)}, o.MountDirs(home)...) {
				if IsWithin(mine, theirs) || IsWithin(theirs, mine) {
					return fmt.Errorf("%s overlaps %s, which belongs to %s", mine, theirs, o.Tenant)
				}
			}
		}
	}
	return nil
}
