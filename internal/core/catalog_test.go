package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const catalogURL = "git+ssh://git@gitlab.example.com/platform/sub/kits.git"

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func kitYAML(kind, version, extra string) string {
	return "# syntax=docker/sandbox-kit:3\nschemaVersion: \"3\"\nkind: " + kind + "\nversion: \"" + version + "\"\ndisplayName: A kit\ndescription: >-\n  Does\n  things\n" + extra
}

// catalogRepo is a kits repository whose default branch is trunk, not main.
func catalogRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "--quiet", "-b", "trunk")
	gitIn(t, repo, "config", "uploadpack.allowFilter", "true")
	gitIn(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	writeFile(t, filepath.Join(repo, "task/task.yaml"), kitYAML("mixin", "1.0.0", ""))
	writeFile(t, filepath.Join(repo, "task/content/README.md"), "hello\n")
	writeFile(t, filepath.Join(repo, "acct/acct.yaml"), kitYAML("mixin", "1.0.0", "requires: [\"claude\"]\ncapabilities:\n  - type: com.docker.sandbox/credential@1\n"))
	writeFile(t, filepath.Join(repo, "tools/deep/spec.yaml"), kitYAML("mixin", "2.0.0", ""))
	writeFile(t, filepath.Join(repo, "claude/claude.yaml"), kitYAML("workload", "1.0.0", ""))
	writeFile(t, filepath.Join(repo, "old/old.yaml"), "schemaVersion: \"2\"\nkind: mixin\n")
	writeFile(t, filepath.Join(repo, "tck/testdata/fixture/spec.yaml"), "schemaVersion: \"1\"\nkind: mixin\n")
	writeFile(t, filepath.Join(repo, "cli/cli.yaml"), kitYAML("mixin", "${{ kit.args.version }}", "args:\n  version:\n    default: \"1.2.3\"\n"))
	writeFile(t, filepath.Join(repo, "scripts/scripts.yaml"), "not: a kit\n")
	writeFile(t, filepath.Join(repo, ".github/x/x.yaml"), kitYAML("mixin", "1.0.0", ""))
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "--quiet", "-m", "one")
	return repo
}

func openTestCatalog(t *testing.T, repo, url string) *gitCatalog {
	t.Helper()
	g := newGitCatalog(KitCatalog{Name: "team", URL: url}, filepath.Join(t.TempDir(), "team"))
	g.cloneURL = "file://" + repo
	if err := g.Fetch(false); err != nil {
		t.Fatal(err)
	}
	return g
}

func kitNamed(kits []CatalogKit, name string) *CatalogKit {
	for i := range kits {
		if kits[i].Name == name {
			return &kits[i]
		}
	}
	return nil
}

func TestGitCatalogFindsV3Mixins(t *testing.T) {
	g := openTestCatalog(t, catalogRepo(t), catalogURL)
	if g.Branch() != "trunk" {
		t.Errorf("branch %q, want the remote's HEAD, trunk", g.Branch())
	}
	kits, skipped, err := g.Kits()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, k := range kits {
		names = append(names, k.Name+"="+k.Dir)
	}
	if got := strings.Join(names, " "); got != "acct=acct cli=cli deep=tools/deep task=task" {
		t.Errorf("kits: %s", got)
	}
	if got := SkipSummary(skipped); got != "1 workload, 1 schema v2" {
		t.Errorf("skipped: %s", got)
	}
	task := kitNamed(kits, "task")
	if task.Version != "1.0.0" || task.Description != "Does things" || task.Credential {
		t.Errorf("task: %+v", task)
	}
	if v := kitNamed(kits, "cli").Version; v != "1.2.3" {
		t.Errorf("cli's version %q, want the arg's default", v)
	}
	if acct := kitNamed(kits, "acct"); !acct.Credential || acct.Agent() != "claude" {
		t.Errorf("acct: %+v", acct)
	}
	if _, err := os.Stat(filepath.Join(g.path, "task/content/README.md")); err == nil {
		t.Error("only YAML files should be checked out")
	}
}

