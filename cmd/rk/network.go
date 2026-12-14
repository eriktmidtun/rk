package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rk/internal/core"
	"github.com/eriktmidtun/rk/internal/sbx"
)

// Where rk network allows hosts.
const (
	scopeTenant  = "tenant"
	scopeSandbox = "sandbox"
	scopeGlobal  = "global"
)

type networkOpts struct {
	tenant, sandbox string
	global, yes     bool
}

func (o *networkOpts) flags(c *cobra.Command, global bool) {
	c.Flags().StringVar(&o.tenant, "tenant", "", "tenant (default: the one for the current folder)")
	c.Flags().StringVar(&o.sandbox, "sandbox", "", "only this sandbox")
	if global {
		c.Flags().BoolVar(&o.global, "global", false, "every sandbox of every tenant, as a global sbx rule")
	}
	_ = c.RegisterFlagCompletionFunc("sandbox", completeSandboxes)
}

func networkCmd() *cobra.Command {
	var o networkOpts
	c := &cobra.Command{
		Use:   "network",
		Short: "Pick blocked hosts and allow them for a tenant or a sandbox",
		Long: "Lists the hosts that the sbx proxy blocked for the tenant's sandboxes, newest first, and\n" +
			"allows the ones you tick. sbx's own lookups are left out.\n\n" +
			"Hosts allowed for the tenant go into a network kit in its definitions folder, which\n" +
			"every sandbox of the tenant uses, so they survive rk recreate. rk also allows them in the\n" +
			"tenant's existing sandboxes right away. You can instead allow them only for the\n" +
			"sandboxes you pick (the ones that tried them start ticked), or for every sandbox of\n" +
			"every tenant.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			return a.networkWizard(o)
		},
	}
	o.flags(c, false)
	c.AddCommand(networkAllowCmd(), networkLsCmd(), networkRmCmd())
	return c
}

// networkTarget is the tenant and the sandboxes rk network works on.
func (a *app) networkTarget(o networkOpts) (*core.Root, []core.Definition, error) {
	if o.sandbox != "" {
		d := core.Find(a.defs, o.sandbox)
		if d == nil {
			return nil, nil, fmt.Errorf("no valid definition named %q (see rk ls)", o.sandbox)
		}
		return a.reg.Get(d.Tenant), []core.Definition{*d}, nil
	}
	root, err := a.chooseRoot(o.tenant, false)
	if err != nil {
		return nil, nil, err
	}
	return root, core.ForTenant(a.defs, root.Tenant), nil
}

func names(defs []core.Definition) []string {
	var out []string
	for _, d := range defs {
		out = append(out, d.Name)
	}
	return out
}

