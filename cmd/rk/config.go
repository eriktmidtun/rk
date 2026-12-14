package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
)

const configStub = `# rk's config. Every key: https://github.com/eriktmidtun/rake/blob/main/docs/configuration.md
# rk tenants new adds tenants here.
version: 1
tenants: []
`

func configCmd() *cobra.Command {
	var printPath bool
	c := &cobra.Command{
		Use:   "config",
		Short: "Open rk.yaml in $VISUAL, $EDITOR or nvim, and check it afterwards",
		Long: "Opens the config file rk reads (" + core.ConfigFile + ", or the old ~/.rk.yaml) in your\n" +
			"editor, creating it if needed. Works even when the file is broken. When the editor\n" +
			"closes, rk checks the file and reports any problem.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, configHome, _, err := dirs()
			if err != nil {
				return err
			}
			path := core.RegistryPath(home, configHome)
			if printPath {
				fmt.Println(path)
				return nil
			}
			if _, err := os.Stat(path); os.IsNotExist(err) {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(path, []byte(configStub), 0o644); err != nil {
					return err
				}
				fmt.Println("created", core.CollapseHome(path, home))
			}
			ed := editor()
			if err := runAttached(ed[0], append(ed[1:], path)...); err != nil {
				return err
			}
			reg, err := core.LoadRegistryFrom(path)
			if err != nil {
				return fmt.Errorf("%w\nfix it with: rk config", err)
			}
			_, problems := core.Scan(reg, home)
			for _, p := range problems {
				fmt.Fprintln(os.Stderr, warnStyle.Render(p.Error()))
			}
			fmt.Printf("%s is valid: %d tenant(s)", core.CollapseHome(path, home), len(reg.Tenants))
			if len(problems) > 0 {
				fmt.Printf(", %d definition(s) with problems (see rk doctor)", len(problems))
			}
			fmt.Println()
			return nil
		},
	}
	c.Flags().BoolVar(&printPath, "path", false, "print the file's path instead of opening it")
	return c
}
