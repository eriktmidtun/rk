package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rk/internal/core"
	"github.com/eriktmidtun/rk/internal/sbx"
)

// catalogCacheDir is where catalogs are fetched to. With RK_HOME set, $XDG_CACHE_HOME is ignored,
// as the other XDG variables are.
func (a *app) catalogCacheDir() string {
	xdg := os.Getenv("XDG_CACHE_HOME")
	if os.Getenv("RK_HOME") != "" {
		xdg = ""
	}
	return core.CatalogCacheDir(a.home, xdg)
}

// catalogRow is a kit found in a catalog, with the catalog it came from.
type catalogRow struct {
	core.CatalogKitState
	cat core.Catalog
}

func (r catalogRow) status() string { return r.Describe(r.cat.Branch()) }

func (a *app) openCatalog(c core.KitCatalog, offline bool) (core.Catalog, []core.CatalogKit, []core.SkippedKit, error) {
	cat, err := core.OpenCatalog(c, a.catalogCacheDir())
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cat.Fetch(offline); err != nil {
		return nil, nil, nil, err
	}
	kits, skipped, err := cat.Kits()
	return cat, kits, skipped, err
}

type catalogResult struct {
	name    string
	rows    []catalogRow
	skipped []core.SkippedKit
	err     error
}

// scanCatalogs fetches cats all at once, keeps the kits keep accepts (all when keep is nil), and
// sets them against rk.yaml. Fetching and comparing take a few round trips per catalog, so a
// spinner runs meanwhile.
func (a *app) scanCatalogs(cats []core.KitCatalog, offline bool, keep func(core.CatalogKit) bool) []catalogResult {
	out := make([]catalogResult, len(cats))
	var names []string
	for _, c := range cats {
		names = append(names, c.Name)
	}
	title := "Fetching from remote catalogs: "
	if offline {
		title = "Reading cached catalogs: "
	}
	withSpinner(title+strings.Join(names, ", "), func() {
		var wg sync.WaitGroup
		for i, c := range cats {
			wg.Go(func() {
				res := catalogResult{name: c.Name}
				cat, kits, skipped, err := a.openCatalog(c, offline)
				res.skipped, res.err = skipped, err
				if err == nil {
					if keep != nil {
						kits = slices.DeleteFunc(kits, func(k core.CatalogKit) bool { return !keep(k) })
					}
					for _, s := range core.CatalogStates(a.reg, a.home, c.Name, cat, kits) {
						res.rows = append(res.rows, catalogRow{s, cat})
					}
				}
				out[i] = res
			})
		}
		wg.Wait()
	})
	return out
}

var faintStyle = lipgloss.NewStyle().Faint(true)

// withSpinner runs fn with a spinner and title on stderr, when stderr is a terminal.
func withSpinner(title string, fn func()) {
	if !term.IsTerminal(os.Stderr.Fd()) {
		fn()
		return
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		tick := time.NewTicker(80 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			fmt.Fprintf(os.Stderr, "\r%s %s…", frames[i%len(frames)], title)
			select {
			case <-stop:
				fmt.Fprint(os.Stderr, "\r\033[K")
				return
			case <-tick.C:
			}
		}
	}()
	fn()
	close(stop)
	<-stopped
}

func catalogCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "catalog",
		Short: "Search git repositories of kits, and add kits from them to remoteKits",
	}
	c.AddCommand(catalogAddCmd(), catalogLsCmd(), catalogRmCmd(), catalogSearchCmd())
	return c
}

