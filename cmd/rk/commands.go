package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"rk/internal/core"
	"rk/internal/sbx"
)

func envCmd(sub, short string) *cobra.Command {
	return &cobra.Command{
		Use:                sub + " [name] [sbx flags] [-- args]",
		Short:              short,
		DisableFlagParsing: true,
		ValidArgsFunction:  completeSandboxes,
		RunE: func(cmd *cobra.Command, args []string) error {
			return envCommand(sub, args)
		},
	}
}

type envArgs struct {
	name  string
	all   bool
	flags []string
	rest  []string
	help  bool
}

func parseEnvArgs(args []string) envArgs {
	var e envArgs
	for i, a := range args {
		if a == "--" {
			e.rest = args[i:]
			break
		}
		switch {
		case a == "--all":
			e.all = true
		case a == "-h" || a == "--help":
			e.help = true
		case i == 0 && !strings.HasPrefix(a, "-"):
			e.name = a
		default:
			e.flags = append(e.flags, a)
		}
	}
	return e
}

func envCommand(sub string, args []string) error {
	e := parseEnvArgs(args)
	if e.help {
		fmt.Printf("usage: rk %s [name] [--all] [sbx env %s flags] [-- args]\n\nWithout a name, pick from the current tenant's sandboxes (--all for every tenant).\nOther flags are passed to sbx env %s.\n", sub, sub, sub)
		return nil
	}
	a, err := load()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(a.home, ".sbxenv.yaml")); err == nil {
		fmt.Fprintln(os.Stderr, "warning: ~/.sbxenv.yaml exists and is merged into every tenant's sandboxes; remove it")
	}
	d, err := a.resolve(e.name, e.all)
	if err != nil {
		return err
	}
	if sub == "run" || sub == "exec" {
		u := core.LoadUsage(a.usagePath)
		u.Touch(d.Name, time.Now())
		_ = u.Save(a.usagePath)
	}
	return sbx.Replace(sbx.EnvArgs(sub, e.flags, d.Dir, e.rest)...)
}

func editCmd() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:               "edit [name]",
		Short:             "Open a sandbox's sbxenv.yaml in $VISUAL, $EDITOR or nvim",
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
			return edit(d.File())
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	return c
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func lsCmd() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "ls",
		Short: "List sandbox definitions across all tenants",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			if asJSON {
				a.warnProblems()
				return printJSON(core.ListDefinitions(a.defs))
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTENANT\tWORKSPACE\tACCOUNT\tTEMPLATE")
			for _, d := range a.defs {
				ws := "-"
				if d.Workspace != "" {
					ws = core.CollapseHome(d.Workspace, a.home)
				}
				tpl := d.Template
				if tpl == "" {
					tpl = "-"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", d.Name, d.Tenant, ws, orNone(d.Identity), tpl)
			}
			w.Flush()
			a.warnProblems()
			return nil
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "print the definitions as JSON")
	return c
}

func pickCmd() *cobra.Command {
	var all, web bool
	c := &cobra.Command{
		Use:   "pick",
		Short: "Pick a sandbox, most recently used first, and print its name",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			if web {
				root := a.contextRoot()
				if root == nil {
					return fmt.Errorf("not inside a tenant folder and no default set in %s", a.configName())
				}
				d := a.webSandbox(*root)
				if d == nil {
					return fmt.Errorf("%s has no web sandbox; create one with rk new --kind web", root.Tenant)
				}
				fmt.Println(d.Name)
				return nil
			}
			d, err := a.pick(all)
			if err != nil {
				return err
			}
			fmt.Println(d.Name)
			return nil
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	c.Flags().BoolVar(&web, "web", false, "print the current tenant's web sandbox without prompting")
	return c
}

func whichCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "which <path>",
		Short: "Print the sandbox whose workspace contains path (deepest match)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			p, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			d := core.Which(a.defs, p)
			if d == nil {
				return fmt.Errorf("no sandbox mounts %s", p)
			}
			fmt.Println(d.Name)
			return nil
		},
	}
}

func doctorVersion(report func(bool, string)) {
	v, err := sbx.Version()
	switch {
	case err != nil:
		report(false, "sbx version ("+err.Error()+")")
	case sbx.Tested(v):
		report(true, "sbx "+v+" is a version rk is tested with")
	case sbx.Compare(v, sbx.MinTested) < 0:
		doctorNote("WARN", "sbx "+v+" is older than rk is tested with ("+sbx.TestedRange()+"); upgrade sbx")
	default:
		doctorNote("WARN", "sbx "+v+" is newer than rk is tested with ("+sbx.TestedRange()+")")
		fmt.Println("      from the rk repository: RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v")
		fmt.Println("      and if it passes, set MaxTested to " + v + " in internal/sbx/version.go")
	}
}

