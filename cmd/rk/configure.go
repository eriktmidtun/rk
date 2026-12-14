package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func configureCmd() *cobra.Command {
	var all, force bool
	c := &cobra.Command{
		Use:               "configure [name]",
		Short:             "Wizard for an existing sandbox definition: agent, workspaces, kits, account, template",
		Long:              "Runs the rk new steps prefilled from the definition and writes the changes back, keeping\neverything the wizard does not manage. Then offers rk recreate, since kits and templates\nonly apply at creation.",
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
			return a.configureWizard(*d, force)
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	c.Flags().BoolVar(&force, "force", false, "when recreating, remove even if the sandbox is in use")
	return c
}

func (a *app) configureWizard(d core.Definition, force bool) error {
	root := a.reg.Get(d.Tenant)
	if root == nil {
		return fmt.Errorf("tenant %q is not registered", d.Tenant)
	}
	if d.Agent != "" && core.FindAgent(d.Agent) == nil {
		return fmt.Errorf("%s uses agent %s, which rk configure does not support yet; change it with rk edit %s", d.Name, d.Agent, d.Name)
	}
	c := d.Configuration()
	agent, err := chooseAgent(d.Agent, true)
	if err != nil {
		return err
	}
	c.Agent = agent
	done("Agent", agent)
	done("Tenant", d.Tenant)
	done("Name", d.Name)

	if d.Workspace != "" {
		ws, err := a.chooseWorkspace(*root, "", d.Workspace, true)
		if err != nil {
			return err
		}
		c.Workspace = ws
		done("Workspace", core.CollapseHome(ws, a.home))
		if c.AdditionalWorkspaces, err = a.chooseAdditionalWorkspaces(*root, ws, d.AdditionalWorkspaces); err != nil {
			return err
		}
		var shown []string
		for _, p := range c.AdditionalWorkspaces {
			shown = append(shown, core.CollapseHome(p, a.home))
		}
		done("Also mount", orNone(strings.Join(shown, ", ")))
	}

	options, selected := core.KitChoices(d, core.ForAgent(core.AvailableKitsWithRemote(a.reg, *root, a.home), agent), a.reg, a.home)
	kits, err := chooseKits(options, selected, true)
	if err != nil {
		return err
	}
	done("Kits", kitNames(kits))

	id, err := a.chooseIdentity(*root, agent, "", d.Identity, true)
	if err != nil {
		return err
	}
	identity := ""
	if id != nil {
		identity = id.Name
		kits = append(kits, id.Kit())
		done("Account", id.Name)
	} else {
		done("Account", "log in inside the sandbox")
	}
	c.Kits = kits
	c.Secrets = core.IdentitySecrets(d.Secrets, d.Identity, identity, a.reg.IdentitySecrets)
	if s, ok := c.Secrets[identity]; ok && identity != d.Identity {
		done("Secret", s.Describe())
	}

	if c.Template, err = chooseTemplate(core.AvailableTemplates(a.reg, root, a.home), d.Template, true); err != nil {
		return err
	}
	done("Template", orNone(c.Template))

	data, err := core.Reconfigure(d, c, a.reg, a.home)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(d.File())
	if err != nil {
		return err
	}
	if bytes.Equal(old, data) {
		fmt.Println("no changes")
		return nil
	}
	action := "save"
	fmt.Printf("\n%s\n%s", diffHeader.Render(core.CollapseHome(d.File(), a.home)), renderDiff(core.Diff(string(old), string(data), 3)))
	if err := ask(huh.NewSelect[string]().Title("Save this definition?").Options(
		huh.NewOption("Save", "save"),
		huh.NewOption("Save and edit in "+editorName(), "edit"),
		huh.NewOption("Abort", "abort"),
	).Value(&action)); err != nil {
		return err
	}
	if action == "abort" {
		return huh.ErrUserAborted
	}
	if err := core.SaveDefinitionFile(d, data); err != nil {
		return err
	}
	fmt.Println("saved " + core.CollapseHome(d.File(), a.home))
	if action == "edit" {
		fmt.Println("apply the changes to an existing sandbox with: rk recreate " + d.Name)
		return edit(d.File())
	}

	fresh, err := load()
	if err != nil {
		return err
	}
	nd := core.Find(fresh.defs, d.Name)
	if nd == nil {
		fresh.warnProblems()
		return fmt.Errorf("%s is no longer a valid definition", d.Name)
	}
	if existing, err := sbx.SandboxNames(); err == nil && !existing[d.Name] {
		fmt.Println("start it with: rk run " + d.Name)
		return nil
	}
	ok, err := confirmRecreate([]core.Definition{*nd})
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("the sandbox keeps its old kits and template until: rk recreate " + d.Name)
		return nil
	}
	return fresh.recreateAndRun(*nd, force)
}

func (a *app) chooseAdditionalWorkspaces(root core.Root, workspace string, current []string) ([]string, error) {
	var paths []string
	for _, c := range core.WorkspaceChoices(root, a.home) {
		if !c.All && c.Path != workspace {
			paths = append(paths, c.Path)
		}
	}
	for _, p := range append(root.ExtraMountDirs(a.home), current...) {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return current, nil
	}
	var opts []huh.Option[string]
	// Selected paths come first, as in chooseKits: huh scrolls the first selected option to the top.
	var rest []huh.Option[string]
	for _, p := range paths {
		if slices.Contains(current, p) {
			opts = append(opts, huh.NewOption(core.CollapseHome(p, a.home), p).Selected(true))
		} else {
			rest = append(rest, huh.NewOption(core.CollapseHome(p, a.home), p))
		}
	}
	opts = append(opts, rest...)
	selected := slices.Clone(current)
	if err := ask(huh.NewMultiSelect[string]().
		Title("Additional workspaces").
		Description("Also mounted into the sandbox. Type to filter.").
		Options(opts...).
		Filtering(true).
		Height(min(len(opts)+2, 15)).
		Value(&selected)); err != nil {
		return nil, err
	}
	return selected, nil
}

var (
	diffHeader = lipgloss.NewStyle().Bold(true)
	diffHunk   = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	diffRemove = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	diffAdd    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
)

func renderDiff(lines []core.DiffLine) string {
	var b strings.Builder
	for _, l := range lines {
		switch l.Op {
		case core.DiffHunk:
			b.WriteString(diffHunk.Render(l.Text))
		case core.DiffRemove:
			b.WriteString(diffRemove.Render("-" + l.Text))
		case core.DiffAdd:
			b.WriteString(diffAdd.Render("+" + l.Text))
		default:
			b.WriteString(" " + l.Text)
		}
		b.WriteString("\n")
	}
	return b.String()
}
