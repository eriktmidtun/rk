package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rk/internal/core"
	"github.com/eriktmidtun/rk/internal/sbx"
)

const reachTimeout = 10 * time.Second

// ensureAllowed asks before widening kit.allowedSources. The setting is replaced as a whole, so the
// current list is read first and the new entry appended to it.
func ensureAllowed(src string, org bool) {
	list, err := sbx.AllowedSources()
	entry := core.AllowEntry(src, org)
	if err != nil {
		fmt.Println(warnStyle.Render("could not read kit.allowedSources: " + err.Error()))
		fmt.Println("  sbx refuses the kit until a kit.allowedSources entry covers " + entry + "; add it with sbx settings set kit.allowedSources")
		return
	}
	if by := core.AllowedBy(list, src); by != "" {
		done("Allowlist", "already covered by "+by)
		return
	}
	next := append(append([]string{}, list...), entry)
	ok := false
	if err := ask(huh.NewConfirm().
		Title("Allow sbx to load kits from " + entry + "?").
		Description("kit.allowedSources is now " + jsonList(list) + "\nand becomes " + jsonList(next) + ".").
		Value(&ok)); err != nil || !ok {
		fmt.Println(warnStyle.Render("not allowlisted; sbx refuses this kit until kit.allowedSources covers " + entry))
		return
	}
	if err := sbx.SetAllowedSources(next); err != nil {
		fmt.Println(warnStyle.Render("could not update kit.allowedSources: " + err.Error()))
		fmt.Println("  run: sbx settings set kit.allowedSources '" + jsonList(next) + "'")
		return
	}
	done("Allowlist", "added "+entry)
}

func jsonList(l []string) string {
	if l == nil {
		l = []string{}
	}
	b, _ := json.Marshal(l)
	return string(b)
}

type secretFlags struct {
	ref, command, refresh string
}

// register adds the --secret-* flags, and their old names as deprecated aliases. legacyRef is
// false where --ref means something else, such as the git ref of add-remote.
func (f *secretFlags) register(c *cobra.Command, legacyRef bool) {
	c.Flags().StringVar(&f.ref, "secret-ref", "", "default secret reference, such as op://Vault/Item/credential")
	c.Flags().StringVar(&f.command, "secret-command", "", "default host command whose output is the secret, such as bw get password item")
	c.Flags().StringVar(&f.refresh, "secret-refresh", "", "how often sbx resolves the secret's ref or command again: on-demand or a duration like 55m")
	old := map[string]*string{"command": &f.command, "refresh": &f.refresh}
	if legacyRef {
		old["ref"] = &f.ref
	}
	for name, v := range old {
		c.Flags().StringVar(v, name, "", "")
		_ = c.Flags().MarkDeprecated(name, "use --secret-"+name)
	}
}

const (
	secretGlobal  = "global"
	secretRef     = "ref"
	secretCommand = "command"
	secretLater   = "later"
	secretNew     = "new"
)

func chooseSecretSource(f secretFlags, allowGlobal, offerNew bool, title string) (string, core.SecretSource, error) {
	s := core.SecretSource{Ref: f.ref, Command: f.command, Refresh: f.refresh}
	switch {
	case f.ref != "" && f.command != "":
		return "", s, errors.New("pass --secret-ref or --secret-command, not both")
	case f.ref != "":
		return secretRef, s, nil
	case f.command != "":
		return secretCommand, s, nil
	case !stdinIsTerminal():
		return secretLater, s, nil
	}
	kind := secretRef
	var opts []huh.Option[string]
	if offerNew {
		kind = secretNew
		opts = append(opts, huh.NewOption("Create a new token now and copy it to the clipboard, to save in a password manager", secretNew))
	}
	opts = append(opts,
		huh.NewOption("Password manager reference (op://…), resolved by sbx", secretRef),
		huh.NewOption("Host command whose output is the secret (bw, Proton Pass, …)", secretCommand),
	)
	if allowGlobal {
		opts = append(opts, huh.NewOption("Store it now as a global sbx secret", secretGlobal))
	}
	opts = append(opts, huh.NewOption("Decide later", secretLater))
	if err := ask(huh.NewSelect[string]().Title(title).Options(opts...).Value(&kind)); err != nil {
		return "", s, err
	}
	switch kind {
	case secretRef:
		if err := ask(huh.NewInput().Title("Reference").Placeholder("op://Vault/Item/credential").Value(&s.Ref).
			Validate(nonEmpty)); err != nil {
			return "", s, err
		}
	case secretCommand:
		if err := ask(huh.NewInput().Title("Command").Placeholder("bw get password claude-work").Value(&s.Command).
			Validate(nonEmpty)); err != nil {
			return "", s, err
		}
	}
	return kind, s, nil
}

