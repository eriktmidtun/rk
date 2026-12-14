// Package release knows which rk this is, and asks GitHub whether a newer one is out.
package release

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const (
	Repo   = "eriktmidtun/rake"
	Module = "github.com/eriktmidtun/rake"
)

// version is set by release builds: -X github.com/eriktmidtun/rake/internal/release.version=v1.2.3
var version string

// LatestURL is GitHub's API for the newest release; tests point it elsewhere.
var LatestURL = "https://api.github.com/repos/" + Repo + "/releases/latest"

// Build is what the binary knows about itself.
type Build struct {
	Version  string // v1.2.3, a Go pseudo-version, or "dev"
	Revision string // the commit, for builds from a clone
	Dirty    bool
	// Released is set by release builds (GoReleaser); Installed by go install module@version.
	Released, Installed bool
}

func Current() Build {
	b := Build{Version: "dev"}
	info, ok := debug.ReadBuildInfo()
	if ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			b.Version = v
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				b.Revision = s.Value
			case "vcs.modified":
				b.Dirty = s.Value == "true"
			}
		}
	}
	if version != "" {
		b.Version = "v" + strings.TrimPrefix(version, "v")
		b.Released = true
	} else if b.Revision == "" && b.Version != "dev" {
		b.Installed = true
	}
	return b
}

// String is the version as rk --version shows it: the release, or dev and the commit for a
// build from a clone that is not exactly a release.
func (b Build) String() string {
	if IsRelease(b.Version) || b.Revision == "" {
		return b.Version
	}
	rev := b.Revision[:min(len(b.Revision), 7)]
	if b.Dirty {
		rev += ", modified"
	}
	return "dev (" + rev + ")"
}

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// IsRelease reports whether v is a plain release tag such as v1.2.3.
func IsRelease(v string) bool { return releaseTag.MatchString(v) }

// Newer reports whether release tag latest is newer than current, which may be a Go
// pseudo-version (v1.2.4-0.20260101-abcdef, built after v1.2.3) or "dev" (never older).
func Newer(latest, current string) bool {
	if !IsRelease(latest) || current == "dev" {
		return false
	}
	base, pre, _ := strings.Cut(strings.TrimPrefix(strings.SplitN(current, "+", 2)[0], "v"), "-")
	if c := compare(strings.TrimPrefix(latest, "v"), base); c != 0 {
		return c > 0
	}
	return pre != ""
}

func compare(a, b string) int {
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

type Latest struct {
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
}

// FetchLatest asks GitHub for the newest release. It sends nothing about this machine.
func FetchLatest(ctx context.Context) (Latest, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, LatestURL, nil)
	if err != nil {
		return Latest{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "rk")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Latest{}, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Latest{}, fmt.Errorf("%s has no releases yet", Repo)
	case resp.StatusCode != http.StatusOK:
		return Latest{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var l Latest
	if err := json.NewDecoder(resp.Body).Decode(&l); err != nil {
		return Latest{}, fmt.Errorf("reading GitHub's answer: %w", err)
	}
	if !IsRelease(l.Tag) {
		return Latest{}, fmt.Errorf("GitHub's newest release has an unexpected tag %q", l.Tag)
	}
	return l, nil
}

// UpgradeHint is how to upgrade this rk, from where it was installed.
func UpgradeHint(b Build, latest Latest) string {
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		if brewed(exe) {
			return "brew upgrade rk"
		}
	}
	switch {
	case b.Installed:
		return "go install " + Module + "/cmd/rk@latest"
	case b.Released:
		return "download it from " + latest.URL
	}
	return "git pull && mise run install   (in your rk clone)"
}

func brewed(exe string) bool {
	if strings.Contains(exe, "/Caskroom/") || strings.Contains(exe, "/Cellar/") {
		return true
	}
	prefix := os.Getenv("HOMEBREW_PREFIX")
	return prefix != "" && strings.HasPrefix(exe, filepath.Clean(prefix)+string(filepath.Separator))
}
