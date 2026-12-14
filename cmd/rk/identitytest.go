package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func identityTestCmd() *cobra.Command {
	var sandboxes []string
	var hostOnly bool
	c := &cobra.Command{
		Use:   "test [name]",
		Short: "Check that an identity's token works, on the host and through the proxy in its sandboxes",
		Long: "Sends a one-token request to Anthropic twice per identity: from the host with the\n" +
			"token from its ref or command, and from each existing sandbox that uses it with the\n" +
			"proxy-managed placeholder, so the sbx proxy has to inject the stored secret.\n" +
			"A host pass and a sandbox failure means the secret sbx stored is wrong, not the token.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeIdentities,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			ids := core.ListIdentities(a.reg, a.home)
			if len(args) == 1 {
				id := core.FindIdentity(ids, args[0])
				if id == nil {
					return fmt.Errorf("no identity %q", args[0])
				}
				ids = []core.Identity{*id}
			}
			if len(ids) == 0 {
				return errors.New("no identities to test")
			}
			var existing map[string]bool
			if !hostOnly {
				if existing, err = sbx.SandboxNames(); err != nil {
					fmt.Println(warnStyle.Render("could not list sandboxes, so only --sandbox ones are tested: " + err.Error()))
				}
			}
			failed := 0
			for i, id := range ids {
				if i > 0 {
					fmt.Println()
				}
				fmt.Println(doneValue.Render(id.Name))
				if id.Remote() {
					fmt.Println("  skipped: remote identity, rk does not know what it injects")
					continue
				}
				failed += a.testIdentity(id.Name, sandboxes, existing, hostOnly)
			}
			if failed > 0 {
				return fmt.Errorf("%d check(s) failed", failed)
			}
			return nil
		},
	}
	c.Flags().StringSliceVar(&sandboxes, "sandbox", nil, "sandboxes to test through (default: every existing sandbox whose definition uses the identity)")
	c.Flags().BoolVar(&hostOnly, "host-only", false, "only test the token from the host")
	return c
}

func (a *app) testIdentity(name string, only []string, existing map[string]bool, hostOnly bool) int {
	failed := 0
	report := func(ok bool, label, detail string) {
		mark := doneMark
		if !ok {
			mark = warnStyle.Render("✗")
			failed++
		}
		fmt.Printf("  %s %-24s %s\n", mark, label, detail)
	}

	hostOK := false
	if src, where := a.tokenSource(name); src.Describe() == "" {
		fmt.Println("  - host                     skipped: only an sbx secret, which rk cannot read back")
	} else if token, err := resolveSecret(src); err != nil {
		report(false, "host ("+where+")", err.Error())
	} else if err := core.CheckToken(token); err != nil {
		report(false, "host ("+where+")", err.Error())
	} else {
		v := probeFromHost(token)
		hostOK = v.OK
		report(v.OK, "host ("+where+")", v.Detail)
	}
	if hostOnly {
		return failed
	}

	targets := only
	if len(targets) == 0 {
		for _, u := range a.identityUsers(name) {
			if existing[u] {
				targets = append(targets, u)
			}
		}
	}
	if len(targets) == 0 {
		fmt.Println("  - sandbox                  skipped: no existing sandbox uses " + name + "; create one with rk recreate and test again")
		return failed
	}
	for _, sb := range targets {
		v := probeInSandbox(sb)
		report(v.OK, "sandbox "+sb, v.Detail)
		if v.Unsent {
			fmt.Println("      the proxy did not inject " + name + ": check sbx secret ls for a " + name + " secret in scope,")
			if hostOK {
				fmt.Println("      and since the token works from the host, re-store the sbx secret without whitespace:")
				fmt.Println("      sbx secret rm " + name + " && rk identity create " + name + " --force")
			} else {
				fmt.Println("      and that the stored value has no trailing newline or other whitespace")
			}
		}
	}
	return failed
}

func (a *app) tokenSource(name string) (core.SecretSource, string) {
	if s, ok := a.reg.IdentitySecrets[name]; ok && s.Describe() != "" {
		return s, "registry " + s.Describe()
	}
	for _, d := range a.defs {
		if s, ok := d.Secrets[name]; ok && s.Describe() != "" {
			return s, d.Name + " " + s.Describe()
		}
	}
	return core.SecretSource{}, ""
}

func resolveSecret(s core.SecretSource) (string, error) {
	var cmd *exec.Cmd
	switch {
	case s.Value != "":
		return core.NormalizeToken(s.Value), nil
	case s.Ref != "":
		cmd = exec.Command("op", "read", s.Ref)
	case s.Command != "":
		cmd = exec.Command("sh", "-c", s.Command)
	default:
		return "", errors.New("no secret source")
	}
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("could not read the token: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("could not read the token: %w", err)
	}
	return core.NormalizeToken(string(out)), nil
}

func probeFromHost(token string) core.ProbeVerdict {
	req, err := http.NewRequest(http.MethodPost, core.ProbeURL, strings.NewReader(core.ProbeBody()))
	if err != nil {
		return core.ProbeVerdict{Detail: err.Error()}
	}
	for k, v := range core.ProbeHeaders(token) {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return core.ProbeVerdict{Detail: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return core.ClassifyProbe(resp.StatusCode, string(body))
}

func probeInSandbox(sandbox string) core.ProbeVerdict {
	out, err := sbx.ExecOutput(sandbox, core.ProbeCurlArgs()...)
	status, body, perr := core.ParseCurlProbe(string(out))
	if perr != nil {
		if err != nil {
			return core.ProbeVerdict{Detail: "could not run curl in the sandbox: " + strings.TrimSpace(string(out))}
		}
		return core.ProbeVerdict{Detail: perr.Error()}
	}
	return core.ClassifyProbe(status, body)
}
