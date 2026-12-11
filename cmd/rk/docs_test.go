package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/spf13/cobra"
)

// TestReferenceListsEveryCommand keeps docs/reference.md in step with the commands.
func TestReferenceListsEveryCommand(t *testing.T) {
	data, err := os.ReadFile("../../docs/reference.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" || c.Name() == "completion" {
				continue
			}
			if !regexp.MustCompile("`" + regexp.QuoteMeta(sub.CommandPath()) + "[ `]").MatchString(doc) {
				t.Errorf("docs/reference.md does not list %s", sub.CommandPath())
			}
			walk(sub)
		}
	}
	walk(newRootCmd())
}
