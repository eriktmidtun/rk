package kits

import (
	"slices"
	"testing"

	"github.com/eriktmidtun/rake/internal/core"
)

func TestBuiltIn(t *testing.T) {
	want := []string{"claude-history", "claude-home", "hide-paths", "open-network"}
	if got := core.BuiltinKits(FS); !slices.Equal(got, want) {
		t.Errorf("built-in kits: %v, want %v", got, want)
	}
}
