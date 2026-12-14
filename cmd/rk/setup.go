package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"rk/internal/core"
)

func findRepoKits(from string) (string, error) {
	if from != "" {
		abs, err := filepath.Abs(from)
		if err != nil {
			return "", err
		}
		if len(core.RepoKits(abs)) == 0 {
			return "", fmt.Errorf("%s contains no kits", abs)
		}
		return abs, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.HasPrefix(string(mod), "module rk\n") {
			return filepath.Join(dir, "kits"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("not inside the rk repository; run rk setup from it or pass --from <repo>/kits")
		}
		dir = parent
	}
}

func setupCmd() *cobra.Command {
	var yes bool
	var from string
	c := &cobra.Command{
		Use:   "setup",
		Short: "Symlink the kits in the rk repository into the shared kits folder",
		Long: "Links each kit in <repo>/kits into the shared kits folder (sharedKits in ~/.rk.yaml,\n" +
			"default ~/.sbx/kits), so edits in the repository apply directly. Existing kit folders\n" +
			"that differ from the repository, and links that point elsewhere, are only replaced\n" +
			"after you confirm.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			repoKits, err := findRepoKits(from)
			if err != nil {
				return err
			}
			dest := a.reg.SharedKitsDir(a.home)
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			for _, name := range core.RepoKits(repoKits) {
				st, err := core.KitLinkStatus(repoKits, name, dest)
				if err != nil {
					return err
				}
				shown := core.CollapseHome(filepath.Join(dest, name), a.home)
				link := shown + " → " + core.CollapseHome(filepath.Join(repoKits, name), a.home)
				switch st.State {
				case core.KitLinked:
					done(name, "linked")
					continue
				case core.KitLinkedElsewhere, core.KitChanged:
					if st.State == core.KitLinkedElsewhere {
						fmt.Println(warnStyle.Render(shown + " links to " + st.Target))
					} else {
						fmt.Println(warnStyle.Render(shown + " differs from the repository:"))
						for _, f := range st.Changed {
							fmt.Println("    " + f)
						}
					}
					replace := yes
					if !yes {
						if err := ask(huh.NewConfirm().Title("Replace it with a link to the repository?").Value(&replace)); err != nil {
							return err
						}
					}
					if !replace {
						done(name, "kept as it is")
						continue
					}
				}
				if err := core.LinkKit(repoKits, name, dest); err != nil {
					return err
				}
				done(name, link)
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "replace differing kits without asking")
	c.Flags().StringVar(&from, "from", "", "kits folder to link from (default: kits/ in the rk repository you are in)")
	return c
}
