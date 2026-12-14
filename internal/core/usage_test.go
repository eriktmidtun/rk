package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageRoundTripAndSort(t *testing.T) {
	home := t.TempDir()
	path := UsagePath(home, "")
	u := LoadUsage(path)
	t0 := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	u.Touch("b", t0)
	u.Touch("c", t0.Add(time.Hour))
	if err := u.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local/state/rk/usage.json")); err != nil {
		t.Fatal(err)
	}

	again := LoadUsage(path)
	defs := []Definition{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}
	again.Sort(defs)
	got := ""
	for _, d := range defs {
		got += d.Name
	}
	if got != "cbad" {
		t.Errorf("want most recent first then alphabetical, got %s", got)
	}
}

func TestLoadUsageToleratesGarbage(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".local/state/rk/usage.json"), "not json")
	if u := LoadUsage(UsagePath(home, "relative/ignored")); len(u) != 0 {
		t.Errorf("%v", u)
	}
}

func TestUsageForget(t *testing.T) {
	u := Usage{"a": time.Now()}
	u.Forget("a")
	if len(u) != 0 {
		t.Error(u)
	}
}

func TestUsagePathHonorsXDG(t *testing.T) {
	if p := UsagePath("/h", "/x/state"); p != "/x/state/rk/usage.json" {
		t.Error(p)
	}
}
