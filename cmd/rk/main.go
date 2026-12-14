package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rk/internal/core"
	"github.com/eriktmidtun/rk/internal/release"
)

type app struct {
	home string
	reg  *core.Registry
	// usagePath is the state file recording when each sandbox was last used.
	usagePath string
	// configHome is $XDG_CONFIG_HOME, or "" when it doesn't apply.
	configHome string
	defs       []core.Definition
	problems   []error
}

// dirs are the home folder, $XDG_CONFIG_HOME and $XDG_STATE_HOME. With RK_HOME set, the XDG
// variables are ignored so a scratch home never reaches the real files.
func dirs() (home, configHome, stateHome string, err error) {
	home = os.Getenv("RK_HOME")
	if home != "" {
		return home, "", "", nil
	}
	home, err = os.UserHomeDir()
	return home, os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_STATE_HOME"), err
}

func load() (*app, error) {
	home, configHome, stateHome, err := dirs()
	if err != nil {
		return nil, err
	}
	reg, err := core.LoadRegistryFrom(core.RegistryPath(home, configHome))
	if err != nil {
		return nil, fmt.Errorf("%w\nfix it with: rk config", err)
	}
	defs, problems := core.Scan(reg, home)
	return &app{home: home, reg: reg, defs: defs, problems: problems, usagePath: core.UsagePath(home, stateHome), configHome: configHome}, nil
}

func (a *app) contextRoot() *core.Root {
	if r := a.cwdRoot(); r != nil {
		return r
	}
	return a.reg.DefaultRoot()
}

func (a *app) cwdRoot() *core.Root {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}
	return a.reg.RootForPath(cwd, a.home)
}

func (a *app) warnProblems() {
	for _, p := range a.problems {
		fmt.Fprintln(os.Stderr, "warning:", p)
	}
}

func (a *app) resolve(name string, all bool) (*core.Definition, error) {
	if name != "" {
		if d := core.Find(a.defs, name); d != nil {
			return d, nil
		}
		a.warnProblems()
		return nil, fmt.Errorf("no valid definition named %q (see rk ls / rk doctor)", name)
	}
	return a.pick(all)
}

func (a *app) pick(all bool) (*core.Definition, error) {
	candidates := a.defs
	title := "Sandbox"
	if root := a.cwdRoot(); root != nil && !all {
		candidates = core.ForTenant(a.defs, root.Tenant)
		title = "Sandbox (" + root.Tenant + ", --all for every tenant)"
	}
	candidates = append([]core.Definition(nil), candidates...)
	core.LoadUsage(a.usagePath).Sort(candidates)
	if len(candidates) == 0 {
		a.warnProblems()
		return nil, errors.New("no sandbox definitions found; create one with rk new or rk tenants new")
	}
	var opts []huh.Option[int]
	for i, d := range candidates {
		label := d.Name
		if d.Workspace != "" {
			label += "  " + core.CollapseHome(d.Workspace, a.home)
		} else {
			label += "  (no workspace)"
		}
		opts = append(opts, huh.NewOption(label, i))
	}
	var choice int
	err := huh.NewForm(huh.NewGroup(
		huh.NewSelect[int]().Title(title).Options(opts...).Filtering(true).Value(&choice),
	)).WithOutput(os.Stderr).Run()
	if err != nil {
		return nil, err
	}
	return &candidates[choice], nil
}

func execve(name string, args ...string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	return syscall.Exec(path, append([]string{name}, args...), os.Environ())
}

// editor is $VISUAL, then $EDITOR, then nvim, split into words so "code -w" works.
func editor() []string {
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(os.Getenv(v)); len(f) > 0 {
			return f
		}
	}
	return []string{"nvim"}
}

func editorName() string { return filepath.Base(editor()[0]) }

func edit(file string) error {
	ed := editor()
	return execve(ed[0], append(ed[1:], file)...)
}

func runAttached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// suggestCommand catches a mistyped command before rk tries to run it as a sandbox: rk lss.
func suggestCommand(root *cobra.Command, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return nil
	}
	if root.SuggestionsMinimumDistance <= 0 {
		root.SuggestionsMinimumDistance = 2
	}
	suggestions := root.SuggestionsFor(args[0])
	if len(suggestions) == 0 {
		return nil
	}
	if a, err := load(); err == nil && core.Find(a.defs, args[0]) != nil {
		return nil
	}
	return fmt.Errorf("%q is neither a command nor a sandbox; did you mean rk %s?", args[0], strings.Join(suggestions, " or rk "))
}

// suggestSubcommands makes a command group such as rk identity fail on an unknown subcommand,
// with a suggestion, instead of printing its help and exiting 0.
func suggestSubcommands(c *cobra.Command) {
	for _, sub := range c.Commands() {
		suggestSubcommands(sub)
	}
	if !c.HasParent() || !c.HasSubCommands() || c.Runnable() {
		return
	}
	c.Args = cobra.ArbitraryArgs
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if cmd.SuggestionsMinimumDistance <= 0 {
			cmd.SuggestionsMinimumDistance = 2
		}
		path := cmd.CommandPath()
		if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
			return fmt.Errorf("%s has no command %q; did you mean %s %s?", path, args[0], path, strings.Join(s, " or "+path+" "))
		}
		return fmt.Errorf("%s has no command %q; see %s --help", path, args[0], path)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "rk",
		Short: "Run Docker Sandboxes per client: each tenant's sandboxes, folders and accounts stay apart",
		Long: "Run Docker Sandboxes per client: each tenant's sandboxes, folders and accounts stay apart.\n\n" +
			"rk finds, creates and runs sbx definitions (sbxenv.yaml) from any folder. Run rk with no\n" +
			"arguments to pick a sandbox of the tenant you are in and attach to it.\n\n" +
			"Docs: https://github.com/eriktmidtun/rk#readme",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
				return cmd.Help()
			}
			if len(args) == 1 && (args[0] == "-v" || args[0] == "--version") {
				fmt.Println("rk " + release.Current().String())
				return nil
			}
			if err := suggestCommand(cmd, args); err != nil {
				return err
			}
			return envCommand("run", args)
		},
		Args:               cobra.ArbitraryArgs,
		ValidArgsFunction:  completeSandboxes,
		DisableFlagParsing: true,
	}
	root.AddCommand(
		envCmd("run", "Create the sandbox if needed and attach (sbx env run)"),
		envCmd("plan", "Show what sbx env run would change"),
		envCmd("create", "Create the sandbox without attaching"),
		rmCmd(),
		envCmd("exec", "Run a command in the sandbox: rk exec <name> -- <cmd>"),
		editCmd(), configureCmd(), lsCmd(), pickCmd(), whichCmd(), newCmd(), tenantsCmd(), configCmd(), networkCmd(), versionCmd(), doctorCmd(), templateCmd(), recreateCmd(), setupCmd(), identityCmd(), kitCmd(), shellCmd(),
	)
	suggestSubcommands(root)
	return root
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			os.Exit(130)
		}
		fmt.Fprintln(os.Stderr, "rk:", err)
		os.Exit(1)
	}
}

// configName is the config file in use, as ~/… for messages.
func (a *app) configName() string { return core.CollapseHome(a.reg.Path(), a.home) }
