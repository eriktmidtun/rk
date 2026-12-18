package sbx

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// The sbx versions rk supports: the contract test (RK_SBX_CONTRACT=1 go test ./internal/sbx)
// passed on both ends, and every version between counts as tested. After a newer sbx passes,
// raise MaxTested to it.
const (
	MinTested = "0.53.0"
	MaxTested = "0.57.0"
)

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

// Tested reports whether v is within MinTested and MaxTested.
func Tested(v string) bool { return Compare(v, MinTested) >= 0 && Compare(v, MaxTested) <= 0 }

// TestedRange is "0.53.0 to 0.57.0", for messages.
func TestedRange() string { return MinTested + " to " + MaxTested }

// Compare orders two x.y.z versions numerically: -1, 0 or 1.
func Compare(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
