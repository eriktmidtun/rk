package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/release"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func versionCmd() *cobra.Command {
	var offline bool
	c := &cobra.Command{
		Use:   "version",
		Short: "Show rk's version, and check GitHub for a newer one",
		Long: "Shows rk's version and the sbx versions it is tested with, then asks GitHub for the\n" +
			"newest release and how to upgrade to it. --offline skips GitHub.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			b := release.Current()
			fmt.Printf("rk %s (tested with sbx %s)\n", b, sbx.TestedRange())
			if offline {
				return nil
			}
			latest, err := release.FetchLatest(context.Background())
			if err != nil {
				fmt.Println(warnStyle.Render("could not check for a newer rk: " + err.Error()))
				return nil
			}
			if release.Newer(latest.Tag, b.Version) {
				fmt.Printf("rk %s is out: %s\n", latest.Tag, latest.URL)
				fmt.Println("upgrade with: " + release.UpgradeHint(b, latest))
				return nil
			}
			fmt.Printf("up to date (newest release: %s)\n", latest.Tag)
			return nil
		},
	}
	c.Flags().BoolVar(&offline, "offline", false, "don't ask GitHub for the newest release")
	return c
}

// doctorRelease warns when GitHub has a newer rk than this one.
func doctorRelease() {
	b := release.Current()
	latest, err := release.FetchLatest(context.Background())
	switch {
	case err != nil:
		doctorNote("WARN", "could not check for a newer rk ("+err.Error()+")")
	case release.Newer(latest.Tag, b.Version):
		doctorNote("WARN", "rk "+latest.Tag+" is out; this is "+b.String())
		fmt.Println("      upgrade with: " + release.UpgradeHint(b, latest))
	default:
		fmt.Printf("ok   rk %s is up to date\n", b)
	}
}
