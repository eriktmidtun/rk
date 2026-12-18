package core

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// KitCatalog is a kitCatalogs entry in rk.yaml: a place to search for kits. The URL says what kind
// of place it is; only git repositories are supported for now.
type KitCatalog struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url"`
}

// CatalogKit is a kit found in a catalog.
type CatalogKit struct {
	Name        string // what sbx calls it: the last folder of Dir
	Dir         string // the folder in the repository, "" for its root
	Kind        string
	Version     string
	DisplayName string
	Description string
	Requires    []string
	// Credential is set when the kit declares a credential capability, which an account's kit does.
	Credential bool
}

// SkippedKit is a kit folder a catalog search leaves out, and why.
type SkippedKit struct {
	Dir    string
	Reason string
}

// Catalog is a place kits are found in. Only git repositories implement it so far.
type Catalog interface {
	// Fetch brings the catalog's copy in the cache up to date; offline only checks there is one.
	Fetch(offline bool) error
	// Kits are the mixin kits of schema version 3 in the fetched copy, and the folders left out.
	Kits() ([]CatalogKit, []SkippedKit, error)
	// Branch is what the catalog follows, such as main.
	Branch() string
	// Source is what to store in rk.yaml for k: pinned to the fetched commit, or following Branch.
	Source(k CatalogKit, follow bool) (string, error)
	// Changed compares the kit at src's ref with the fetched one. old is the version at src's ref,
	// read only when the kit changed.
	Changed(src string, k CatalogKit) (changed bool, old string, err error)
	// Fetched is when the cache was last brought up to date, zero if never.
	Fetched() time.Time
}

// OpenCatalog is the catalog c names, kept in cacheDir/<name>.
func OpenCatalog(c KitCatalog, cacheDir string) (Catalog, error) {
	if IsGitSource(c.URL) {
		return newGitCatalog(c, filepath.Join(cacheDir, c.Name)), nil
	}
	return nil, fmt.Errorf("catalog %s: %s is not a git+ssh:// or git+https:// source", c.Name, c.URL)
}

// CatalogCacheDir is where catalogs are fetched to: $XDG_CACHE_HOME/rk/catalogs, or
// ~/.cache/rk/catalogs. xdg is ignored unless absolute.
func CatalogCacheDir(home, xdg string) string {
	if !filepath.IsAbs(xdg) {
		xdg = filepath.Join(home, ".cache")
	}
	return filepath.Join(xdg, "rk", "catalogs")
}

var catalogNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidateCatalogName allows letters, digits, '.', '_' and '-', starting with a letter or digit:
// the name is a folder in the cache and an argument on the command line.
func ValidateCatalogName(name string) error {
	if !catalogNameRe.MatchString(name) {
		return fmt.Errorf("%q is not a valid catalog name (letters, digits, '.', '_' and '-', starting with a letter or digit)", name)
	}
	return nil
}

// KitCatalog is the catalog named name, whatever its case: Team and team would share a cache
// folder on a case-insensitive disk, so they are one name.
func (reg *Registry) KitCatalog(name string) *KitCatalog {
	for i := range reg.KitCatalogs {
		if strings.EqualFold(reg.KitCatalogs[i].Name, name) {
			return &reg.KitCatalogs[i]
		}
	}
	return nil
}

func (reg *Registry) RemoveKitCatalog(name string) {
	reg.KitCatalogs = slices.DeleteFunc(reg.KitCatalogs, func(c KitCatalog) bool { return strings.EqualFold(c.Name, name) })
}

// CatalogFor is the catalog src comes from: the same repository, and the kit's folder inside the
// catalog's dir when it has one.
func (reg *Registry) CatalogFor(src string) *KitCatalog {
	if !IsGitSource(src) {
		return nil
	}
	_, dir := SourceParams(src)
	for i, c := range reg.KitCatalogs {
		if allowKey(c.URL) != allowKey(src) {
			continue
		}
		if _, cdir := SourceParams(c.URL); cdir == "" || dir == cdir || strings.HasPrefix(dir, cdir+"/") {
			return &reg.KitCatalogs[i]
		}
	}
	return nil
}

func (reg *Registry) validateCatalogs() error {
	seen := map[string]bool{}
	for _, c := range reg.KitCatalogs {
		if err := ValidateCatalogName(c.Name); err != nil {
			return fmt.Errorf("kitCatalogs: %w", err)
		}
		if seen[strings.ToLower(c.Name)] {
			return fmt.Errorf("kitCatalogs: %s is listed twice (names are compared ignoring case)", c.Name)
		}
		seen[strings.ToLower(c.Name)] = true
		if !IsGitSource(c.URL) {
			return fmt.Errorf("kitCatalogs: %s: %s is not a git+ssh:// or git+https:// source", c.Name, c.URL)
		}
		if err := ValidRemoteSource(c.URL); err != nil {
			return fmt.Errorf("kitCatalogs: %s: %w", c.Name, err)
		}
	}
	return nil
}

// CatalogStatus is how a catalog kit stands against rk.yaml.
type CatalogStatus int

const (
	CatalogNew       CatalogStatus = iota // not registered, and can be added
	CatalogCurrent                        // registered, and the same as in the catalog
	CatalogChanged                        // registered, and the catalog's copy differs
	CatalogFollowing                      // registered without a pin, so sbx gets the branch as it is
	CatalogUnknown                        // registered, but rk couldn't compare it
	CatalogTaken                          // not registered, and its name is used by another kit
)

