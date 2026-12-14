package core

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// NetworkKit is the kit in a tenant's definitions folder that holds the hosts rk network allowed
// for the whole tenant.
const NetworkKit = "network"

func NetworkKitDir(root Root, home string) string {
	return filepath.Join(root.DefinitionsDir(home), "kits", NetworkKit)
}

// NetworkRequest is a request the sbx proxy blocked.
type NetworkRequest struct {
	Sandbox  string
	Host     string // host:port, as sbx logs it
	Count    int
	LastSeen time.Time
}

// BlockedHost is one host, with every sandbox that tried to reach it.
type BlockedHost struct {
	Host      string
	Sandboxes []string
	Count     int
	LastSeen  time.Time
}

// sbxInternal is a lookup sbx makes itself, such as the DNS service records for its gateway.
func sbxInternal(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	return strings.HasPrefix(name, "_") || strings.HasSuffix(name, ".docker.internal")
}

// GroupBlocked groups the blocked requests of the given sandboxes by host, newest first. It
// leaves out sbx's own lookups, and requests that allowed says are allowed by now: sbx's log
// keeps a request after a rule allows it.
func GroupBlocked(reqs []NetworkRequest, sandboxes []string, allowed func(sandbox, host string) bool) []BlockedHost {
	byHost := map[string]*BlockedHost{}
	for _, r := range reqs {
		if !slices.Contains(sandboxes, r.Sandbox) || sbxInternal(r.Host) || allowed(r.Sandbox, r.Host) {
			continue
		}
		b := byHost[r.Host]
		if b == nil {
			b = &BlockedHost{Host: r.Host}
			byHost[r.Host] = b
		}
		if !slices.Contains(b.Sandboxes, r.Sandbox) {
			b.Sandboxes = append(b.Sandboxes, r.Sandbox)
		}
		b.Count += r.Count
		if r.LastSeen.After(b.LastSeen) {
			b.LastSeen = r.LastSeen
		}
	}
	out := make([]BlockedHost, 0, len(byHost))
	for _, b := range byHost {
		sort.Strings(b.Sandboxes)
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].Host < out[j].Host
	})
	return out
}

type networkKitFile struct {
	Capabilities []struct {
		Type   string `yaml:"type"`
		Config struct {
			Runtime struct {
				Allow []string `yaml:"allow"`
			} `yaml:"runtime"`
		} `yaml:"config"`
	} `yaml:"capabilities"`
}

// ReadNetworkKit is the hosts the network kit in dir allows; none when it doesn't exist.
func ReadNetworkKit(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, NetworkKit+".yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f networkKitFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	var hosts []string
	for _, c := range f.Capabilities {
		if strings.HasPrefix(c.Type, "com.docker.sandbox/network-policy@") {
			hosts = append(hosts, c.Config.Runtime.Allow...)
		}
	}
	return hosts, nil
}

const networkKitTemplate = `# syntax=docker/sandbox-kit:3
# Written by rk network: the hosts every %[1]s sandbox may reach, on top of sbx's defaults.
# Add hosts with rk network, or edit the list and run rk recreate.
schemaVersion: "3"
displayName: Network for %[1]s
description: Hosts that rk network allowed for every sandbox of the %[1]s tenant.
kind: mixin
version: "1.0.0"

capabilities:
  - type: com.docker.sandbox/network-policy@1
    config:
      runtime:
        allow:
%[2]s`

// WriteNetworkKit writes the tenant's network kit with hosts, sorted and without duplicates.
func WriteNetworkKit(dir, tenant string, hosts []string) error {
	hosts = slices.Compact(slices.Sorted(slices.Values(hosts)))
	var list bytes.Buffer
	for _, h := range hosts {
		fmt.Fprintf(&list, "          - %q\n", h)
	}
	if len(hosts) == 0 {
		list.WriteString("          []\n")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, NetworkKit+".yaml"), fmt.Appendf(nil, networkKitTemplate, tenant, list.String()), 0o644)
}

// UsesKit reports whether d lists the local kit in dir.
func (d Definition) UsesKit(dir string) bool {
	return slices.ContainsFunc(d.Kits, func(k string) bool { return sameKit(k, dir) })
}

// NetworkRule is an sbx network rule as far as rk network needs it.
type NetworkRule struct {
	Allow     bool
	For       func(sandbox string) bool
	Resources []string
}

// Allowed reports whether the rules let sandbox reach host now: an allow rule matches, and no
// deny rule names it, since deny wins in sbx. A deny that only matches through "**" is sbx's
// fallback for hosts no rule decides (default-deny-all), which an allow overrides.
func Allowed(rules []NetworkRule, sandbox, host string) bool {
	allowed := false
	for _, r := range rules {
		if !r.For(sandbox) {
			continue
		}
		matches := slices.ContainsFunc(r.Resources, func(p string) bool { return p != "**" && MatchHost(p, host) })
		if r.Allow && slices.Contains(r.Resources, "**") {
			matches = true
		}
		if !matches {
			continue
		}
		if !r.Allow {
			return false
		}
		allowed = true
	}
	return allowed
}

// MatchHost reports whether an sbx network pattern matches host:port as the log shows it. It
// knows sbx's forms: example.com, *.example.com (one label), **.example.com (one or more),
// ** (everything), ? and [...] globs, and an optional :port; a pattern without a port
// matches every port. An IP or CIDR pattern only matches the same address.
func MatchHost(pattern, host string) bool {
	if pattern == "**" {
		return true
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name, port = host, ""
	}
	pname, pport, err := net.SplitHostPort(pattern)
	if err != nil {
		pname, pport = pattern, ""
	}
	if pport != "" && pport != port {
		return false
	}
	re, err := hostPattern(strings.ToLower(pname))
	return err == nil && re.MatchString(strings.ToLower(name))
}

func hostPattern(p string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case strings.HasPrefix(p[i:], "**."):
			b.WriteString(`(?:[^.]+\.)+`)
			i += 2
		case c == '*':
			b.WriteString(`[^.]*`)
		case c == '?':
			b.WriteString(`[^.]`)
		case c == '[':
			end := strings.IndexByte(p[i:], ']')
			if end < 0 {
				return nil, fmt.Errorf("unclosed [ in %s", p)
			}
			class := p[i+1 : i+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[" + class + "]")
			i += end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}
