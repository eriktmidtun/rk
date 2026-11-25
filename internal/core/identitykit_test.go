package core

import (
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestValidateIdentityName(t *testing.T) {
	for name, ok := range map[string]bool{"work": true, "acme-max": true, "a1": true, "Work": false, "-x": false, "x-": false, "a b": false, "": false} {
		if (ValidateIdentityName(name) == nil) != ok {
			t.Errorf("%q", name)
		}
	}
}

func TestCheckToken(t *testing.T) {
	good := "sk-ant-oat01-" + strings.Repeat("a", 90)
	cases := map[string]bool{
		good:                        true,
		"":                          false,
		"sk-ant-api03-" + good[13:]: false,
		"sk-ant-oat01-short":        false,
		"hello" + good:              false,
	}
	for tok, ok := range cases {
		if (CheckToken(tok) == nil) != ok {
			t.Errorf("%.20q: %v", tok, CheckToken(tok))
		}
	}
	if NormalizeToken(" sk-ant-oat01-abc\n\tdef \r\n") != "sk-ant-oat01-abcdef" {
		t.Error("NormalizeToken")
	}
}

func TestExtractToken(t *testing.T) {
	tok := "sk-ant-oat01-" + strings.Repeat("Ab_9-", 18)
	out := "Opening browser...\r\n\x1b[1mYour token:\x1b[0m\r\n" + tok[:30] + "\x1b[0m" + tok[30:] + "\r\nStore it safely.\r\n"
	if got := ExtractToken(out); got != tok {
		t.Errorf("got %q", got)
	}
	if ExtractToken("no token here") != "" {
		t.Error("want empty")
	}
}

func TestWriteIdentityKit(t *testing.T) {
	dir := t.TempDir()
	path, err := WriteIdentityKit(dir, "acme-max", false)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "acme-max", "acme-max.yaml") {
		t.Errorf("path %s", path)
	}
	if _, err := WriteIdentityKit(dir, "acme-max", false); err == nil {
		t.Error("want error without force")
	}
	if _, err := WriteIdentityKit(dir, "acme-max", true); err != nil {
		t.Error(err)
	}

	data, _ := RenderIdentityKit("acme-max")
	var kit struct {
		SchemaVersion string `yaml:"schemaVersion"`
		Kind          string `yaml:"kind"`
		Requires      []string
		Capabilities  []struct {
			Type   string
			Config map[string]any
		}
	}
	if err := yaml.Unmarshal(data, &kit); err != nil {
		t.Fatalf("rendered kit is not valid yaml: %v", err)
	}
	if kit.SchemaVersion != "3" || kit.Kind != "mixin" || len(kit.Requires) != 1 {
		t.Errorf("%+v", kit)
	}
	var service string
	for _, c := range kit.Capabilities {
		if strings.HasSuffix(c.Type, "credential@1") {
			service, _ = c.Config["service"].(string)
		}
	}
	if service != "acme-max" {
		t.Errorf("credential service %q", service)
	}
	if !strings.Contains(string(data), "CLAUDE_IDENTITY_KIT=acme-max") || strings.Contains(string(data), "{{") {
		t.Errorf("template not filled:\n%s", data)
	}
	if IdentityDomain(filepath.Join(dir, "acme-max")) != "api.anthropic.com" {
		t.Errorf("domain %q", IdentityDomain(filepath.Join(dir, "acme-max")))
	}
}
