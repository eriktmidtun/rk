package sbx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestContract runs rk's sbx calls against the real sbx. Run it after upgrading sbx:
//
//	RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v
//
// It only reads, apart from sbx env rm on a sandbox that doesn't exist.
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

	if !t.Failed() && !Tested(v) {
		t.Logf("sbx %s passed; add %q to TestedVersions in internal/sbx/version.go", v, v)
	}
}
