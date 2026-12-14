package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func recreateCmd() *cobra.Command {
	var all, force, detach bool
	c := &cobra.Command{
		Use:               "recreate [name]",
		Short:             "Remove a sandbox and create it again from its definition",
		Long:              "Runs sbx env rm and then sbx env run (or create with --detach), so changes that only apply\nat creation take effect: templates, kits and sandbox options.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeSandboxes,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			d, err := a.resolve(name, all)
			if err != nil {
				return err
			}
			fmt.Println(historyNote(*d))
			if detach {
				return a.recreate(*d, force)
			}
			return a.recreateAndRun(*d, force)
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	c.Flags().BoolVar(&force, "force", false, "remove even if the sandbox is in use; disconnects open sessions")
	c.Flags().BoolVar(&detach, "detach", false, "create the sandbox again without attaching")
	return c
}

func keepsHistory(d core.Definition) bool {
	for _, k := range d.Kits {
		if filepath.Base(k) == "claude-history" {
			return true
		}
	}
	return false
}

func historyNote(d core.Definition) string {
	if keepsHistory(d) {
		return d.Name + ": Claude history is kept (claude-history kit)"
	}
	return warnStyle.Render(d.Name + ": Claude history is lost (add the claude-history kit to keep it)")
}

func confirmRecreate(defs []core.Definition) (bool, error) {
	desc := ""
	for _, d := range defs {
		desc += historyNote(d) + "\n"
	}
	title := "Recreate " + defs[0].Name + "? Anything installed inside it is lost."
	if len(defs) > 1 {
		title = fmt.Sprintf("Recreate %d sandboxes? Anything installed inside them is lost.", len(defs))
	}
	ok := false
	err := ask(huh.NewConfirm().Title(title).Description(desc).Value(&ok))
	return ok, err
}

func (a *app) removeSandbox(d core.Definition, force bool) error {
	if err := sbx.RemoveEnv(d.Dir, force); err != nil {
		if errors.Is(err, sbx.ErrNotFound) {
			fmt.Println("no sandbox named " + d.Name + " exists, so there is nothing to remove in sbx")
			return nil
		}
		if !force {
			fmt.Println(warnStyle.Render("If " + d.Name + " is in use in another terminal, close that session or rerun with --force."))
		}
		return fmt.Errorf("removing %s: %w", d.Name, err)
	}
	return nil
}

func (a *app) recreateAndRun(d core.Definition, force bool) error {
	if err := a.removeSandbox(d, force); err != nil {
		return err
	}
	return a.runDefinition(d.Name, d.Dir)
}

// runDefinition records the use and replaces rk with sbx env run, which creates the sandbox if
// needed and attaches.
func (a *app) runDefinition(name, dir string) error {
	u := core.LoadUsage(a.usagePath)
	u.Touch(name, time.Now())
	_ = u.Save(a.usagePath)
	return sbx.Replace(sbx.EnvArgs("run", nil, dir, nil)...)
}

func (a *app) recreate(d core.Definition, force bool) error {
	if err := a.removeSandbox(d, force); err != nil {
		return err
	}
	if err := sbx.CreateEnv(d.Dir); err != nil {
		return fmt.Errorf("creating %s: %w", d.Name, err)
	}
	return nil
}

func rmCmd() *cobra.Command {
	var all, force, definition bool
	c := &cobra.Command{
		Use:               "rm [name]",
		Short:             "Remove a sandbox, and optionally its definition",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeSandboxes,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			d, err := a.resolve(name, all)
			if err != nil {
				return err
			}
			if err := a.removeSandbox(*d, force); err != nil {
				return err
			}
			if !definition {
				if err := ask(huh.NewConfirm().
					Title("Also delete the definition " + core.CollapseHome(d.Dir, a.home) + "?").
					Value(&definition)); err != nil {
					return err
				}
			}
			if !definition {
				return nil
			}
			if err := core.DeleteDefinition(*d, a.reg, a.home); err != nil {
				return err
			}
			u := core.LoadUsage(a.usagePath)
			u.Forget(d.Name)
			_ = u.Save(a.usagePath)
			fmt.Println("deleted " + core.CollapseHome(d.Dir, a.home))
			return nil
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	c.Flags().BoolVar(&force, "force", false, "remove even if the sandbox is in use; disconnects open sessions")
	c.Flags().BoolVar(&definition, "definition", false, "also delete the definition folder without asking")
	return c
}