func TestGitCatalogDirLimitsTheSearch(t *testing.T) {
	g := openTestCatalog(t, catalogRepo(t), catalogURL+"#dir=tools")
	kits, _, err := g.Kits()
	if err != nil || len(kits) != 1 || kits[0].Dir != "tools/deep" {
		t.Fatalf("%v %+v", err, kits)
	}
	src, _ := g.Source(kits[0], true)
	if src != "git+ssh://git@gitlab.example.com/platform/sub/kits.git#dir=tools/deep" {
		t.Errorf("source %s: the dir is from the repository's root", src)
	}
}

func TestCatalogStatesTrackTheKitsFolder(t *testing.T) {
	repo := catalogRepo(t)
	g := openTestCatalog(t, repo, catalogURL)
	kits, _, _ := g.Kits()
	pinned, err := g.Source(*kitNamed(kits, "task"), false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pinned, "git+ssh://git@gitlab.example.com/platform/sub/kits.git#ref=") || !strings.HasSuffix(pinned, "&dir=task") {
		t.Fatalf("pinned source %s", pinned)
	}
	followed, _ := g.Source(*kitNamed(kits, "deep"), true)
	reg := &Registry{
		RemoteKits: []RemoteKit{
			{Name: "task", Source: pinned},
			{Name: "deep", Source: followed},
			{Name: "acct", Source: "docker.io/acme/acct:1"},
		},
	}
	home := t.TempDir()

	// Another kit changes: task is still current.
	writeFile(t, filepath.Join(repo, "deep/other.yaml"), "x: 1\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "--quiet", "-m", "two")
	if err := g.Fetch(false); err != nil {
		t.Fatal(err)
	}
	states := statesByName(CatalogStates(reg, home, "team", g, kits))
	if states["task"].Status != CatalogCurrent {
		t.Errorf("task: %+v", states["task"])
	}
	if s := states["deep"]; s.Status != CatalogFollowing || s.Describe(g.Branch()) != "following trunk" {
		t.Errorf("deep: %+v", s)
	}
	if s := states["acct"]; s.Status != CatalogTaken || !strings.Contains(s.Describe(""), "docker.io/acme/acct:1") {
		t.Errorf("acct: %+v", s)
	}

	// A file outside the spec changes: changed, without a version bump.
	writeFile(t, filepath.Join(repo, "task/content/README.md"), "changed\n")
	gitIn(t, repo, "commit", "--quiet", "-am", "three")
	if err := g.Fetch(false); err != nil {
		t.Fatal(err)
	}
	if s := statesByName(CatalogStates(reg, home, "team", g, kits))["task"]; s.Status != CatalogChanged || s.Describe("") != "changed, version not bumped" {
		t.Errorf("task after a content change: %+v %s", s, s.Describe(""))
	}

	// The version goes up too.
	writeFile(t, filepath.Join(repo, "task/task.yaml"), kitYAML("mixin", "1.1.0", ""))
	gitIn(t, repo, "commit", "--quiet", "-am", "four")
	if err := g.Fetch(false); err != nil {
		t.Fatal(err)
	}
	kits, _, _ = g.Kits()
	if s := statesByName(CatalogStates(reg, home, "team", g, kits))["task"]; s.Describe("") != "changed, 1.0.0 → 1.1.0" {
		t.Errorf("task after a bump: %s", s.Describe(""))
	}

	// Offline, a fresh cache can't compare a commit it never fetched.
	g2 := newGitCatalog(g.c, g.path)
	if err := g2.Fetch(true); err != nil {
		t.Fatal(err)
	}
	if s := statesByName(CatalogStates(reg, home, "team", g2, kits))["task"]; s.Status != CatalogChanged {
		t.Errorf("offline, with the pinned commit in the cache: %+v", s)
	}
}

func statesByName(states []CatalogKitState) map[string]CatalogKitState {
	out := map[string]CatalogKitState{}
	for _, s := range states {
		out[s.Kit.Name] = s
	}
	return out
}

func TestCatalogStatesNameTakenByLocalKit(t *testing.T) {
	g := openTestCatalog(t, catalogRepo(t), catalogURL)
	kits, _, _ := g.Kits()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".sbx/kits/task/spec.yaml"), "kind: mixin\n")
	s := statesByName(CatalogStates(&Registry{}, home, "team", g, kits))["task"]
	if s.Status != CatalogTaken || s.Describe("") != "name taken by local kit ~/.sbx/kits/task" {
		t.Errorf("%+v %s", s, s.Describe(""))
	}
}

