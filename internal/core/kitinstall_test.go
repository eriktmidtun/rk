package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKitLinks(t *testing.T) {
	repo := t.TempDir()
	dest := t.TempDir()
	writeFile(t, filepath.Join(repo, "home/home.yaml"), "kind: mixin\n")
	writeFile(t, filepath.Join(repo, "home/content/settings.json"), "{}\n")
	writeFile(t, filepath.Join(repo, "net/net.yaml"), "kind: mixin\n")

	if got := RepoKits(repo); len(got) != 2 || got[0] != "home" || got[1] != "net" {
		t.Fatalf("RepoKits: %v", got)
	}

	if st, _ := KitLinkStatus(repo, "home", dest); st.State != KitMissing {
		t.Fatalf("want missing, got %+v", st)
	}
	if err := LinkKit(repo, "home", dest); err != nil {
		t.Fatal(err)
	}
	if st, _ := KitLinkStatus(repo, "home", dest); st.State != KitLinked {
		t.Fatalf("want linked, got %+v", st)
	}

	writeFile(t, filepath.Join(dest, "net/net.yaml"), "kind: mixin\n")
	if st, _ := KitLinkStatus(repo, "net", dest); st.State != KitSame {
		t.Fatalf("identical real folder: %+v", st)
	}
	writeFile(t, filepath.Join(dest, "net/extra.txt"), "x")
	st, _ := KitLinkStatus(repo, "net", dest)
	if st.State != KitChanged || len(st.Changed) != 1 || st.Changed[0] != "extra.txt" {
		t.Fatalf("changed real folder: %+v", st)
	}
	if err := LinkKit(repo, "net", dest); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(dest, "net")); err != nil || target != filepath.Join(repo, "net") {
		t.Fatalf("readlink: %s %v", target, err)
	}

	other := t.TempDir()
	os.Remove(filepath.Join(dest, "home"))
	os.Symlink(other, filepath.Join(dest, "home"))
	if st, _ := KitLinkStatus(repo, "home", dest); st.State != KitLinkedElsewhere || st.Target != other {
		t.Fatalf("elsewhere: %+v", st)
	}
}

func TestBrokenKitLinks(t *testing.T) {
	dest := t.TempDir()
	os.Symlink(filepath.Join(dest, "gone"), filepath.Join(dest, "home"))
	if got := BrokenKitLinks(dest); len(got) != 1 || got[0] != "home" {
		t.Errorf("%v", got)
	}
}
