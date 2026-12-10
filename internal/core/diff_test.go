package core

import (
	"strings"
	"testing"
)

func render(lines []DiffLine) string {
	var b strings.Builder
	for _, l := range lines {
		if l.Op == DiffHunk {
			b.WriteString(l.Text + "\n")
			continue
		}
		b.WriteString(string(l.Op) + l.Text + "\n")
	}
	return b.String()
}

func TestDiffShowsChangesWithContext(t *testing.T) {
	old := "name: x\nagent: claude\nkits:\n  - a\n  - b\nworkspace: .\n"
	new := "name: x\nagent: claude\nkits:\n  - a\n  - relay-kit\nworkspace: .\n"
	want := `@@ -2,5 +2,5 @@
 agent: claude
 kits:
   - a
-  - b
+  - relay-kit
 workspace: .
`
	if got := render(Diff(old, new, 3)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDiffSplitsDistantChangesIntoHunks(t *testing.T) {
	var a, b []string
	for i := range 20 {
		line := string(rune('a' + i))
		a = append(a, line)
		b = append(b, line)
	}
	b[1], b[18] = "B", "S"
	got := render(Diff(strings.Join(a, "\n")+"\n", strings.Join(b, "\n")+"\n", 2))
	if strings.Count(got, "@@ -") != 2 || !strings.Contains(got, "-b\n+B\n") || !strings.Contains(got, "-s\n+S\n") {
		t.Fatalf("got:\n%s", got)
	}
	if strings.Contains(got, " j\n") {
		t.Fatalf("unchanged middle shown:\n%s", got)
	}
}

func TestDiffOfEqualFilesIsEmpty(t *testing.T) {
	if d := Diff("a\nb\n", "a\nb\n", 3); len(d) != 0 {
		t.Fatalf("got %v", d)
	}
}

func TestDiffAddsToAnEmptyFile(t *testing.T) {
	if got := render(Diff("", "a\nb\n", 3)); got != "@@ -0,0 +1,2 @@\n+a\n+b\n" {
		t.Fatalf("got:\n%s", got)
	}
}
