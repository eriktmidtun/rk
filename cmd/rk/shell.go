package main

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
	"github.com/eriktmidtun/rake/internal/sbx"
)

func shellCmd() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:               "shell [name]",
		Short:             "Open a login shell in a running sandbox",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeSandboxes,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := load()
			if err != nil {
				return err
			}
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			d, err := a.resolve(name, all)
			if err != nil {
				return err
			}
			u := core.LoadUsage(a.usagePath)
			u.Touch(d.Name, time.Now())
			_ = u.Save(a.usagePath)
			return sbx.Replace(sbx.ShellArgs(d.Name)...)
		},
	}
	c.Flags().BoolVar(&all, "all", false, "pick from every tenant")
	return c
}
