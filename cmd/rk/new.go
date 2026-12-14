package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

type newOpts struct {
	tenant, kind, name, path, template, agent, identity string
	kits                                                []string
	yes, run                                            bool
}

func ask(fields ...huh.Field) error {
	return huh.NewForm(huh.NewGroup(fields...)).Run()
}

func newCmd() *cobra.Command {
	var o newOpts
	c := &cobra.Command{
		Use:   "new",
		Short: "Wizard for a new sandbox definition (every step prefilled, Enter accepts)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			return a.newWizard(o, cmd.Flags().Changed)
		},
	}
	f := c.Flags()
	f.StringVar(&o.tenant, "tenant", "", "tenant from "+core.ConfigFile)
	f.StringVar(&o.kind, "kind", "", "workspace or web")
	f.StringVar(&o.name, "name", "", "sandbox name")
	f.StringVar(&o.path, "path", "", "workspace folder (workspace kind)")
	f.StringSliceVar(&o.kits, "kit", nil, "kit name or path (repeatable)")
	f.StringVar(&o.template, "template", "", "template name, or none")
	f.StringVar(&o.identity, "identity", "", "account (identity kit name)")
	f.StringVar(&o.agent, "agent", core.DefaultAgent, "agent (only claude is supported for now)")
	f.BoolVarP(&o.yes, "yes", "y", false, "accept every default without prompting")
	f.BoolVar(&o.run, "run", false, "start the sandbox and attach once it is written (asked when not given)")
	_ = c.RegisterFlagCompletionFunc("tenant", completeTenants)
	_ = c.RegisterFlagCompletionFunc("identity", completeIdentities)
	_ = c.RegisterFlagCompletionFunc("kind", cobra.FixedCompletions([]string{"workspace", "web"}, cobra.ShellCompDirectiveNoFileComp))
	_ = c.RegisterFlagCompletionFunc("agent", completeAgents)
	return c
}

