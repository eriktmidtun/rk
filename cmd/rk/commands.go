package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
		u := core.LoadUsage(a.home)
		u.Touch(d.Name, time.Now())
		_ = u.Save(a.home)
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
					return fmt.Errorf("not inside a tenant folder and no default set in ~/%s", core.RegistryFile)
				}
				name := core.DefaultName(core.KindWeb, *root)
				if core.Find(a.defs, name) == nil {
					return fmt.Errorf("no %s definition; run rk init %s", name, root.Tenant)
				}
				fmt.Println(name)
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
	c.Flags().BoolVar(&web, "web", false, "print the current tenant's claude-web sandbox without prompting")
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

func tenantsCmd() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "tenants",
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
				fmt.Println("no tenants registered; run rk init <tenant>")
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "TENANT\tPROJECTS\tSBX")
			for _, r := range a.reg.Tenants {
				name := r.Tenant
				if r.Default {
					name += " (default)"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\n", name, existMark(r.Projects, r.ProjectsDir(a.home)), existMark(r.Sbx, r.SbxDir(a.home)))
			}
			return w.Flush()
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "print the tenants as JSON")
	return c
}

func doctorVersion(report func(bool, string)) {
	v, err := sbx.Version()
	switch {
	case err != nil:
		report(false, "sbx version ("+err.Error()+")")
	case sbx.Tested(v):
		report(true, "sbx "+v+" is a version rk is tested with")
	default:
		tested := "none yet"
		if len(sbx.TestedVersions) > 0 {
			tested = strings.Join(sbx.TestedVersions, ", ")
		}
		doctorNote("WARN", "sbx "+v+" is not a version rk is tested with (tested: "+tested+")")
		fmt.Println("      from the rk repository: RK_SBX_CONTRACT=1 go test ./internal/sbx -run Contract -v")
		fmt.Println("      and if it passes, add " + v + " to TestedVersions in internal/sbx/version.go")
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
			_, err = os.Stat(filepath.Join(a.home, ".sbxenv.yaml"))
			report(err != nil, "~/.sbxenv.yaml is absent")
			report(len(a.reg.Tenants) > 0, fmt.Sprintf("%d tenant(s) registered in ~/%s", len(a.reg.Tenants), core.RegistryFile))
			report(a.reg.Default != "", "default tenant set (default: in ~/"+core.RegistryFile+")")
			for _, r := range a.reg.Tenants {
				report(core.ValidateRoot(a.reg, r, a.home) == nil, fmt.Sprintf("%s: folders do not overlap other tenants", r.Tenant))
				for _, p := range []string{r.ProjectsDir(a.home), r.SbxDir(a.home)} {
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
			broken := core.BrokenKitLinks(core.SharedKitsDir(a.home))
			report(len(broken) == 0, "no broken kit links in ~/.sbx/kits")
			for _, b := range broken {
				fmt.Println("      " + b + " (run rk setup from the rk repository)")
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
