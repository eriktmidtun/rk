package core

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const reachTestTimeout = 5 * time.Second

const remoteSrc = "git+ssh://github.com/initech/sbx-kit-initech.git"

func TestValidRemoteSource(t *testing.T) {
	for _, ok := range []string{
		remoteSrc,
		"git+https://github.com/initech/sbx-kit-initech",
		"git+ssh://git@github.com/initech/sbx-kit-initech.git#ref=v2&dir=kits/initech",
		"docker.io/sbx/playwright:1.61.1",
		"ghcr.io/acme/kit@sha256:" + strings.Repeat("a", 64),
		"acme/kit",
	} {
		if err := ValidRemoteSource(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"https://github.com/initech/sbx-kit-initech",
		"git+ssh://github.com",
		"../kits/x",
		"/abs/kit",
		"initech",
	} {
		if err := ValidRemoteSource(bad); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestSameSourceIgnoresRefAndSuffixes(t *testing.T) {
	for _, s := range []string{
		"git+ssh://github.com/initech/sbx-kit-initech",
		"git+ssh://github.com/initech/sbx-kit-initech/",
		"git+ssh://github.com/initech/sbx-kit-initech.git#ref=main",
		"git+ssh://github.com/initech/sbx-kit-initech.git?ref=main", // as rk once suggested
	} {
		if !SameSource(remoteSrc, s) {
			t.Errorf("%s should match %s", s, remoteSrc)
		}
	}
	if SameSource(remoteSrc, "git+ssh://github.com/initech/other.git") {
		t.Error("different repos must not match")
	}
	if SameSource(remoteSrc+"#dir=a", remoteSrc+"#dir=b") || SameSource(remoteSrc, remoteSrc+"#dir=a") {
		t.Error("another dir is another kit")
	}
	if !SameSource(remoteSrc+"#ref=v1&dir=a", "git+https://github.com/initech/sbx-kit-initech#dir=a/") {
		t.Error("the same dir, with another ref and scheme, is the same kit")
	}
}

func TestParseSource(t *testing.T) {
	for _, c := range []struct{ in, ref, dir, want string }{
		{"git@github.com:initech/sbx-kits.git", "", "", "git+ssh://git@github.com/initech/sbx-kits.git"},
		{"  git@github.com:initech/sbx-kits  ", "", "", "git+ssh://git@github.com/initech/sbx-kits"},
		{"deploy@git.example.com:team/kits.git", "", "", "git+ssh://deploy@git.example.com/team/kits.git"},
		{"https://github.com/initech/sbx-kits.git", "", "", "git+https://github.com/initech/sbx-kits.git"},
		{"ssh://git@git.example.com:2222/team/kits.git", "", "", "git+ssh://git@git.example.com:2222/team/kits.git"},
		{"git+ssh://github.com/initech/sbx-kits.git", "", "", "git+ssh://git@github.com/initech/sbx-kits.git"},
		{"git@github.com:initech/sbx-kits.git", "v1", "/identities/initech/", "git+ssh://git@github.com/initech/sbx-kits.git#ref=v1&dir=identities/initech"},
		{"git+https://github.com/initech/sbx-kits.git?ref=v1", "", "kits/x", "git+https://github.com/initech/sbx-kits.git#ref=v1&dir=kits/x"},
		{"git+https://github.com/initech/sbx-kits.git#dir=kits/x&ref=v1", "v1", "", "git+https://github.com/initech/sbx-kits.git#ref=v1&dir=kits/x"},
		{"docker.io/sbx/playwright:1.61.1", "", "", "docker.io/sbx/playwright:1.61.1"},
		{"localhost:5000/acme/kit", "", "", "localhost:5000/acme/kit"},
	} {
		got, err := ParseSource(c.in, c.ref, c.dir)
		if err != nil || got != c.want {
			t.Errorf("ParseSource(%q, %q, %q) = %q, %v; want %q", c.in, c.ref, c.dir, got, err, c.want)
		}
	}
	for _, c := range []struct{ in, ref, dir string }{
		{"git@github.com:initech/sbx-kits.git#ref=v1", "v2", ""},
		{"git@github.com:initech/sbx-kits.git#dir=a", "", "b"},
		{"git@github.com:initech/sbx-kits.git", "", "../outside"},
		{"git@github.com:initech/sbx-kits.git#branch=main", "", ""},
		{"docker.io/sbx/playwright:1.61.1", "", "kits/x"},
		{"https://github.com", "", ""},
		{"not a source", "", ""},
	} {
		if got, err := ParseSource(c.in, c.ref, c.dir); err == nil {
			t.Errorf("ParseSource(%q, %q, %q) = %q; want an error", c.in, c.ref, c.dir, got)
		}
	}
}

func TestKitHandle(t *testing.T) {
	for src, want := range map[string]string{
		remoteSrc:                         "sbx-kit-initech",
		remoteSrc + "#ref=v1&dir=kits/x/": "x",
		"docker.io/sbx/playwright:1.61.1": "playwright:1.61.1",
		"/home/me/kits/claude-home":       "claude-home",
	} {
		if got := KitHandle(src); got != want {
			t.Errorf("KitHandle(%s) = %s, want %s", src, got, want)
		}
	}
	if !LegacyQueryParams(remoteSrc+"?ref=v1") || LegacyQueryParams(remoteSrc+"#ref=v1") || LegacyQueryParams("docker.io/a/b") {
		t.Error("LegacyQueryParams")
	}
}

func TestAllowlist(t *testing.T) {
	allowed := []string{"docker.io/", "github.com/initech/"}
	if by := AllowedBy(allowed, remoteSrc); by != "github.com/initech/" {
		t.Errorf("initech allowed by %q", by)
	}
	if by := AllowedBy(allowed, "git+ssh://git@github.com/initech/x.git#ref=v1&dir=kits/x"); by != "github.com/initech/" {
		t.Errorf("user and ref should not matter, got %q", by)
	}
	if by := AllowedBy(allowed, "acme/kit"); by != "docker.io/" {
		t.Errorf("bare registry refs are on Docker Hub, got %q", by)
	}
	if by := AllowedBy(allowed, "git+https://github.com/acme/kit"); by != "" {
		t.Errorf("acme should not be allowed, got %q", by)
	}
	if e := AllowEntry(remoteSrc, false); e != "github.com/initech/sbx-kit-initech" {
		t.Errorf("repo entry %q", e)
	}
	if e := AllowEntry(remoteSrc, true); e != "github.com/initech/" {
		t.Errorf("org entry %q", e)
	}
}

func TestLsRemoteURL(t *testing.T) {
	for src, want := range map[string]string{
		remoteSrc: "ssh://github.com/initech/sbx-kit-initech.git",
		"git+ssh://git@github.com/initech/sbx-kit-initech.git": "ssh://git@github.com/initech/sbx-kit-initech.git",
		"git+ssh://deploy@git.example.com/x/y.git?ref=v1":      "ssh://deploy@git.example.com/x/y.git",
		"git+https://github.com/initech/sbx-kit-initech":       "https://github.com/initech/sbx-kit-initech",
		"docker.io/sbx/playwright:1.61.1":                      "",
	} {
		if got := LsRemoteURL(src); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

func TestSSHUser(t *testing.T) {
	if !MissingSSHUser(remoteSrc) || MissingSSHUser("git+ssh://git@github.com/x/y") || MissingSSHUser("git+https://github.com/x/y") {
		t.Error("MissingSSHUser")
	}
	if got := WithSSHUser(remoteSrc + "?ref=v2"); got != "git+ssh://git@github.com/initech/sbx-kit-initech.git?ref=v2" {
		t.Errorf("WithSSHUser: %s", got)
	}
	if !SameSource(remoteSrc, WithSSHUser(remoteSrc)) {
		t.Error("adding the ssh user must not change which identity a source is")
	}
}

func TestCheckReachableLocalRepo(t *testing.T) {
	if err := CheckReachable("git+https://127.0.0.1:1/nothing", reachTestTimeout); err == nil {
		t.Error("want an error for an unreachable source")
	}
}

func TestRegistryRemotesRoundTrip(t *testing.T) {
	home := t.TempDir()
	writeFile(t, LegacyConfigPath(home), `default: acme
remoteKits:
  - name: playwright
    source: docker.io/sbx/playwright:1.61.1
remoteIdentities:
  - name: initech
    source: `+remoteSrc+`
identitySecrets:
  initech:
    ref: op://Vault/Initech/credential
    refresh: 55m
tenants:
  - name: acme
    workspaces: ~/projects
    definitions: ~/sbx-projects
`)
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if reg.RemoteIdentityFor(remoteSrc+"?ref=v2") == nil || reg.RemoteKit("playwright") == nil {
		t.Fatalf("remotes not loaded: %+v", reg)
	}
	if err := reg.Save(home); err != nil {
		t.Fatal(err)
	}
	again, err := LoadRegistry(home)
	if err != nil || again.IdentitySecrets["initech"].Refresh != "55m" {
		t.Fatalf("round trip: %+v %v", again, err)
	}
	again.RemoveRemote(true, "initech")
	if again.RemoteIdentity("initech") != nil || len(again.IdentitySecrets) != 0 {
		t.Errorf("RemoveRemote should drop the identity and its default: %+v", again)
	}
}

func TestRegistryRejectsBadRemotes(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate": "remoteKits:\n  - {name: x, source: acme/x}\nremoteIdentities:\n  - {name: x, source: acme/y}\n",
		"bad name":  "remoteKits:\n  - {name: X_y, source: acme/x}\n",
		"no source": "remoteIdentities:\n  - {name: x}\n",
		"value":     "identitySecrets:\n  x: {value: hunter2}\n",
		"both":      "identitySecrets:\n  x: {ref: op://a/b/c, command: echo}\n",
		"refresh":   "identitySecrets:\n  x: {ref: op://a/b/c, refresh: soon}\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			writeFile(t, LegacyConfigPath(home), body+"tenants: []\n")
			if _, err := LoadRegistry(home); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestRemoteIdentityInDefinitions(t *testing.T) {
	home, reg := identityHome(t)
	reg.RemoteIdentities = []RemoteKit{{Name: "remote-acme", Source: remoteSrc}}
	reg.Tenants[0].Identities = append(reg.Tenants[0].Identities, "remote-acme")
	writeFile(t, filepath.Join(home, "sbx-projects/r/sbxenv.yaml"), "schemaVersion: \"1\"\nname: r\nagent: claude\nkits:\n  - "+remoteSrc+"?ref=v2\nsecrets:\n  remote-acme:\n    ref: op://Work/acme/credential\n")
	writeFile(t, filepath.Join(home, "sbx-projects/both/sbxenv.yaml"), "schemaVersion: \"1\"\nname: both\nagent: claude\nkits:\n  - "+remoteSrc+"\n  - ../../ids/initech\n")
	writeFile(t, filepath.Join(home, "sbx-projects/hand/sbxenv.yaml"), "schemaVersion: \"1\"\nname: hand\nagent: claude\nkits:\n  - git+ssh://github.com/someone/unregistered.git\n")
	defs, problems := Scan(reg, home)
	r := Find(defs, "r")
	if r == nil || r.Identity != "remote-acme" || r.Secrets["remote-acme"].Ref != "op://Work/acme/credential" {
		t.Fatalf("r: %+v problems=%v", r, problems)
	}
	if h := Find(defs, "hand"); h == nil || h.Identity != "" {
		t.Errorf("unregistered git kits are not identities: %+v", h)
	}
	if Find(defs, "both") != nil || !strings.Contains(joinErrs(problems), "more than one Claude account") {
		t.Errorf("two accounts must be refused: %v", problems)
	}
}

func TestListIdentitiesAndSelectable(t *testing.T) {
	home, reg := identityHome(t)
	reg.RemoteIdentities = []RemoteKit{{Name: "remote-acme", Source: remoteSrc}}
	all := ListIdentities(reg, home)
	if names(all) != "acme-sub,initech,personal,remote-acme" {
		t.Fatalf("all: %s", names(all))
	}
	if id := FindIdentity(all, "remote-acme"); id == nil || !id.Remote() || id.Kit() != remoteSrc {
		t.Errorf("remote identity: %+v", id)
	}
	root := Root{Tenant: "x"}
	got := SelectableIdentities(root, all, map[string]bool{"personal": true}, map[string]SecretSource{"remote-acme": {Ref: "op://a/b/c"}})
	if names(got) != "personal,remote-acme" {
		t.Errorf("selectable: %s", names(got))
	}
}

func TestNameClashes(t *testing.T) {
	home, reg := identityHome(t)
	writeFile(t, filepath.Join(home, ".sbx/kits/claude-home/claude-home.yaml"), "kind: mixin\n")
	reg.RemoteIdentities = []RemoteKit{{Name: "initech", Source: remoteSrc}}
	reg.RemoteKits = []RemoteKit{{Name: "claude-home", Source: "acme/claude-home"}, {Name: "fine", Source: "acme/fine"}}
	if got := strings.Join(NameClashes(reg, home), ","); got != "claude-home,initech" {
		t.Errorf("clashes: %s", got)
	}
}

func TestRenderRemoteKitsAndSecrets(t *testing.T) {
	home := t.TempDir()
	s := Spec{Name: "x", Agent: "claude", Dir: filepath.Join(home, "sbx/x"),
		Kits:    []string{filepath.Join(home, ".sbx/kits/claude-home"), remoteSrc},
		Secrets: map[string]SecretSource{"initech": {Ref: "op://Vault/Initech/credential"}}}
	data, err := Render(s, home)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{"- ../../.sbx/kits/claude-home", "- " + remoteSrc, "secrets:\n    initech:\n        ref: op://Vault/Initech/credential"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "refresh") || strings.Contains(out, "value") {
		t.Errorf("empty fields must be omitted:\n%s", out)
	}
}

func TestAvailableKitsWithRemote(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".sbx/kits/claude-home/claude-home.yaml"), "kind: mixin\n")
	reg := &Registry{RemoteKits: []RemoteKit{{Name: "aaa", Source: "acme/aaa"}}}
	kits := AvailableKitsWithRemote(reg, Root{Tenant: "t", Definitions: "~/sbx"}, home)
	if len(kits) != 2 || !kits[0].Remote || kits[0].Label() != "aaa (remote)" || kits[0].Path != "acme/aaa" {
		t.Fatalf("%+v", kits)
	}
	if d := DefaultKits(reg.DefaultKitNames(KindWeb), kits); len(d) != 1 {
		t.Errorf("remote kits are never preselected: %v", d)
	}
}

func joinErrs(errs []error) string {
	var s []string
	for _, e := range errs {
		s = append(s, e.Error())
	}
	return strings.Join(s, "\n")
}