func (a *app) newWizard(o newOpts, given func(string) bool) error {
	prompt := func(flag string) bool { return !o.yes && !given(flag) }

	agent, err := chooseAgent(o.agent, prompt("agent"))
	if err != nil {
		return err
	}
	done("Agent", agent)

	root, err := a.chooseRoot(o.tenant, prompt("tenant"))
	if err != nil {
		return err
	}

	done("Tenant", root.Tenant)

	kind := core.Kind(o.kind)
	if kind == "" {
		kind = core.KindWorkspace
	}
	if prompt("kind") {
		if err := ask(huh.NewSelect[core.Kind]().Title("Kind").Options(
			huh.NewOption("workspace: mounts a folder from the workspaces folder", core.KindWorkspace),
			huh.NewOption("web: no workspace, open network", core.KindWeb),
		).Value(&kind)); err != nil {
			return err
		}
	}
	if kind != core.KindWorkspace && kind != core.KindWeb {
		return fmt.Errorf("unknown kind %q", kind)
	}
	done("Kind", string(kind))

	spec := core.DefaultSpec(a.reg, kind, *root, a.home)
	spec.Agent = agent
	spec.Cmd = a.reg.Cmd

	if kind == core.KindWorkspace {
		ws, err := a.chooseWorkspace(*root, o.path, "", prompt("path"))
		if err != nil {
			return err
		}
		spec.Workspace = ws
		done("Workspace", core.CollapseHome(ws, a.home))
	}

	existing, err := sbx.SandboxNames()
	if err != nil {
		fmt.Println(warnStyle.Render("could not check sbx for an existing sandbox with the same name: " + err.Error()))
	}
	defined := func(n string) bool {
		return core.Find(a.defs, n) != nil || core.DefinitionExists(filepath.Join(root.DefinitionsDir(a.home), n))
	}
	spec.Name = core.FreeName(a.reg.SandboxName(*root, agent, kind, spec.Workspace, a.home), func(n string) bool { return defined(n) || existing[n] })
	if o.name != "" {
		spec.Name = o.name
	}
	validName := func(n string) error {
		if err := core.ValidateName(n); err != nil {
			return err
		}
		if defined(n) {
			return fmt.Errorf("%s already exists", n)
		}
		return nil
	}
	clash := func(n string) string {
		var msgs []string
		if d := core.Find(a.defs, n); d != nil {
			msgs = append(msgs, "✗ a definition named "+n+" already exists in "+core.CollapseHome(d.Dir, a.home))
		} else if dir := filepath.Join(root.DefinitionsDir(a.home), n); core.DefinitionExists(dir) {
			msgs = append(msgs, "✗ "+core.CollapseHome(dir, a.home)+" already exists")
		}
		if existing[n] {
			msgs = append(msgs, "⚠ a sandbox named "+n+" already exists in sbx (sbx ls)")
		}
		if len(msgs) == 0 {
			return ""
		}
		return warnStyle.Render(strings.Join(msgs, "\n"))
	}
	if prompt("name") {
		if err := ask(huh.NewInput().Title("Name").Value(&spec.Name).
			Description(clash(spec.Name)).
			DescriptionFunc(func() string { return clash(spec.Name) }, &spec.Name).
			Validate(validName)); err != nil {
			return err
		}
	}
	if err := validName(spec.Name); err != nil {
		return err
	}
	spec.Dir = filepath.Join(root.DefinitionsDir(a.home), spec.Name)
	done("Name", spec.Name)
	if w := clash(spec.Name); w != "" {
		fmt.Println("  " + w)
	}

	allKits := core.AvailableKitsWithRemote(a.reg, *root, a.home)
	available := core.ForAgent(allKits, agent)
	spec.Kits, err = resolveKits(o.kits, available, a.reg.DefaultKitNames(kind))
	for _, k := range allKits {
		if err != nil && slices.Contains(o.kits, k.Name) && !slices.ContainsFunc(available, func(x core.Kit) bool { return x.Name == k.Name }) {
			err = fmt.Errorf("kit %s requires %s, not %s", k.Name, strings.Join(core.RequiredAgents(k.Requires), ", "), agent)
		}
	}
	if err != nil {
		return err
	}
	if spec.Kits, err = chooseKits(available, spec.Kits, prompt("kit")); err != nil {
		return err
	}

	done("Kits", kitNames(spec.Kits))

	id, err := a.chooseIdentity(*root, agent, o.identity, "", prompt("identity"))
	if err != nil {
		return err
	}
	if id != nil {
		spec.Kits = append(spec.Kits, id.Kit())
		done("Account", id.Name)
		if s, ok := a.reg.IdentitySecrets[id.Name]; ok {
			spec.Secrets = map[string]core.SecretSource{id.Name: s}
			done("Secret", s.Describe())
		}
	} else {
		done("Account", "log in inside the sandbox")
	}

	templates := core.AvailableTemplates(a.reg, root, a.home)
	if o.template != "" && o.template != "none" {
		t := core.FindTemplate(templates, o.template)
		if t == nil {
			return fmt.Errorf("no template named %q", o.template)
		}
		spec.Template = t.Ref
	}
	if spec.Template, err = chooseTemplate(templates, spec.Template, prompt("template")); err != nil {
		return err
	}

	done("Template", orNone(spec.Template))

	data, err := core.Render(spec, a.home)
	if err != nil {
		return err
	}
	action := "create"
	if !o.yes {
		fmt.Printf("\n%s\n%s\n", core.CollapseHome(filepath.Join(spec.Dir, core.EnvFile), a.home), indent(string(data)))
		if err := ask(huh.NewSelect[string]().Title("Write this definition?").Options(
			huh.NewOption("Create", "create"),
			huh.NewOption("Create and edit in "+editorName(), "edit"),
			huh.NewOption("Abort", "abort"),
		).Value(&action)); err != nil {
			return err
		}
	}
	if action == "abort" {
		return huh.ErrUserAborted
	}
	if err := core.WriteDefinition(spec, a.home); err != nil {
		return err
	}
	fmt.Println("created", core.CollapseHome(spec.Dir, a.home))
	if action == "edit" {
		ed := editor()
		if err := runAttached(ed[0], append(ed[1:], filepath.Join(spec.Dir, core.EnvFile))...); err != nil {
			return err
		}
		// The edit may have renamed it or broken a rule: read it back before offering to start it.
		fresh, err := load()
		if err != nil {
			return err
		}
		d := core.FindDir(fresh.defs, spec.Dir)
		if d == nil {
			for _, p := range fresh.problems {
				fmt.Fprintln(os.Stderr, p)
			}
			return fmt.Errorf("%s is no longer a valid definition; fix it with rk edit", core.CollapseHome(spec.Dir, a.home))
		}
		spec.Name = d.Name
	}
	run := o.run
	if prompt("run") {
		run = true
		if err := ask(huh.NewConfirm().Title("Start " + spec.Name + " now?").
			Description("Creates the sandbox and attaches to it, like rk run.").
			Value(&run)); err != nil {
			return err
		}
	}
	if !run {
		fmt.Println("start it with: rk run " + spec.Name)
		return nil
	}
	return a.runDefinition(spec.Name, spec.Dir)
}