func catalogAddCmd() *cobra.Command {
	var ref, dir string
	c := &cobra.Command{
		Use:   "add <name> <url> [--ref <branch>] [--dir <dir>]",
		Short: "Register a git repository of kits to search",
		Long: "Adds <name> to kitCatalogs in " + core.ConfigFile + " and fetches it into rk's cache.\n\n" +
			"The url is the repository's clone URL from any git host (git@gitlab.com:group/kits.git,\n" +
			"https://github.com/org/kits.git) or a git+ssh:// or git+https:// source. --ref sets the branch\n" +
			"the catalog follows, its default branch unless given; --dir searches only that folder.\n\n" +
			"No kit is added yet: pick them with rk kit catalog search.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := args[0]
			if err := core.ValidateCatalogName(name); err != nil {
				return err
			}
			if a.reg.KitCatalog(name) != nil {
				return fmt.Errorf("catalog %s is already in %s", name, a.configName())
			}
			src, err := core.ParseSource(args[1], ref, dir)
			if err != nil {
				return err
			}
			if !core.IsGitSource(src) {
				return fmt.Errorf("%s: a catalog is a git repository; add a registry kit with rk kit add-remote", args[1])
			}
			if src != strings.TrimSpace(args[1]) {
				done("Source", src)
			}
			entry := core.KitCatalog{Name: name, URL: src}
			var cat core.Catalog
			var kits []core.CatalogKit
			var skipped []core.SkippedKit
			withSpinner("Fetching from remote catalog: "+name, func() { cat, kits, skipped, err = a.openCatalog(entry, false) })
			if err != nil {
				return err
			}
			a.reg.KitCatalogs = append(a.reg.KitCatalogs, entry)
			if err := a.reg.Save(a.home); err != nil {
				return err
			}
			done("Catalog", fmt.Sprintf("%d kits on %s", len(kits), cat.Branch()))
			if len(skipped) > 0 {
				done("Left out", core.SkipSummary(skipped))
			}
			done("Registry", "added "+name+" to kitCatalogs")
			fmt.Println("\nPick kits from it with: rk kit catalog search --catalog " + name)
			return nil
		},
	}
	c.Flags().StringVar(&ref, "ref", "", "the branch the catalog follows, instead of the repository's default branch")
	c.Flags().StringVar(&dir, "dir", "", "search only this folder of the repository")
	return c
}

func catalogLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List kit catalogs, their kits and when rk last fetched them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			if len(a.reg.KitCatalogs) == 0 {
				fmt.Println("no kit catalogs; add one with rk kit catalog add <name> <url>")
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tURL\tBRANCH\tKITS\tFETCHED")
			for _, c := range a.reg.KitCatalogs {
				kits, branch, fetched := "-", "-", "never"
				if cat, list, _, err := a.openCatalog(c, true); err == nil {
					kits, branch = fmt.Sprint(len(list)), cat.Branch()
					if t := cat.Fetched(); !t.IsZero() {
						fetched = t.Format("2006-01-02 15:04")
					}
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", c.Name, c.URL, branch, kits, fetched)
			}
			return w.Flush()
		},
	}
}

func catalogRmCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:               "rm <name>",
		Short:             "Remove a kit catalog and its cache; kits added from it stay",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeCatalogs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			c := a.reg.KitCatalog(args[0])
			if c == nil {
				return fmt.Errorf("no kit catalog named %q in %s", args[0], a.configName())
			}
			if !yes {
				ok := false
				if err := ask(huh.NewConfirm().Title("Remove kit catalog " + c.Name + "?").
					Description(c.URL + "\nKits added from it stay in remoteKits, pinned as they are.").Value(&ok)); err != nil || !ok {
					return err
				}
			}
			name := c.Name
			a.reg.RemoveKitCatalog(name)
			if err := a.reg.Save(a.home); err != nil {
				return err
			}
			if err := os.RemoveAll(filepath.Join(a.catalogCacheDir(), name)); err != nil {
				fmt.Println(warnStyle.Render("could not remove its cache: " + err.Error()))
			}
			done("Registry", "removed catalog "+name)
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return c
}

