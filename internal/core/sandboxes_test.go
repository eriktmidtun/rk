package core

import "testing"

func TestParseSandboxNames(t *testing.T) {
	out := "SANDBOX          AGENT   STATUS    WORKSPACE\nclaude-projects  claude  running   /home/x/projects\n\nclaude-web       claude  stopped   -\n"
	got := ParseSandboxNames(out)
	if len(got) != 2 || !got["claude-projects"] || !got["claude-web"] || got["SANDBOX"] {
		t.Errorf("got %v", got)
	}
	if len(ParseSandboxNames("")) != 0 {
		t.Error("empty output")
	}
	if !ParseSandboxNames("claude-projects claude running")["claude-projects"] {
		t.Error("headerless output")
	}
}
