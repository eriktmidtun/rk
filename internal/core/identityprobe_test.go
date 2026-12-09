package core

import (
	"strings"
	"testing"
)

func TestClassifyProbe(t *testing.T) {
	cases := []struct {
		status       int
		body         string
		ok, unsent   bool
		detailSubstr string
	}{
		{200, `{"content":[]}`, true, false, "accepted"},
		{429, `{"error":{"message":"rate limited"}}`, true, false, "rate limited"},
		{404, `{"error":{"message":"model: claude-x"}}`, true, false, "model"},
		{401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, false, true, "x-api-key"},
		{401, `{"error":{"message":"OAuth token has expired"}}`, false, false, "expired"},
		{401, `{"error":{"message":"Invalid bearer token"}}`, false, false, "Invalid bearer token"},
		{403, "Blocked by network policy: domain api.anthropic.com\n  rule: x", false, false, "Blocked by network policy"},
		{500, "oops", false, false, "500"},
	}
	for _, c := range cases {
		v := ClassifyProbe(c.status, c.body)
		if v.OK != c.ok || v.Unsent != c.unsent || !strings.Contains(v.Detail, c.detailSubstr) {
			t.Errorf("%d %s: %+v", c.status, c.body, v)
		}
	}
}

func TestProbeCurlArgsUseSentinel(t *testing.T) {
	args := strings.Join(ProbeCurlArgs(), " ")
	for _, want := range []string{"Authorization: Bearer proxy-managed", "anthropic-beta: oauth-2025-04-20", ProbeURL} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %s", want, args)
		}
	}
	if strings.Contains(args, "sk-ant") {
		t.Error("curl args must not carry a real token")
	}
}

func TestParseCurlProbe(t *testing.T) {
	code, body, err := ParseCurlProbe(`{"error":{}}` + statusMarker + "401")
	if err != nil || code != 401 || body != `{"error":{}}` {
		t.Errorf("%d %q %v", code, body, err)
	}
	if _, _, err := ParseCurlProbe("curl: (6) Could not resolve host"); err == nil {
		t.Error("want error without a status")
	}
}
