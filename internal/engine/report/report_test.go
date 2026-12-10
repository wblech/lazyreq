package report

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/wblech/lazyreq/internal/platform/httpexec"
	"github.com/wblech/lazyreq/internal/platform/mask"
)

func resp(status int, body []byte, h http.Header) *httpexec.Response {
	return &httpexec.Response{Status: status, StatusText: http.StatusText(status), Header: h, Body: body, Duration: 312 * time.Millisecond}
}

func TestFormatStatusLine(t *testing.T) {
	out := Format(resp(201, nil, http.Header{}), Meta{Method: "POST", Path: "/v1/x"}, mask.New())
	first := strings.SplitN(out, "\n", 2)[0]
	if !regexp.MustCompile(`^POST /v1/x → 201 Created \(\d+ms\) \[env: —\]$`).MatchString(first) {
		t.Fatalf("first line %q", first)
	}
}

func TestFormatHeadersFiltered(t *testing.T) {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("X-Request-Id", "abc123")
	h.Set("X-RateLimit-Remaining", "9")
	h.Set("Server", "nginx")
	out := Format(resp(200, nil, h), Meta{Method: "GET", Path: "/"}, mask.New())
	want := "headers: content-type: application/json, x-ratelimit-remaining: 9, x-request-id: abc123"
	if !strings.Contains(out, want+"\n") || strings.Contains(out, "server") {
		t.Fatalf("out %q", out)
	}
	verbose := Format(resp(200, nil, h), Meta{Method: "GET", Path: "/", Verbose: true}, mask.New())
	if !strings.Contains(verbose, "server: nginx") {
		t.Fatalf("verbose %q", verbose)
	}
}

func TestFormatMasksBody(t *testing.T) {
	out := Format(resp(200, []byte(`{"k":"tok-SECRET"}`), http.Header{}), Meta{Method: "GET", Path: "/", EnvName: "staging"}, mask.New("tok-SECRET"))
	if !strings.Contains(out, "•••") || strings.Contains(out, "tok-SECRET") || !strings.Contains(out, "[env: staging]") {
		t.Fatalf("out %q", out)
	}
}

func TestFormatTruncatesOnRuneBoundary(t *testing.T) {
	body := []byte("a" + strings.Repeat("é", 4500))
	out := Format(resp(200, body, http.Header{}), Meta{Method: "GET", Path: "/"}, mask.New())
	if !utf8.ValidString(out) || !strings.Contains(out, "truncado, 8.8 KB no total") {
		t.Fatalf("out tail %q", out[len(out)-80:])
	}
	if !strings.Contains(out, "body (8.8 KB): ") {
		t.Fatalf("out %q", out[:120])
	}
}

func TestFormatBinaryBody(t *testing.T) {
	out := Format(resp(200, []byte{0xff, 0xfe, 0x00}, http.Header{}), Meta{Method: "GET", Path: "/"}, mask.New())
	if !strings.Contains(out, "body: (binário, 3 bytes)") {
		t.Fatalf("out %q", out)
	}
}

func TestFormatEmptyBodyAndRunID(t *testing.T) {
	out := Format(resp(204, nil, http.Header{}), Meta{Method: "GET", Path: "/", RunID: "r_7f3a"}, mask.New())
	if !strings.Contains(out, "body: (vazio)") || !strings.HasSuffix(out, "run_id: r_7f3a") {
		t.Fatalf("out %q", out)
	}
}

func TestFormatRedirectBlocked(t *testing.T) {
	r := resp(302, nil, http.Header{})
	r.RedirectBlocked = true
	out := Format(r, Meta{Method: "GET", Path: "/"}, mask.New())
	if !strings.Contains(out, "redirect para outro host não seguido (a request carrega credenciais)") {
		t.Fatalf("out %q", out)
	}
}

func TestFormatMasksSecretStraddlingTruncation(t *testing.T) {
	body := []byte(strings.Repeat("a", 8188) + "tok-SECRET" + "zzz")
	out := Format(resp(200, body, http.Header{}), Meta{Method: "GET", Path: "/"}, mask.New("tok-SECRET"))
	if strings.Contains(out, "tok-") || strings.Contains(out, "SECRET") {
		t.Fatalf("vazou fragmento: %q", out[len(out)-80:])
	}
}

func TestFormatUnknownStatusHasNoDoubleSpace(t *testing.T) {
	r := &httpexec.Response{Status: 599, Header: http.Header{}, Duration: time.Millisecond}
	first := strings.SplitN(Format(r, Meta{Method: "GET", Path: "/"}, mask.New()), "\n", 2)[0]
	if first != "GET / → 599 (1ms) [env: —]" {
		t.Fatalf("first %q", first)
	}
}

func TestFormatHeadersSortedByName(t *testing.T) {
	h := http.Header{}
	h.Set("X-Request-Id", "1")
	h.Set("X-Request-Id-Extra", "2")
	h.Set("X-Request", "no")
	out := Format(resp(200, nil, h), Meta{Method: "GET", Path: "/"}, mask.New())
	if !strings.Contains(out, "headers: x-request-id: 1, x-request-id-extra: 2\n") {
		t.Fatalf("out %q", out)
	}
}

func TestFormatNoTruncationNoticeWhenMaskingShrinksBody(t *testing.T) {
	secret := strings.Repeat("S", 1000)
	body := []byte(strings.Repeat("a", 7500) + secret)
	out := Format(resp(200, body, http.Header{}), Meta{Method: "GET", Path: "/"}, mask.New(secret))
	if strings.Contains(out, "truncado") || !strings.Contains(out, "body (8.3 KB): ") {
		t.Fatalf("out tail %q", out[len(out)-60:])
	}
}

// With a one-character secret, masking the whole report used to eat letters
// of the fixed labels and of the run_id.
func TestFormatShortSecretKeepsLabelsAndRunID(t *testing.T) {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	r := resp(200, []byte(`{"k":"a"}`), h)
	r.RedirectBlocked = true
	meta := Meta{Method: "GET", Path: "/v1/x?key=a", EnvName: "staging", RunID: "r_7f3a"}
	out := Format(r, meta, mask.New("a"))
	for _, want := range []string{"headers: content-type: •••pplic•••tion/json", "run_id: r_7f3a", "body (", "redirect para outro host não seguido", "[env: staging]", "/v1/x?key=•••", `{"k":"•••"}`} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em:\n%s", want, out)
		}
	}
}
