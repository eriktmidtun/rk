package sbx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/eriktmidtun/rake/internal/core"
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