func catalogSearchCmd() *cobra.Command {
	var catalog, agent string
	var offline, follow, list bool
	c := &cobra.Command{
		Use:   "search [query]",
		Short: "Find kits in the catalogs, and tick the ones to add or update",
		Long: "Fetches the catalogs and lists their mixin kits of schema version 3, with whether each is\n" +
			"new, added and up to date, changed since it was pinned, or following a branch. The words of\n" +
			"the query must all be in a kit's name, title or description.\n\n" +
			"Tick kits to add them to remoteKits, pinned to the commit just fetched (or with --follow,\n" +
			"following the catalog's branch), or to update a changed kit's pin and the definitions that\n" +
			"use it. A kit with a credential can be added as an account instead. With --list, or\n" +
			"without a terminal, search prints every kit and its status instead.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			cats := a.reg.KitCatalogs
			if catalog != "" {
				c := a.reg.KitCatalog(catalog)
				if c == nil {
					return fmt.Errorf("no kit catalog named %q in %s", catalog, a.configName())
				}
				cats = []core.KitCatalog{*c}
			}
			if len(cats) == 0 {
				return fmt.Errorf("no kit catalogs in %s; add one with rk kit catalog add <name> <url>", a.configName())
			}
			if agent != "" {
				if err := core.CheckAgent(agent); err != nil {
					return err
				}
			}
			query := strings.Join(args, " ")
			var rows []catalogRow
			for _, res := range a.scanCatalogs(cats, offline, func(k core.CatalogKit) bool {
				req := core.RequiredAgents(k.Requires)
				return k.MatchesQuery(query) && (agent == "" || len(req) == 0 || slices.Contains(req, agent))
			}) {
				if res.err != nil {
					fmt.Println(warnStyle.Render("Catalog: " + res.name + ": " + res.err.Error()))
					continue
				}
				if len(res.skipped) > 0 {
					fmt.Println(faintStyle.Render("Catalog: " + res.name + ": left out " + core.SkipSummary(res.skipped)))
				}
				rows = append(rows, res.rows...)
			}
			if len(rows) == 0 {
				fmt.Println("no kits match")
				return nil
			}
			if list || !stdinIsTerminal() {
				printCatalogRows(rows)
				return nil
			}
			var actionable []int
			nameW, statusW := 0, 0
			for i, r := range rows {
				if r.Status == core.CatalogNew || r.Status == core.CatalogChanged {
					actionable = append(actionable, i)
					nameW, statusW = max(nameW, len(r.Kit.Name)), max(statusW, len([]rune(r.status())))
				}
			}
			if len(actionable) == 0 {
				fmt.Println("nothing to add or update:")
				printCatalogRows(rows)
				return nil
			}
			var opts []huh.Option[int]
			for _, i := range actionable {
				r := rows[i]
				label := fmt.Sprintf("%-*s  %-*s  %s", nameW, r.Kit.Name, statusW, r.status(), r.Kit.DisplayName)
				if len(cats) > 1 {
					label += "  (" + r.Catalog + ")"
				}
				opts = append(opts, huh.NewOption(label, i))
			}
			desc := ""
			if n := len(rows) - len(actionable); n > 0 {
				desc = fmt.Sprintf("%d more already added or taken; --list shows every kit", n)
			}
			var picked []int
			if err := ask(huh.NewMultiSelect[int]().Title("Kits to add or update").Description(desc).Options(opts...).Filterable(true).Value(&picked)); err != nil {
				return err
			}
			var chosen []catalogRow
			for _, i := range picked {
				chosen = append(chosen, rows[i])
			}
			return a.applyCatalogRows(chosen, follow, cmd.Flags().Changed("follow"))
		},
	}
	c.Flags().StringVar(&catalog, "catalog", "", "search only this catalog")
	c.Flags().StringVar(&agent, "agent", "", "leave out kits that require another agent")
	c.Flags().BoolVar(&offline, "offline", false, "search the cache without fetching")
	c.Flags().BoolVar(&list, "list", false, "print every kit and its status instead of picking")
	c.Flags().BoolVar(&follow, "follow", false, "add kits following the catalog's branch instead of pinned to a commit")
	_ = c.RegisterFlagCompletionFunc("catalog", completeCatalogs)
	_ = c.RegisterFlagCompletionFunc("agent", completeAgents)
	return c
}

func printCatalogRows(rows []catalogRow) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tCATALOG\tVERSION\tREQUIRES\tSTATUS\tDESCRIPTION")
	for _, r := range rows {
		desc := r.Kit.Description
		if r.Kit.DisplayName != "" {
			desc = r.Kit.DisplayName
		}
		if len(desc) > 60 {
			desc = desc[:57] + "..."
		}
		req := strings.Join(r.Kit.Requires, ",")
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Kit.Name, r.Catalog, orDash(r.Kit.Version), orDash(req), r.status(), desc)
	}
	_ = w.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

