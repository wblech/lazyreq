// Package report formats an HTTP response as masked text for the AI.
package report

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wblech/lazyreq/internal/platform/httpexec"
	"github.com/wblech/lazyreq/internal/platform/mask"
)

// maxBodyBytes is the largest body slice shown.
const maxBodyBytes = 8192

// Meta describes the request that produced the response. Path includes the query.
type Meta struct {
	Method, Path, EnvName, RunID string
	Verbose                      bool
}

// Format renders the response as text and masks the whole result.
//
//	text := report.Format(resp, report.Meta{Method: "GET", Path: "/v1/x"}, masker)
func Format(r *httpexec.Response, meta Meta, m *mask.Masker) string {
	lines := []string{statusLine(r, meta), "headers: " + headerLine(r.Header, meta.Verbose), bodyLine(r.Body)}
	if r.RedirectBlocked {
		lines = append(lines, "redirect para outro host não seguido (a request carrega credenciais)")
	}
	if meta.RunID != "" {
		lines = append(lines, "run_id: "+meta.RunID)
	}
	return m.Apply(strings.Join(lines, "\n"))
}

func statusLine(r *httpexec.Response, meta Meta) string {
	env := meta.EnvName
	if env == "" {
		env = "—"
	}
	ms := r.Duration.Milliseconds()
	if rem := r.Duration % 1e6; rem >= 5e5 {
		ms++
	}
	return fmt.Sprintf("%s %s → %d %s (%dms) [env: %s]", meta.Method, meta.Path, r.Status, http.StatusText(r.Status), ms, env)
}

// headerLine lists the relevant headers alphabetically (all when verbose).
func headerLine(h http.Header, verbose bool) string {
	var parts []string
	for name, vals := range h {
		lower := strings.ToLower(name)
		if verbose || relevantHeader(lower) {
			parts = append(parts, lower+": "+strings.Join(vals, ", "))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

func relevantHeader(lower string) bool {
	if lower == "content-type" || lower == "location" {
		return true
	}
	for _, frag := range []string{"request-id", "ratelimit", "rate-limit"} {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func bodyLine(body []byte) string {
	if len(body) == 0 {
		return "body: (vazio)"
	}
	if !utf8.Valid(body) {
		return fmt.Sprintf("body: (binário, %d bytes)", len(body))
	}
	if len(body) <= maxBodyBytes {
		return fmt.Sprintf("body (%s): %s", sizeLabel(len(body)), body)
	}
	cut := maxBodyBytes
	for cut > 0 && !utf8.RuneStart(body[cut]) {
		cut--
	}
	return fmt.Sprintf("body (%s): %s\n… (truncado, %s no total)", sizeLabel(len(body)), body[:cut], sizeLabel(len(body)))
}

func sizeLabel(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
