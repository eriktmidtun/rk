package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rk/internal/core"
	"github.com/eriktmidtun/rk/internal/sbx"
)

const defaultSetupTokenCmd = "npx -y @anthropic-ai/claude-code setup-token"

func identityCmd() *cobra.Command {
	c := &cobra.Command{
		Use:     "identity",
		Aliases: []string{"id"},
		Short:   "Create, list and remove accounts (identity kits)",
	}
	c.AddCommand(identityCreateCmd(), addRemoteCmd(true), identityLsCmd(), identityTestCmd(), identityRmCmd())
	return c
}

func stdinIsTerminal() bool { return term.IsTerminal(os.Stdin.Fd()) }

func identityCreateCmd() *cobra.Command {
	var setupToken, force bool
	var sf secretFlags
	c := &cobra.Command{
		Use:   "create [name]",
		Short: "Create an identity kit for a Claude subscription",
		Long: "Writes <identityKits>/<name>/<name>.yaml. The subscription token comes from\n" +
			"claude setup-token and is either stored now with sbx secret set <name>, or read by sbx\n" +
			"from a password manager: --secret-ref op://… or --secret-command '<cmd>' saves that as the identity's\n" +
			"default in rk.yaml, and rk new copies it into each definition's secrets block.\n" +
			"--setup-token runs setup-token here and captures the token. Sign in as the account that\n" +
			"should pay for this identity. Set RK_SETUP_TOKEN_CMD to change the command.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			dir := a.reg.IdentityKitsDir(a.home)
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			validName := func(n string) error {
				if err := core.ValidateIdentityName(n); err != nil {
					return err
				}
				if _, err := os.Stat(filepath.Join(dir, n)); err == nil && !force {
					return fmt.Errorf("%s already exists (--force overwrites it)", n)
				}
				if a.reg.RemoteIdentity(n) != nil || a.reg.RemoteKit(n) != nil {
					return fmt.Errorf("%s is a remote kit in %s; pick another name", n, a.configName())
				}
				return nil
			}
			if name == "" {
				if err := ask(huh.NewInput().Title("Identity name").
					Description("Used as the kit name, folder name and sbx secret name.").
					Placeholder("acme-max").Value(&name).Validate(validName)); err != nil {
					return err
				}
			}
			if err := validName(name); err != nil {
				return err
			}
			done("Identity", name)

			kind := secretGlobal
			var source core.SecretSource
			pipedToken := !stdinIsTerminal() && sf.ref == "" && sf.command == ""
			if !setupToken && !pipedToken {
				if kind, source, err = chooseSecretSource(sf, true, true, "Where does the secret come from?"); err != nil {
					return err
				}
			}
			if kind == secretNew {
				copied := newTokenToClipboard()
				kind, source, err = chooseSecretSource(sf, false, false, "Saved it? Where does sbx read it from?")
				if copied {
					if copyToClipboard("") == nil {
						done("Clipboard", "cleared")
					} else {
						fmt.Println(warnStyle.Render("could not clear the clipboard; the token is still on it"))
					}
				}
				if err != nil {
					return err
				}
			}
			if kind != secretGlobal {
				path, err := core.WriteIdentityKit(dir, name, force)
				if err != nil {
					return err
				}
				done("Kit", core.CollapseHome(path, a.home))
				if kind != secretLater {
					a.reg.SetIdentitySecret(name, source)
					if err := a.reg.Save(a.home); err != nil {
						return err
					}
					done("Secret", source.Describe()+" (default in "+a.configName()+")")
				} else {
					fmt.Println("No secret yet: rk new offers " + name + " once it has one (sbx secret set " + name + ", or rk identity create --force with --secret-ref/--secret-command).")
				}
				a.inspectKit(path)
				a.afterIdentity(name)
				return nil
			}

			token := ""
			if setupToken {
				token, err = runSetupToken()
				if err != nil {
					fmt.Println(warnStyle.Render("could not capture a token: " + err.Error()))
				}
			}
			if token == "" {
				token, err = promptToken()
				if err != nil {
					return err
				}
			}
			token = core.NormalizeToken(token)
			if err := core.CheckToken(token); err != nil {
				return err
			}
			done("Token", "accepted")

			path, err := core.WriteIdentityKit(dir, name, force)
			if err != nil {
				return err
			}
			done("Kit", core.CollapseHome(path, a.home))

			if err := sbx.SetSecret(name, token); err != nil {
				fmt.Println(warnStyle.Render("could not store the secret: " + err.Error()))
				fmt.Println("  run this and paste the token:  sbx secret set " + name)
			} else {
				done("Secret", "stored as sbx secret "+name)
			}

			a.inspectKit(path)
			a.afterIdentity(name)
			return nil
		},
	}
	c.Flags().BoolVar(&setupToken, "setup-token", false, "run claude setup-token and capture the token")
	c.Flags().BoolVar(&force, "force", false, "overwrite an existing identity kit")
	sf.register(c, true)
	return c
}

