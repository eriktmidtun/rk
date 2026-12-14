package core

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The built-in patterns, used when rk.yaml sets none.
const (
	DefaultNamePattern        = "{agent}-{folder}-{tenant}"
	DefaultDefinitionsPattern = "~/sandboxes/{tenant}"
	DefaultTemplatePattern    = "rk/{template}-{tenant}:latest"
)

// NameVars fill a pattern's placeholders: {agent}, {kind}, {tenant}, {folder} and {template}.
type NameVars struct {
	Agent, Kind, Tenant, Folder, Template string
}

func expand(pattern string, v NameVars) string {
	return strings.NewReplacer(
		"{agent}", v.Agent,
		"{kind}", v.Kind,
		"{tenant}", v.Tenant,
		"{folder}", v.Folder,
		"{template}", v.Template,
	).Replace(pattern)
}

var (
	repeatedSep   = regexp.MustCompile(`-{2,}`)
	repeatedSlash = regexp.MustCompile(`/{2,}`)
	sepAtEdge     = regexp.MustCompile(`-+([:/@])|([:/@])-+`)
)

// SandboxName expands pattern into a valid sandbox name. An empty placeholder leaves no stray '-'.
func SandboxName(pattern string, v NameVars) string {
	s := nonName.ReplaceAllString(strings.ToLower(expand(pattern, v)), "-")
	return strings.Trim(repeatedSep.ReplaceAllString(s, "-"), "-.")
}

// FreeName is base, or base-2, base-3 and so on: the first that is not taken.
func FreeName(base string, taken func(string) bool) string {
	name := base
	for i := 2; taken(name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}

// NamePattern is the pattern for root's new sandboxes: its own, rk.yaml's default, or the built-in one.
func (reg *Registry) NamePattern(root Root) string {
	switch {
	case root.NamePattern != "":
		return root.NamePattern
	case reg.Defaults.Name != "":
		return reg.Defaults.Name
	}
	return DefaultNamePattern
}

// SandboxName suggests a name for a new sandbox of root. The default tenant's names leave {tenant} out.
// {folder} is the mounted folder's name, or the kind when the sandbox mounts no single folder of
// its own: a web sandbox, or one that mounts the whole workspaces folder.
func (reg *Registry) SandboxName(root Root, agent string, kind Kind, workspace, home string) string {
	v := NameVars{Agent: agent, Kind: string(kind), Folder: string(kind)}
	if !root.Default {
		v.Tenant = root.Tenant
	}
	if workspace != "" && filepath.Clean(workspace) != filepath.Clean(root.WorkspacesDir(home)) {
		v.Folder = filepath.Base(workspace)
	}
	return SandboxName(reg.NamePattern(root), v)
}

// DefinitionsFor is where a new tenant's definitions folder goes, as ~/… when it is in home.
func (reg *Registry) DefinitionsFor(tenant string) string {
	pattern := reg.Defaults.Definitions
	if pattern == "" {
		pattern = DefaultDefinitionsPattern
	}
	return expand(pattern, NameVars{Tenant: tenant})
}

// WorkspacesFor is where a new tenant's workspaces folder goes, or "" when rk.yaml sets no pattern.
func (reg *Registry) WorkspacesFor(tenant string) string {
	if reg.Defaults.Workspaces == "" {
		return ""
	}
	return expand(reg.Defaults.Workspaces, NameVars{Tenant: tenant})
}

// TemplateRef is the image name for a template; tenant is "" for a shared one.
func (reg *Registry) TemplateRef(template, tenant string) string {
	pattern := reg.Defaults.Template
	if pattern == "" {
		pattern = DefaultTemplatePattern
	}
	s := strings.ToLower(expand(pattern, NameVars{Template: template, Tenant: tenant}))
	s = repeatedSlash.ReplaceAllString(repeatedSep.ReplaceAllString(s, "-"), "/")
	return sepAtEdge.ReplaceAllString(s, "$1$2")
}

// DefaultKitNames are the kits preselected for a new sandbox of kind.
func (reg *Registry) DefaultKitNames(kind Kind) []string {
	if names, ok := reg.Defaults.Kits[string(kind)]; ok {
		return names
	}
	if kind == KindWeb {
		return []string{"claude-home", "open-network"}
	}
	return []string{"claude-home"}
}