func (a *app) networkWizard(o networkOpts) error {
	root, defs, err := a.networkTarget(o)
	if err != nil {
		return err
	}
	allowed, err := core.ReadNetworkKit(core.NetworkKitDir(*root, a.home))
	if err != nil {
		return err
	}
	reqs, err := sbx.Blocked()
	if err != nil {
		return err
	}
	var all []core.NetworkRequest
	for _, r := range reqs {
		all = append(all, core.NetworkRequest{Sandbox: r.Sandbox, Host: r.Host, Count: r.Count, LastSeen: r.LastSeen})
	}
	who := root.Tenant + "'s sandboxes"
	if o.sandbox != "" {
		who = o.sandbox
	}
	blocked := core.GroupBlocked(all, names(defs), a.allowedNow(allowed))
	if len(blocked) == 0 {
		fmt.Println("nothing blocked for " + who)
		fmt.Println("allow a host by hand with: rk network allow <host>")
		return nil
	}

	var opts []huh.Option[string]
	for _, b := range blocked {
		label := fmt.Sprintf("%-38s %4d×  %-9s %s", b.Host, b.Count, ago(b.LastSeen), strings.Join(b.Sandboxes, ", "))
		opts = append(opts, huh.NewOption(label, b.Host))
	}
	var hosts []string
	if err := ask(huh.NewMultiSelect[string]().
		Title("Blocked for " + who).
		Description("x to tick, enter to allow the ticked hosts.").
		Options(opts...).
		Height(min(len(opts)+4, 20)).
		Value(&hosts)); err != nil {
		return err
	}
	if len(hosts) == 0 {
		fmt.Println("nothing allowed")
		return nil
	}

	tried := map[string][]string{}
	for _, b := range blocked {
		if slices.Contains(hosts, b.Host) {
			for _, s := range b.Sandboxes {
				tried[s] = append(tried[s], b.Host)
			}
		}
	}
	existing, err := sbx.SandboxNames()
	if err != nil {
		return err
	}
	var candidates []string
	for _, d := range defs {
		if existing[d.Name] {
			candidates = append(candidates, d.Name)
		}
	}
	// The sandboxes that tried the ticked hosts: when that is one, "only" means it, without a list.
	var triedNames []string
	for _, c := range candidates {
		if len(tried[c]) > 0 {
			triedNames = append(triedNames, c)
		}
	}
	only := triedNames
	if len(candidates) == 1 {
		only = candidates
	}
	var scopes []huh.Option[string]
	switch {
	case len(candidates) == 0: // sbx can only add a rule to a sandbox that exists
	case len(only) == 1:
		scopes = append(scopes, huh.NewOption("only "+only[0], scopeSandbox))
	default:
		scopes = append(scopes, huh.NewOption("only the sandboxes I pick", scopeSandbox))
	}
	scopes = append(scopes,
		huh.NewOption("every "+root.Tenant+" sandbox (saved in its network kit)", scopeTenant),
		huh.NewOption("every sandbox of every tenant (global sbx rule)", scopeGlobal))
	scope := scopes[0].Value
	if err := ask(huh.NewSelect[string]().Title("Allow for").Options(scopes...).Value(&scope)); err != nil {
		return err
	}
	switch scope {
	case scopeSandbox:
		picked := only
		if len(only) != 1 {
			if picked, err = pickSandboxes(*root, candidates, tried, len(hosts)); err != nil {
				return err
			}
		}
		if len(picked) == 0 {
			fmt.Println("nothing allowed")
			return nil
		}
		for _, s := range picked {
			if err := sbx.AllowNetwork(s, hosts); err != nil {
				return err
			}
			done(s, strings.Join(hosts, ", "))
		}
		return nil
	case scopeGlobal:
		return a.allowGlobal(hosts, o.yes)
	}
	return a.allowForTenant(*root, hosts)
}

// pickSandboxes asks which of the sandboxes get the hosts, with the ones that tried them ticked.
func pickSandboxes(root core.Root, sandboxes []string, tried map[string][]string, hosts int) ([]string, error) {
	var opts []huh.Option[string]
	for _, n := range sandboxes {
		label := n
		if t := len(tried[n]); t > 0 {
			label += "  " + netFaint.Render(fmt.Sprintf("tried %d of %d", t, hosts))
		}
		opts = append(opts, huh.NewOption(label, n).Selected(len(tried[n]) > 0))
	}
	var picked []string
	err := ask(huh.NewMultiSelect[string]().
		Title("Which " + root.Tenant + " sandboxes?").
		Description("x to tick or untick. Each ticked sandbox gets every host you picked.").
		Options(opts...).
		Height(min(len(opts)+4, 20)).
		Value(&picked))
	return picked, err
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case t.IsZero():
		return ""
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d d ago", int(d.Hours()/24))
}

func (a *app) allowGlobal(hosts []string, yes bool) error {
	fmt.Println(warnStyle.Render("a global rule lets every sandbox of every tenant reach " + strings.Join(hosts, ", ")))
	ok := yes
	if !yes {
		if err := ask(huh.NewConfirm().Title("Allow it for every tenant?").Value(&ok)); err != nil {
			return err
		}
	}
	if !ok {
		fmt.Println("nothing allowed")
		return nil
	}
	if err := sbx.AllowNetwork("", hosts); err != nil {
		return err
	}
	done("global", strings.Join(hosts, ", "))
	return nil
}

