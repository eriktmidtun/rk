package core

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

type RemoteKit struct {
	Name   string `yaml:"name"`
	Source string `yaml:"source"`
	// Agent is the agent a remote identity is for. rk can't read a remote kit, so it is set here;
	// entries without it are from before rk knew agents, when every identity was for claude.
	Agent string `yaml:"agent,omitempty"`
}

func (k RemoteKit) AgentName() string {
	if k.Agent == "" {
		return DefaultAgent
	}
	return k.Agent
}

// SecretSource is one entry of sbx's secrets block in sbxenv.yaml. In rk.yaml only Ref or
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

// repoOf is the source without its parameters, a trailing slash and .git.
func repoOf(src string) string {
	return strings.TrimSuffix(strings.TrimSuffix(stripQuery(src), "/"), ".git")
}

// NormalizeSource drops the ref parameter, a trailing slash and .git, so a pinned and an unpinned
// reference to the same kit compare equal. The dir parameter stays: it picks another kit.
func NormalizeSource(src string) string {
	if _, dir := SourceParams(src); dir != "" {
		return repoOf(src) + "#dir=" + dir
	}
	return repoOf(src)
}

// SameSource reports whether a and b are the same kit, whatever the scheme, ssh user or ref.
func SameSource(a, b string) bool {
	_, dirA := SourceParams(a)
	_, dirB := SourceParams(b)
	return allowKey(a) == allowKey(b) && dirA == dirB
}

// SourceParams is the ref and dir of a git source: after #, as sbx reads them, or after ? as
// rk once suggested.
func SourceParams(src string) (ref, dir string) {
	i := strings.IndexAny(src, "?#")
	if i < 0 {
		return "", ""
	}
	for _, kv := range strings.FieldsFunc(src[i+1:], func(r rune) bool { return r == '&' || r == '#' || r == '?' }) {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "ref":
			ref = v
		case "dir":
			dir = strings.Trim(v, "/")
		}
	}
	return ref, dir
}

// KitHandle is the name sbx gives a kit from src: its dir's last folder, or else the repository's
// (or image's) name.
func KitHandle(src string) string {
	if _, dir := SourceParams(src); dir != "" {
		return path.Base(dir)
	}
	return path.Base(repoOf(src))
}

// LegacyQueryParams reports a git source with ?ref= or ?dir=; sbx reads them after #.
func LegacyQueryParams(src string) bool {
	i := strings.IndexAny(src, "?#")
	return IsGitSource(src) && i >= 0 && src[i] == '?'
}

var scpSourceRe = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([A-Za-z0-9.-]+):(.+)$`)

// ParseSource turns a clone URL, as GitHub's Clone button gives it, into the source sbx expects,
// and adds ref and dir: git@github.com:org/repo.git becomes git+ssh://git@github.com/org/repo.git,
// https://github.com/org/repo.git becomes git+https://github.com/org/repo.git. Parameters after
// ? move after #. Registry references are kept as they are.
func ParseSource(input, ref, dir string) (string, error) {
	s := strings.TrimSpace(input)
	base, params := s, ""
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		base, params = s[:i], s[i+1:]
	}
	switch {
	case strings.HasPrefix(base, "git+ssh://"), strings.HasPrefix(base, "git+https://"):
	case strings.HasPrefix(base, "ssh://"), strings.HasPrefix(base, "https://"):
		base = "git+" + base
	case !strings.Contains(base, "://") && scpSourceRe.MatchString(base):
		m := scpSourceRe.FindStringSubmatch(base)
		base = "git+ssh://" + m[1] + "@" + m[2] + "/" + strings.TrimPrefix(m[3], "/")
	}
	if !IsGitSource(base) {
		if params != "" || ref != "" || dir != "" {
			return "", fmt.Errorf("%s: ref and dir only apply to git sources", input)
		}
		return s, ValidRemoteSource(s)
	}
	base = WithSSHUser(base)

	srcRef, srcDir := SourceParams("#" + params)
	for _, kv := range strings.FieldsFunc(params, func(r rune) bool { return r == '&' || r == '#' || r == '?' }) {
		if k, _, _ := strings.Cut(kv, "="); k != "ref" && k != "dir" {
			return "", fmt.Errorf("%s: unknown parameter %q; sbx knows ref and dir", input, k)
		}
	}
	dir = strings.Trim(dir, "/")
	if ref != "" && srcRef != "" && ref != srcRef {
		return "", fmt.Errorf("%s already pins ref %s, not %s", input, srcRef, ref)
	}
	if dir != "" && srcDir != "" && dir != srcDir {
		return "", fmt.Errorf("%s already has dir %s, not %s", input, srcDir, dir)
	}
	ref, dir = cmp.Or(ref, srcRef), cmp.Or(dir, srcDir)
	if slices.Contains(strings.Split(dir, "/"), "..") {
		return "", fmt.Errorf("dir %s leaves the repository", dir)
	}
	var p []string
	if ref != "" {
		p = append(p, "ref="+ref)
	}
	if dir != "" {
		p = append(p, "dir="+dir)
	}
	out := base
	if len(p) > 0 {
		out += "#" + strings.Join(p, "&")
	}
	return out, ValidRemoteSource(out)
}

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
	s := repoOf(src)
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
	_, err := runGit(ctx, "", timeout, "ls-remote", "--quiet", url, "HEAD")
	return err
}

// runGit runs git without prompts: SSH in batch mode, no terminal prompt for HTTPS. An error
// carries git's first line of output.
func runGit(ctx context.Context, dir string, timeout time.Duration, args ...string) (string, error) {
	return runGitEnv(ctx, dir, timeout, nil, args...)
}

func runGitEnv(ctx context.Context, dir string, timeout time.Duration, env []string, args ...string) (string, error) {
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), env...)
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=%d", int(timeout.Seconds())))
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		for _, l := range strings.Split(stderr.String()+stdout.String(), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				return "", errors.New(l)
			}
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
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
