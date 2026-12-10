// Package prepare turns a request template, its collection and an
// environment into an *http.Request, enforcing variable precedence, the
// rules on where secrets may be used, the base_url host lock, auth and
// environment protection. Nothing is sent from here.
package prepare

import (
	"net/http"
	"strings"
	"time"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

const defaultTimeout = 30 * time.Second

// Call is everything Prepare needs about one execution.
type Call struct {
	Collection *collection.Collection
	Request    *collection.Request
	Env        *collection.Environment // may be nil
	Overrides  map[string]string       // literal values, never rendered
	BodyPatch  *jsonvalue.Value        // merge patch over Body.JSON
	FromAI     bool                    // the request template is AI-written: check every field and auth
	AIInputs   bool                    // the call inputs (body patch, overrides) come from the AI
	Confirmed  bool
}

// Prepared is a ready-to-send request plus what the executor must know.
type Prepared struct {
	HTTP          *http.Request
	EnvName       string
	Template      *collection.Request // patched copy of the template, unrendered
	SecretValues  []string            // secrets rendered + applied auth values
	CarriesSecret bool
	Timeout       time.Duration
}

// Prepare applies the rules in order: secret override, AI secret use,
// protection, lookup, URL, auth and body.
// Example: p, err := prepare.Prepare(prepare.Call{Collection: c, Request: r}, store).
func Prepare(call Call, secrets secretstore.Store) (*Prepared, error) {
	if err := checkRules(call); err != nil {
		return nil, err
	}
	base, err := baseURL(call)
	if err != nil {
		return nil, err
	}
	auth, err := effectiveAuth(call)
	if err != nil {
		return nil, err
	}
	tpl := patchedTemplate(call)
	res := &resolver{call: call, store: secrets}
	out := renderAll(res, tpl, auth)
	if err := res.finish(); err != nil {
		return nil, err
	}
	return assemble(call, base, tpl, out, res.used)
}

// checkRules runs the checks that need no variable values.
func checkRules(call Call) error {
	if err := checkOverrides(call); err != nil {
		return err
	}
	if err := checkAISecrets(call); err != nil {
		return err
	}
	if err := checkProtection(call); err != nil {
		return err
	}
	if err := checkBodyPatch(call); err != nil {
		return err
	}
	return checkPath(call.Request.Path)
}

// checkBodyPatch refuses a patch on text or form bodies instead of silently
// turning them into JSON.
func checkBodyPatch(call Call) error {
	b := call.Request.Body
	if call.BodyPatch == nil || b == nil {
		return nil
	}
	if b.Text != nil {
		return &BodyPatchError{Kind: "text"}
	}
	if len(b.Form) > 0 {
		return &BodyPatchError{Kind: "form"}
	}
	return nil
}

func checkOverrides(call Call) error {
	for _, name := range sortedKeys(call.Overrides) {
		if isSecret(call, name) {
			return &SecretOverrideError{Name: name}
		}
	}
	return nil
}

func requestMethod(r *collection.Request) string {
	if r.Method == "" {
		return http.MethodGet
	}
	return strings.ToUpper(r.Method)
}

func checkProtection(call Call) error {
	if call.Env == nil || call.Env.Protected == collection.ProtectNone {
		return nil
	}
	method := requestMethod(call.Request)
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if call.Env.Protected == collection.ProtectConfirm && call.Confirmed {
		return nil
	}
	return &ProtectedError{Env: call.Env.Name, Method: method, RequestID: call.Request.ID, Mode: call.Env.Protected}
}

func baseURL(call Call) (string, error) {
	if call.Env != nil && call.Env.BaseURL != "" {
		return call.Env.BaseURL, nil
	}
	if call.Collection.BaseURL != "" {
		return call.Collection.BaseURL, nil
	}
	return "", &NoBaseURLError{Collection: call.Collection.Name}
}

func checkPath(path string) error {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") {
		return &BadPathError{Path: path}
	}
	return nil
}

// patchedTemplate copies the request (maps included) and applies BodyPatch
// to the copy, so the loaded request is never mutated.
func patchedTemplate(call Call) *collection.Request {
	cp := copyRequest(call.Request)
	if call.BodyPatch == nil {
		return cp
	}
	if cp.Body == nil {
		cp.Body = &collection.Body{}
	}
	target := jsonvalue.Null()
	if cp.Body.JSON != nil {
		target = *cp.Body.JSON
	}
	merged := jsonvalue.MergePatch(target, *call.BodyPatch)
	cp.Body.JSON = &merged
	return cp
}

func cloneMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
