package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/release"
	"github.com/eriktmidtun/rake/kits"
)

// findRepoKits is the kits folder to link from: --from, or kits/ of the clone rk runs in. It is
// "" outside a clone, where rk setup copies the kits built into rk.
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
		if err == nil && strings.HasPrefix(string(mod), "module "+release.Module+"\n") {
			return filepath.Join(dir, "kits"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

func setupCmd() *cobra.Command {
	var yes bool
	var from string
	c := &cobra.Command{
		Use:   "setup",
		Short: "Install rk's shared kits into the shared kits folder",
		Long: "Installs the kits that come with rk into the shared kits folder (sharedKits in rk.yaml,\n" +
			"default ~/.sbx/kits). Run it again after upgrading rk to update them.\n\n" +
			"Outside a clone of rk it copies the kits built into rk. Inside a clone, or with --from,\n" +
			"it links them instead, so edits in the clone apply directly. A kit folder that differs,\n" +
			"or a link that points elsewhere, is only replaced after you confirm.",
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
			names := core.BuiltinKits(kits.FS)
			source, question := "rk "+release.Current().String(), "Replace it with the kit from rk?"
			if repoKits != "" {
				names = core.RepoKits(repoKits)
				source, question = core.CollapseHome(repoKits, a.home), "Replace it with a link to the repository?"
			}
			for _, name := range names {
				var st core.KitCheck
				if repoKits != "" {
					st, err = core.KitLinkStatus(repoKits, name, dest)
				} else {
					st, err = core.KitCopyStatus(kits.FS, name, dest)
				}
				if err != nil {
					return err
				}
				shown := core.CollapseHome(filepath.Join(dest, name), a.home)
				switch st.State {
				case core.KitLinked:
					done(name, "linked")
					continue
				case core.KitSame:
					if repoKits == "" {
						done(name, "up to date")
						continue
					}
				case core.KitLinkedElsewhere, core.KitChanged:
					if st.State == core.KitLinkedElsewhere {
						fmt.Println(warnStyle.Render(shown + " links to " + st.Target))
					} else {
						fmt.Println(warnStyle.Render(shown + " differs from " + source + ":"))
						for _, f := range st.Changed {
							fmt.Println("    " + f)
						}
					}
					replace := yes
					if !yes {
						if err := ask(huh.NewConfirm().Title(question).Value(&replace)); err != nil {
							return err
						}
					}
					if !replace {
						done(name, "kept as it is")
						continue
					}
				}
				if repoKits != "" {
					if err := core.LinkKit(repoKits, name, dest); err != nil {
						return err
					}
					done(name, shown+" → "+core.CollapseHome(filepath.Join(repoKits, name), a.home))
					continue
				}
				if err := core.CopyKit(kits.FS, name, dest); err != nil {
					return err
				}
				done(name, shown+" (from "+source+")")
			}
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "replace differing kits without asking")
	c.Flags().StringVar(&from, "from", "", "kits folder to link from (default: kits/ of the rk clone you are in; outside one, rk copies its built-in kits)")
	return c
}
