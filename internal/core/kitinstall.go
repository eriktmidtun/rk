package core

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
)

type KitState int

const (
	KitMissing KitState = iota
	KitLinked
	KitLinkedElsewhere
	KitSame
	KitChanged
)

type KitCheck struct {
	State   KitState
	Target  string
	Changed []string
}

func RepoKits(repoKits string) []string {
	entries, err := os.ReadDir(repoKits)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && isKit(filepath.Join(repoKits, e.Name())) {
			names = append(names, e.Name())
		}
	}
	return names
}

// BuiltinKits are the kits in fsys, such as the ones built into rk.
func BuiltinKits(fsys fs.FS) []string {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		for _, f := range []string{e.Name() + ".yaml", "spec.yaml"} {
			if _, err := fs.Stat(fsys, path.Join(e.Name(), f)); err == nil {
				names = append(names, e.Name())
				break
			}
		}
	}
	return names
}

func readTree(root string) (map[string][]byte, error) { return readTreeFS(os.DirFS(root)) }

func readTreeFS(fsys fs.FS) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		files[p] = data
		return err
	})
	return files, err
}

func KitLinkStatus(repoKits, name, dest string) (KitCheck, error) {
	src := filepath.Join(repoKits, name)
	target := filepath.Join(dest, name)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return KitCheck{State: KitMissing}, nil
	}
	if err != nil {
		return KitCheck{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(target)
		if err != nil {
			return KitCheck{}, err
		}
		if filepath.Clean(link) == filepath.Clean(src) {
			return KitCheck{State: KitLinked, Target: link}, nil
		}
		return KitCheck{State: KitLinkedElsewhere, Target: link}, nil
	}
	return compareTree(os.DirFS(src), target)
}

// KitCopyStatus is like KitLinkStatus, for a kit that rk setup copies out of fsys. A link at
// dest, such as one to a clone, counts as KitLinkedElsewhere.
func KitCopyStatus(fsys fs.FS, name, dest string) (KitCheck, error) {
	target := filepath.Join(dest, name)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return KitCheck{State: KitMissing}, nil
	}
	if err != nil {
		return KitCheck{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(target)
		return KitCheck{State: KitLinkedElsewhere, Target: link}, err
	}
	sub, err := fs.Sub(fsys, name)
	if err != nil {
		return KitCheck{}, err
	}
	return compareTree(sub, target)
}

func compareTree(src fs.FS, target string) (KitCheck, error) {
	want, err := readTreeFS(src)
	if err != nil {
		return KitCheck{}, err
	}
	have, err := readTree(target)
	if err != nil {
		return KitCheck{}, err
	}
	var changed []string
	for p, data := range want {
		if h, ok := have[p]; !ok || !bytes.Equal(h, data) {
			changed = append(changed, p)
		}
	}
	for p := range have {
		if _, ok := want[p]; !ok {
			changed = append(changed, p)
		}
	}
	sort.Strings(changed)
	if len(changed) == 0 {
		return KitCheck{State: KitSame}, nil
	}
	return KitCheck{State: KitChanged, Changed: changed}, nil
}

func LinkKit(repoKits, name, dest string) error {
	target := filepath.Join(dest, name)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return os.Symlink(filepath.Join(repoKits, name), target)
}

// CopyKit replaces dest/name with a copy of the kit in fsys. Files starting with #! are made
// executable, since embedded files carry no mode.
func CopyKit(fsys fs.FS, name, dest string) error {
	target := filepath.Join(dest, name)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return fs.WalkDir(fsys, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dest, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if bytes.HasPrefix(data, []byte("#!")) {
			mode = 0o755
		}
		return os.WriteFile(out, data, mode)
	})
}

func BrokenKitLinks(dest string) []string {
	entries, err := os.ReadDir(dest)
	if err != nil {
		return nil
	}
	var broken []string
	for _, e := range entries {
		p := filepath.Join(dest, e.Name())
		if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 {
			if _, err := os.Stat(p); err != nil {
				broken = append(broken, e.Name())
			}
		}
	}
	return broken
}