func nonEmpty(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("required")
	}
	return nil
}

func addRemoteCmd(identity bool) *cobra.Command {
	var org bool
	var agent, ref, dir string
	var sf secretFlags
	what, list := "a kit", "remoteKits"
	if identity {
		what, list = "an identity", "remoteIdentities"
	}
	c := &cobra.Command{
		Use:   "add-remote <name> <source> [--ref <ref>] [--dir <dir>]",
		Short: "Register " + what + " that sbx loads from git or a registry",
		Long: "Adds <name> to " + list + " in " + core.ConfigFile + " so rk new offers it.\n\n" +
			"The source is a clone URL as GitHub's Clone button gives it (git@github.com:org/repo.git or\n" +
			"https://github.com/org/repo.git), a git+ssh:// or git+https:// source, or a registry reference.\n" +
			"rk stores a git source in sbx's form, git+ssh://git@github.com/org/repo.git#ref=v1&dir=kits/x:\n" +
			"--ref pins a branch, tag or commit, and --dir picks the kit's folder in the repository.\n\n" +
			"rk checks that git sources are reachable and asks before adding the source to sbx's\n" +
			"kit.allowedSources.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := args[0]
			if err := core.ValidateIdentityName(name); err != nil {
				return err
			}
			if identity {
				if err := core.CheckAgent(agent); err != nil {
					return err
				}
			}
			src, err := core.ParseSource(args[1], ref, dir)
			if err != nil {
				return err
			}
			if src != strings.TrimSpace(args[1]) {
				done("Source", src)
			}
			if a.reg.RemoteKit(name) != nil || a.reg.RemoteIdentity(name) != nil {
				return fmt.Errorf("%s is already registered in %s", name, a.configName())
			}
			for _, id := range core.ListIdentities(&core.Registry{IdentityKits: a.reg.IdentityKits}, a.home) {
				if id.Name == name {
					return fmt.Errorf("a local identity named %s exists in %s; remove it or pick another name", name, core.CollapseHome(id.Path, a.home))
				}
			}
			for _, r := range a.reg.Tenants {
				for _, k := range core.AvailableKits(a.reg, r, a.home) {
					if k.Name == name {
						return fmt.Errorf("a local kit named %s exists in %s; pick another name", name, core.CollapseHome(k.Path, a.home))
					}
				}
			}
			if core.IsGitSource(src) {
				if err := core.CheckReachable(src, reachTimeout); err != nil {
					return fmt.Errorf("cannot reach %s: %w", core.LsRemoteURL(src), err)
				}
				done("Source", "reachable")
			}
			ensureAllowed(src, org)

			k := core.RemoteKit{Name: name, Source: src}
			if identity {
				k.Agent = agent
			}
			a.reg.AddRemote(identity, k)
			if identity {
				after, err := a.askIdentitySecret(name, sf)
				if err != nil {
					return err
				}
				if err := a.reg.Save(a.home); err != nil {
					return err
				}
				done("Registry", "added "+name+" to "+list)
				after()
				fmt.Println("\nThe name must be the credential service the kit asks for. rk new offers " + name + " at the " + core.AccountLabel(agent) + " step.")
			} else {
				if err := a.reg.Save(a.home); err != nil {
					return err
				}
				done("Registry", "added "+name+" to "+list)
				fmt.Println("\nrk new offers " + name + " (remote) at the Kits step.")
			}
			return nil
		},
	}
	c.Flags().StringVar(&ref, "ref", "", "branch, tag or commit of a git source to pin")
	c.Flags().StringVar(&dir, "dir", "", "the kit's folder in a git source's repository")
	c.Flags().BoolVar(&org, "allow-org", false, "allowlist the whole owner (github.com/org/) instead of only this repository")
	if identity {
		sf.register(c, false)
		c.Flags().StringVar(&agent, "agent", core.DefaultAgent, "agent the identity is for (only claude is supported for now)")
		_ = c.RegisterFlagCompletionFunc("agent", completeAgents)
	}
	return c
}

