package sbx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Shape of sbx ls --json from sbx 0.53.0, trimmed, with names changed.
const lsJSON = `[
  {"name": "scratch", "id": "6d904176", "agent": "claude", "status": "stopped", "mounts": ["/home/me:/home/me"]},
  {"name": "claude-repo", "agent": "claude", "status": "running"}
]`

// Shape of sbx secret ls --json from sbx 0.53.0, trimmed, with names changed.
const secretsJSON = `{
  "secrets": [
    {"scope": "claude-docs", "type": "service", "name": "github", "secret": "(stored)"},
    {"scope": "claude-repo-initech", "type": "service", "name": "initech", "secret": "(stored)"},
    {"scope": "global", "type": "service", "name": "work", "secret": "(stored)"}
  ],
  "custom_secrets": [],
  "shadowed_services": [],
  "env_only_count": 0
}`

func TestParseList(t *testing.T) {
	got, err := ParseList([]byte(lsJSON))
	if err != nil || len(got) != 2 || got[1] != (Sandbox{Name: "claude-repo", Agent: "claude", Status: "running"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParseList([]byte("NAME  AGENT\nfoo  claude\n")); err == nil {
		t.Error("want an error for table output")
	}
}

func TestParseSecrets(t *testing.T) {
	got, err := ParseSecrets([]byte(secretsJSON))
	if err != nil || len(got) != 3 || got[1] != (Secret{Scope: "claude-repo-initech", Type: "service", Name: "initech"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if !HasSecret(got, "work", GlobalScope) || HasSecret(got, "initech", GlobalScope) || !HasSecret(got, "initech", GlobalScope, "claude-repo-initech") {
		t.Error("HasSecret: a secret stored for one sandbox is not global")
	}
	if _, err := ParseSecrets([]byte(`{"items": []}`)); err == nil {
		t.Error("want an error when the secrets field is gone")
	}
	if got, err := ParseSecrets([]byte(`{"secrets": []}`)); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
}

func TestParseAllowedSources(t *testing.T) {
	for _, out := range []string{`["docker.io/","github.com/initech/"]`, "kit.allowedSources = [\"docker.io/\", \"github.com/initech/\"]\n"} {
		got, err := ParseAllowedSources(out)
		if err != nil || strings.Join(got, ",") != "docker.io/,github.com/initech/" {
			t.Errorf("%q: %v %v", out, got, err)
		}
	}
	if _, err := ParseAllowedSources("not set"); err == nil {
		t.Error("want error without a list")
	}
}

func TestParseVersion(t *testing.T) {
	for out, want := range map[string]string{
		"sbx version v0.53.0 2c62838074738845f8f1096ff5f8920df61152fb\n": "0.53.0",
		"sbx version v0.9.2 (abc123)\n":                                  "0.9.2",
		"0.10.0\n":                                                       "0.10.0",
		"Client: 1.2.3-beta.1":                                           "1.2.3",
		"dev build":                                                      "",
	} {
		if got := ParseVersion(out); got != want {
			t.Errorf("%q: got %q want %q", out, got, want)
		}
	}
}

// fakeSbx puts a shell script in place of sbx for the rest of the test.
func fakeSbx(t *testing.T, script string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sbx")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := Bin
	Bin = p
	t.Cleanup(func() { Bin = old })
}

func TestErrorsCarrySbxOutput(t *testing.T) {
	fakeSbx(t, "echo 'daemon not running' >&2; exit 1\n")
	_, err := GlobalSecretNames()
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(err.Error(), "daemon not running") || !strings.Contains(err.Error(), "secret ls --json") {
		t.Fatalf("err = %v", err)
	}
}

func TestRemoveEnvNotFound(t *testing.T) {
	for _, script := range []string{
		// sbx 0.53.0 exits 0.
		"echo \"error: sandbox 'rk-contract-1' not found\" >&2; echo '  try: sbx ls' >&2; exit 0\n",
		"echo 'Error: sandbox \"x\" not found' >&2; exit 1\n",
	} {
		fakeSbx(t, script)
		if err := RemoveEnv(t.TempDir(), false); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v", script, err)
		}
	}
	fakeSbx(t, "echo removed; exit 0\n")
	if err := RemoveEnv(t.TempDir(), false); err != nil {
		t.Errorf("removed: err = %v", err)
	}
}

func TestGlobalSecretNames(t *testing.T) {
	fakeSbx(t, "cat <<'EOF'\n"+secretsJSON+"\nEOF\n")
	got, err := GlobalSecretNames()
	if err != nil || len(got) != 1 || !got["work"] {
		t.Fatalf("%v %v", got, err)
	}
}

func TestRemoveSecretSkipsConfirmation(t *testing.T) {
	fakeSbx(t, "[ \"$*\" = 'secret rm work -f' ] || { echo \"got: $*\"; exit 1; }\n")
	if err := RemoveSecret("work"); err != nil {
		t.Fatal(err)
	}
}

func TestVersionFallsBackToSubcommand(t *testing.T) {
	fakeSbx(t, "[ \"$1\" = version ] && echo 'sbx 1.4.0' && exit 0; exit 2\n")
	if v, err := Version(); err != nil || v != "1.4.0" {
		t.Fatalf("%q %v", v, err)
	}
}

func TestTestedRange(t *testing.T) {
	for v, want := range map[string]bool{
		"0.52.9": false, MinTested: true, "0.54.1": true, "0.55.0": true, "0.56.1": true, MaxTested: true,
		"0.57.1": false, "0.100.0": false, "1.0.0": false,
	} {
		if got := Tested(v); got != want {
			t.Errorf("Tested(%s) = %v, want %v", v, got, want)
		}
	}
	if Compare("0.10.0", "0.9.0") != 1 || Compare("1.2", "1.2.0") != 0 {
		t.Error("Compare must be numeric")
	}
}