func existMark(label, path string) string {
	if _, err := os.Stat(path); err != nil {
		return label + " (missing)"
	}
	return label
}

func doctorCmd() *cobra.Command {
	var offline bool
	c := &cobra.Command{
		Use:   "doctor",
		Short: "Check tools, registry and definitions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			issues := 0
			report := func(ok bool, msg string) {
				mark := "ok  "
				if !ok {
					mark = "FAIL"
					issues++
				}
				fmt.Printf("%s %s\n", mark, msg)
			}
			for _, tool := range []string{"sbx", "git", "docker"} {
				_, err := lookPath(tool)
				report(err == nil, "found "+tool)
			}
			ed := editor()
			_, err := lookPath(ed[0])
			report(err == nil, "found editor "+ed[0]+" ($VISUAL, $EDITOR or nvim)")
			if sbx.Available() {
				doctorVersion(report)
			}
			a, err := load()
			if err != nil {
				report(false, err.Error())
				return errors.New("doctor found problems")
			}
			a.doctorConfigFile()
			_, err = os.Stat(filepath.Join(a.home, ".sbxenv.yaml"))
			report(err != nil, "~/.sbxenv.yaml is absent")
			report(len(a.reg.Tenants) > 0, fmt.Sprintf("%d tenant(s) registered in %s", len(a.reg.Tenants), a.configName()))
			report(a.reg.Default != "", "default tenant set (default: in "+a.configName()+")")
			for _, r := range a.reg.Tenants {
				report(core.ValidateRoot(a.reg, r, a.home) == nil, fmt.Sprintf("%s: folders do not overlap other tenants", r.Tenant))
				for _, p := range []string{r.WorkspacesDir(a.home), r.DefinitionsDir(a.home)} {
					_, err := os.Stat(p)
					report(err == nil, fmt.Sprintf("%s: %s exists", r.Tenant, core.CollapseHome(p, a.home)))
				}
			}
			if len(core.ListIdentities(a.reg, a.home)) > 0 {
				if secrets, err := sbx.GlobalSecretNames(); err != nil {
					report(false, "list sbx secrets ("+err.Error()+")")
				} else {
					report(!secrets["anthropic"], "no global anthropic secret (it sends a second auth header next to an identity's; remove it with sbx secret rm anthropic)")
				}
			}
			a.doctorRemotes(offline, report)
			broken := core.BrokenKitLinks(a.reg.SharedKitsDir(a.home))
			report(len(broken) == 0, "no broken kit links in "+core.CollapseHome(a.reg.SharedKitsDir(a.home), a.home))
			for _, b := range broken {
				fmt.Println("      " + b + " (run rk setup from the rk repository)")
			}
			if missing := a.missingDefaultKits(); len(a.reg.Defaults.Kits) > 0 {
				report(len(missing) == 0, "every kit in defaults.kits exists")
				for _, m := range missing {
					fmt.Println("      " + m)
				}
			}
			report(len(a.problems) == 0, fmt.Sprintf("%d valid definition(s)", len(a.defs)))
			for _, p := range a.problems {
				fmt.Println("     ", p)
			}
			if issues > 0 {
				return errors.New("doctor found problems")
			}
			return nil
		},
	}
	c.Flags().BoolVar(&offline, "offline", false, "skip network checks of git kit sources")
	return c
}

// missingDefaultKits are the defaults.kits names that no tenant can use.
func (a *app) missingDefaultKits() []string {
	known := map[string]bool{}
	for _, r := range a.reg.Tenants {
		for _, k := range core.AvailableKitsWithRemote(a.reg, r, a.home) {
			known[k.Name] = true
		}
	}
	var missing []string
	for _, kind := range slices.Sorted(maps.Keys(a.reg.Defaults.Kits)) {
		for _, n := range a.reg.Defaults.Kits[kind] {
			if !known[n] {
				missing = append(missing, fmt.Sprintf("defaults.kits.%s: no kit named %s", kind, n))
			}
		}
	}
	return missing
}

// doctorConfigFile says which config file rk reads, and points out the legacy ~/.rk.yaml.
func (a *app) doctorConfigFile() {
	legacy := core.LegacyConfigPath(a.home)
	xdg := core.ConfigPath(a.home, a.configHome)
	_, legacyErr := os.Stat(legacy)
	switch {
	case a.reg.Path() == legacy:
		doctorNote("WARN", "config is "+a.configName()+"; move it to the standard place:\n"+
			"      mkdir -p "+core.CollapseHome(filepath.Dir(xdg), a.home)+" && mv "+a.configName()+" "+core.CollapseHome(xdg, a.home))
	case legacyErr == nil:
		doctorNote("WARN", core.CollapseHome(legacy, a.home)+" is ignored because "+a.configName()+" exists; delete it")
	default:
		fmt.Println("ok   config is " + a.configName())
	}
}