func chooseKits(available []core.Kit, selected []string, interactive bool) ([]string, error) {
	if !interactive || len(available) == 0 {
		return selected, nil
	}
	// Preselected kits come first: huh opens with the cursor on the first selected option and
	// scrolls it to the top, which would hide any kit listed above it.
	var picked, rest []huh.Option[string]
	for _, k := range available {
		if slices.Contains(selected, k.Path) {
			picked = append(picked, huh.NewOption(k.Label(), k.Path).Selected(true))
		} else {
			rest = append(rest, huh.NewOption(k.Label(), k.Path))
		}
	}
	if err := ask(huh.NewMultiSelect[string]().Title("Kits").Options(append(picked, rest...)...).Value(&selected)); err != nil {
		return nil, err
	}
	return selected, nil
}

func chooseTemplate(templates []core.Template, current string, interactive bool) (string, error) {
	if !interactive {
		return current, nil
	}
	opts := []huh.Option[string]{huh.NewOption("none", "")}
	known := current == ""
	for _, t := range templates {
		opts = append(opts, huh.NewOption(t.Name+"  "+t.Ref, t.Ref))
		known = known || t.Ref == current
	}
	if !known {
		opts = append(opts, huh.NewOption(current, current))
	}
	if len(opts) == 1 {
		return current, nil
	}
	if err := ask(huh.NewSelect[string]().Title("Template").Options(opts...).Value(&current)); err != nil {
		return "", err
	}
	return current, nil
}

const otherPath = "\x00other"

func (a *app) chooseWorkspace(root core.Root, given, current string, interactive bool) (string, error) {
	workspaces := root.WorkspacesDir(a.home)
	validate := func(p string) error {
		abs := core.ExpandHome(strings.TrimSpace(p), a.home)
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(workspaces, abs)
		}
		if !core.IsWithin(abs, workspaces) {
			return fmt.Errorf("must be inside %s", root.Workspaces)
		}
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			return fmt.Errorf("%s is not a folder", core.CollapseHome(abs, a.home))
		}
		return nil
	}
	resolve := func(p string) string {
		abs := core.ExpandHome(strings.TrimSpace(p), a.home)
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(workspaces, abs)
		}
		return filepath.Clean(abs)
	}
	if given != "" {
		if err := validate(given); err != nil {
			return "", err
		}
		return resolve(given), nil
	}
	choices := core.WorkspaceChoices(root, a.home)
	if current != "" && !slices.ContainsFunc(choices, func(c core.WorkspaceChoice) bool { return c.Path == current }) {
		choices = append(choices, core.WorkspaceChoice{Path: current})
	}
	choice := current
	if choice == "" {
		cwd, _ := os.Getwd()
		choice = core.PreselectWorkspace(choices, cwd)
	}
	if !interactive {
		return choice, nil
	}

	var opts []huh.Option[string]
	for _, c := range choices {
		label := filepath.Base(c.Path)
		switch {
		case c.All:
			label = core.CollapseHome(c.Path, a.home) + "  (whole workspaces folder)"
		case c.Git:
			label += "  git"
		}
		opts = append(opts, huh.NewOption(label, c.Path))
	}
	opts = append(opts, huh.NewOption("Other path…", otherPath))
	if err := ask(huh.NewSelect[string]().
		Title("Workspace").
		Description("Mounted read-write into the sandbox. Type to filter.").
		Options(opts...).
		Filtering(true).
		Height(min(len(opts)+2, 15)).
		Value(&choice)); err != nil {
		return "", err
	}
	if choice != otherPath {
		return choice, nil
	}

	path := core.CollapseHome(workspaces, a.home) + "/"
	if err := ask(huh.NewInput().
		Title("Workspace path").
		Description("Inside " + root.Workspaces + "; relative paths start there.").
		Value(&path).
		Validate(validate)); err != nil {
		return "", err
	}
	return resolve(path), nil
}

// chooseAgent offers the agents rk supports. It is asked even with one, so the wizard says that
// the other sbx agents are not supported yet.
func chooseAgent(current string, interactive bool) (string, error) {
	if current == "" {
		current = core.DefaultAgent
	}
	if interactive {
		var opts []huh.Option[string]
		for _, ag := range core.Agents {
			opts = append(opts, huh.NewOption(ag.Title+"  ("+ag.Name+")", ag.Name))
		}
		if core.FindAgent(current) == nil {
			current = core.DefaultAgent
		}
		if err := ask(huh.NewSelect[string]().
			Title("Agent").
			Description("Only Claude Code is supported for now; other sbx agents are not yet.").
			Options(opts...).
			Value(&current)); err != nil {
			return "", err
		}
	}
	return current, core.CheckAgent(current)
}

