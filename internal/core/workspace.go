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
	p := root.ProjectsDir(home)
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

func SuggestName(root Root, workspace, home string) string {
	if filepath.Clean(workspace) == root.ProjectsDir(home) {
		return DefaultName(KindWorkspace, root)
	}
	base := strings.Trim(nonName.ReplaceAllString(strings.ToLower(filepath.Base(workspace)), "-"), "-.")
	name := "claude-" + base
	if !root.Default {
		name += "-" + root.Tenant
	}
	return name
}
