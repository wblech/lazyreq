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
	"github.com/wblech/lazyreq/internal/platform/textnorm"
)

// maxBodyBytes is the largest body slice shown.
const maxBodyBytes = 8192

// Meta describes the request that produced the response. Path includes the query.
type Meta struct {
	Method, Path, EnvName, RunID string
	Verbose                      bool
}

// Format renders the response as text. Only the parts that come from the
// server or carry request data (path with query, status text, headers, body)
// are masked; fixed labels, env and run_id are appended as they are, so a
// short secret cannot eat letters of them.
//
//	text := report.Format(resp, report.Meta{Method: "GET", Path: "/v1/x"}, masker)
func Format(r *httpexec.Response, meta Meta, m *mask.Masker) string {
	lines := []string{statusLine(r, meta, m), "headers: " + m.Apply(headerLine(r.Header, meta.Verbose)), bodyLine(r.Body, m)}
	if r.RedirectBlocked {
		lines = append(lines, "redirect para outro host não seguido (a request carrega credenciais)")
	}
	if meta.RunID != "" {
		lines = append(lines, "run_id: "+meta.RunID)
	}
	return strings.Join(lines, "\n")
}

func statusLine(r *httpexec.Response, meta Meta, m *mask.Masker) string {
	env := meta.EnvName
	if env == "" {
		env = "—"
	}
	ms := r.Duration.Milliseconds()
	if rem := r.Duration % 1e6; rem >= 5e5 {
		ms++
	}
	text := r.StatusText
	if text == "" {
		text = http.StatusText(r.Status)
	}
	status := strings.TrimSpace(fmt.Sprintf("%d %s", r.Status, m.Apply(text)))
	return fmt.Sprintf("%s %s → %s (%dms) [env: %s]", meta.Method, m.Apply(meta.Path), status, ms, env)
}

// headerLine lists the relevant headers sorted by name (all when verbose).
func headerLine(h http.Header, verbose bool) string {
	var names []string
	for name := range h {
		lower := strings.ToLower(name)
		if verbose || relevantHeader(lower) {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, strings.ToLower(name)+": "+strings.Join(h[name], ", "))
	}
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

// bodyLine masks the body BEFORE truncating, so a secret straddling the cut
// cannot leak a fragment. The size label uses the original length.
func bodyLine(body []byte, m *mask.Masker) string {
	if len(body) == 0 {
		return "body: (vazio)"
	}
	if !utf8.Valid(body) {
		return fmt.Sprintf("body: (binário, %d bytes)", len(body))
	}
	text := m.Apply(string(body))
	label := sizeLabel(len(body))
	if len(text) <= maxBodyBytes {
		return fmt.Sprintf("body (%s): %s", label, text)
	}
	return fmt.Sprintf("body (%s): %s\n… (truncado, %s no total)", label, textnorm.CutOnRune(text, maxBodyBytes), label)
}

func sizeLabel(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