// allowForTenant adds hosts to the tenant's network kit, adds the kit to every definition of the
// tenant, and allows the hosts in the tenant's existing sandboxes, so nothing needs recreating.
func (a *app) allowForTenant(root core.Root, hosts []string) error {
	dir := core.NetworkKitDir(root, a.home)
	current, err := core.ReadNetworkKit(dir)
	if err != nil {
		return err
	}
	if err := core.WriteNetworkKit(dir, root.Tenant, append(current, hosts...)); err != nil {
		return err
	}
	existing, err := sbx.SandboxNames()
	if err != nil {
		fmt.Println(warnStyle.Render("could not list sbx's sandboxes, so the hosts apply at their next rk recreate: " + err.Error()))
	}
	var added, now, later []string
	for _, d := range core.ForTenant(a.defs, root.Tenant) {
		if !d.UsesKit(dir) {
			c := d.Configuration()
			c.Kits = append(c.Kits, dir)
			data, err := core.Reconfigure(d, c, a.reg, a.home)
			if err == nil {
				err = core.SaveDefinitionFile(d, data)
			}
			if err != nil {
				fmt.Println(warnStyle.Render(d.Name + ": could not add the network kit: " + err.Error()))
				continue
			}
			added = append(added, d.Name)
		}
		if !existing[d.Name] {
			later = append(later, d.Name)
			continue
		}
		// sbx fixes a kit's rules when it creates a sandbox, so a running one gets its own rule.
		if err := sbx.AllowNetwork(d.Name, hosts); err != nil {
			fmt.Println(warnStyle.Render(d.Name + ": " + err.Error()))
			continue
		}
		now = append(now, d.Name)
	}

	done("allowed", strings.Join(hosts, ", ")+" for every "+root.Tenant+" sandbox")
	more := func(label, value string) {
		fmt.Println(" ", doneLabel.Render(fmt.Sprintf("%-11s", label)), doneValue.Render(value))
	}
	more("saved in", core.CollapseHome(dir, a.home))
	if len(added) > 0 {
		more("kit added", strings.Join(added, ", "))
	}
	if len(now) > 0 {
		more("works now", strings.Join(now, ", "))
	}
	if len(later) > 0 {
		more("on create", strings.Join(later, ", ")+netFaint.Render("  (not created yet)"))
	}
	return nil
}

func validHosts(hosts []string) error {
	for _, h := range hosts {
		if h == "" || strings.ContainsAny(h, ", \t") {
			return fmt.Errorf("%q is not a host: give one host per argument, such as api.example.com or *.example.com:443", h)
		}
	}
	return nil
}

func networkAllowCmd() *cobra.Command {
	var o networkOpts
	c := &cobra.Command{
		Use:   "allow <host>...",
		Short: "Allow hosts for the tenant, one sandbox (--sandbox) or every tenant (--global)",
		Long: "Allows hosts, such as api.example.com, *.example.com or example.com:443, in the same\n" +
			"places as rk network: by default for the tenant, through its network kit.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validHosts(args); err != nil {
				return err
			}
			a, err := load()
			if err != nil {
				return err
			}
			switch {
			case o.global && (o.sandbox != "" || o.tenant != ""):
				return errors.New("--global allows for every tenant; leave out --tenant and --sandbox")
			case o.global:
				return a.allowGlobal(args, o.yes)
			case o.sandbox != "":
				if core.Find(a.defs, o.sandbox) == nil {
					return fmt.Errorf("no valid definition named %q (see rk ls)", o.sandbox)
				}
				if err := sbx.AllowNetwork(o.sandbox, args); err != nil {
					return err
				}
				done(o.sandbox, strings.Join(args, ", "))
				return nil
			}
			root, _, err := a.networkTarget(o)
			if err != nil {
				return err
			}
			return a.allowForTenant(*root, args)
		},
	}
	o.flags(c, true)
	c.Flags().BoolVarP(&o.yes, "yes", "y", false, "don't ask before a --global rule")
	return c
}

// networkAllows is what a tenant's sandboxes may reach beyond sbx's defaults.
type networkAllows struct {
	kitDir string
	// tenant is the tenant's network kit.
	tenant []string
	// sandbox is the rules added for one sandbox, by name, without the hosts that are in the kit:
	// those are the copies rk network adds so the kit applies without a recreate.
	sandbox map[string][]string
	// global is the rules added for every sandbox of every tenant.
	global []string
	// kits is the sandboxes that each host was allowed for by their kits when sbx created them,
	// leaving out sbx's defaults and the tenant's network kit.
	kits map[string][]string
}

