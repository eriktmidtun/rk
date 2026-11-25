package core

import "strings"

func ParseSandboxNames(lsOutput string) map[string]bool {
	names := map[string]bool{}
	for i, line := range strings.Split(lsOutput, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if i == 0 && (strings.EqualFold(fields[0], "NAME") || strings.EqualFold(fields[0], "SANDBOX")) {
			continue
		}
		names[fields[0]] = true
	}
	return names
}
