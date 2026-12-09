package core

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	ProbeURL      = "https://api.anthropic.com/v1/messages"
	ProbeSentinel = "proxy-managed"
	probeBody     = `{"model":"claude-haiku-4-5","max_tokens":1,"messages":[{"role":"user","content":"hi"}]}`
	statusMarker  = "\nrk-status:"
)

func ProbeHeaders(token string) map[string]string {
	return map[string]string{
		"Authorization":     "Bearer " + token,
		"anthropic-beta":    "oauth-2025-04-20",
		"anthropic-version": "2023-06-01",
		"content-type":      "application/json",
	}
}

func ProbeBody() string { return probeBody }

func ProbeCurlArgs() []string {
	args := []string{"curl", "-sS", "--max-time", "30", "-w", statusMarker + "%{http_code}", "-X", "POST", ProbeURL, "-d", probeBody}
	for k, v := range ProbeHeaders(ProbeSentinel) {
		args = append(args, "-H", k+": "+v)
	}
	return args
}

func ParseCurlProbe(out string) (int, string, error) {
	i := strings.LastIndex(out, statusMarker)
	if i < 0 {
		return 0, "", fmt.Errorf("no status in curl output: %s", strings.TrimSpace(out))
	}
	code, err := strconv.Atoi(strings.TrimSpace(out[i+len(statusMarker):]))
	if err != nil {
		return 0, "", fmt.Errorf("bad status in curl output: %s", strings.TrimSpace(out))
	}
	return code, out[:i], nil
}

type ProbeVerdict struct {
	OK bool
	// Unsent means the request reached Anthropic without the Bearer token,
	// which Anthropic reports as an invalid x-api-key.
	Unsent bool
	Detail string
}

func ClassifyProbe(status int, body string) ProbeVerdict {
	msg := apiErrorMessage(body)
	switch {
	case status == 200:
		return ProbeVerdict{OK: true, Detail: "token accepted"}
	case status == 429:
		return ProbeVerdict{OK: true, Detail: "token accepted (rate limited)"}
	case status == 400 || status == 404:
		return ProbeVerdict{OK: true, Detail: "token accepted (" + orDefault(msg, "request rejected after authentication") + ")"}
	case status == 401 && strings.Contains(msg, "x-api-key"):
		return ProbeVerdict{Unsent: true, Detail: "Anthropic got no usable Bearer token: " + msg}
	case status == 401, status == 403 && msg != "":
		return ProbeVerdict{Detail: fmt.Sprintf("token rejected (%d): %s", status, orDefault(msg, "unauthorized"))}
	case status == 403:
		return ProbeVerdict{Detail: "blocked before Anthropic (403): " + firstLine(body)}
	}
	return ProbeVerdict{Detail: fmt.Sprintf("unexpected status %d: %s", status, orDefault(msg, firstLine(body)))}
}

func apiErrorMessage(body string) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &e) != nil {
		return ""
	}
	return e.Error.Message
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