// networkAllows collects the hosts allowed for defs, the sandboxes of root. It warns and lists
// only the kit when sbx can't list its rules.
func (a *app) networkAllows(root core.Root, defs []core.Definition) (networkAllows, error) {
	n := networkAllows{kitDir: core.NetworkKitDir(root, a.home), sandbox: map[string][]string{}, kits: map[string][]string{}}
	var err error
	if n.tenant, err = core.ReadNetworkKit(n.kitDir); err != nil {
		return n, err
	}
	rules, err := sbx.NetworkRules()
	if err != nil {
		fmt.Println(warnStyle.Render("could not read sbx's rules, so only the network kit is listed: " + err.Error()))
	}
	added := func(keep func(sbx.Rule) bool) []string {
		var hosts []string
		for _, r := range rules {
			if r.Allow() && r.Added() && keep(r) {
				hosts = append(hosts, r.Resources...)
			}
		}
		return slices.Compact(slices.Sorted(slices.Values(hosts)))
	}
	for _, d := range defs {
		hosts := added(func(r sbx.Rule) bool { return !r.Global() && r.For(d.Name) })
		hosts = slices.DeleteFunc(hosts, func(h string) bool { return slices.Contains(n.tenant, h) })
		if len(hosts) > 0 {
			n.sandbox[d.Name] = hosts
		}
	}
	n.global = added(sbx.Rule.Global)

	var defaults []string
	for _, r := range rules {
		if r.Allow() && r.Default() && r.Global() {
			defaults = append(defaults, r.Resources...)
		}
	}
	if err == nil && len(defaults) == 0 {
		// sbx always has default allow rules, so their absence means sbx changed how it lists rules.
		fmt.Println(warnStyle.Render("sbx's rules don't look as rk expects, so this list may be incomplete; check sbx policy ls, and update rk"))
	}
	for _, d := range defs {
		for _, r := range rules {
			if !r.Allow() || !r.Provisioned() || r.Global() || !r.For(d.Name) {
				continue
			}
			for _, h := range r.Resources {
				if slices.Contains(n.tenant, h) || slices.Contains(defaults, h) || slices.Contains(n.kits[h], d.Name) {
					continue
				}
				n.kits[h] = append(n.kits[h], d.Name)
			}
		}
	}
	return n, nil
}

func networkLsCmd() *cobra.Command {
	var o networkOpts
	c := &cobra.Command{
		Use:   "ls",
		Short: "List the hosts allowed for the tenant, for each of its sandboxes, and for every tenant",
		Long: "Lists the hosts beyond sbx's defaults that the tenant's sandboxes may reach: the tenant's\n" +
			"network kit, the rules added for one sandbox (by rk network or sbx policy allow --sandbox),\n" +
			"the hosts each sandbox's kits allowed when sbx created it, and the global rules you\n" +
			"added. sbx's defaults: sbx policy ls.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			root, defs, err := a.networkTarget(o)
			if err != nil {
				return err
			}
			n, err := a.networkAllows(*root, defs)
			if err != nil {
				return err
			}
			section := func(title, note string, hosts []string) {
				fmt.Println(netHeading.Render(title) + "  " + netFaint.Render(note))
				if len(hosts) == 0 {
					fmt.Println("  " + netNone.Render("none"))
				}
				for _, h := range hosts {
					fmt.Println("  " + netFaint.Render("•") + " " + hostLabel(h))
				}
				fmt.Println()
			}
			count := func(hosts []string) string {
				if len(hosts) == 1 {
					return "1 host"
				}
				return fmt.Sprintf("%d hosts", len(hosts))
			}

			fmt.Println()
			if o.sandbox == "" {
				section("Every "+root.Tenant+" sandbox", "network kit "+core.CollapseHome(n.kitDir, a.home), n.tenant)
			}
			for _, d := range defs {
				if hosts := n.sandbox[d.Name]; len(hosts) > 0 || o.sandbox != "" {
					section("Only "+d.Name, count(hosts), hosts)
				}
			}
			if len(n.kits) > 0 {
				printKitHosts(n.kits, defs)
			}
			if len(n.global) > 0 {
				section("Every sandbox of every tenant", "global sbx rules", n.global)
			}
			var without []string
			for _, d := range defs {
				if len(n.tenant) > 0 && !d.UsesKit(n.kitDir) {
					without = append(without, d.Name)
				}
			}
			if len(without) > 0 {
				fmt.Println(warnStyle.Render("not using the network kit: " + strings.Join(without, ", ") + " (rk network allow adds it)"))
			}
			fmt.Println(netFaint.Render("sbx's defaults: sbx policy ls"))
			return nil
		},
	}
	o.flags(c, false)
	return c
}

// networkRemoval is the hosts to remove, by where they are allowed.
type networkRemoval struct {
	tenant  []string
	sandbox map[string][]string
	global  []string
}