// askIdentitySecret asks where a remote account's secret comes from and sets its default in the
// registry. after finishes the job once the registry is saved: it reports the choice, or lets sbx
// ask for a global secret.
func (a *app) askIdentitySecret(name string, sf secretFlags) (after func(), err error) {
	kind, s, err := chooseSecretSource(sf, true, false, "Where does the secret for "+name+" come from?")
	if err != nil {
		return nil, err
	}
	switch kind {
	case secretRef, secretCommand:
		a.reg.SetIdentitySecret(name, s)
	}
	return func() {
		switch kind {
		case secretRef, secretCommand:
			done("Secret", s.Describe()+" (copied into new definitions)")
		case secretGlobal:
			fmt.Println("sbx asks for the secret now (service " + name + "):")
			if err := sbx.PromptSecret(name); err != nil {
				fmt.Println(warnStyle.Render("could not store it; run sbx secret set " + name))
			}
		default:
			fmt.Println("No secret yet for " + name + ": add one with sbx secret set " + name + ", or a secrets." + name + " entry in a definition.")
		}
	}, nil
}

func kitCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "kit",
		Short: "Register, update and remove remote kits, and search kit catalogs for them",
	}
	c.AddCommand(addRemoteCmd(false), kitRmCmd(), kitUpdateCmd(), catalogCmd())
	return c
}

func (a *app) kitUsers(src string) []string {
	var users []string
	for _, d := range a.defs {
		for _, k := range d.Kits {
			if core.SameSource(k, src) {
				users = append(users, d.Name)
				break
			}
		}
	}
	return users
}

func kitRmCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "rm <name>",
		Short: "Remove a remote kit from " + core.ConfigFile,
		Long:  "Local kits are folders; remove those by hand. kit.allowedSources is left as it is.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			k := a.reg.RemoteKit(args[0])
			if k == nil {
				return fmt.Errorf("no remote kit named %q in %s", args[0], a.configName())
			}
			if users := a.kitUsers(k.Source); len(users) > 0 {
				return fmt.Errorf("%s is still used by %s; remove it from those definitions first", k.Name, strings.Join(users, ", "))
			}
			if !yes {
				ok := false
				if err := ask(huh.NewConfirm().Title("Remove remote kit " + k.Name + "?").
					Description(k.Source).Value(&ok)); err != nil || !ok {
					return err
				}
			}
			a.reg.RemoveRemote(false, k.Name)
			if err := a.reg.Save(a.home); err != nil {
				return err
			}
			done("Registry", "removed "+k.Name)
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return c
}

func doctorNote(mark, msg string) { fmt.Printf("%-4s %s\n", mark, msg) }

