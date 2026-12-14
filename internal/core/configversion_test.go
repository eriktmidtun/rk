package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rk.yaml")

	writeFile(t, path, "tenants: []\n")
	reg, err := LoadRegistryFrom(path)
	if err != nil {
		t.Fatalf("a file without version: is version 1: %v", err)
	}
	if err := reg.Save(dir); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.HasPrefix(string(data), "version: 1\n") {
		t.Errorf("Save must write the version first:\n%s", data)
	}

	writeFile(t, path, "version: 99\ntenants: []\n")
	if _, err := LoadRegistryFrom(path); err == nil || !strings.Contains(err.Error(), "upgrade rk") {
		t.Errorf("a newer file must be refused: %v", err)
	}
}

func TestConfigMigration(t *testing.T) {
	old := configMigrations
	defer func() { configMigrations = old }()
	// Pretend version 2 renamed sharedKits to kitsFolder, and this file is version 1.
	data := []byte("sharedKits: ~/kits\ntenants: []\n")
	configMigrations = map[int]func(map[string]any) error{
		1: func(doc map[string]any) error {
			doc["kitsFolder"] = doc["sharedKits"]
			delete(doc, "sharedKits")
			return nil
		},
	}
	got, err := migrateTo(data, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(got); !strings.Contains(s, "kitsFolder: ~/kits") || strings.Contains(s, "sharedKits") || !strings.Contains(s, "version: 2") {
		t.Errorf("migrated:\n%s", s)
	}
	if _, err := migrateTo([]byte("version: 1\n"), 3); err == nil {
		t.Error("a missing migration must fail")
	}
}