const (
	addAsKit     = "kit"
	addAsAccount = "account"
)

// applyCatalogRows adds the new kits among rows to rk.yaml and re-pins the changed ones, then
// re-pins the definitions that use them. followSet says --follow was given, so rk doesn't ask.
func (a *app) applyCatalogRows(rows []catalogRow, follow, followSet bool) error {
	var adds, updates []catalogRow
	for _, r := range rows {
		if r.Status == core.CatalogChanged {
			updates = append(updates, r)
		} else {
			adds = append(adds, r)
		}
	}
	if len(adds) > 0 && !followSet {
		mode := "pin"
		if err := ask(huh.NewSelect[string]().Title("How should the new kits be pinned?").Options(
			huh.NewOption("Pin to the commit fetched now; rk kit update moves the pin", "pin"),
			huh.NewOption("Follow the catalog's branch; sbx gets it as it is at each create", "follow"),
		).Value(&mode)); err != nil {
			return err
		}
		follow = mode == "follow"
	}
	var afters []func()
	added := 0
	for _, r := range adds {
		k := r.Kit
		if a.reg.RemoteKit(k.Name) != nil || a.reg.RemoteIdentity(k.Name) != nil {
			fmt.Println(warnStyle.Render(k.Name + ": the name is taken by now; skipped"))
			continue
		}
		src, err := r.cat.Source(k, follow)
		if err != nil {
			return err
		}
		as := addAsKit
		if agent := k.Agent(); k.Credential && agent != "" {
			if err := ask(huh.NewSelect[string]().Title(k.Name+" declares a credential. Add it as").Options(
				huh.NewOption("a kit", addAsKit),
				huh.NewOption("a "+core.AccountLabel(agent)+", offered at rk new's account step", addAsAccount),
			).Value(&as)); err != nil {
				return err
			}
		}
		ensureAllowed(src, false)
		entry := core.RemoteKit{Name: k.Name, Source: src}
		if as == addAsAccount {
			entry.Agent = k.Agent()
			after, err := a.askIdentitySecret(k.Name, secretFlags{})
			if err != nil {
				return err
			}
			afters = append(afters, after)
		}
		a.reg.AddRemote(as == addAsAccount, entry)
		done("Added", k.Name+" as "+map[string]string{addAsKit: "a remote kit", addAsAccount: "a remote account"}[as])
		added++
	}
	var repinned []string
	for _, r := range updates {
		src, err := r.cat.Source(r.Kit, false)
		if err != nil {
			return err
		}
		a.reg.Repin(r.Registered.Name, src)
		repinned = append(repinned, src)
		done("Updated", r.Registered.Name+" ("+r.status()+")")
	}
	if added == 0 && len(repinned) == 0 {
		return nil
	}
	if err := a.reg.Save(a.home); err != nil {
		return err
	}
	done("Registry", "saved "+a.configName())
	for _, after := range afters {
		after()
	}
	if added > 0 {
		fmt.Println("\nrk new and rk configure offer the added kits.")
	}
	return a.repinDefinitions(repinned)
}

