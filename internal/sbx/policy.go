package sbx

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Request is one entry of sbx policy log: a host a sandbox tried to reach.
type Request struct {
	Sandbox   string    `json:"sandbox_id"`
	Host      string    `json:"host"`
	ProxyType string    `json:"proxy_type"`
	Rule      string    `json:"rule"`
	Reason    string    `json:"reason"`
	Count     int       `json:"count"`
	LastSeen  time.Time `json:"last_seen"`
}

// Blocked is every network request sbx's proxy blocked, for all sandboxes.
func Blocked() ([]Request, error) {
	out, err := output("policy", "log", "--json", "--type", "network", "--limit", "0")
	if err != nil {
		return nil, err
	}
	return ParseBlocked(out)
}

func ParseBlocked(out []byte) ([]Request, error) {
	var log struct {
		Blocked *[]Request `json:"blocked"`
	}
	if err := json.Unmarshal(out, &log); err != nil {
		return nil, fmt.Errorf("reading sbx policy log --json: %w", err)
	}
	if log.Blocked == nil {
		return nil, fmt.Errorf("sbx policy log --json has no blocked list")
	}
	return *log.Blocked, nil
}

// AllowNetwork adds an allow rule for hosts: for one sandbox, or for all with sandbox "".
func AllowNetwork(sandbox string, hosts []string) error {
	args := []string{"policy", "allow", "network"}
	if sandbox != "" {
		args = append(args, "--sandbox", sandbox)
	}
	return combined(nil, append(args, strings.Join(hosts, ","))...)
}

// RemoveNetwork removes the allow or deny rules for hosts: for one sandbox, or global with "".
func RemoveNetwork(sandbox string, hosts []string) error {
	args := []string{"policy", "rm", "network", "--force", "--resource", strings.Join(hosts, ",")}
	if sandbox != "" {
		args = append(args, "--sandbox", sandbox)
	}
	return combined(nil, args...)
}

// The values of sbx policy ls --json that rk reads. The contract test fails when sbx uses
// others, since rk network would then quietly list nothing.
const (
	DecisionAllow = "allow"
	DecisionDeny  = "deny"
	StatusActive  = "active"
	LayerLocal    = "local"
	AppliesToAll  = "all"
	// SandboxPrefix starts applies_to for a rule of one sandbox: sandbox:<name>.
	SandboxPrefix = "sandbox:"

	ViaDefault     = "default"     // sbx's own rules
	ViaAdded       = "added"       // sbx policy allow or deny
	ViaApproval    = "approval"    // an answered approval
	ViaProvisioned = "provisioned" // from the sandbox's kits, when sbx created it
)

// Rule is one rule of sbx policy ls --json.
type Rule struct {
	Scope        string   `json:"scope"`
	AppliesTo    string   `json:"applies_to"`
	ResourceType string   `json:"resource_type"`
	Decision     string   `json:"decision"`
	Status       string   `json:"status"`
	Resources    []string `json:"resources"`
	// Layer is local for the rules sbx policy allow adds, and for sbx's defaults.
	Layer      string `json:"layer"`
	Provenance struct {
		CreatedVia string `json:"created_via"` // one of the Via constants; empty for default-deny-all
	} `json:"provenance"`
}

// Added reports whether someone added the rule with sbx policy allow or deny, or by answering
// an approval, rather than it being one of sbx's defaults, a kit's or the organization's.
func (r Rule) Added() bool {
	return r.Layer == LayerLocal && (r.Provenance.CreatedVia == ViaAdded || r.Provenance.CreatedVia == ViaApproval)
}

// Provisioned reports whether sbx made the rule from the sandbox's kits when it created the
// sandbox. sbx merges every kit of the sandbox into one rule, so it doesn't say which kit.
func (r Rule) Provisioned() bool { return r.Provenance.CreatedVia == ViaProvisioned }

// Default reports whether the rule is one of sbx's defaults.
func (r Rule) Default() bool { return r.Provenance.CreatedVia == ViaDefault }

// Allow reports whether the rule allows its hosts rather than denying them.
func (r Rule) Allow() bool { return r.Decision == DecisionAllow }

// Global reports whether the rule applies to every sandbox.
func (r Rule) Global() bool {
	return r.AppliesTo == AppliesToAll || (r.AppliesTo == "" && r.Scope == "global")
}

// NetworkRules are the network rules sbx applies now: global, per sandbox, from kits and from
// the organization.
func NetworkRules() ([]Rule, error) {
	out, err := policyLs()
	if err != nil {
		return nil, err
	}
	return ParseRules(out)
}

func policyLs() ([]byte, error) { return output("policy", "ls", "--json", "--type", "network") }

// parseAllRules is every rule of sbx policy ls --json, whatever its type and status.
func parseAllRules(out []byte) ([]Rule, error) {
	var ls struct {
		Rules *[]Rule `json:"rules"`
	}
	if err := json.Unmarshal(out, &ls); err != nil {
		return nil, fmt.Errorf("reading sbx policy ls --json: %w", err)
	}
	if ls.Rules == nil {
		return nil, fmt.Errorf("sbx policy ls --json has no rules list")
	}
	return *ls.Rules, nil
}

func ParseRules(out []byte) ([]Rule, error) {
	all, err := parseAllRules(out)
	if err != nil {
		return nil, err
	}
	var rules []Rule
	for _, r := range all {
		if (r.ResourceType == "" || r.ResourceType == "network") && (r.Status == "" || r.Status == StatusActive) {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// For reports whether the rule applies to the sandbox.
func (r Rule) For(sandbox string) bool {
	if r.Global() {
		return true
	}
	return strings.TrimPrefix(r.AppliesTo, SandboxPrefix) == sandbox
}
