package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type WorkspaceChoice struct {
	Path string
	All  bool
	Git  bool
}

func WorkspaceChoices(root Root, home string) []WorkspaceChoice {
	p := root.WorkspacesDir(home)
	out := []WorkspaceChoice{{Path: p, All: true}}
	entries, err := os.ReadDir(p)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(p, e.Name())
		_, gitErr := os.Stat(filepath.Join(dir, ".git"))
		out = append(out, WorkspaceChoice{Path: dir, Git: gitErr == nil})
	}
	return out
}

func PreselectWorkspace(choices []WorkspaceChoice, cwd string) string {
	for _, c := range choices {
		if !c.All && IsWithin(cwd, c.Path) {
			return c.Path
		}
	}
	return choices[0].Path
}

var nonName = regexp.MustCompile(`[^a-z0-9._-]+`)

// skipFolders are folders under home that never hold code: macOS system folders and package caches.
var skipFolders = map[string]bool{"Library": true, "Applications": true, "node_modules": true}

// FolderCandidates are the folders under home, two levels deep, that could be a new tenant's
// workspaces folder: not hidden, and not overlapping any tenant's folders.
func FolderCandidates(reg *Registry, home string) []string {
	var taken []string
	for _, r := range reg.Tenants {
		taken = append(taken, r.DefinitionsDir(home))
		taken = append(taken, r.MountDirs(home)...)
	}
	free := func(p string) bool {
		for _, t := range taken {
			if IsWithin(p, t) || IsWithin(t, p) {
				return false
			}
		}
		return true
	}
	var out []string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || skipFolders[e.Name()] {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if free(p) {
				out = append(out, p)
			}
			if depth < 2 {
				walk(p, depth+1)
			}
		}
	}
	walk(home, 1)
	return out
}
