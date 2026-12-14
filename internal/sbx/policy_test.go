package sbx

import (
	"testing"
	"time"
)

// Shape of sbx policy log --json from sbx 0.56.0, trimmed, with names changed.
const policyLogJSON = `{
  "allowed": [
    {"sandbox_id": "claude-web", "host": "api.anthropic.com:443", "proxy_type": "forward", "count": 88,
     "first_seen": "2026-12-14T10:07:22.285612+01:00", "last_seen": "2026-12-14T19:03:27.782812+01:00"}
  ],
  "blocked": [
    {"sandbox_id": "claude-api", "host": "203.0.113.4:22", "proxy_type": "transparent",
     "rule": "no applicable policies for op(action=net:connect:tcp, resource=net:domain:203.0.113.4:22)",
     "reason": "No matching allow rule (default deny)", "count": 3,
     "first_seen": "2026-12-14T11:07:46.286049+01:00", "last_seen": "2026-12-14T13:32:56.40111+01:00"},
    {"sandbox_id": "claude-api", "host": "mise.jdx.dev:443", "proxy_type": "forward",
     "rule": "no applicable policies for op(action=net:connect:tcp, resource=net:domain:mise.jdx.dev:443)",
     "reason": "No matching allow rule (default deny)", "count": 1,
     "first_seen": "2026-12-14T10:31:21+01:00", "last_seen": "2026-12-14T10:31:21+01:00"}
  ]
}`

func TestParseBlocked(t *testing.T) {
	got, err := ParseBlocked([]byte(policyLogJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Sandbox != "claude-api" || got[0].Host != "203.0.113.4:22" || got[0].Count != 3 {
		t.Fatalf("got %+v", got)
	}
	if want := time.Date(2026, 12, 14, 12, 32, 56, 401110000, time.UTC); !got[0].LastSeen.Equal(want) {
		t.Errorf("last seen %v", got[0].LastSeen)
	}
	if _, err := ParseBlocked([]byte(`{"allowed": []}`)); err == nil {
		t.Error("a log without a blocked list must fail")
	}
}

func TestPolicyCommands(t *testing.T) {
	fakeSbx(t, `[ "$*" = 'policy allow network --sandbox claude-api a.test:443,b.test:443' ] || { echo "got: $*"; exit 1; }`+"\n")
	if err := AllowNetwork("claude-api", []string{"a.test:443", "b.test:443"}); err != nil {
		t.Error(err)
	}
	fakeSbx(t, `[ "$*" = 'policy allow network a.test:443' ] || { echo "got: $*"; exit 1; }`+"\n")
	if err := AllowNetwork("", []string{"a.test:443"}); err != nil {
		t.Error(err)
	}
	fakeSbx(t, `[ "$*" = 'policy rm network --force --resource a.test:443 --sandbox claude-api' ] || { echo "got: $*"; exit 1; }`+"\n")
	if err := RemoveNetwork("claude-api", []string{"a.test:443"}); err != nil {
		t.Error(err)
	}
	fakeSbx(t, `[ "$*" = 'policy log --json --type network --limit 0' ] || { echo "got: $*"; exit 1; }; echo '{"blocked": []}'`+"\n")
	if got, err := Blocked(); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
}

// Shape of sbx policy ls --json from sbx 0.56.0, trimmed. The sandbox rule's applies_to follows
// the table's "sandbox:<name>"; For also accepts a bare name.
const policyLsJSON = `{"rules": [
  {"id": "default-ai-services", "scope": "global", "applies_to": "all", "resource_type": "network",
   "decision": "allow", "resources": ["api.anthropic.com:443"], "status": "active"},
  {"id": "r2", "scope": "local", "applies_to": "sandbox:claude-api", "resource_type": "network",
   "decision": "allow", "resources": ["mise.jdx.dev:443"], "status": "active"},
  {"name": "kit:claude-web", "scope": "sandbox:claude-web", "applies_to": "sandbox:claude-web",
   "resource_type": "network", "decision": "allow", "resources": ["api.anthropic.com:443", "**"],
   "status": "active", "layer": "local", "origin": "scoped", "provenance": {"created_via": "provisioned"}},
  {"id": "r3", "scope": "global", "applies_to": "all", "resource_type": "network",
   "decision": "deny", "resources": ["bad.test"], "status": "inactive"},
  {"id": "r4", "scope": "global", "applies_to": "all", "resource_type": "filesystem",
   "decision": "allow", "resources": ["/tmp"], "status": "active"}
]}`

func TestParseRules(t *testing.T) {
	rules, err := ParseRules([]byte(policyLsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("only active network rules: %+v", rules)
	}
	if !rules[0].For("anything") || !rules[1].For("claude-api") || rules[1].For("claude-web") {
		t.Errorf("For: %+v", rules)
	}
	if kit := rules[2]; !kit.Provisioned() || kit.Added() || kit.Global() || !kit.For("claude-web") {
		t.Errorf("kit rule: %+v", kit)
	}
	if (Rule{AppliesTo: "claude-api"}).For("claude-api") != true {
		t.Error("a bare sandbox name in applies_to")
	}
	if _, err := ParseRules([]byte(`{}`)); err == nil {
		t.Error("no rules list must fail")
	}
}

func TestRuleAdded(t *testing.T) {
	rule := func(layer, via string) Rule {
		r := Rule{Layer: layer}
		r.Provenance.CreatedVia = via
		return r
	}
	for _, c := range []struct {
		r    Rule
		want bool
	}{
		{rule("local", "added"), true},
		{rule("local", "approval"), true},
		{rule("local", "default"), false},
		{rule("kit", "provisioned"), false},
		{rule("local", "provisioned"), false},
	} {
		if got := c.r.Added(); got != c.want {
			t.Errorf("%+v: Added() = %v", c.r, got)
		}
	}
	if !rule("local", "default").Default() || rule("local", "added").Default() {
		t.Error("Default")
	}
	if !rule("local", "provisioned").Provisioned() || rule("local", "added").Provisioned() {
		t.Error("Provisioned")
	}
}
