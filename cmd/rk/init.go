package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"rk/internal/core"
)

func initCmd() *cobra.Command {
	var projects, sbx string
	var yes, makeDefault bool
	c := &cobra.Command{
		Use:   "init <tenant>",
		Short: "Register a tenant and create its folders and starter sandboxes (safe to rerun)",
		Long: "Creates the projects folder, a git-tracked definitions folder with kits/ and templates/,\n" +
			"registers both in ~/" + core.RegistryFile + " and writes claude-projects and claude-web definitions.\n" +
			"Existing folders and definitions are kept. The first tenant, or one given --default,\n" +
			"becomes the default: its sandbox names need no suffix and it suggests ~/projects.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			return a.initTenant(args[0], projects, sbx, yes, makeDefault)
		},
	}
	c.Flags().StringVar(&projects, "projects", "", "projects folder (default ~/projects-<tenant>)")
	c.Flags().StringVar(&sbx, "sbx", "", "definitions folder (default ~/sbx-projects-<tenant>)")
	c.Flags().BoolVarP(&yes, "yes", "y", false, "accept defaults without prompting")
	c.Flags().BoolVar(&makeDefault, "default", false, "make this the default tenant")
	return c
}

func (a *app) initTenant(tenant, projects, sbx string, yes, makeDefault bool) error {
	root := core.Root{Tenant: tenant}
	registered := a.reg.Get(tenant)
	if makeDefault || a.reg.Default == "" {
		if a.reg.Default != "" && a.reg.Default != tenant {
			fmt.Printf("default tenant changes from %s to %s; %s's sandbox names now need the -%s suffix\n", a.reg.Default, tenant, a.reg.Default, a.reg.Default)
		}
		a.reg.SetDefault(tenant)
		if registered != nil {
			registered = a.reg.Get(tenant)
		}
	}
	if registered != nil {
		root = *registered
		fmt.Printf("%s is already registered (%s, %s); filling in anything missing\n", tenant, root.Projects, root.Sbx)
	} else {
		suffix := "-" + strings.ToLower(tenant)
		if a.reg.Default == tenant {
			suffix = ""
		}
		root.Default = a.reg.Default == tenant
		root.Projects, root.Sbx = "~/projects"+suffix, "~/sbx-projects"+suffix
		if projects != "" {
			root.Projects = projects
		}
		if sbx != "" {
			root.Sbx = sbx
		}
		validate := func(string) error { return core.ValidateRoot(a.reg, root, a.home) }
		if !yes {
			if err := huh.NewForm(huh.NewGroup(
				huh.NewInput().Title("Projects folder (mounted into sandboxes)").Value(&root.Projects),
				huh.NewInput().Title("Definitions folder (never mounted)").Value(&root.Sbx).Validate(validate),
			)).Run(); err != nil {
				return err
			}
		}
		if err := validate(""); err != nil {
			return err
		}
		done("Tenant", tenant)
		done("Projects", root.Projects)
		done("Sandboxes", root.Sbx)
	}

	sbxDir := root.SbxDir(a.home)
	for _, d := range []string{root.ProjectsDir(a.home), filepath.Join(sbxDir, "kits"), filepath.Join(sbxDir, "templates")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	for _, d := range []string{"kits", "templates"} {
		keep := filepath.Join(sbxDir, d, ".gitkeep")
		if entries, _ := os.ReadDir(filepath.Join(sbxDir, d)); len(entries) == 0 {
			if err := os.WriteFile(keep, nil, 0o644); err != nil {
				return err
			}
		}
	}
	if _, err := os.Stat(filepath.Join(sbxDir, ".git")); err != nil {
		if err := runAttached("git", "init", "-q", sbxDir); err != nil {
			return fmt.Errorf("git init %s: %w", sbxDir, err)
		}
		fmt.Println("initialised git repo in", root.Sbx)
	}

	if registered == nil {
		if err := a.reg.Add(root, a.home); err != nil {
			return err
		}
		fmt.Printf("registered %s in ~/%s\n", tenant, core.RegistryFile)
	} else {
		root = *registered
	}
	if err := a.reg.Save(a.home); err != nil {
		return err
	}

	kits := core.AvailableKits(root, a.home)
	for _, kind := range []core.Kind{core.KindWorkspace, core.KindWeb} {
		spec := core.DefaultSpec(kind, root, a.home)
		spec.Kits = core.DefaultKits(kind, kits)
		spec.Cmd = a.reg.Cmd
		if id := core.FindIdentity(core.AllowedIdentities(root, core.ListIdentities(a.reg, a.home)), root.Identity); id != nil {
			spec.Kits = append(spec.Kits, id.Path)
		}
		if core.DefinitionExists(spec.Dir) {
			fmt.Println("kept existing", spec.Name)
			continue
		}
		if existing := core.Find(a.defs, spec.Name); existing != nil {
			return fmt.Errorf("%s is already defined in %s", spec.Name, existing.Dir)
		}
		if err := core.WriteDefinition(spec, a.home); err != nil {
			return err
		}
		fmt.Println("created", core.CollapseHome(spec.Dir, a.home))
	}
	return nil
}
