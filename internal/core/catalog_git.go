package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const catalogFetchTimeout = 2 * time.Minute

// gitCatalog is a git repository of kits. The cache holds a shallow clone without blobs, with only
// the YAML files checked out: enough to read every kit's spec, and to compare a kit's folder at two
// commits by its tree hash, which changes exactly when something in the folder does.
type gitCatalog struct {
	c        KitCatalog
	path     string
	cloneURL string
	ref, dir string // the catalog's own #ref and #dir
	offline  bool
	branch   string
	commits  map[string]string
}

func newGitCatalog(c KitCatalog, cachePath string) *gitCatalog {
	ref, dir := SourceParams(c.URL)
	return &gitCatalog{c: c, path: cachePath, cloneURL: LsRemoteURL(c.URL), ref: ref, dir: dir, commits: map[string]string{}}
}

func (g *gitCatalog) git(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), catalogFetchTimeout)
	defer cancel()
	return runGit(ctx, g.path, catalogFetchTimeout, args...)
}

// has reports whether the cache holds obj, without fetching it as a partial clone otherwise would.
func (g *gitCatalog) has(obj string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), catalogFetchTimeout)
	defer cancel()
	_, err := runGitEnv(ctx, g.path, catalogFetchTimeout, []string{"GIT_NO_LAZY_FETCH=1"}, "cat-file", "-e", obj)
	return err == nil
}

func (g *gitCatalog) cached() bool {
	_, err := os.Stat(filepath.Join(g.path, ".git"))
	return err == nil
}

func (g *gitCatalog) stamp() string { return filepath.Join(g.path, ".git", "rk-fetched") }

func (g *gitCatalog) Fetched() time.Time {
	info, err := os.Stat(g.stamp())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (g *gitCatalog) Branch() string {
	if g.branch == "" && g.cached() {
		g.branch, _ = g.git("config", "--get", "rk.branch")
	}
	return g.branch
}

func (g *gitCatalog) Fetch(offline bool) error {
	g.offline = offline
	if offline {
		if !g.cached() {
			return fmt.Errorf("catalog %s is not fetched yet; search once without --offline", g.c.Name)
		}
		return nil
	}
	if !g.cached() {
		if err := g.init(); err != nil {
			_ = os.RemoveAll(g.path)
			return err
		}
	} else if _, err := g.git("remote", "set-url", "origin", g.cloneURL); err != nil {
		return err
	}
	// Without a ref the catalog follows the remote's HEAD. Its branch's name, only shown, is
	// asked for once: that costs a round trip, and fetching HEAD doesn't say.
	ref, branch := g.ref, g.ref
	if ref == "" {
		ref, branch = "HEAD", g.Branch()
		if branch == "" {
			var err error
			if branch, err = g.defaultBranch(); err != nil {
				return err
			}
		}
	}
	if _, err := g.git("fetch", "--quiet", "--no-tags", "--depth", "1", "--filter=blob:none", "origin", ref); err != nil {
		return fmt.Errorf("fetching %s from %s: %w", ref, g.cloneURL, err)
	}
	if _, err := g.git("-c", "advice.detachedHead=false", "checkout", "--quiet", "--force", "--detach", "FETCH_HEAD"); err != nil {
		return err
	}
	if _, err := g.git("config", "rk.branch", branch); err != nil {
		return err
	}
	g.branch = branch
	now := time.Now()
	if err := os.WriteFile(g.stamp(), nil, 0o644); err != nil {
		return err
	}
	return os.Chtimes(g.stamp(), now, now)
}

func (g *gitCatalog) init() error {
	if err := os.MkdirAll(g.path, 0o755); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"remote", "add", "origin", g.cloneURL},
		{"config", "core.repositoryformatversion", "1"},
		{"config", "extensions.partialClone", "origin"},
		{"config", "remote.origin.promisor", "true"},
		{"config", "remote.origin.partialclonefilter", "blob:none"},
		{"sparse-checkout", "set", "--no-cone", "*.yaml"},
	} {
		if _, err := g.git(args...); err != nil {
			return err
		}
	}
	return nil
}

