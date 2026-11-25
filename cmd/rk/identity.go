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
	"github.com/spf13/cobra"

	"rk/internal/core"
)

const defaultSetupTokenCmd = "npx -y @anthropic-ai/claude-code setup-token"

func identityCmd() *cobra.Command {
	c := &cobra.Command{
		Use:     "identity",
		Aliases: []string{"id"},
		Short:   "Create, list and remove Claude accounts (identity kits)",
	}
	c.AddCommand(identityCreateCmd(), identityLsCmd(), identityRmCmd())
	return c
}

func stdinIsTerminal() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func identityCreateCmd() *cobra.Command {
	var setupToken, force bool
	c := &cobra.Command{
		Use:   "create [name]",
		Short: "Create an identity kit for a Claude subscription and store its token in sbx",
		Long: "Writes <identityKits>/<name>/<name>.yaml and stores the subscription token with\n" +
			"sbx secret set <name>. The token comes from claude setup-token: paste it, or pass\n" +
			"--setup-token to run it here and capture the token. Sign in as the account that\n" +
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

			set := exec.Command("sbx", "secret", "set", name)
			set.Stdin = strings.NewReader(token)
			if out, err := set.CombinedOutput(); err != nil {
				fmt.Println(warnStyle.Render("could not store the secret: " + strings.TrimSpace(string(out))))
				fmt.Println("  run this and paste the token:  sbx secret set " + name)
			} else {
				done("Secret", "stored as sbx secret "+name)
			}

			if out, err := exec.Command("sbx", "kit", "inspect", filepath.Dir(path)).CombinedOutput(); err != nil {
				fmt.Println(warnStyle.Render("sbx kit inspect reported a problem:"))
				fmt.Println(indent(strings.TrimSpace(string(out))))
			}

			fmt.Println("\nrk new offers " + name + " at the Claude account step.")
			for _, r := range a.reg.Tenants {
				if len(r.Identities) > 0 {
					fmt.Printf("%s only allows %s; add %s to its identities in ~/%s to use it there.\n", r.Tenant, strings.Join(r.Identities, ", "), name, core.RegistryFile)
				}
			}
			return nil
		},
	}
	c.Flags().BoolVar(&setupToken, "setup-token", false, "run claude setup-token and capture the token")
	c.Flags().BoolVar(&force, "force", false, "overwrite an existing identity kit")
	return c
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
		Short: "List identity kits, whether their secret is stored and who uses them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			ids := core.ListIdentities(a.reg, a.home)
			if len(ids) == 0 {
				fmt.Println("no identities in " + core.CollapseHome(a.reg.IdentityKitsDir(a.home), a.home) + "; create one with rk identity create")
				return nil
			}
			secrets := existingSecrets()
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "IDENTITY\tDOMAIN\tSECRET\tUSED BY")
			for _, id := range ids {
				secret := "missing (sbx secret set " + id.Name + ")"
				if secrets == nil {
					secret = "unknown"
				} else if secrets[id.Name] {
					secret = "stored"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", id.Name, orNone(core.IdentityDomain(id.Path)), secret, orNone(strings.Join(a.identityUsers(id.Name), ", ")))
			}
			return w.Flush()
		},
	}
}

func identityRmCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:               "rm [name]",
		Short:             "Delete an identity kit and its sbx secret",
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
				return fmt.Errorf("no identity named %q in %s", name, core.CollapseHome(a.reg.IdentityKitsDir(a.home), a.home))
			}
			if users := a.identityUsers(name); len(users) > 0 {
				return fmt.Errorf("%s is still used by %s; remove it from those definitions first", name, strings.Join(users, ", "))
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
			if out, err := exec.Command("sbx", "secret", "rm", name).CombinedOutput(); err != nil {
				fmt.Println(warnStyle.Render("could not remove the sbx secret " + name + ": " + strings.TrimSpace(string(out))))
			} else {
				done("Secret", "removed "+name)
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return c
}