func (a *app) chooseIdentity(root core.Root, agent, given, current string, interactive bool) (*core.Identity, error) {
	label := core.AccountLabel(agent)
	all := core.IdentitiesForAgent(core.ListIdentities(a.reg, a.home), agent)
	if len(all) == 0 {
		return nil, nil
	}
	// Without the list, accounts that only have a global secret would silently drop out, and the
	// sandbox would fall back to logging in inside, which replaces the login for every sandbox.
	secrets, err := sbx.GlobalSecretNames()
	if err != nil {
		return nil, fmt.Errorf("cannot tell which accounts have a secret: %w", err)
	}
	selectable := core.SelectableIdentities(root, all, secrets, a.reg.IdentitySecrets)
	if id := core.FindIdentity(all, current); id != nil && core.FindIdentity(selectable, current) == nil {
		selectable = append(selectable, *id)
	}
	if given != "" {
		id := core.FindIdentity(selectable, given)
		if id == nil {
			return nil, fmt.Errorf("%s %q is not available for %s (it must be for %s, allowed, and have an sbx secret or a secret default)", label, given, root.Tenant, agent)
		}
		return id, nil
	}
	if len(selectable) == 0 {
		return nil, nil
	}
	choice := selectable[0].Name
	if id := core.FindIdentity(selectable, root.Identity); id != nil {
		choice = id.Name
	}
	if current != "" {
		choice = current
	}
	if interactive && len(selectable) > 1 {
		var opts []huh.Option[string]
		for _, id := range selectable {
			label := id.Name
			if id.Remote() {
				label += "  (remote)"
			}
			opts = append(opts, huh.NewOption(label, id.Name))
		}
		if err := ask(huh.NewSelect[string]().
			Title(label).
			Description("Logging in inside the sandbox is off while accounts exist: it would replace the login for every sandbox.").
			Options(opts...).
			Value(&choice)); err != nil {
			return nil, err
		}
	}
	return core.FindIdentity(selectable, choice), nil
}

func completeAgents(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	var out []string
	for _, ag := range core.Agents {
		out = append(out, ag.Name+"\t"+ag.Title)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) chooseRoot(tenant string, interactive bool) (*core.Root, error) {
	if len(a.reg.Tenants) == 0 {
		return nil, errors.New("no tenants registered; add one with rk tenants new")
	}
	if tenant == "" {
		if r := a.cwdRoot(); r != nil {
			tenant = r.Tenant
		} else if r := a.reg.DefaultRoot(); r != nil {
			tenant = r.Tenant
		} else if len(a.reg.Tenants) == 1 {
			tenant = a.reg.Tenants[0].Tenant
		}
	}
	if interactive {
		var opts []huh.Option[string]
		for _, r := range a.reg.Tenants {
			opts = append(opts, huh.NewOption(r.Tenant, r.Tenant))
		}
		if tenant == "" {
			tenant = a.reg.Tenants[0].Tenant
		}
		if err := ask(huh.NewSelect[string]().Title("Tenant").Options(opts...).Value(&tenant)); err != nil {
			return nil, err
		}
	}
	if tenant == "" {
		return nil, errors.New("cannot tell which tenant from the current folder; pass --tenant")
	}
	r := a.reg.Get(tenant)
	if r == nil {
		return nil, fmt.Errorf("tenant %q is not registered", tenant)
	}
	return r, nil
}

func resolveKits(names []string, available []core.Kit, defaults []string) ([]string, error) {
	if len(names) == 0 {
		return core.DefaultKits(defaults, available), nil
	}
	var out []string
	for _, n := range names {
		found := ""
		for _, k := range available {
			if k.Name == n || k.Path == n {
				found = k.Path
				break
			}
		}
		if found == "" {
			return nil, fmt.Errorf("no kit named %q", n)
		}
		out = append(out, found)
	}
	return out, nil
}

var (
	doneMark  = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render("✓")
	doneLabel = lipgloss.NewStyle().Faint(true)
	doneValue = lipgloss.NewStyle().Bold(true)
)

var warnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))

func done(label, value string) {
	fmt.Println(doneMark, doneLabel.Render(fmt.Sprintf("%-11s", label)), doneValue.Render(value))
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func kitNames(paths []string) string {
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(core.NormalizeSource(p))
	}
	return orNone(strings.Join(names, ", "))
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  ")
}

func lookPath(name string) (string, error) { return exec.LookPath(name) }
