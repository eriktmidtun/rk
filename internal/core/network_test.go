package core

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestGroupBlocked(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 14, h, 0, 0, 0, time.UTC) }
	reqs := []NetworkRequest{
		{Sandbox: "claude-api", Host: "mise.jdx.dev:443", Count: 1, LastSeen: at(10)},
		{Sandbox: "claude-web", Host: "mise.jdx.dev:443", Count: 2, LastSeen: at(12)},
		{Sandbox: "claude-api", Host: "203.0.113.4:22", Count: 3, LastSeen: at(11)},
		{Sandbox: "claude-api", Host: "_https._tcp.gateway.docker.internal", Count: 9, LastSeen: at(13)},
		{Sandbox: "claude-api", Host: "proxy.docker.internal:443", Count: 9, LastSeen: at(13)},
		{Sandbox: "claude-api", Host: "goreleaser.com:443", Count: 2, LastSeen: at(9)},
		{Sandbox: "other-tenant", Host: "secret.example:443", Count: 5, LastSeen: at(14)},
	}
	got := GroupBlocked(reqs, []string{"claude-api", "claude-web"}, func(_, host string) bool { return host == "goreleaser.com:443" })
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if m := got[0]; m.Host != "mise.jdx.dev:443" || m.Count != 3 || !m.LastSeen.Equal(at(12)) || !slices.Equal(m.Sandboxes, []string{"claude-api", "claude-web"}) {
		t.Errorf("mise: %+v", m)
	}
	if ip := got[1]; ip.Host != "203.0.113.4:22" {
		t.Errorf("ip: %+v", ip)
	}
}

func TestNetworkKit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kits", NetworkKit)
	if hosts, err := ReadNetworkKit(dir); err != nil || hosts != nil {
		t.Fatalf("missing kit: %v %v", hosts, err)
	}
	if err := WriteNetworkKit(dir, "acme", []string{"b.test:443", "a.test:443", "b.test:443"}); err != nil {
		t.Fatal(err)
	}
	hosts, err := ReadNetworkKit(dir)
	if err != nil || !slices.Equal(hosts, []string{"a.test:443", "b.test:443"}) {
		t.Fatalf("got %v %v", hosts, err)
	}
	if !isKit(dir) || KitAgent(dir) != "" {
		t.Error("the network kit must be a kit for any agent")
	}
	if err := WriteNetworkKit(dir, "acme", nil); err != nil {
		t.Fatal(err)
	}
	if hosts, err := ReadNetworkKit(dir); err != nil || len(hosts) != 0 {
		t.Errorf("empty kit: %v %v", hosts, err)
	}
}

func TestMatchHost(t *testing.T) {
	cases := []struct {
		pattern, host string
		want          bool
	}{
		{"mise.jdx.dev", "mise.jdx.dev:443", true},
		{"mise.jdx.dev:443", "mise.jdx.dev:443", true},
		{"mise.jdx.dev:80", "mise.jdx.dev:443", false},
		{"MISE.jdx.dev", "mise.jdx.dev:443", true},
		{"*.npmjs.org", "registry.npmjs.org:443", true},
		{"*.npmjs.org", "a.b.npmjs.org:443", false},
		{"*.npmjs.org", "npmjs.org:443", false},
		{"**.openai.com:443", "api.eu.openai.com:443", true},
		{"**.openai.com:443", "openai.com:443", false},
		{"**", "anything.test:22", true},
		{"api?.example.com", "api1.example.com:443", true},
		{"api[12].example.com", "api3.example.com:443", false},
		{"api[!1].example.com", "api2.example.com:443", true},
		{"203.0.113.4", "203.0.113.4:22", true},
		{"jdx.dev", "mise.jdx.dev:443", false},
		{"mise.jdx.dev", "mise-jdx.dev:443", false},
	}
	for _, c := range cases {
		if got := MatchHost(c.pattern, c.host); got != c.want {
			t.Errorf("MatchHost(%q, %q) = %v, want %v", c.pattern, c.host, got, c.want)
		}
	}
}

func TestAllowed(t *testing.T) {
	all := func(string) bool { return true }
	only := func(name string) func(string) bool { return func(s string) bool { return s == name } }
	rules := []NetworkRule{
		{Allow: true, For: all, Resources: []string{"*.npmjs.org"}},
		{Allow: true, For: only("claude-api"), Resources: []string{"mise.jdx.dev:443"}},
		{Allow: false, For: all, Resources: []string{"bad.npmjs.org"}},
		// sbx's default-deny-all: the fallback for hosts no rule decides.
		{Allow: false, For: all, Resources: []string{"**"}},
		{Allow: true, For: only("claude-open"), Resources: []string{"**"}},
	}
	for _, c := range []struct {
		sandbox, host string
		want          bool
	}{
		{"claude-web", "registry.npmjs.org:443", true},
		{"claude-api", "mise.jdx.dev:443", true},
		{"claude-web", "mise.jdx.dev:443", false},
		{"claude-web", "bad.npmjs.org:443", false},
		{"claude-web", "other.test:443", false},
		{"claude-open", "other.test:443", true},
		{"claude-open", "bad.npmjs.org:443", false},
	} {
		if got := Allowed(rules, c.sandbox, c.host); got != c.want {
			t.Errorf("Allowed(%s, %s) = %v, want %v", c.sandbox, c.host, got, c.want)
		}
	}
}
