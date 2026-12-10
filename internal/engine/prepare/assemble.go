package prepare

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wblech/lazyreq/internal/platform/collection"
)

// rendered holds every request field after variable substitution.
type rendered struct {
	path    string
	headers map[string]string
	query   map[string]string
	body    renderedBody
	auth    *collection.Auth
}

// renderAll expands path (path-escaped), headers, query, body and auth, in a
// fixed order so missing variables are reported deterministically.
func renderAll(r *resolver, tpl *collection.Request, auth *collection.Auth) rendered {
	out := rendered{path: r.render(tpl.Path, url.PathEscape)}
	out.headers = renderMap(r, tpl.Headers)
	out.query = renderMap(r, tpl.Query)
	out.body = renderBody(r, tpl.Body)
	if auth != nil {
		a := renderAuth(r, auth)
		out.auth = &a
	}
	return out
}

func renderMap(r *resolver, m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for _, k := range sortedKeys(m) {
		out[k] = r.render(m[k], nil)
	}
	return out
}

// assemble builds the *http.Request and the Prepared result.
func assemble(call Call, base string, tpl *collection.Request, out rendered, used []string) (*Prepared, error) {
	full := strings.TrimRight(base, "/") + out.path
	bad := &BadURLError{Base: base, Path: tpl.Path}
	req, err := http.NewRequest(requestMethod(call.Request), full, strings.NewReader(out.body.text))
	if err != nil {
		return nil, bad
	}
	if err := checkHost(base, tpl.Path, req.URL); err != nil {
		return nil, err
	}
	secrets := fillRequest(req, out)
	all := maskForms(append(used, secrets...))
	return &Prepared{
		HTTP: req, EnvName: envName(call), Template: tpl, SecretValues: all,
		CarriesSecret: len(all) > 0, Timeout: timeoutOf(call.Collection),
	}, nil
}

// fillRequest sets headers, query and auth and returns the auth secrets.
func fillRequest(req *http.Request, out rendered) []string {
	for _, k := range sortedKeys(out.headers) {
		req.Header.Set(k, out.headers[k])
	}
	if out.body.contentType != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", out.body.contentType)
	}
	query := req.URL.Query()
	for _, k := range sortedKeys(out.query) {
		query.Set(k, out.query[k])
	}
	var secrets []string
	if out.auth != nil {
		secrets = applyAuth(*out.auth, req, query)
	}
	req.URL.RawQuery = query.Encode()
	return secrets
}

// checkHost enforces that the final URL keeps the base_url scheme and host:port.
func checkHost(base, tplPath string, final *url.URL) error {
	b, err := url.Parse(base)
	if err != nil {
		return &BadURLError{Base: base, Path: tplPath}
	}
	if b.Scheme == final.Scheme && b.Host == final.Host {
		return nil
	}
	return &HostMismatchError{Got: final.Scheme + "://" + final.Host, Want: b.Scheme + "://" + b.Host}
}

func envName(call Call) string {
	if call.Env == nil {
		return ""
	}
	return call.Env.Name
}

func timeoutOf(c *collection.Collection) time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return defaultTimeout
}

// maskForms returns every non-empty value plus its URL-encoded spellings, so
// masking also catches secrets that went out percent-encoded.
func maskForms(values []string) []string {
	var out []string
	for _, v := range values {
		if v == "" {
			continue
		}
		out = appendName(out, v)
		out = appendName(out, url.QueryEscape(v))
		out = appendName(out, url.PathEscape(v))
	}
	return out
}
