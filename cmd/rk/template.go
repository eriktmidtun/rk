package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func templateCmd() *cobra.Command {
	c := &cobra.Command{Use: "template", Short: "Build and list sandbox templates"}
	var tenant string
	build := &cobra.Command{
		Use:               "build <name>",
		Short:             "Build templates/<name>/Dockerfile, load it into sbx and offer to recreate sandboxes using it",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeTemplates,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			root := a.contextRoot()
			if tenant != "" {
				if root = a.reg.Get(tenant); root == nil {
					return fmt.Errorf("tenant %q is not registered", tenant)
				}
			}
			t := core.FindTemplate(core.AvailableTemplates(a.reg, root, a.home), args[0])
			if t == nil {
				return fmt.Errorf("no template %q in %s or the current tenant's templates/ (pass --tenant)", args[0], core.CollapseHome(a.reg.SharedTemplatesDir(a.home), a.home))
			}
			return a.buildTemplate(*t)
		},
	}
	build.Flags().StringVar(&tenant, "tenant", "", "look in this tenant's templates/ instead of the current folder's")
	_ = build.RegisterFlagCompletionFunc("tenant", completeTenants)
	ls := &cobra.Command{
		Use:   "ls",
		Short: "List templates and the sandboxes that use them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			all := core.AvailableTemplates(a.reg, nil, a.home)
			for i := range a.reg.Tenants {
				all = append(all, core.AvailableTemplates(a.reg, &a.reg.Tenants[i], a.home)...)
			}
			seen := map[string]bool{}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tREF\tUSED BY\tDIR")
			for _, t := range all {
				if seen[t.Dir] {
					continue
				}
				seen[t.Dir] = true
				fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", t.Name, t.Ref, len(core.UsingTemplate(a.defs, t.Ref)), core.CollapseHome(t.Dir, a.home))
			}
			return w.Flush()
		},
	}
	c.AddCommand(build, ls)
	return c
}

// Passed as a build secret so mise isn't rate limited by the GitHub API; it
// never lands in the image.
func githubToken() string {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (a *app) buildTemplate(t core.Template) error {
	fmt.Printf("building %s from %s\n", t.Ref, core.CollapseHome(t.Dir, a.home))
	build := exec.Command("docker", "build", "--pull", "--no-cache", "--secret", "id=github_token,env=GITHUB_TOKEN", "-t", t.Ref, t.Dir)
	build.Stdin, build.Stdout, build.Stderr = os.Stdin, os.Stdout, os.Stderr
	build.Env = append(os.Environ(), "GITHUB_TOKEN="+githubToken())
	if err := build.Run(); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "rk-template-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tar := filepath.Join(tmp, "image.tar")
	if err := runAttached("docker", "image", "save", "-o", tar, t.Ref); err != nil {
		return err
	}
	sbx.RemoveTemplate(t.Ref)
	if err := sbx.LoadTemplate(tar); err != nil {
		return err
	}
	fmt.Println("loaded", t.Ref, "into sbx")

	users := core.UsingTemplate(a.defs, t.Ref)
	if len(users) == 0 {
		return nil
	}
	fmt.Println("\nExisting sandboxes keep the old image until recreated:")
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
