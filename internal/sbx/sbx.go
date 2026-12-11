// Package sbx is the only place rk runs the sbx CLI and reads its output. When sbx changes, the
// fixtures in sbx_test.go and the contract test (RK_SBX_CONTRACT=1) show what broke.
package sbx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
)

// Bin is the sbx executable. Tests point it at a fake.
var Bin = "sbx"

var ErrNotFound = errors.New("not found in sbx")

// Error is a failed sbx call, with what sbx printed.
type Error struct {
	Args   []string
	Output string
	Err    error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Output)
	if msg == "" {
		msg = e.Err.Error()
	}
	return "sbx " + strings.Join(e.Args, " ") + ": " + msg
}

func (e *Error) Unwrap() error { return e.Err }

func output(args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(Bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, &Error{Args: args, Output: stderr.String() + stdout.String(), Err: err}
	}
	return stdout.Bytes(), nil
}

func combined(stdin io.Reader, args ...string) error {
	cmd := exec.Command(Bin, args...)
	cmd.Stdin = stdin
	if out, err := cmd.CombinedOutput(); err != nil {
		return &Error{Args: args, Output: string(out), Err: err}
	}
	return nil
}

func attached(args ...string) error {
	cmd := exec.Command(Bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return &Error{Args: args, Err: err}
	}
	return nil
}

// Replace runs sbx in place of rk, so it owns the terminal and its exit code is rk's.
func Replace(args ...string) error {
	path, err := exec.LookPath(Bin)
	if err != nil {
		return err
	}
	return syscall.Exec(path, append([]string{Bin}, args...), os.Environ())
}

func Available() bool {
	_, err := exec.LookPath(Bin)
	return err == nil
}

type Sandbox struct {
	Name   string `json:"name"`
	Agent  string `json:"agent"`
	Status string `json:"status"`
}

func List() ([]Sandbox, error) {
	out, err := output("ls", "--json")
	if err != nil {
		return nil, err
	}
	return ParseList(out)
}

func ParseList(out []byte) ([]Sandbox, error) {
	var list []Sandbox
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("sbx ls --json: %w", err)
	}
	return list, nil
}

// SandboxNames lists the sandboxes that exist in sbx, running or not.
func SandboxNames() (map[string]bool, error) {
	list, err := List()
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, s := range list {
		if s.Name != "" {
			names[s.Name] = true
		}
	}
	return names, nil
}

// GlobalScope is the scope of a secret every sandbox gets: sbx secret set NAME.
const GlobalScope = "global"

// Secret is one stored secret. Name is the credential service; Scope is GlobalScope or a sandbox name.
type Secret struct {
	Scope string `json:"scope"`
	Type  string `json:"type"`
	Name  string `json:"name"`
}

func Secrets() ([]Secret, error) {
	out, err := output("secret", "ls", "--json")
	if err != nil {
		return nil, err
	}
	return ParseSecrets(out)
}

func ParseSecrets(out []byte) ([]Secret, error) {
	var list struct {
		Secrets *[]Secret `json:"secrets"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("sbx secret ls --json: %w", err)
	}
	if list.Secrets == nil {
		return nil, errors.New("sbx secret ls --json: no secrets field")
	}
	return *list.Secrets, nil
}

// HasSecret reports whether service has a secret in one of scopes.
func HasSecret(list []Secret, service string, scopes ...string) bool {
	for _, s := range list {
		if s.Name == service && slices.Contains(scopes, s.Scope) {
			return true
		}
	}
	return false
}

// GlobalSecretNames lists the services with a global secret. A secret stored for one sandbox
// doesn't count: other sandboxes don't get it.
func GlobalSecretNames() (map[string]bool, error) {
	list, err := Secrets()
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, s := range list {
		if s.Scope == GlobalScope && s.Name != "" {
			names[s.Name] = true
		}
	}
	return names, nil
}

func SetSecret(name, value string) error {
	return combined(strings.NewReader(value), "secret", "set", name)
}

// PromptSecret lets sbx ask for the value itself.
func PromptSecret(name string) error { return attached("secret", "set", name) }

// RemoveSecret removes the global secret. -f skips the confirmation, which would otherwise be
// cancelled without a terminal.
func RemoveSecret(name string) error { return combined(nil, "secret", "rm", name, "-f") }

func AllowedSources() ([]string, error) {
	out, err := output("settings", "get", "kit.allowedSources")
	if err != nil {
		return nil, err
	}
	return ParseAllowedSources(string(out))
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

// SetAllowedSources replaces the whole list.
func SetAllowedSources(list []string) error {
	if list == nil {
		list = []string{}
	}
	b, _ := json.Marshal(list)
	return combined(nil, "settings", "set", "kit.allowedSources", string(b))
}

func InspectKit(dir string) error { return combined(nil, "kit", "inspect", dir) }

func LoadTemplate(tar string) error { return attached("template", "load", tar) }

// RemoveTemplate ignores a template that isn't loaded.
func RemoveTemplate(ref string) { _ = combined(nil, "template", "rm", ref) }

func CreateEnv(dir string) error { return attached("env", "create", dir) }

// RemoveEnv tees sbx's output rather than capturing it, so its approval prompt stays visible. It
// returns ErrNotFound when the sandbox doesn't exist, which sbx 0.53 reports with exit status 0.
func RemoveEnv(dir string, force bool) error {
	args := []string{"env", "rm"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, dir)
	var out bytes.Buffer
	cmd := exec.Command(Bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = io.MultiWriter(os.Stdout, &out)
	cmd.Stderr = io.MultiWriter(os.Stderr, &out)
	err := cmd.Run()
	if notFoundRe.MatchString(out.String()) || (err != nil && strings.Contains(out.String(), "not found")) {
		return ErrNotFound
	}
	if err != nil {
		return &Error{Args: args, Err: err}
	}
	return nil
}

// notFoundRe is sbx env rm's message for a sandbox that doesn't exist; it has no machine-readable form.
var notFoundRe = regexp.MustCompile(`sandbox '[^']*' not found`)

// EnvArgs is the sbx env <sub> command line for a definition folder.
func EnvArgs(sub string, flags []string, dir string, rest []string) []string {
	args := append([]string{"env", sub}, flags...)
	args = append(args, dir)
	return append(args, rest...)
}

func ShellArgs(name string) []string { return []string{"exec", "-it", name, "bash", "-il"} }

// ExecOutput runs a command in a running sandbox and returns everything it printed.
func ExecOutput(name string, command ...string) ([]byte, error) {
	args := append([]string{"exec", name}, command...)
	out, err := exec.Command(Bin, args...).CombinedOutput()
	if err != nil {
		return out, &Error{Args: args[:2], Output: string(out), Err: err}
	}
	return out, nil
}
