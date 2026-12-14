package core

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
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

func TestKitCopies(t *testing.T) {
	fsys := fstest.MapFS{
		"home/home.yaml":           {Data: []byte("kind: mixin\n")},
		"home/content/hook.sh":     {Data: []byte("#!/bin/sh\necho hi\n")},
		"home/content/settings.js": {Data: []byte("{}\n")},
		"notakit/readme.md":        {Data: []byte("x")},
		"kits.go":                  {Data: []byte("package kits\n")},
	}
	if got := BuiltinKits(fsys); len(got) != 1 || got[0] != "home" {
		t.Fatalf("BuiltinKits: %v", got)
	}
	dest := t.TempDir()
	if st, _ := KitCopyStatus(fsys, "home", dest); st.State != KitMissing {
		t.Fatalf("want missing, got %+v", st)
	}
	if err := CopyKit(fsys, "home", dest); err != nil {
		t.Fatal(err)
	}
	if st, _ := KitCopyStatus(fsys, "home", dest); st.State != KitSame {
		t.Fatalf("want same, got %+v", st)
	}
	if info, err := os.Stat(filepath.Join(dest, "home/content/hook.sh")); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("a #! file must be executable: %v %v", info, err)
	}
	if info, _ := os.Stat(filepath.Join(dest, "home/home.yaml")); info.Mode().Perm() != 0o644 {
		t.Errorf("other files are 0644: %v", info.Mode())
	}
	writeFile(t, filepath.Join(dest, "home/content/settings.js"), "{\"mine\":1}\n")
	if st, _ := KitCopyStatus(fsys, "home", dest); st.State != KitChanged || len(st.Changed) != 1 {
		t.Fatalf("want changed, got %+v", st)
	}
	clone := t.TempDir()
	os.RemoveAll(filepath.Join(dest, "home"))
	os.Symlink(clone, filepath.Join(dest, "home"))
	if st, _ := KitCopyStatus(fsys, "home", dest); st.State != KitLinkedElsewhere || st.Target != clone {
		t.Fatalf("a link to a clone: %+v", st)
	}
}
