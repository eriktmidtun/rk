package sbx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/eriktmidtun/rk/internal/core"
)

// TestContract runs rk's sbx calls against the real sbx. Run it after upgrading sbx:
//
//	RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v
//
// It only reads, apart from sbx env rm on a sandbox that doesn't exist, and a throwaway global
// secret rk-contract-<pid> that it stores and removes. sbx env plan runs on definitions for
// sandboxes that don't exist, so it only reports what it would create.
func TestContract(t *testing.T) {
	if os.Getenv("RK_SBX_CONTRACT") == "" {
		t.Skip("set RK_SBX_CONTRACT=1 to test against the installed sbx")
	}
	v, err := Version()
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	t.Logf("sbx %s", v)

	t.Run("ls", func(t *testing.T) {
		list, err := List()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.Name == "" || s.Status == "" {
				t.Errorf("sandbox without name or status: %+v", s)
			}
		}
	})
	t.Run("secret ls", func(t *testing.T) {
		list, err := Secrets()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list {
			if s.Name == "" || s.Scope == "" {
				t.Errorf("secret without name or scope: %+v", s)
			}
		}
	})
	t.Run("allowedSources", func(t *testing.T) {
		if _, err := AllowedSources(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("env rm of a missing sandbox", func(t *testing.T) {
		dir := t.TempDir()
		name := fmt.Sprintf("rk-contract-%d", os.Getpid())
		def := "schemaVersion: \"1\"\nname: " + name + "\nagent: claude\n"
		if err := os.WriteFile(filepath.Join(dir, "sbxenv.yaml"), []byte(def), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := RemoveEnv(dir, false); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("global secret round trip", func(t *testing.T) {
		name := fmt.Sprintf("rk-contract-%d", os.Getpid())
		if err := SetSecret(name, "dummy"); err != nil {
			t.Fatal(err)
		}
		removed := false
		defer func() {
			if !removed {
				_ = RemoveSecret(name)
			}
		}()
		global, err := GlobalSecretNames()
		if err != nil {
			t.Fatal(err)
		}
		if !global[name] {
			t.Errorf("%s is not listed with scope %q", name, GlobalScope)
		}
		if err := RemoveSecret(name); err != nil {
			t.Fatalf("remove without a terminal: %v", err)
		}
		removed = true
		if global, err = GlobalSecretNames(); err != nil || global[name] {
			t.Errorf("%s is still there after RemoveSecret (%v)", name, err)
		}
	})

	t.Run("commands and flags rk passes on", func(t *testing.T) {
		// rk builds these command lines without reading their output, so only --help shows a rename.
		for _, c := range []struct {
			args  []string
			flags []string
		}{
			{[]string{"env", "run"}, nil},
			{[]string{"env", "create"}, nil},
			{[]string{"env", "plan"}, nil},
			{[]string{"env", "exec"}, nil},
			{[]string{"env", "rm"}, []string{"--force"}},
			{[]string{"exec"}, []string{"-i", "-t"}},
			{[]string{"secret", "set"}, nil},
			{[]string{"secret", "rm"}, []string{"-f"}},
			{[]string{"settings", "set"}, nil},
			{[]string{"kit", "inspect"}, nil},
			{[]string{"template", "load"}, nil},
			{[]string{"template", "rm"}, nil},
			{[]string{"policy", "allow", "network"}, []string{"--sandbox"}},
			{[]string{"policy", "rm", "network"}, []string{"--sandbox", "--resource", "--force"}},
			{[]string{"policy", "log"}, []string{"--json", "--type", "--limit"}},
		} {
			out, err := exec.Command(Bin, append(c.args, "--help")...).CombinedOutput()
			if err != nil {
				t.Errorf("sbx %v --help: %v\n%s", c.args, err, out)
				continue
			}
			for _, f := range c.flags {
				if !regexp.MustCompile(`(^|[\s,])` + regexp.QuoteMeta(f) + `([\s,=]|$)`).Match(out) {
					t.Errorf("sbx %v has no %s flag:\n%s", c.args, f, out)
				}
			}
		}
	})

	t.Run("policy log", func(t *testing.T) {
		reqs, err := Blocked()
		if err != nil {
			t.Fatal(err)
		}
		// rk network groups by host and offers to allow it for sandbox_id.
		for _, r := range reqs {
			if r.Sandbox == "" || r.Host == "" || r.LastSeen.IsZero() {
				t.Errorf("blocked request without sandbox_id, host or last_seen: %+v", r)
			}
		}
	})

	// rk network reads these values of sbx policy ls --json; a renamed one would make it list
	// nothing, or hide allowed hosts, without an error. See the constants in policy.go.
	t.Run("policy ls values", func(t *testing.T) {
		out, err := policyLs()
		if err != nil {
			t.Fatal(err)
		}
		all, err := parseAllRules(out)
		if err != nil {
			t.Fatal(err)
		}
		known := func(v string, values ...string) bool { return slices.Contains(values, v) }
		for _, r := range all {
			if r.ResourceType != "network" {
				t.Errorf("--type network returned a %q rule: %+v", r.ResourceType, r)
			}
			if !known(r.Decision, DecisionAllow, DecisionDeny) {
				t.Errorf("decision %q: %+v", r.Decision, r)
			}
			if r.AppliesTo != AppliesToAll && !strings.HasPrefix(r.AppliesTo, SandboxPrefix) {
				t.Errorf("applies_to %q; rk expects %s or %s<name>: %+v", r.AppliesTo, AppliesToAll, SandboxPrefix, r)
			}
			if !known(r.Provenance.CreatedVia, ViaDefault, ViaAdded, ViaApproval, ViaProvisioned, "") {
				t.Errorf("provenance.created_via %q: %+v", r.Provenance.CreatedVia, r)
			}
			if known(r.Provenance.CreatedVia, ViaAdded, ViaApproval) && r.Layer != LayerLocal {
				t.Errorf("a rule someone added has layer %q, so rk network ls leaves it out: %+v", r.Layer, r)
			}
			if r.Provisioned() && r.Global() {
				t.Errorf("a kit rule applies to every sandbox; rk expects one rule per sandbox: %+v", r)
			}
		}

		rules, err := ParseRules(out)
		if err != nil {
			t.Fatal(err)
		}
		// The status values aren't documented; sbx's defaults are always active, so none left
		// after ParseRules' status filter means sbx renamed active or default.
		if !slices.ContainsFunc(rules, func(r Rule) bool { return r.Allow() && r.Default() && r.Global() }) {
			t.Errorf("no active global default allow rule; rk network ls warns and can't hide sbx's defaults. Statuses: %v",
				statuses(all))
		}
	})

	t.Run("policy ls has the kit rules of existing sandboxes", func(t *testing.T) {
		names, err := SandboxNames()
		if err != nil {
			t.Fatal(err)
		}
		if len(names) == 0 {
			t.Skip("no sandboxes, so no kit rules to look for")
		}
		rules, err := NetworkRules()
		if err != nil {
			t.Fatal(err)
		}
		// Every agent comes from a kit with network hosts, so a sandbox normally has a kit rule.
		withKit := 0
		for n := range names {
			if slices.ContainsFunc(rules, func(r Rule) bool { return r.Provisioned() && r.For(n) }) {
				withKit++
			}
		}
		if withKit == 0 {
			t.Errorf("none of the %d sandboxes has a %s rule; rk network ls shows no hosts from kits", len(names), ViaProvisioned)
		}
	})

	t.Run("kit inspect of the network kit rk writes", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), core.NetworkKit)
		if err := core.WriteNetworkKit(dir, "contract", []string{"example.com:443", "*.example.org"}); err != nil {
			t.Fatal(err)
		}
		if err := InspectKit(dir); err != nil {
			t.Error(err)
		}
	})

	t.Run("kit inspect of the repository's kits", func(t *testing.T) {
		kits, err := filepath.Glob("../../kits/*")
		if err != nil || len(kits) == 0 {
			t.Fatalf("no kits found in ../../kits (%v)", err)
		}
		for _, k := range kits {
			if fi, err := os.Stat(k); err != nil || !fi.IsDir() {
				continue
			}
			if err := InspectKit(k); err != nil {
				t.Errorf("%s: %v", filepath.Base(k), err)
			}
		}
	})

	t.Run("env plan of the definitions rk writes", func(t *testing.T) {
		home := t.TempDir()
		kit, err := filepath.Abs("../../kits/claude-home")
		if err != nil {
			t.Fatal(err)
		}
		workspace := filepath.Join(home, "code", "repo")
		if err := os.MkdirAll(workspace, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, spec := range []core.Spec{
			{
				Name: fmt.Sprintf("rk-contract-%d-workspace", os.Getpid()), Agent: core.DefaultAgent,
				Workspace: workspace, Kits: []string{kit}, Cmd: []string{"--permission-mode", "auto"},
				Secrets: map[string]core.SecretSource{"rk-contract": {Command: "echo dummy"}},
			},
			{Name: fmt.Sprintf("rk-contract-%d-web", os.Getpid()), Agent: core.DefaultAgent, Kits: []string{kit}},
		} {
			spec.Dir = filepath.Join(home, "sandboxes", spec.Name)
			if err := core.WriteDefinition(spec, home); err != nil {
				t.Fatal(err)
			}
			out, err := output(EnvArgs("plan", nil, spec.Dir, nil)...)
			if err != nil {
				data, _ := os.ReadFile(filepath.Join(spec.Dir, core.EnvFile))
				t.Errorf("sbx rejects the definition rk writes: %v\n%s", err, data)
				continue
			}
			t.Logf("plan for %s:\n%s", spec.Name, out)
		}
	})

	if !t.Failed() && !Tested(v) {
		t.Logf("sbx %s passed; set MaxTested to %q in internal/sbx/version.go (or MinTested, if it is older)", v, v)
	}
}

func statuses(rules []Rule) []string {
	var s []string
	for _, r := range rules {
		s = append(s, r.Status)
	}
	return slices.Compact(slices.Sorted(slices.Values(s)))
}