// CatalogKitState is a catalog kit and how it stands.
type CatalogKitState struct {
	Kit     CatalogKit
	Catalog string
	Status  CatalogStatus
	// Registered is the remoteKits or remoteIdentities entry for the kit.
	Registered *RemoteKit
	Identity   bool
	// OldVersion is the registered kit's version, for CatalogChanged.
	OldVersion string
	// Detail says what took the name, or why rk couldn't compare.
	Detail string
}

// Describe is the state as the search shows it.
func (s CatalogKitState) Describe(branch string) string {
	switch s.Status {
	case CatalogNew:
		return "new"
	case CatalogCurrent:
		return "added, up to date"
	case CatalogChanged:
		switch {
		case s.OldVersion != "" && s.OldVersion != s.Kit.Version:
			return "changed, " + s.OldVersion + " → " + orDash(s.Kit.Version)
		case s.OldVersion == s.Kit.Version && s.Kit.Version != "":
			return "changed, version not bumped"
		}
		return "changed"
	case CatalogFollowing:
		return "following " + branch
	case CatalogUnknown:
		return "added, not compared (" + s.Detail + ")"
	case CatalogTaken:
		return "name taken by " + s.Detail
	}
	return ""
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// CatalogStates sets each kit of cat against the remote kits and identities in reg, and the local
// kits whose names sbx would confuse with it.
func CatalogStates(reg *Registry, home, catalog string, cat Catalog, kits []CatalogKit) []CatalogKitState {
	local := localKitNames(reg, home)
	if p, ok := cat.(interface{ Prefetch([]string) }); ok {
		var pinned []string
		for _, r := range append(append([]RemoteKit{}, reg.RemoteKits...), reg.RemoteIdentities...) {
			pinned = append(pinned, r.Source)
		}
		p.Prefetch(pinned)
	}
	var out []CatalogKitState
	for _, k := range kits {
		st := CatalogKitState{Kit: k, Catalog: catalog}
		src, err := cat.Source(k, true)
		if err != nil {
			st.Status, st.Detail = CatalogUnknown, err.Error()
			out = append(out, st)
			continue
		}
		st.Registered, st.Identity = registeredFor(reg, src)
		switch r := st.Registered; {
		case r != nil:
			ref, _ := SourceParams(r.Source)
			if ref == "" || ref == cat.Branch() {
				st.Status = CatalogFollowing
				break
			}
			changed, old, err := cat.Changed(r.Source, k)
			switch {
			case err != nil:
				st.Status, st.Detail = CatalogUnknown, err.Error()
			case changed:
				st.Status, st.OldVersion = CatalogChanged, old
			default:
				st.Status = CatalogCurrent
			}
		case reg.RemoteKit(k.Name) != nil:
			st.Status, st.Detail = CatalogTaken, "remote kit "+reg.RemoteKit(k.Name).Source
		case reg.RemoteIdentity(k.Name) != nil:
			st.Status, st.Detail = CatalogTaken, "remote account "+reg.RemoteIdentity(k.Name).Source
		case local[k.Name] != "":
			st.Status, st.Detail = CatalogTaken, local[k.Name]
		}
		out = append(out, st)
	}
	return out
}

func registeredFor(reg *Registry, src string) (*RemoteKit, bool) {
	for i := range reg.RemoteKits {
		if SameSource(reg.RemoteKits[i].Source, src) {
			return &reg.RemoteKits[i], false
		}
	}
	if r := reg.RemoteIdentityFor(src); r != nil {
		return r, true
	}
	return nil, false
}

// localKitNames are the local kits and accounts, by name, with where they are.
func localKitNames(reg *Registry, home string) map[string]string {
	out := map[string]string{}
	for _, id := range ListIdentities(&Registry{IdentityKits: reg.IdentityKits}, home) {
		out[id.Name] = "local account " + CollapseHome(id.Path, home)
	}
	kits := listKits(reg.SharedKitsDir(home), true)
	for _, r := range reg.Tenants {
		kits = append(kits, AvailableKits(reg, r, home)...)
	}
	for _, k := range kits {
		out[k.Name] = "local kit " + CollapseHome(k.Path, home)
	}
	return out
}

// MatchesQuery reports whether every word of query is in the kit's name, title or description.
func (k CatalogKit) MatchesQuery(query string) bool {
	text := strings.ToLower(k.Name + " " + k.DisplayName + " " + k.Description)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Agent is the agent an account kit is for: the first agent rk supports among its requires, or
// the default when it requires none. "" when it requires only agents rk doesn't support.
func (k CatalogKit) Agent() string {
	req := RequiredAgents(k.Requires)
	if len(req) == 0 {
		return DefaultAgent
	}
	for _, a := range req {
		if FindAgent(a) != nil {
			return a
		}
	}
	return ""
}

// SkipSummary counts skipped kits by reason: "22 workload, 3 schema v2".
func SkipSummary(skipped []SkippedKit) string {
	var reasons []string
	count := map[string]int{}
	for _, s := range skipped {
		if count[s.Reason] == 0 {
			reasons = append(reasons, s.Reason)
		}
		count[s.Reason]++
	}
	parts := make([]string, len(reasons))
	for i, r := range reasons {
		parts[i] = fmt.Sprintf("%d %s", count[r], r)
	}
	return strings.Join(parts, ", ")
}

// Repin points the remote kit or identity named name at src.
func (reg *Registry) Repin(name, src string) {
	for _, list := range [][]RemoteKit{reg.RemoteKits, reg.RemoteIdentities} {
		for i := range list {
			if list[i].Name == name {
				list[i].Source = src
			}
		}
	}
}

func kitHandleOfDir(dir, repoSrc string) string {
	if dir == "" {
		return path.Base(repoOf(repoSrc))
	}
	return path.Base(dir)
}
