package main

import (
	"github.com/spf13/cobra"

	"rk/internal/core"
)

func completeSandboxes(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	a, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, d := range a.defs {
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