func (a *app) doctorRemotes(offline bool, report func(bool, string)) {
	clashes := core.NameClashes(a.reg, a.home)
	report(len(clashes) == 0, "no local and remote kit or identity share a name")
	for _, n := range clashes {
		fmt.Println("      " + n + " is both local and in " + a.configName())
	}

	remotes := append(append([]core.RemoteKit{}, a.reg.RemoteKits...), a.reg.RemoteIdentities...)
	if len(remotes) > 0 {
		for _, k := range remotes {
			err := core.ValidRemoteSource(k.Source)
			msg := k.Name + ": source is a git+ssh://, git+https:// or registry reference"
			if err != nil {
				msg += " (" + err.Error() + ")"
			}
			report(err == nil, msg)
			if core.MissingSSHUser(k.Source) {
				report(false, k.Name+": ssh source has a user (sbx would log in as your local user; use "+core.WithSSHUser(k.Source)+")")
			}
			if core.LegacyQueryParams(k.Source) {
				fixed, _ := core.ParseSource(k.Source, "", "")
				report(false, k.Name+": ref and dir go after #, not ? (use "+fixed+" in "+a.configName()+")")
			}
		}
		for _, d := range a.defs {
			for _, src := range d.Kits {
				if core.MissingSSHUser(src) {
					report(false, d.Name+": kit "+src+" has no ssh user (use "+core.WithSSHUser(src)+" in "+core.CollapseHome(d.File(), a.home)+")")
				}
				if core.LegacyQueryParams(src) {
					fixed, _ := core.ParseSource(src, "", "")
					report(false, d.Name+": kit "+src+": ref and dir go after #, not ? (use "+fixed+" in "+core.CollapseHome(d.File(), a.home)+")")
				}
			}
		}
		if allowed, err := sbx.AllowedSources(); err != nil {
			doctorNote("WARN", "could not read kit.allowedSources: "+err.Error())
		} else {
			for _, k := range remotes {
				by := core.AllowedBy(allowed, k.Source)
				msg := k.Name + ": allowed by kit.allowedSources"
				if by != "" {
					msg += " (" + by + ")"
				} else {
					msg += " (add " + core.AllowEntry(k.Source, false) + ")"
				}
				report(by != "", msg)
			}
		}
		if offline {
			doctorNote("skip", "reachability of git sources (--offline)")
		} else {
			a.doctorReachable(remotes, report)
		}
	}

	if len(a.reg.KitCatalogs) > 0 {
		if offline {
			doctorNote("skip", "reachability of kit catalogs (--offline)")
		} else {
			var cats []core.RemoteKit
			for _, c := range a.reg.KitCatalogs {
				cats = append(cats, core.RemoteKit{Name: "catalog " + c.Name, Source: c.URL})
			}
			a.doctorReachable(cats, report)
		}
	}

	for _, id := range core.ListIdentities(a.reg, a.home) {
		if id.Agent == "" {
			doctorNote("WARN", id.Name+": its kit requires no agent, so rk new does not offer it (add requires: [\"claude\"] to "+core.CollapseHome(id.Path, a.home)+")")
		}
	}
	secrets, err := sbx.Secrets()
	if err != nil && (len(a.reg.RemoteIdentities) > 0 || len(a.defs) > 0) {
		doctorNote("WARN", "could not list sbx secrets, so secrets are not checked: "+err.Error())
	}
	for _, k := range a.reg.RemoteIdentities {
		if _, ok := a.reg.IdentitySecrets[k.Name]; !ok && err == nil && !sbx.HasSecret(secrets, k.Name, sbx.GlobalScope) {
			doctorNote("WARN", k.Name+": no secret (no global sbx secret and no identitySecrets default)")
		}
	}
	for _, d := range a.defs {
		if d.Identity == "" {
			continue
		}
		own, hasOwn := d.Secrets[d.Identity]
		if !hasOwn && err == nil && !sbx.HasSecret(secrets, d.Identity, sbx.GlobalScope, d.Name) {
			doctorNote("WARN", d.Name+": no secret for its "+core.AccountLabel(d.Agent)+" "+d.Identity+" (no secrets."+d.Identity+" entry, no global sbx secret and none stored for "+d.Name+")")
		}
		if def, ok := a.reg.IdentitySecrets[d.Identity]; ok && hasOwn && own != def {
			doctorNote("info", d.Name+": secrets."+d.Identity+" differs from the identitySecrets default ("+own.Describe()+" vs "+def.Describe()+")")
		}
	}
}

func (a *app) doctorReachable(remotes []core.RemoteKit, report func(bool, string)) {
	var git []core.RemoteKit
	for _, k := range remotes {
		if core.IsGitSource(k.Source) {
			git = append(git, k)
		}
	}
	errs := make([]error, len(git))
	var wg sync.WaitGroup
	for i, k := range git {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = core.CheckReachable(k.Source, reachTimeout)
		}()
	}
	wg.Wait()
	for i, k := range git {
		msg := k.Name + ": " + core.LsRemoteURL(k.Source) + " is reachable"
		if errs[i] != nil {
			msg += " (" + errs[i].Error() + ")"
		}
		report(errs[i] == nil, msg)
	}
}

func copyToClipboard(text string) error {
	cands := [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
	if runtime.GOOS == "darwin" {
		cands = [][]string{{"pbcopy"}}
	}
	var tried []string
	for _, c := range cands {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
		tried = append(tried, c[0])
	}
	if len(tried) > 0 {
		return fmt.Errorf("%s failed", strings.Join(tried, ", "))
	}
	return errors.New("no clipboard tool found (pbcopy, wl-copy, xclip or xsel)")
}