func networkRmCmd() *cobra.Command {
	var o networkOpts
	c := &cobra.Command{
		Use:   "rm [<host>...]",
		Short: "Pick allowed hosts to remove, or remove the hosts given",
		Long: "Without hosts, lists what rk network ls shows and removes the ones you tick, each from\n" +
			"where it is allowed.\n\n" +
			"With hosts, removes them from the tenant's network kit and the copies rk added to its\n" +
			"sandboxes; with --sandbox, the rule for that sandbox only; with --global, the rule for\n" +
			"every tenant.\n\n" +
			"A sandbox created with the network kit keeps its hosts until rk recreate: sbx fixes a\n" +
			"kit's rules when it creates the sandbox. Hosts from other kits go away when you drop\n" +
			"the kit (rk configure) and rk recreate.",
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			if o.global && (o.sandbox != "" || o.tenant != "") {
				return errors.New("--global removes the rule for every tenant; leave out --tenant and --sandbox")
			}
			root, defs, err := a.networkTarget(o)
			if err != nil {
				return err
			}
			var rm networkRemoval
			switch {
			case len(args) == 0:
				if rm, err = a.pickRemoval(*root, defs, o.sandbox); err != nil {
					return err
				}
			case o.global:
				rm.global = args
			case o.sandbox != "":
				rm.sandbox = map[string][]string{o.sandbox: args}
			default:
				kit, err := core.ReadNetworkKit(core.NetworkKitDir(*root, a.home))
				if err != nil {
					return err
				}
				var missing []string
				for _, h := range args {
					if !slices.Contains(kit, h) {
						missing = append(missing, h)
					}
				}
				if len(missing) > 0 {
					return fmt.Errorf("not in %s's network kit: %s (rk network ls shows where each host is allowed)", root.Tenant, strings.Join(missing, ", "))
				}
				rm.tenant = args
			}
			return a.removeNetwork(*root, rm)
		},
	}
	o.flags(c, true)
	return c
}

// pickRemoval lets you tick the allowed hosts to remove. With sandbox set, only that sandbox's
// rules are offered.
func (a *app) pickRemoval(root core.Root, defs []core.Definition, sandbox string) (networkRemoval, error) {
	n, err := a.networkAllows(root, defs)
	if err != nil {
		return networkRemoval{}, err
	}
	type entry struct{ scope, sandbox, host string }
	var entries []entry
	if sandbox == "" {
		for _, h := range n.tenant {
			entries = append(entries, entry{scope: scopeTenant, host: h})
		}
	}
	for _, d := range defs {
		for _, h := range n.sandbox[d.Name] {
			entries = append(entries, entry{scope: scopeSandbox, sandbox: d.Name, host: h})
		}
	}
	if sandbox == "" {
		for _, h := range n.global {
			entries = append(entries, entry{scope: scopeGlobal, host: h})
		}
	}
	if len(entries) == 0 {
		fmt.Println("nothing allowed beyond sbx's defaults; sbx policy ls shows those")
		return networkRemoval{}, nil
	}
	var opts []huh.Option[int]
	for i, e := range entries {
		where := "every " + root.Tenant + " sandbox"
		switch e.scope {
		case scopeSandbox:
			where = "only " + e.sandbox
		case scopeGlobal:
			where = "every tenant"
		}
		opts = append(opts, huh.NewOption(fmt.Sprintf("%-38s %s", e.host, where), i))
	}
	var picked []int
	if err := ask(huh.NewMultiSelect[int]().
		Title("Remove which hosts?").
		Description("x to tick, enter to remove the ticked hosts.").
		Options(opts...).
		Height(min(len(opts)+4, 20)).
		Value(&picked)); err != nil {
		return networkRemoval{}, err
	}
	rm := networkRemoval{sandbox: map[string][]string{}}
	for _, i := range picked {
		switch e := entries[i]; e.scope {
		case scopeTenant:
			rm.tenant = append(rm.tenant, e.host)
		case scopeSandbox:
			rm.sandbox[e.sandbox] = append(rm.sandbox[e.sandbox], e.host)
		case scopeGlobal:
			rm.global = append(rm.global, e.host)
		}
	}
	return rm, nil
}

