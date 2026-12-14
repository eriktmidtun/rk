package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
)

func tenantsCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "tenants",
		Short: "List and add tenants",
	}
	c.AddCommand(tenantsLsCmd(), tenantsNewCmd())
	return c
}

type tenantOpts struct {
	workspaces, definitions string
	makeDefault, yes        bool
}

func tenantsNewCmd() *cobra.Command {
	var o tenantOpts
	c := &cobra.Command{
		Use:   "new [name]",
		Short: "Wizard for a new tenant: its folders, and starter sandboxes",
		Long: "Asks for the tenant's workspaces folder (sandboxes mount folders inside it) and its\n" +
			"definitions folder (a git repo of sbxenv.yaml files, never mounted), registers both in\n" +
			core.ConfigFile + ", and writes starter sandboxes. The defaults come from defaults: in\n" +
			core.ConfigFile + ". Existing folders are kept.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return a.newTenant(name, o, cmd.Flags().Changed)
		},
	}
	f := c.Flags()
	f.StringVar(&o.workspaces, "workspaces", "", "workspaces folder: sandboxes mount folders inside it (default: defaults.workspaces)")
	f.StringVar(&o.definitions, "definitions", "", "definitions folder, never mounted (default: defaults.definitions, or ~/sandboxes/<tenant>)")
	f.BoolVar(&o.makeDefault, "default", false, "make this the default tenant")
	f.BoolVarP(&o.yes, "yes", "y", false, "accept every default without prompting")
	return c
}

func (a *app) newTenant(name string, o tenantOpts, given func(string) bool) error {
	interactive := !o.yes
	validName := func(n string) error {
		if err := core.ValidateTenantName(n); err != nil {
			return err
		}
		if a.reg.Get(n) != nil {
			return fmt.Errorf("%s is already registered; change it with rk config", n)
		}
		return nil
	}
	if name == "" && interactive {
		if err := ask(huh.NewInput().Title("Tenant name").
			Description("Letters, digits and '-'. Usually a client or an employer.").
			Value(&name).Validate(validName)); err != nil {
			return err
		}
	}
	if name == "" {
		return errors.New("give the tenant a name: rk tenants new <name>")
	}
	if err := validName(name); err != nil {
		return err
	}
	done("Tenant", name)

	root := core.Root{Tenant: name, Workspaces: o.workspaces, Definitions: o.definitions}
	if root.Workspaces == "" {
		if !interactive {
			if root.Workspaces = a.reg.WorkspacesFor(name); root.Workspaces == "" {
				return errors.New("pass --workspaces, or set defaults.workspaces in " + a.configName())
			}
		} else {
			ws, err := a.chooseTenantWorkspaces(name)
			if err != nil {
				return err
			}
			root.Workspaces = ws
		}
	}
	root.Workspaces = core.CollapseHome(core.ExpandHome(root.Workspaces, a.home), a.home)
	done("Workspaces", root.Workspaces)

	if root.Definitions == "" {
		root.Definitions = a.reg.DefinitionsFor(name)
	}
	validate := func(string) error { return core.ValidateRoot(a.reg, root, a.home) }
	if interactive && !given("definitions") {
		if err := ask(huh.NewInput().Title("Definitions folder").
			Description("A git repo with one sbxenv.yaml per sandbox. Never mounted.").
			Value(&root.Definitions).Validate(validate)); err != nil {
			return err
		}
	}
	root.Definitions = core.CollapseHome(core.ExpandHome(strings.TrimSpace(root.Definitions), a.home), a.home)
	if err := validate(""); err != nil {
		return err
	}
	done("Definitions", root.Definitions)

	makeDefault := o.makeDefault || a.reg.Default == ""
	if interactive && !given("default") {
		if err := ask(huh.NewConfirm().Title("Make " + name + " the default tenant?").
			Description("rk uses it outside every tenant's folders, and its sandbox names leave out the tenant.").
			Value(&makeDefault)); err != nil {
			return err
		}
	}
	if makeDefault {
		if a.reg.Default != "" && a.reg.Default != name {
			fmt.Printf("the default tenant changes from %s to %s\n", a.reg.Default, name)
		}
		a.reg.SetDefault(name)
		root.Default = true
	}
	done("Default", map[bool]string{true: "yes", false: "no"}[makeDefault])

	kinds := []core.Kind{core.KindWorkspace, core.KindWeb}
	if interactive {
		if err := ask(huh.NewMultiSelect[core.Kind]().Title("Starter sandboxes").Options(
			huh.NewOption("workspace: mounts the whole workspaces folder", core.KindWorkspace).Selected(true),
			huh.NewOption("web: no workspace, open network", core.KindWeb).Selected(true),
		).Value(&kinds)); err != nil {
			return err
		}
	}

	if err := a.createTenantFolders(root); err != nil {
		return err
	}
	if err := a.reg.Add(root, a.home); err != nil {
		return err
	}
	if err := a.reg.Save(a.home); err != nil {
		return err
	}
	fmt.Printf("registered %s in %s\n", name, a.configName())
	return a.writeStarters(*a.reg.Get(name), kinds)
}