// repinDefinitions points the definitions that use any of srcs, at another ref, at srcs, and
// offers to recreate their sandboxes.
func (a *app) repinDefinitions(srcs []string) error {
	if len(srcs) == 0 {
		return nil
	}
	var users []core.Definition
	for _, d := range a.defs {
		touched := false
		for _, src := range srcs {
			data, changed, err := core.RepinKit(d, src, a.reg, a.home)
			if err != nil {
				fmt.Println(warnStyle.Render(d.Name + ": " + err.Error()))
				continue
			}
			if !changed {
				continue
			}
			if err := core.SaveDefinitionFile(d, data); err != nil {
				return err
			}
			touched = true
		}
		if touched {
			done("Re-pinned", d.Name+" ("+core.CollapseHome(d.File(), a.home)+")")
			users = append(users, d)
		}
	}
	if len(users) == 0 {
		return nil
	}
	existing, err := sbx.SandboxNames()
	if err != nil {
		fmt.Println("recreate the sandboxes that exist to use the new kits: rk recreate <name>")
		return nil
	}
	users = slices.DeleteFunc(users, func(d core.Definition) bool { return !existing[d.Name] })
	if len(users) == 0 || !stdinIsTerminal() {
		for _, d := range users {
			fmt.Println("recreate to use the new kits: rk recreate " + d.Name)
		}
		return nil
	}
	fmt.Println("\nExisting sandboxes keep the old kits until recreated:")
	for _, d := range users {
		fmt.Println("  -", d.Name)
	}
	ok, err := confirmRecreate(users)
	if err != nil || !ok {
		return err
	}
	for _, d := range users {
		if err := a.recreate(d, false); err != nil {
			return err
		}
	}
	return nil
}

func kitUpdateCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "update [name...]",
		Short: "Re-pin remote kits that changed in their catalog, and the definitions that use them",
		Long: "Fetches the catalog of each pinned remote kit and account, or of those named, and moves the\n" +
			"pin of each whose folder changed to the catalog's latest commit, in " + core.ConfigFile + " and\n" +
			"in the definitions that use it. Kits that follow a branch, or that come from no catalog,\n" +
			"are left as they are.",
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completeRemoteKits,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			all := append(append([]core.RemoteKit{}, a.reg.RemoteKits...), a.reg.RemoteIdentities...)
			want := map[string]bool{}
			for _, n := range args {
				if !slices.ContainsFunc(all, func(k core.RemoteKit) bool { return k.Name == n }) {
					return fmt.Errorf("no remote kit or account named %q in %s", n, a.configName())
				}
				want[n] = true
			}
			byCatalog := map[string]bool{}
			for _, k := range all {
				if len(want) > 0 && !want[k.Name] {
					continue
				}
				if c := a.reg.CatalogFor(k.Source); c != nil {
					byCatalog[c.Name] = true
				} else if len(want) > 0 {
					fmt.Println(k.Name + ": from no kit catalog; pin it with rk kit rm and rk kit add-remote --ref")
				}
			}
			var cats []core.KitCatalog
			for _, c := range a.reg.KitCatalogs {
				if byCatalog[c.Name] {
					cats = append(cats, c)
				}
			}
			var changed []catalogRow
			for _, res := range a.scanCatalogs(cats, false, nil) {
				if res.err != nil {
					fmt.Println(warnStyle.Render("Catalog: " + res.name + ": " + res.err.Error()))
					continue
				}
				for _, r := range res.rows {
					if r.Registered == nil || (len(want) > 0 && !want[r.Registered.Name]) {
						continue
					}
					switch r.Status {
					case core.CatalogChanged:
						changed = append(changed, r)
					case core.CatalogFollowing, core.CatalogUnknown:
						fmt.Println(r.Registered.Name + ": " + r.status())
					}
				}
			}
			if len(changed) == 0 {
				fmt.Println("no pinned kit changed")
				return nil
			}
			fmt.Println("Changed in their catalogs:")
			for _, r := range changed {
				fmt.Printf("  - %s: %s (%s)\n", r.Registered.Name, r.status(), r.Catalog)
			}
			if !yes {
				if !stdinIsTerminal() {
					return errors.New("run with --yes to update them")
				}
				ok := false
				if err := ask(huh.NewConfirm().Title("Update them, and the definitions that use them?").Value(&ok)); err != nil || !ok {
					return err
				}
			}
			return a.applyCatalogRows(changed, false, true)
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return c
}

func completeCatalogs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	a, err := load()
	if err != nil || len(args) > 0 && cmd.Name() == "rm" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, c := range a.reg.KitCatalogs {
		out = append(out, c.Name+"\t"+c.URL)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeRemoteKits(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, k := range append(append([]core.RemoteKit{}, a.reg.RemoteKits...), a.reg.RemoteIdentities...) {
		if !slices.Contains(args, k.Name) {
			out = append(out, k.Name+"\t"+k.Source)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}
