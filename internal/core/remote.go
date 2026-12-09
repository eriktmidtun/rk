package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type RemoteKit struct {
	Name   string `yaml:"name"`
	Source string `yaml:"source"`
}

// SecretSource is one entry of sbx's secrets block in sbxenv.yaml. In ~/.rk.yaml only Ref or
// Command is allowed, because a literal value there would be readable by anyone who can read the file.
type SecretSource struct {
	Value   string `yaml:"value,omitempty"`
	Ref     string `yaml:"ref,omitempty"`
	Command string `yaml:"command,omitempty"`
	Refresh string `yaml:"refresh,omitempty"`
}

func (s SecretSource) Describe() string {
	switch {
	case s.Ref != "":
		return "ref " + s.Ref
	case s.Command != "":
		return "command"
	case s.Value != "":
		return "value"
	}
	return ""
}

func (s SecretSource) validateDefault() error {
	n := 0
	for _, v := range []string{s.Ref, s.Command} {
		if v != "" {
			n++
		}
	}
	switch {
	case s.Value != "":
		return errors.New("value is not allowed here; use ref or command, or store it with sbx secret set")
	case n != 1:
		return errors.New("set exactly one of ref or command")
	case s.Refresh != "" && s.Refresh != "on-demand":
		if _, err := time.ParseDuration(s.Refresh); err != nil {
			return fmt.Errorf("refresh %q is neither on-demand nor a duration like 55m", s.Refresh)
		}
	}
	return nil
}

var imageRefRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]+)?(/[a-z0-9._-]+)+(:[A-Za-z0-9._-]+|@sha256:[a-f0-9]{64})?$`)

func ValidRemoteSource(src string) error {
	for _, p := range []string{"git+ssh://", "git+https://"} {
		if rest, ok := strings.CutPrefix(src, p); ok {
			host, path, _ := strings.Cut(stripQuery(rest), "/")
			if host == "" || strings.Trim(path, "/") == "" {
				return fmt.Errorf("%s: want %shost/org/repo", src, p)
			}
			return nil
		}
	}
	if imageRefRe.MatchString(src) {
		return nil
	}
	if strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
		return fmt.Errorf("%s: a git source needs a git+ prefix, such as git+https:// or git+ssh://", src)
	}
	return fmt.Errorf("%s: not a git+ssh://, git+https:// or registry reference", src)
}

func IsGitSource(src string) bool {
	return strings.HasPrefix(src, "git+ssh://") || strings.HasPrefix(src, "git+https://")
}

func stripQuery(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

// NormalizeSource drops the ref parameter, a trailing slash and .git, so a pinned and an unpinned
// reference to the same repository compare equal.
func NormalizeSource(src string) string {
	s := strings.TrimSuffix(stripQuery(src), "/")
	return strings.TrimSuffix(s, ".git")
}

func SameSource(a, b string) bool { return allowKey(a) == allowKey(b) }

// MissingSSHUser reports a git+ssh:// source without a user. ssh then logs in as the local user,
// which GitHub-style hosts reject; they only accept git@.
func MissingSSHUser(src string) bool {
	rest, ok := strings.CutPrefix(src, "git+ssh://")
	if !ok {
		return false
	}
	host, _, _ := strings.Cut(rest, "/")
	return !strings.Contains(host, "@")
}

func WithSSHUser(src string) string {
	if !MissingSSHUser(src) {
		return src
	}
	return "git+ssh://git@" + strings.TrimPrefix(src, "git+ssh://")
}

// allowKey is the form sbx matches kit.allowedSources prefixes against: host and path, without scheme,
// user or ref. A registry reference without a registry host is on Docker Hub.
func allowKey(src string) string {
	s := NormalizeSource(src)
	if rest, ok := strings.CutPrefix(s, "git+ssh://"); ok {
		if at := strings.Index(rest, "@"); at >= 0 && at < strings.Index(rest+"/", "/") {
			rest = rest[at+1:]
		}
		return rest
	}
	if rest, ok := strings.CutPrefix(s, "git+https://"); ok {
		return rest
	}
	if first, _, _ := strings.Cut(s, "/"); !strings.ContainsAny(first, ".:") {
		return "docker.io/" + s
	}
	return s
}

func AllowedBy(allowed []string, src string) string {
	key := allowKey(src)
	for _, a := range allowed {
		if a != "" && strings.HasPrefix(key, a) {
			return a
		}
	}
	return ""
}

func AllowEntry(src string, org bool) string {
	key := allowKey(src)
	if !org {
		return key
	}
	parts := strings.SplitN(key, "/", 3)
	if len(parts) < 3 {
		return key
	}
	return parts[0] + "/" + parts[1] + "/"
}

// ParseAllowedSources reads the JSON list out of `sbx settings get kit.allowedSources`, whatever
// text surrounds it.
func ParseAllowedSources(out string) ([]string, error) {
	i, j := strings.Index(out, "["), strings.LastIndex(out, "]")
	if i < 0 || j < i {
		return nil, fmt.Errorf("no JSON list in %q", strings.TrimSpace(out))
	}
	var list []string
	if err := json.Unmarshal([]byte(out[i:j+1]), &list); err != nil {
		return nil, err
	}
	return list, nil
}

// LsRemoteURL is the URL sbx clones. It is not corrected, so a source sbx can't clone fails here too.
func LsRemoteURL(src string) string {
	s := stripQuery(src)
	if rest, ok := strings.CutPrefix(s, "git+ssh://"); ok {
		return "ssh://" + rest
	}
	if rest, ok := strings.CutPrefix(s, "git+https://"); ok {
		return "https://" + rest
	}
	return ""
}

// CheckReachable runs git ls-remote against a git source. SSH runs in batch mode so a passphrase
// prompt fails instead of hanging.
func CheckReachable(src string, timeout time.Duration) error {
	url := LsRemoteURL(src)
	if url == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-remote", "--quiet", url, "HEAD")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=%d", int(timeout.Seconds())))
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				return errors.New(l)
			}
		}
		return err
	}
	return nil
}

func findRemote(list []RemoteKit, name string) *RemoteKit {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

func (reg *Registry) RemoteIdentity(name string) *RemoteKit {
	return findRemote(reg.RemoteIdentities, name)
}
func (reg *Registry) RemoteKit(name string) *RemoteKit { return findRemote(reg.RemoteKits, name) }

func (reg *Registry) RemoteIdentityFor(src string) *RemoteKit {
	for i := range reg.RemoteIdentities {
		if SameSource(reg.RemoteIdentities[i].Source, src) {
			return &reg.RemoteIdentities[i]
		}
	}
	return nil
}

func (reg *Registry) AddRemote(identity bool, k RemoteKit) {
	if identity {
		reg.RemoteIdentities = append(reg.RemoteIdentities, k)
	} else {
		reg.RemoteKits = append(reg.RemoteKits, k)
	}
}

func (reg *Registry) RemoveRemote(identity bool, name string) {
	drop := func(list []RemoteKit) []RemoteKit {
		var out []RemoteKit
		for _, k := range list {
			if k.Name != name {
				out = append(out, k)
			}
		}
		return out
	}
	if identity {
		reg.RemoteIdentities = drop(reg.RemoteIdentities)
		delete(reg.IdentitySecrets, name)
	} else {
		reg.RemoteKits = drop(reg.RemoteKits)
	}
}

func (reg *Registry) SetIdentitySecret(name string, s SecretSource) {
	if reg.IdentitySecrets == nil {
		reg.IdentitySecrets = map[string]SecretSource{}
	}
	reg.IdentitySecrets[name] = s
}

func (reg *Registry) validateRemotes() error {
	seen := map[string]bool{}
	for _, list := range []struct {
		field string
		kits  []RemoteKit
	}{{"remoteKits", reg.RemoteKits}, {"remoteIdentities", reg.RemoteIdentities}} {
		for _, k := range list.kits {
			if err := ValidateIdentityName(k.Name); err != nil {
				return fmt.Errorf("%s: %w", list.field, err)
			}
			if k.Source == "" {
				return fmt.Errorf("%s: %s has no source", list.field, k.Name)
			}
			if seen[k.Name] {
				return fmt.Errorf("%s: %s is listed twice across remoteKits and remoteIdentities", list.field, k.Name)
			}
			seen[k.Name] = true
		}
	}
	for name, s := range reg.IdentitySecrets {
		if err := s.validateDefault(); err != nil {
			return fmt.Errorf("identitySecrets.%s: %w", name, err)
		}
	}
	return nil
}