// newTokenToClipboard runs setup-token and copies the token, so it can be saved in a password manager
// without being shown on screen. It reports whether the clipboard now holds the token.
func newTokenToClipboard() bool {
	token, err := runSetupToken()
	if err == nil {
		token = core.NormalizeToken(token)
		err = core.CheckToken(token)
	}
	if err != nil {
		fmt.Println(warnStyle.Render("could not capture a token: " + err.Error()))
		fmt.Println("  run claude setup-token yourself and save the token in your password manager.")
		return false
	}
	if err := copyToClipboard(token); err != nil {
		fmt.Println(warnStyle.Render("could not copy the token: " + err.Error()))
		return false
	}
	done("Token", "copied to the clipboard; save it in your password manager now")
	return true
}

func (a *app) inspectKit(path string) {
	if err := sbx.InspectKit(filepath.Dir(path)); err != nil {
		fmt.Println(warnStyle.Render("sbx kit inspect reported a problem:"))
		fmt.Println(indent(err.Error()))
	}
}

func (a *app) afterIdentity(name string) {
	fmt.Println("\nrk new offers " + name + " at the " + core.AccountLabel(core.DefaultAgent) + " step.")
	for _, r := range a.reg.Tenants {
		if len(r.Identities) > 0 {
			fmt.Printf("%s only allows %s; add %s to its identities in %s to use it there.\n", r.Tenant, strings.Join(r.Identities, ", "), name, a.configName())
		}
	}
}

func promptToken() (string, error) {
	if !stdinIsTerminal() {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no token on stdin")
		}
		return line, nil
	}
	setupCmd := os.Getenv("RK_SETUP_TOKEN_CMD")
	if setupCmd == "" {
		setupCmd = defaultSetupTokenCmd
	}
	token := ""
	err := ask(huh.NewInput().Title("Subscription token").
		Description("Run " + setupCmd + " signed in as the account that should pay, then paste the token.").
		EchoMode(huh.EchoModePassword).Value(&token))
	return token, err
}

// setup-token needs a real terminal for its login, so it runs under script(1),
// which records the session to a file the token is read back from.
func runSetupToken() (string, error) {
	if !stdinIsTerminal() {
		return "", errors.New("no terminal to run the login in")
	}
	setupCmd := os.Getenv("RK_SETUP_TOKEN_CMD")
	if setupCmd == "" {
		setupCmd = defaultSetupTokenCmd
	}
	f, err := os.CreateTemp("", "rk-setup-token-")
	if err != nil {
		return "", err
	}
	f.Close()
	defer os.Remove(f.Name())

	fmt.Println("Running " + setupCmd)
	fmt.Println("Sign in as the account that should pay for this identity.")
	var c *exec.Cmd
	if out, _ := exec.Command("script", "--version").CombinedOutput(); strings.Contains(string(out), "util-linux") {
		c = exec.Command("script", "-q", "-c", setupCmd, f.Name())
	} else {
		c = exec.Command("script", "-q", f.Name(), "sh", "-c", setupCmd)
	}
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	_ = c.Run()
	out, err := os.ReadFile(f.Name())
	if err != nil {
		return "", err
	}
	token := core.ExtractToken(string(out))
	if token == "" {
		return "", errors.New("no sk-ant-oat token in the output")
	}
	return token, nil
}

func (a *app) identityUsers(name string) []string {
	var users []string
	for _, d := range a.defs {
		if d.Identity == name {
			users = append(users, d.Name)
		}
	}
	return users
}

func identityLsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List identity kits, their agent, whether their secret is stored and who uses them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			ids := core.ListIdentities(a.reg, a.home)
			if len(ids) == 0 {
				fmt.Println("no identities in " + core.CollapseHome(a.reg.IdentityKitsDir(a.home), a.home) + "; create one with rk identity create or rk identity add-remote")
				return nil
			}
			secrets, err := sbx.GlobalSecretNames()
			if err != nil {
				fmt.Fprintln(os.Stderr, "warning: could not list sbx secrets:", err)
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "IDENTITY\tAGENT\tDOMAIN OR SOURCE\tSECRET\tUSED BY")
			for _, id := range ids {
				where := core.IdentityDomain(id.Path)
				if id.Remote() {
					where = id.Source
				}
				agent := id.Agent
				if agent == "" {
					agent = "? (kit requires no agent)"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", id.Name, agent, orNone(where), a.secretStatus(id.Name, secrets), orNone(strings.Join(a.identityUsers(id.Name), ", ")))
			}
			return w.Flush()
		},
	}
}

