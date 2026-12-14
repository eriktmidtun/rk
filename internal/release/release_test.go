package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.2.0", "v0.10.0", false},
		{"v0.10.0", "v0.9.1", true},
		{"v0.2.0", "dev", false},
		{"v0.2.1", "v0.2.1-0.20261214120000-abcdef123456", true},
		{"v0.2.0", "v0.2.1-0.20261214120000-abcdef123456+dirty", false},
		{"nightly", "v0.1.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%s, %s) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestBuildString(t *testing.T) {
	cases := []struct {
		b    Build
		want string
	}{
		{Build{Version: "v0.2.0", Released: true}, "v0.2.0"},
		{Build{Version: "dev", Revision: "0123456789abc"}, "dev (0123456)"},
		{Build{Version: "v0.2.1-0.2026-0123456789ab", Revision: "0123456789abc", Dirty: true}, "dev (0123456, modified)"},
		{Build{Version: "v0.2.1-0.2026-0123456789ab", Installed: true}, "v0.2.1-0.2026-0123456789ab"},
		{Build{Version: "v0.2.0", Revision: "0123456789abc"}, "v0.2.0"},
	}
	for _, c := range cases {
		if got := c.b.String(); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.b, got, c.want)
		}
	}
}

func TestFetchLatest(t *testing.T) {
	status, body := http.StatusOK, `{"tag_name":"v0.3.0","html_url":"https://example.test/r/v0.3.0"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "rk" {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	old := LatestURL
	LatestURL = srv.URL
	defer func() { LatestURL = old }()

	l, err := FetchLatest(context.Background())
	if err != nil || l.Tag != "v0.3.0" || l.URL != "https://example.test/r/v0.3.0" {
		t.Fatalf("got %+v, %v", l, err)
	}
	status = http.StatusNotFound
	if _, err := FetchLatest(context.Background()); err == nil || !strings.Contains(err.Error(), "no releases yet") {
		t.Errorf("404: %v", err)
	}
	status, body = http.StatusOK, `{"tag_name":"latest"}`
	if _, err := FetchLatest(context.Background()); err == nil {
		t.Error("a tag that is not a release must fail")
	}
}

func TestUpgradeHint(t *testing.T) {
	t.Setenv("HOMEBREW_PREFIX", "")
	l := Latest{Tag: "v0.3.0", URL: "https://example.test/r/v0.3.0"}
	if got := UpgradeHint(Build{Installed: true}, l); !strings.HasPrefix(got, "go install "+Module+"/cmd/rk@latest") {
		t.Errorf("go install: %s", got)
	}
	if got := UpgradeHint(Build{Released: true}, l); got != "download it from "+l.URL {
		t.Errorf("release: %s", got)
	}
	if got := UpgradeHint(Build{Revision: "abc"}, l); !strings.HasPrefix(got, "git pull") {
		t.Errorf("source: %s", got)
	}
	if !brewed("/opt/homebrew/Caskroom/rk/0.3.0/rk") || brewed("/home/x/go/bin/rk") {
		t.Error("brewed")
	}
}