// defaultBranch asks the remote what its HEAD is, since it isn't always main.
func (g *gitCatalog) defaultBranch() (string, error) {
	out, err := g.git("ls-remote", "--symref", g.cloneURL, "HEAD")
	if err != nil {
		return "", fmt.Errorf("cannot reach %s: %w", g.cloneURL, err)
	}
	for _, l := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(l, "ref: refs/heads/"); ok {
			if b, _, ok := strings.Cut(rest, "\t"); ok {
				return b, nil
			}
		}
	}
	return "", fmt.Errorf("%s does not say what its default branch is; add #ref=<branch> to the catalog's url", g.cloneURL)
}

type kitSpec struct {
	SchemaVersion yaml.Node `yaml:"schemaVersion"`
	Kind          string    `yaml:"kind"`
	Version       yaml.Node `yaml:"version"`
	DisplayName   string    `yaml:"displayName"`
	Description   string    `yaml:"description"`
	Requires      yaml.Node `yaml:"requires"`
	Capabilities  []struct {
		Type string `yaml:"type"`
	} `yaml:"capabilities"`
	Args map[string]struct {
		Default yaml.Node `yaml:"default"`
	} `yaml:"args"`
}

var kitArgRe = regexp.MustCompile(`\$\{\{\s*kit\.args\.([A-Za-z0-9_-]+)\s*\}\}`)

// version is the spec's version, with ${{ kit.args.<name> }} replaced by the arg's default, as
// a kit that takes its version from a build arg writes it.
func (s kitSpec) version() string {
	return kitArgRe.ReplaceAllStringFunc(s.Version.Value, func(m string) string {
		if a, ok := s.Args[kitArgRe.FindStringSubmatch(m)[1]]; ok && a.Default.Value != "" {
			return a.Default.Value
		}
		return m
	})
}

// kitSpecFiles are the names a kit's spec may have in the folder dir of the repository src.
func kitSpecFiles(dir, src string) []string {
	return []string{kitHandleOfDir(dir, src) + ".yaml", "spec.yaml"}
}

func (g *gitCatalog) Kits() ([]CatalogKit, []SkippedKit, error) {
	if !g.cached() {
		return nil, nil, fmt.Errorf("catalog %s is not fetched yet", g.c.Name)
	}
	start := filepath.Join(g.path, filepath.FromSlash(g.dir))
	var kits []CatalogKit
	var skipped []SkippedKit
	err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == start {
				return fmt.Errorf("catalog %s has no folder %s", g.c.Name, g.dir)
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if p != start && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(g.path, p)
		dir := filepath.ToSlash(rel)
		if dir == "." {
			dir = ""
		}
		var data []byte
		for _, f := range kitSpecFiles(dir, g.c.URL) {
			if b, err := os.ReadFile(filepath.Join(p, f)); err == nil {
				data = b
				break
			}
		}
		if data == nil {
			return nil
		}
		var spec kitSpec
		if yaml.Unmarshal(data, &spec) != nil {
			return nil
		}
		schema := spec.SchemaVersion.Value
		if schema == "" && spec.Kind == "" {
			return nil
		}
		switch {
		case schema != "3":
			skipped = append(skipped, SkippedKit{Dir: dir, Reason: "schema v" + orDash(schema)})
		case spec.Kind != "mixin":
			skipped = append(skipped, SkippedKit{Dir: dir, Reason: orDash(spec.Kind)})
		default:
			kits = append(kits, specKit(dir, g.c.URL, spec))
		}
		return filepath.SkipDir
	})
	slices.SortFunc(kits, func(a, b CatalogKit) int { return strings.Compare(a.Name, b.Name) })
	return kits, skipped, err
}

