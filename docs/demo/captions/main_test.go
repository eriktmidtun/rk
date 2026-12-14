package main

import (
	"math"
	"testing"
)

func TestParseSharesLeftoverTimeOverActions(t *testing.T) {
	tape := `Output demo.mp4
Set TypingSpeed 90ms
Hide
Type "hidden setup" Enter
Sleep 5s
Show
# caption: First
Type "ab" Sleep 1s
# caption: Second: with a colon, and ’quotes’
Enter Sleep 2s
Down 2
`
	// Visible: 3s of sleep and 5 actions (2 typed, Enter, Down 2). A 4s video leaves 1s,
	// so each action takes 0.2s.
	caps, err := parse(tape, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []caption{
		{"First", 0, 1.4},
		{"Second: with a colon, and ’quotes’", 1.4, 4},
	}
	if len(caps) != len(want) {
		t.Fatalf("got %+v", caps)
	}
	for i, c := range caps {
		if c.text != want[i].text || math.Abs(c.start-want[i].start) > 1e-9 || math.Abs(c.end-want[i].end) > 1e-9 {
			t.Errorf("caption %d: got %+v, want %+v", i, c, want[i])
		}
	}
}

func TestParseRejectsUnknownCommands(t *testing.T) {
	if _, err := parse("Teleport 3\n", 1); err == nil {
		t.Error("want an error for an unknown command")
	}
}

func TestTokens(t *testing.T) {
	got := tokens(`Type "a b" Sleep 1s Enter`)
	if len(got) != 5 || got[1] != "a b" || got[4] != "Enter" {
		t.Errorf("%q", got)
	}
}