func TestCatalogFor(t *testing.T) {
	reg := &Registry{KitCatalogs: []KitCatalog{
		{Name: "contrib", URL: "git+https://github.com/docker/sbx-kits-contrib.git"},
		{Name: "team", URL: catalogURL + "#ref=stable&dir=sandbox/kits"},
	}}
	for src, want := range map[string]string{
		"git+ssh://git@github.com/docker/sbx-kits-contrib.git#ref=abc&dir=task": "contrib",
		catalogURL + "#ref=abc&dir=sandbox/kits/x":                              "team",
		catalogURL + "#dir=other/x":                                             "",
		"git+https://github.com/docker/other.git#dir=task":                      "",
		"docker.io/sbx/task:1":                                                  "",
	} {
		got := ""
		if c := reg.CatalogFor(src); c != nil {
			got = c.Name
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

func TestRegistryValidatesCatalogs(t *testing.T) {
	for _, bad := range []string{
		"kitCatalogs:\n  - name: Bad Name\n    url: git+https://github.com/a/b.git\n",
		"kitCatalogs:\n  - name: ..\n    url: git+https://github.com/a/b.git\n",
		"kitCatalogs:\n  - name: -x\n    url: git+https://github.com/a/b.git\n",
		"kitCatalogs:\n  - name: a/b\n    url: git+https://github.com/a/b.git\n",
		"kitCatalogs:\n  - name: Team\n    url: git+https://github.com/a/b.git\n  - name: team\n    url: git+https://github.com/a/c.git\n",
		"kitCatalogs:\n  - name: a\n    url: docker.io/sbx/task\n",
		"kitCatalogs:\n  - name: a\n    url: git+https://github.com/a/b.git\n  - name: a\n    url: git+https://github.com/a/c.git\n",
	} {
		home := t.TempDir()
		writeFile(t, filepath.Join(home, ".rk.yaml"), "tenants: []\n"+bad)
		if _, err := LoadRegistry(home); err == nil {
			t.Errorf("want an error for %s", bad)
		}
	}
}

func TestCatalogNames(t *testing.T) {
	for _, ok := range []string{"contrib", "Kantega", "node_java", "team.infra", "v2"} {
		if err := ValidateCatalogName(ok); err != nil {
			t.Error(err)
		}
	}
	reg := &Registry{KitCatalogs: []KitCatalog{{Name: "Team", URL: catalogURL}}}
	if c := reg.KitCatalog("team"); c == nil || c.Name != "Team" {
		t.Error("--catalog team should find Team")
	}
}

func TestRepinKitKeepsTheRest(t *testing.T) {
	old := "git+ssh://git@github.com/initech/kits.git#ref=" + strings.Repeat("a", 40) + "&dir=task"
	next := "git+ssh://git@github.com/initech/kits.git#ref=" + strings.Repeat("b", 40) + "&dir=task"
	env := strings.Replace(configureEnv, "  - ../../.sbx/identities/work\n",
		"  - ../../.sbx/identities/work\n  - "+old+" # pinned\n  - source: "+old+"\n    with: x\n  - git+ssh://git@github.com/initech/kits.git#dir=other\n", 1)
	home, reg, d := setupConfigure(t, env)
	data, changed, err := RepinKit(d, next, reg, home)
	if err != nil || !changed {
		t.Fatal(err, changed)
	}
	got := string(data)
	if strings.Contains(got, old) || strings.Count(got, next) != 2 || !strings.Contains(got, next+" # pinned") || !strings.Contains(got, "#dir=other") || !strings.Contains(got, "# managed by hand too") {
		t.Errorf("repinned:\n%s", got)
	}
	if err := SaveDefinitionFile(d, data); err != nil {
		t.Fatal(err)
	}
	defs, _ := Scan(reg, home)
	if _, changed, _ := RepinKit(defs[0], next, reg, home); changed {
		t.Error("a second repin changes nothing")
	}
}