func (a *app) chooseTenantWorkspaces(tenant string) (string, error) {
	var opts []huh.Option[string]
	var choice string
	if p := a.reg.WorkspacesFor(tenant); p != "" {
		label := p + "  (defaults.workspaces)"
		if _, err := os.Stat(core.ExpandHome(p, a.home)); err != nil {
			label += "  (new)"
		}
		opts = append(opts, huh.NewOption(label, p))
		choice = p
	}
	for _, p := range core.FolderCandidates(a.reg, a.home) {
		opts = append(opts, huh.NewOption(core.CollapseHome(p, a.home), core.CollapseHome(p, a.home)))
	}
	opts = append(opts, huh.NewOption("Other path…", otherPath))
	if choice == "" {
		choice = opts[0].Value
	}
	if err := ask(huh.NewSelect[string]().
		Title("Workspaces folder").
		Description("Sandboxes mount folders inside it. Type / to filter.").
		Options(opts...).
		Height(min(len(opts)+2, 15)).
		Value(&choice)); err != nil {
		return "", err
	}
	if choice != otherPath {
		return choice, nil
	}
	path := "~/"
	if err := ask(huh.NewInput().Title("Workspaces folder").
		Description("Created if it doesn't exist.").
		Value(&path).
		Validate(func(p string) error {
			p = strings.TrimSpace(p)
			if !strings.HasPrefix(p, "~/") && !filepath.IsAbs(p) {
				return errors.New("must be absolute or start with ~/")
			}
			return nil
		})); err != nil {
		return "", err
	}
	return strings.TrimSpace(path), nil
}

func (a *app) createTenantFolders(root core.Root) error {
	defs := root.DefinitionsDir(a.home)
	for _, d := range []string{root.WorkspacesDir(a.home), filepath.Join(defs, "kits"), filepath.Join(defs, "templates")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	for _, d := range []string{"kits", "templates"} {
		if entries, _ := os.ReadDir(filepath.Join(defs, d)); len(entries) == 0 {
			if err := os.WriteFile(filepath.Join(defs, d, ".gitkeep"), nil, 0o644); err != nil {
				return err
			}
		}
	}
	if _, err := os.Stat(filepath.Join(defs, ".git")); err != nil {
		if err := runAttached("git", "init", "-q", defs); err != nil {
			return fmt.Errorf("git init %s: %w", defs, err)
		}
		fmt.Println("initialised git repo in", root.Definitions)
	}
	return nil
}

func (a *app) writeStarters(root core.Root, kinds []core.Kind) error {
	available := core.ForAgent(core.AvailableKitsWithRemote(a.reg, root, a.home), core.DefaultAgent)
	for _, kind := range kinds {
		spec := core.DefaultSpec(a.reg, kind, root, a.home)
		spec.Kits = core.DefaultKits(a.reg.DefaultKitNames(kind), available)
		spec.Cmd = a.reg.Cmd
		if id := core.FindIdentity(core.AllowedIdentities(root, core.ListIdentities(a.reg, a.home)), root.Identity); id != nil {
			spec.Kits = append(spec.Kits, id.Kit())
		}
		if core.DefinitionExists(spec.Dir) {
			fmt.Println("kept existing", spec.Name)
			continue
		}
		if existing := core.Find(a.defs, spec.Name); existing != nil {
			fmt.Println(warnStyle.Render("skipped " + spec.Name + ": that name is already used by " + core.CollapseHome(existing.Dir, a.home)))
			continue
		}
		if err := core.WriteDefinition(spec, a.home); err != nil {
			return err
		}
		fmt.Println("created", core.CollapseHome(spec.Dir, a.home))
	}
	return nil
}

// webSandbox is root's web sandbox: the one its name pattern gives, or else its only definition
// without a workspace.
func (a *app) webSandbox(root core.Root) *core.Definition {
	if d := core.Find(a.defs, a.reg.SandboxName(root, core.DefaultAgent, core.KindWeb, "", a.home)); d != nil && d.Tenant == root.Tenant {
		return d
	}
	var webs []core.Definition
	for _, d := range core.ForTenant(a.defs, root.Tenant) {
		if d.Workspace == "" && len(d.AdditionalWorkspaces) == 0 {
			webs = append(webs, d)
		}
	}
	if len(webs) == 1 {
		return &webs[0]
	}
	return nil
}

func tenantsLsCmd() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List registered tenants and their folders",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(core.ListTenants(a.reg, a.home))
			}
			if len(a.reg.Tenants) == 0 {
				fmt.Println("no tenants registered; add one with rk tenants new")
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "TENANT\tWORKSPACES\tDEFINITIONS")
			for _, r := range a.reg.Tenants {
				name := r.Tenant
				if r.Default {
					name += " (default)"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\n", name, existMark(r.Workspaces, r.WorkspacesDir(a.home)), existMark(r.Definitions, r.DefinitionsDir(a.home)))
			}
			return w.Flush()
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "print the tenants as JSON")
	return c
}
