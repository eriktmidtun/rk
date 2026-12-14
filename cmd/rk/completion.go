package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/eriktmidtun/rake/internal/core"
)

func completeSandboxes(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	all, _ := cmd.Flags().GetBool("all")
	if cmd.DisableFlagParsing && len(args) > 0 && args[0] == "--all" {
		// Commands that pass flags through to sbx see --all as a plain argument.
		all, args = true, args[1:]
	}
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	defs := a.defs
	if !all {
		if root := a.cwdRoot(); root != nil {
			if local := core.ForTenant(a.defs, root.Tenant); anyHasPrefix(local, toComplete) {
				defs = local
			}
		}
	}
	var out []string
	for _, d := range defs {
		desc := d.Tenant
		if d.Workspace != "" {
			desc += " " + core.CollapseHome(d.Workspace, a.home)
		}
		out = append(out, d.Name+"\t"+desc)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeTenants(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, r := range a.reg.Tenants {
		out = append(out, r.Tenant)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeIdentities(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, id := range core.ListIdentities(a.reg, a.home) {
		out = append(out, id.Name)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeTemplates(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, t := range core.AvailableTemplates(a.reg, a.contextRoot(), a.home) {
		out = append(out, t.Name)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// anyHasPrefix keeps another tenant's sandbox completable by name when nothing in the current tenant matches.
func anyHasPrefix(defs []core.Definition, prefix string) bool {
	for _, d := range defs {
		if strings.HasPrefix(d.Name, prefix) {
			return true
		}
	}
	return false
}