func (a *app) secretStatus(name string, secrets map[string]bool) string {
	var parts []string
	if s, ok := a.reg.IdentitySecrets[name]; ok {
		parts = append(parts, s.Describe())
	}
	switch {
	case secrets == nil:
		parts = append(parts, "global unknown")
	case secrets[name]:
		parts = append(parts, "global")
	}
	if len(parts) == 0 {
		return "missing"
	}
	return strings.Join(parts, ", ")
}

func identityRmCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:               "rm [name]",
		Short:             "Delete an identity kit and its sbx secret, or unregister a remote identity",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeIdentities,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			ids := core.ListIdentities(a.reg, a.home)
			name := ""
			if len(args) == 1 {
				name = args[0]
			} else {
				if len(ids) == 0 {
					return errors.New("no identities to remove")
				}
				var opts []huh.Option[string]
				for _, id := range ids {
					opts = append(opts, huh.NewOption(id.Name, id.Name))
				}
				if err := ask(huh.NewSelect[string]().Title("Identity to remove").Options(opts...).Value(&name)); err != nil {
					return err
				}
			}
			id := core.FindIdentity(ids, name)
			if id == nil {
				return fmt.Errorf("no identity named %q in %s or %s", name, core.CollapseHome(a.reg.IdentityKitsDir(a.home), a.home), a.configName())
			}
			if users := a.identityUsers(name); len(users) > 0 {
				return fmt.Errorf("%s is still used by %s; remove it from those definitions first", name, strings.Join(users, ", "))
			}
			if id.Remote() {
				return a.removeRemoteIdentity(*id, yes)
			}
			if !yes {
				ok := false
				if err := ask(huh.NewConfirm().
					Title("Delete identity " + name + "?").
					Description("Removes " + core.CollapseHome(id.Path, a.home) + " and the sbx secret " + name + ".\nSandboxes already created with it keep working until recreated.").
					Value(&ok)); err != nil || !ok {
					return err
				}
			}
			if err := os.RemoveAll(id.Path); err != nil {
				return err
			}
			done("Kit", "removed "+core.CollapseHome(id.Path, a.home))
			if _, ok := a.reg.IdentitySecrets[name]; ok {
				delete(a.reg.IdentitySecrets, name)
				if err := a.reg.Save(a.home); err != nil {
					return err
				}
				done("Default", "removed the secret default from "+a.configName())
			}
			if err := sbx.RemoveSecret(name); err != nil {
				fmt.Println(warnStyle.Render("could not remove the sbx secret " + name + ": " + err.Error()))
			} else {
				done("Secret", "removed "+name)
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return c
}

// removeRemoteIdentity unregisters it. The global secret may be used outside rk, so removing it is
// offered but off by default.
func (a *app) removeRemoteIdentity(id core.Identity, yes bool) error {
	if !yes {
		ok := false
		if err := ask(huh.NewConfirm().Title("Unregister remote identity " + id.Name + "?").
			Description("Removes it and its secret default from " + a.configName() + ".\n" + id.Source).
			Value(&ok)); err != nil || !ok {
			return err
		}
	}
	a.reg.RemoveRemote(true, id.Name)
	if err := a.reg.Save(a.home); err != nil {
		return err
	}
	done("Registry", "removed "+id.Name)
	secrets, err := sbx.GlobalSecretNames()
	if err != nil {
		fmt.Println(warnStyle.Render("could not list sbx secrets, so a global " + id.Name + " secret is left alone: " + err.Error()))
	}
	if secrets[id.Name] && !yes {
		rm := false
		if err := ask(huh.NewConfirm().Title("Also remove the global sbx secret " + id.Name + "?").
			Description("Keep it if anything outside rk uses it.").Value(&rm)); err != nil {
			return err
		}
		if rm {
			if err := sbx.RemoveSecret(id.Name); err != nil {
				fmt.Println(warnStyle.Render("could not remove the sbx secret " + id.Name + ": " + err.Error()))
			} else {
				done("Secret", "removed "+id.Name)
			}
		}
	}
	return nil
}
