package core

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Agent is an sbx agent rk can set sandboxes up for.
type Agent struct {
	Name    string // sbx's agent name, as in sbxenv.yaml
	Title   string
	Account string // what an identity is for this agent
}

var Agents = []Agent{
	{Name: "claude", Title: "Claude Code", Account: "Claude account"},
}

const DefaultAgent = "claude"

// otherAgents are sbx agents rk does not support yet. Kits that require one are not offered.
var otherAgents = []string{"codex", "gemini", "copilot", "kiro", "opencode", "cagent", "docker-agent", "shell"}

func FindAgent(name string) *Agent {
	for i := range Agents {
		if Agents[i].Name == name {
			return &Agents[i]
		}
	}
	return nil
}

func CheckAgent(name string) error {
	if FindAgent(name) != nil {
		return nil
	}
	var names []string
	for _, a := range Agents {
		names = append(names, a.Name)
	}
	return fmt.Errorf("agent %q is not supported by rk yet; supported: %s", name, strings.Join(names, ", "))
}

// AccountLabel names an identity for the agent, or just "account" when the agent is unknown.
func AccountLabel(agent string) string {
	if a := FindAgent(agent); a != nil {
		return a.Account
	}
	return "account"
}

func isAgentName(s string) bool {
	return FindAgent(s) != nil || slices.Contains(otherAgents, s)
}

// KitRequires reads the requires of a local kit: a list like ["claude", "other@1.0.0"], or the
// older map form {agent: claude}. Versions are dropped.
func KitRequires(dir string) []string {
	var data []byte
	for _, f := range []string{filepath.Base(dir) + ".yaml", "spec.yaml"} {
		if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
			data = b
			break
		}
	}
	if data == nil {
		return nil
	}
	var spec struct {
		Requires yaml.Node `yaml:"requires"`
	}
	if yaml.Unmarshal(data, &spec) != nil {
		return nil
	}
	return requiresNames(spec.Requires)
}

func requiresNames(n yaml.Node) []string {
	var out []string
	switch n.Kind {
	case yaml.SequenceNode:
		var list []string
		_ = n.Decode(&list)
		for _, r := range list {
			name, _, _ := strings.Cut(r, "@")
			out = append(out, name)
		}
	case yaml.MappingNode:
		var m struct {
			Agent string `yaml:"agent"`
		}
		_ = n.Decode(&m)
		if m.Agent != "" {
			out = append(out, m.Agent)
		}
	}
	return out
}

// RequiredAgents are the agents among requires.
func RequiredAgents(requires []string) []string {
	var out []string
	for _, r := range requires {
		if isAgentName(r) {
			out = append(out, r)
		}
	}
	return out
}

// KitAgent is the agent a local kit requires, or "" when it requires none.
func KitAgent(dir string) string {
	if a := RequiredAgents(KitRequires(dir)); len(a) > 0 {
		return a[0]
	}
	return ""
}

// ForAgent keeps the kits that work with agent: those that require no agent or require it.
// Remote kits are kept, since rk can't read their requires.
func ForAgent(kits []Kit, agent string) []Kit {
	var out []Kit
	for _, k := range kits {
		if req := RequiredAgents(k.Requires); len(req) == 0 || slices.Contains(req, agent) {
			out = append(out, k)
		}
	}
	return out
}

// IdentitiesForAgent keeps the identities tagged with agent.
func IdentitiesForAgent(ids []Identity, agent string) []Identity {
	var out []Identity
	for _, i := range ids {
		if i.Agent == agent {
			out = append(out, i)
		}
	}
	return out
}
