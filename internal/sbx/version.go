package sbx

import (
	"errors"
	"regexp"
	"slices"
)

// TestedVersions are the sbx versions rk has passed the contract test against
// (RK_SBX_CONTRACT=1 go test ./internal/sbx). Add a version here after it passes.
var TestedVersions = []string{"0.53.0", "0.56.0"}

var versionRe = regexp.MustCompile(`\bv?(\d+\.\d+\.\d+)\b`)

// ParseVersion finds the first x.y.z in sbx's version output.
func ParseVersion(out string) string {
	if m := versionRe.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func Version() (string, error) {
	var firstErr error
	for _, args := range [][]string{{"--version"}, {"version"}} {
		out, err := output(args...)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if v := ParseVersion(string(out)); v != "" {
			return v, nil
		}
	}
	if firstErr != nil {
		return "", firstErr
	}
	return "", errors.New("no version number in sbx version output")
}

func Tested(v string) bool { return slices.Contains(TestedVersions, v) }