func specKit(dir, src string, spec kitSpec) CatalogKit {
	k := CatalogKit{
		Name:        kitHandleOfDir(dir, src),
		Dir:         dir,
		Kind:        spec.Kind,
		Version:     spec.version(),
		DisplayName: strings.TrimSpace(spec.DisplayName),
		Description: strings.Join(strings.Fields(spec.Description), " "),
		Requires:    requiresNames(spec.Requires),
	}
	for _, c := range spec.Capabilities {
		if strings.HasPrefix(c.Type, "com.docker.sandbox/credential@") {
			k.Credential = true
		}
	}
	return k
}

func (g *gitCatalog) Source(k CatalogKit, follow bool) (string, error) {
	ref := g.ref
	if !follow {
		sha, err := g.git("rev-parse", "HEAD")
		if err != nil {
			return "", fmt.Errorf("catalog %s is not fetched yet", g.c.Name)
		}
		ref = sha
	}
	return ParseSource(stripQuery(g.c.URL), ref, k.Dir)
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// commit is the commit ref names, fetched when the cache doesn't have it.
func (g *gitCatalog) commit(ref string) (string, error) {
	if c, ok := g.commits[ref]; ok {
		return c, nil
	}
	if shaRe.MatchString(ref) {
		if g.has(ref + "^{commit}") {
			g.commits[ref] = ref
			return ref, nil
		}
	}
	if g.offline {
		return "", errors.New(ref + " is not in the cache; search without --offline")
	}
	if _, err := g.git("fetch", "--quiet", "--no-tags", "--depth", "1", "--filter=blob:none", "origin", ref); err != nil {
		return "", fmt.Errorf("fetching %s: %w", ref, err)
	}
	c, err := g.git("rev-parse", "FETCH_HEAD")
	if err != nil {
		return "", err
	}
	g.commits[ref] = c
	return c, nil
}

// Prefetch fetches what comparing the kits pinned at srcs needs and the cache lacks: their
// commits, then the specs of those that changed, to read their old version. Each takes one round
// trip however many kits there are. What it can't fetch is left for Changed to report.
func (g *gitCatalog) Prefetch(srcs []string) {
	if g.offline {
		return
	}
	var pinned, want []string
	for _, src := range srcs {
		ref, _ := SourceParams(src)
		if allowKey(src) != allowKey(g.c.URL) || !shaRe.MatchString(ref) {
			continue
		}
		pinned = append(pinned, src)
		if !g.has(ref + "^{commit}") {
			want = append(want, ref)
		}
	}
	if len(want) > 0 {
		_, _ = g.git(append([]string{"fetch", "--quiet", "--no-tags", "--depth", "1", "--filter=blob:none", "origin"}, want...)...)
	}
	var blobs []string
	for _, src := range pinned {
		ref, dir := SourceParams(src)
		then, err := g.git("rev-parse", ref+":"+dir)
		if now, _ := g.git("rev-parse", "HEAD:"+dir); err != nil || then == now {
			continue
		}
		for _, f := range kitSpecFiles(dir, g.c.URL) {
			if oid, err := g.git("rev-parse", ref+":"+path.Join(dir, f)); err == nil {
				if !g.has(oid) {
					blobs = append(blobs, oid)
				}
				break
			}
		}
	}
	if len(blobs) > 0 {
		_, _ = g.git(append([]string{"-c", "fetch.negotiationAlgorithm=noop", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--recurse-submodules=no", "--filter=blob:none", "origin"}, blobs...)...)
	}
}

func (g *gitCatalog) Changed(src string, k CatalogKit) (bool, string, error) {
	ref, dir := SourceParams(src)
	commit, err := g.commit(ref)
	if err != nil {
		return false, "", err
	}
	now, err := g.git("rev-parse", "HEAD:"+k.Dir)
	if err != nil {
		return false, "", err
	}
	then, err := g.git("rev-parse", commit+":"+dir)
	if err == nil && then == now {
		return false, "", nil
	}
	old := ""
	for _, f := range kitSpecFiles(dir, g.c.URL) {
		if data, err := g.git("show", commit+":"+path.Join(dir, f)); err == nil {
			var spec kitSpec
			if yaml.Unmarshal([]byte(data), &spec) == nil {
				old = spec.version()
			}
			break
		}
	}
	return true, old, nil
}