func (a *app) removeNetwork(root core.Root, rm networkRemoval) error {
	if len(rm.tenant) == 0 && len(rm.sandbox) == 0 && len(rm.global) == 0 {
		fmt.Println("nothing removed")
		return nil
	}
	if len(rm.tenant) > 0 {
		dir := core.NetworkKitDir(root, a.home)
		kit, err := core.ReadNetworkKit(dir)
		if err != nil {
			return err
		}
		keep := slices.DeleteFunc(slices.Clone(kit), func(h string) bool { return slices.Contains(rm.tenant, h) })
		if err := core.WriteNetworkKit(dir, root.Tenant, keep); err != nil {
			return err
		}
		done("every "+root.Tenant+" sandbox", "removed "+strings.Join(rm.tenant, ", "))
		// Remove the copies rk network added, so the kit applies without a recreate.
		existing, _ := sbx.SandboxNames()
		for _, d := range core.ForTenant(a.defs, root.Tenant) {
			if existing[d.Name] {
				_ = sbx.RemoveNetwork(d.Name, rm.tenant)
			}
		}
		fmt.Println(netFaint.Render("sandboxes created with the kit keep these hosts until: rk recreate <name>"))
	}
	for _, s := range slices.Sorted(maps.Keys(rm.sandbox)) {
		if err := sbx.RemoveNetwork(s, rm.sandbox[s]); err != nil {
			return err
		}
		done("only "+s, "removed "+strings.Join(rm.sandbox[s], ", "))
	}
	if len(rm.global) > 0 {
		if err := sbx.RemoveNetwork("", rm.global); err != nil {
			return err
		}
		done("every tenant", "removed "+strings.Join(rm.global, ", "))
	}
	return nil
}

// defaultKitNames are the kits a new sandbox of kind starts with: rk.yaml's defaults, and the
// tenant's network kit when it has one.
func defaultKitNames(reg *core.Registry, kind core.Kind) []string {
	return append(slices.Clone(reg.DefaultKitNames(kind)), core.NetworkKit)
}

// allowedNow reports whether a blocked request is allowed by now: by a host in the tenant's
// network kit, or by a rule sbx applies to that sandbox.
func (a *app) allowedNow(kit []string) func(sandbox, host string) bool {
	var rules []core.NetworkRule
	list, err := sbx.NetworkRules()
	if err != nil {
		fmt.Println(warnStyle.Render("could not read sbx's rules, so hosts allowed outside the tenant's network kit may still be listed: " + err.Error()))
	}
	for _, r := range list {
		rules = append(rules, core.NetworkRule{Allow: r.Allow(), For: r.For, Resources: r.Resources})
	}
	return func(sandbox, host string) bool {
		if slices.ContainsFunc(kit, func(p string) bool { return core.MatchHost(p, host) }) {
			return true
		}
		return core.Allowed(rules, sandbox, host)
	}
}

var (
	netHeading = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("5"))
	netFaint   = lipgloss.NewStyle().Faint(true)
	netNone    = lipgloss.NewStyle().Faint(true).Italic(true)
)

// hostLabel shows a host with its port dimmed: the name is what you look for.
// printKitHosts lists the hosts from kits, ** first, each with the sandboxes that have it.
func printKitHosts(kits map[string][]string, defs []core.Definition) {
	hosts := slices.Sorted(maps.Keys(kits))
	if i := slices.Index(hosts, "**"); i > 0 {
		hosts = append([]string{"**"}, slices.Delete(hosts, i, i+1)...)
	}
	labels := make([]string, len(hosts))
	width := 0
	for i, h := range hosts {
		labels[i] = hostLabel(h)
		if h == "**" {
			labels[i] = warnStyle.Render("**  every host")
		}
		width = max(width, lipgloss.Width(labels[i]))
	}
	fmt.Println(netHeading.Render("From kits") + "  " + netFaint.Render("set when each sandbox was created"))
	for i, h := range hosts {
		who := strings.Join(kits[h], ", ")
		if len(defs) > 1 && len(kits[h]) == len(defs) {
			who = "every sandbox"
		}
		pad := strings.Repeat(" ", width-lipgloss.Width(labels[i]))
		fmt.Println("  " + netFaint.Render("•") + " " + labels[i] + pad + "  " + netFaint.Render(who))
	}
	fmt.Println()
}

func hostLabel(h string) string {
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.Contains(h[i:], "]") && strings.Count(h, ":") == 1 {
		return h[:i] + netFaint.Render(h[i:])
	}
	return h
}
