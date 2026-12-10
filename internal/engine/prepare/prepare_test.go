package prepare

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

func str(s string) *string { return &s }

func fixtureCollection() *collection.Collection {
	return &collection.Collection{
		Name: "aud", Scope: collection.ScopeGlobal, ScopeID: "global",
		BaseURL: "https://api.test/v1",
		Auth:    &collection.Auth{Type: "bearer", Token: "{{api_token}}"},
		Vars: collection.Vars{
			"api_token": {Secret: true},
			"tenant":    {Value: str("acme")},
		},
		Envs: map[string]*collection.Environment{"staging": fixtureEnv()},
	}
}

func fixtureEnv() *collection.Environment {
	return &collection.Environment{
		Name: "staging",
		Vars: collection.Vars{"tenant": {Value: str("acme-stg")}},
	}
}

func fixtureStore(t *testing.T) *secretstore.Memory {
	t.Helper()
	s := secretstore.NewMemory()
	if err := s.Set(secretstore.Key("global", "aud", "", "api_token"), "tok-SECRET"); err != nil {
		t.Fatal(err)
	}
	return s
}

func getReq(path string) *collection.Request {
	return &collection.Request{ID: "aud/r", Method: "GET", Path: path}
}

func prep(t *testing.T, call Call, s secretstore.Store) (*Prepared, error) {
	t.Helper()
	if call.Collection == nil {
		call.Collection = fixtureCollection()
	}
	if s == nil {
		s = fixtureStore(t)
	}
	return Prepare(call, s)
}

func mustPrep(t *testing.T, call Call) *Prepared {
	t.Helper()
	p, err := prep(t, call, nil)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	return p
}

func asErr[T error](t *testing.T, err error) T {
	t.Helper()
	var target T
	if !errors.As(err, &target) {
		t.Fatalf("erro = %T %v, queria %T", err, err, target)
	}
	return target
}

func tenantReq() *collection.Request {
	r := getReq("/x")
	r.Headers = map[string]string{"X-T": "{{tenant}}"}
	return r
}

func TestPrecedence(t *testing.T) {
	cases := []struct {
		name string
		env  *collection.Environment
		ov   map[string]string
		want string
	}{
		{"no env", nil, nil, "acme"},
		{"env", fixtureEnv(), nil, "acme-stg"},
		{"override", fixtureEnv(), map[string]string{"tenant": "zz"}, "zz"},
	}
	for _, c := range cases {
		p := mustPrep(t, Call{Request: tenantReq(), Env: c.env, Overrides: c.ov})
		if got := p.HTTP.Header.Get("X-T"); got != c.want {
			t.Errorf("%s: X-T = %q, queria %q", c.name, got, c.want)
		}
	}
}

func TestBearerApplied(t *testing.T) {
	p := mustPrep(t, Call{Request: getReq("/x")})
	if got := p.HTTP.Header.Get("Authorization"); got != "Bearer tok-SECRET" {
		t.Fatalf("Authorization = %q", got)
	}
	if !p.CarriesSecret {
		t.Error("CarriesSecret = false")
	}
	assertContains(t, p.SecretValues, "tok-SECRET", "Bearer tok-SECRET")
}

func assertContains(t *testing.T, list []string, want ...string) {
	t.Helper()
	for _, w := range want {
		found := false
		for _, s := range list {
			found = found || s == w
		}
		if !found {
			t.Errorf("SecretValues %v sem %q", list, w)
		}
	}
}

func TestEnvSecretBeatsCollection(t *testing.T) {
	s := fixtureStore(t)
	_ = s.Set(secretstore.Key("global", "aud", "staging", "api_token"), "env-tok")
	p, err := prep(t, Call{Request: getReq("/x"), Env: fixtureEnv()}, s)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.HTTP.Header.Get("Authorization"); got != "Bearer env-tok" {
		t.Fatalf("Authorization = %q", got)
	}
}

func TestEmptySecretIsMissing(t *testing.T) {
	s := secretstore.NewMemory()
	_ = s.Set(secretstore.Key("global", "aud", "", "api_token"), "")
	_, err := prep(t, Call{Request: getReq("/x")}, s)
	m := asErr[*MissingVarsError](t, err)
	v := m.Vars[0]
	if v.Name != "api_token" || !v.Secret {
		t.Fatalf("Vars[0] = %+v", v)
	}
	if !strings.Contains(v.Hint, "lazyreq secret set aud api_token") {
		t.Errorf("Hint = %q", v.Hint)
	}
}

func TestEnvDeclaredSecretHintHasEnv(t *testing.T) {
	env := fixtureEnv()
	env.Vars["env_only"] = collection.VarDecl{Secret: true}
	r := getReq("/x")
	r.Headers = map[string]string{"X-E": "{{env_only}}"}
	_, err := prep(t, Call{Request: r, Env: env}, nil)
	m := asErr[*MissingVarsError](t, err)
	if !strings.Contains(m.Error(), "lazyreq secret set aud/staging env_only") {
		t.Errorf("Error() = %q", m.Error())
	}
}

func TestMissingVarsCollected(t *testing.T) {
	r := getReq("/c/{{cid}}/x/{{other}}")
	r.Vars = collection.Vars{"cid": {Description: "ID", Example: "42"}}
	_, err := prep(t, Call{Request: r}, nil)
	m := asErr[*MissingVarsError](t, err)
	if len(m.Vars) != 2 {
		t.Fatalf("Vars = %+v", m.Vars)
	}
	if !strings.Contains(m.Error(), "cid: ID (ex: 42)") {
		t.Errorf("Error() = %q", m.Error())
	}
}

func TestSecretOverrideRefused(t *testing.T) {
	_, err := prep(t, Call{Request: getReq("/x"), Overrides: map[string]string{"api_token": "x"}}, nil)
	e := asErr[*SecretOverrideError](t, err)
	if !strings.Contains(e.Error(), `"api_token"`) {
		t.Errorf("Error() = %q", e.Error())
	}
}

func aiCall(r *collection.Request) Call { return Call{Request: r, FromAI: true} }

func TestAISecretInHeaderRefused(t *testing.T) {
	r := getReq("/x")
	r.Headers = map[string]string{"X-K": "{{api_token}}"}
	_, err := prep(t, aiCall(r), nil)
	asErr[*SecretNotAllowedError](t, err)
}

func TestAISecretInPatchRefused(t *testing.T) {
	r := getReq("/x")
	patch := jsonvalue.Object(jsonvalue.Member{Key: "k", Value: jsonvalue.String("{{api_token}}")})
	c := aiCall(r)
	c.BodyPatch = &patch
	_, err := prep(t, c, nil)
	e := asErr[*SecretNotAllowedError](t, err)
	if e.Where != "body_patch" {
		t.Errorf("Where = %q", e.Where)
	}
}

func TestAISecretInOverrideValueRefused(t *testing.T) {
	c := aiCall(getReq("/x"))
	c.Overrides = map[string]string{"tenant": "{{api_token}}"}
	_, err := prep(t, c, nil)
	asErr[*SecretNotAllowedError](t, err)
}

func TestHumanSecretInHeaderAllowed(t *testing.T) {
	r := getReq("/x")
	r.Headers = map[string]string{"X-K": "{{api_token}}"}
	p := mustPrep(t, Call{Request: r})
	if p.HTTP.Header.Get("X-K") != "tok-SECRET" || !p.CarriesSecret {
		t.Errorf("X-K = %q carries=%v", p.HTTP.Header.Get("X-K"), p.CarriesSecret)
	}
}

func TestAIAuthBlockRefused(t *testing.T) {
	r := getReq("/x")
	r.Auth = &collection.Auth{Type: "bearer", Token: "abc"}
	_, err := prep(t, aiCall(r), nil)
	e := asErr[*SecretNotAllowedError](t, err)
	if e.Where != "auth" {
		t.Errorf("Where = %q", e.Where)
	}
}

func TestAIUsesCollectionAuth(t *testing.T) {
	p := mustPrep(t, aiCall(getReq("/x")))
	if p.HTTP.Header.Get("Authorization") != "Bearer tok-SECRET" {
		t.Errorf("Authorization = %q", p.HTTP.Header.Get("Authorization"))
	}
}

func TestBadPath(t *testing.T) {
	for _, path := range []string{"http://evil/x", "x"} {
		_, err := prep(t, Call{Request: getReq(path)}, nil)
		asErr[*BadPathError](t, err)
	}
}

func TestNoBaseURL(t *testing.T) {
	col := fixtureCollection()
	col.BaseURL = ""
	_, err := prep(t, Call{Collection: col, Request: getReq("/x")}, nil)
	asErr[*NoBaseURLError](t, err)
}

func TestPathEscapingAndJoin(t *testing.T) {
	col := fixtureCollection()
	col.BaseURL = "https://api.test/v1/"
	r := getReq("/c/{{cid}}")
	r.Query = map[string]string{"q": "ã b"}
	p := mustPrep(t, Call{Collection: col, Request: r, Overrides: map[string]string{"cid": "a b/c"}})
	if got := p.HTTP.URL.String(); got != "https://api.test/v1/c/a%20b%2Fc?q=%C3%A3+b" {
		t.Fatalf("URL = %q", got)
	}
}

func TestEnvBaseURLOverrides(t *testing.T) {
	env := fixtureEnv()
	env.BaseURL = "https://stg.test"
	p := mustPrep(t, Call{Request: getReq("/x"), Env: env})
	if p.HTTP.URL.Host != "stg.test" {
		t.Errorf("host = %q", p.HTTP.URL.Host)
	}
	if p.EnvName != "staging" {
		t.Errorf("EnvName = %q", p.EnvName)
	}
}

func postReq() *collection.Request {
	r := getReq("/x")
	r.Method = "POST"
	return r
}

func TestReadonlyBlocksWrite(t *testing.T) {
	env := fixtureEnv()
	env.Protected = collection.ProtectReadonly
	_, err := prep(t, Call{Request: postReq(), Env: env, Confirmed: true}, nil)
	e := asErr[*ProtectedError](t, err)
	if !strings.Contains(e.Error(), "somente leitura") {
		t.Errorf("Error() = %q", e.Error())
	}
	mustPrep(t, Call{Request: getReq("/x"), Env: env})
}

func TestConfirmNeedsConfirmed(t *testing.T) {
	env := fixtureEnv()
	env.Protected = collection.ProtectConfirm
	req := postReq()
	req.ID = ""
	_, err := prep(t, Call{Request: req, Env: env}, nil)
	e := asErr[*ProtectedError](t, err)
	if !strings.Contains(e.Error(), "escrita só pelo terminal") {
		t.Errorf("Error() = %q", e.Error())
	}
	mustPrep(t, Call{Request: req, Env: env, Confirmed: true})
}

func TestConfirmMessageWithRequestID(t *testing.T) {
	e := &ProtectedError{Env: "prod", Method: "POST", RequestID: "aud/r", Mode: collection.ProtectConfirm}
	want := "environment \"prod\" protegido; rode `lazyreq run aud/r --env prod` no terminal"
	if e.Error() != want {
		t.Errorf("Error() = %q", e.Error())
	}
}

func readBody(t *testing.T, r *http.Request) string {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBodyPatchAndJSON(t *testing.T) {
	base, _ := jsonvalue.Parse([]byte(`{"name":"t-{{tenant}}","type":"static"}`))
	patch, _ := jsonvalue.Parse([]byte(`{"type":"dynamic"}`))
	r := postReq()
	r.Body = &collection.Body{JSON: &base}
	p := mustPrep(t, Call{Request: r, BodyPatch: &patch})
	if got := readBody(t, p.HTTP); got != `{"name":"t-acme","type":"dynamic"}` {
		t.Fatalf("body = %s", got)
	}
	if p.HTTP.Header.Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q", p.HTTP.Header.Get("Content-Type"))
	}
	tpl, _ := p.Template.Body.JSON.MarshalJSON()
	if !strings.Contains(string(tpl), "dynamic") || !strings.Contains(string(tpl), "{{tenant}}") {
		t.Errorf("Template body = %s", tpl)
	}
	orig, _ := base.MarshalJSON()
	if !strings.Contains(string(orig), "static") {
		t.Errorf("template original mutado: %s", orig)
	}
}

func TestFormTextAndExplicitContentType(t *testing.T) {
	r := postReq()
	r.Body = &collection.Body{Form: map[string]string{"b": "2 3", "a": "{{tenant}}"}}
	p := mustPrep(t, Call{Request: r})
	if got := readBody(t, p.HTTP); got != "a=acme&b=2+3" {
		t.Errorf("form = %q", got)
	}
	if p.HTTP.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", p.HTTP.Header.Get("Content-Type"))
	}
	r2 := postReq()
	r2.Body = &collection.Body{Text: str("hi {{tenant}}")}
	r2.Headers = map[string]string{"content-type": "application/xml"}
	p2 := mustPrep(t, Call{Request: r2})
	if readBody(t, p2.HTTP) != "hi acme" || p2.HTTP.Header.Get("Content-Type") != "application/xml" {
		t.Errorf("text ct = %q", p2.HTTP.Header.Get("Content-Type"))
	}
}

func TestBasicAndAPIKey(t *testing.T) {
	col := fixtureCollection()
	col.Auth = &collection.Auth{Type: "basic", Username: "u", Password: "{{api_token}}"}
	p := mustPrep(t, Call{Collection: col, Request: getReq("/x")})
	creds := base64.StdEncoding.EncodeToString([]byte("u:tok-SECRET"))
	assertContains(t, p.SecretValues, "tok-SECRET", creds, "Basic "+creds)
	col.Auth = &collection.Auth{Type: "apikey", In: "query", Name: "k", Value: "{{api_token}}"}
	p = mustPrep(t, Call{Collection: col, Request: getReq("/x")})
	if p.HTTP.URL.Query().Get("k") != "tok-SECRET" {
		t.Errorf("URL = %s", p.HTTP.URL)
	}
	col.Auth = &collection.Auth{Type: "apikey", In: "header", Name: "X-Key", Value: "v1"}
	p = mustPrep(t, Call{Collection: col, Request: getReq("/x")})
	if p.HTTP.Header.Get("X-Key") != "v1" || !p.CarriesSecret {
		t.Errorf("X-Key = %q", p.HTTP.Header.Get("X-Key"))
	}
	assertContains(t, p.SecretValues, "v1")
}

func TestAuthNone(t *testing.T) {
	r := getReq("/x")
	r.Auth = &collection.Auth{Type: "none"}
	p := mustPrep(t, Call{Request: r})
	if p.HTTP.Header.Get("Authorization") != "" || p.CarriesSecret || len(p.SecretValues) != 0 {
		t.Errorf("auth none vazou: %v %v", p.HTTP.Header, p.SecretValues)
	}
}

func TestUnsupportedAuth(t *testing.T) {
	col := fixtureCollection()
	col.Auth = &collection.Auth{Type: "command"}
	_, err := prep(t, Call{Collection: col, Request: getReq("/x")}, nil)
	asErr[*UnsupportedAuthError](t, err)
}

func TestTimeoutDefaultAndCollection(t *testing.T) {
	if p := mustPrep(t, Call{Request: getReq("/x")}); p.Timeout.Seconds() != 30 {
		t.Errorf("Timeout = %v", p.Timeout)
	}
	col := fixtureCollection()
	col.Timeout = 5e9
	if p := mustPrep(t, Call{Collection: col, Request: getReq("/x")}); p.Timeout.Seconds() != 5 {
		t.Errorf("Timeout = %v", p.Timeout)
	}
}

func TestTemplateDoesNotAliasRequest(t *testing.T) {
	r := tenantReq()
	p := mustPrep(t, Call{Request: r})
	p.Template.Headers["X-T"] = "mutado"
	if r.Headers["X-T"] != "{{tenant}}" {
		t.Errorf("request original mutado: %v", r.Headers)
	}
}

func TestOverrideValueIsLiteral(t *testing.T) {
	p := mustPrep(t, Call{Request: tenantReq(), Overrides: map[string]string{"tenant": "{{other}}"}})
	if p.HTTP.Header.Get("X-T") != "{{other}}" {
		t.Errorf("X-T = %q", p.HTTP.Header.Get("X-T"))
	}
}

func TestHostLockHostilePathsStayOnBase(t *testing.T) {
	for _, path := range []string{"//evil.test/x", "/@evil.test/x", "/x@evil.test", "/\\evil.test", "/{{cid}}"} {
		p, err := prep(t, Call{Request: getReq(path), Overrides: map[string]string{"cid": "@evil.test"}}, nil)
		if err != nil {
			continue
		}
		if p.HTTP.URL.Host != "api.test" || p.HTTP.URL.Scheme != "https" {
			t.Errorf("path %q saiu do host: %s", path, p.HTTP.URL)
		}
	}
}

// Prepare always builds the URL as base+escaped path, so a mismatch cannot be
// forced through it today; the guard is exercised directly as defense in depth.
func TestCheckHostGuard(t *testing.T) {
	evil, _ := url.Parse("https://evil.test/x")
	asErr[*HostMismatchError](t, checkHost("https://api.test/v1", "/x", evil))
	other, _ := url.Parse("http://api.test/x")
	if err := checkHost("https://api.test", "/x", other); err == nil {
		t.Error("esquema diferente deveria falhar")
	}
}

func TestMalformedEscapeDoesNotLeakSecret(t *testing.T) {
	r := getReq("/u/{{api_token}}/%zz")
	_, err := prep(t, Call{Request: r}, nil)
	asErr[*BadURLError](t, err)
	if strings.Contains(err.Error(), "tok-SECRET") {
		t.Errorf("erro vaza segredo: %v", err)
	}
}

func TestMaskCoversEncodedForms(t *testing.T) {
	col := fixtureCollection()
	col.Auth = &collection.Auth{Type: "apikey", In: "query", Name: "k", Value: "{{api_token}}"}
	s := secretstore.NewMemory()
	_ = s.Set(secretstore.Key("global", "aud", "", "api_token"), "ab+c/d=")
	r := getReq("/p/{{api_token}}")
	p, err := prep(t, Call{Collection: col, Request: r}, s)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, p.SecretValues, "ab+c/d=", "ab%2Bc%2Fd%3D")
	if !strings.Contains(p.HTTP.URL.String(), "ab%2Bc%2Fd%3D") {
		t.Fatalf("URL = %s", p.HTTP.URL)
	}
}

func TestBodyPatchRefusedOnTextAndForm(t *testing.T) {
	patch := jsonvalue.Object()
	text := postReq()
	text.Body = &collection.Body{Text: str("x")}
	form := postReq()
	form.Body = &collection.Body{Form: map[string]string{"a": "1"}}
	for kind, r := range map[string]*collection.Request{"text": text, "form": form} {
		_, err := prep(t, Call{Request: r, BodyPatch: &patch}, nil)
		e := asErr[*BodyPatchError](t, err)
		if e.Kind != kind || !strings.Contains(e.Error(), "body_patch só se aplica a body json") {
			t.Errorf("%s: %v", kind, e)
		}
	}
}

func TestTemplateIsDeepCopy(t *testing.T) {
	js, _ := jsonvalue.Parse([]byte(`{"a":{"b":"1"}}`))
	r := postReq()
	r.Body = &collection.Body{JSON: &js, Form: map[string]string{"f": "1"}}
	r.Vars = collection.Vars{"v": {Value: str("orig")}}
	r.Tags = []string{"t"}
	p := mustPrep(t, Call{Request: r})
	p.Template.Body.JSON.Members[0].Value.Members[0].Value.Str = "mutado"
	p.Template.Body.Form["f"] = "mutado"
	*p.Template.Vars["v"].Value = "mutado"
	p.Template.Tags[0] = "mutado"
	got, _ := js.MarshalJSON()
	if string(got) != `{"a":{"b":"1"}}` || r.Body.Form["f"] != "1" || *r.Vars["v"].Value != "orig" || r.Tags[0] != "t" {
		t.Errorf("original mutado: %s %v %v %v", got, r.Body.Form, *r.Vars["v"].Value, r.Tags)
	}
}

func TestAIRefusesSecretInEveryField(t *testing.T) {
	keyed, _ := jsonvalue.Parse([]byte(`{"{{api_token}}":"v"}`))
	mk := func(edit func(r *collection.Request)) *collection.Request {
		r := postReq()
		edit(r)
		return r
	}
	cases := map[string]*collection.Request{
		"path":  getReq("/p/{{api_token}}"),
		"query": mk(func(r *collection.Request) { r.Query = map[string]string{"q": "{{api_token}}"} }),
		"text":  mk(func(r *collection.Request) { r.Body = &collection.Body{Text: str("{{api_token}}")} }),
		"form":  mk(func(r *collection.Request) { r.Body = &collection.Body{Form: map[string]string{"a": "{{api_token}}"}} }),
		"jsonk": mk(func(r *collection.Request) { r.Body = &collection.Body{JSON: &keyed} }),
	}
	for name, r := range cases {
		_, err := prep(t, aiCall(r), nil)
		if _, ok := err.(*SecretNotAllowedError); !ok {
			t.Errorf("%s: erro = %T %v", name, err, err)
		}
	}
}

func TestLowercaseMethodIsProtected(t *testing.T) {
	env := fixtureEnv()
	env.Protected = collection.ProtectReadonly
	r := getReq("/x")
	r.Method = "post"
	_, err := prep(t, Call{Request: r, Env: env}, nil)
	asErr[*ProtectedError](t, err)
}

func TestAIInputsPatchRefusedOnHumanTemplate(t *testing.T) {
	patch := jsonvalue.Object(jsonvalue.Member{Key: "k", Value: jsonvalue.String("{{api_token}}")})
	c := Call{Request: getReq("/x"), AIInputs: true, BodyPatch: &patch}
	_, err := prep(t, c, nil)
	e := asErr[*SecretNotAllowedError](t, err)
	if e.Where != "body_patch" {
		t.Errorf("Where = %q", e.Where)
	}
	c.AIInputs = false
	if _, err := prep(t, c, nil); err != nil {
		t.Errorf("sem AIInputs a patch é permitida: %v", err)
	}
}

func TestBadURLErrorUsesTemplatePath(t *testing.T) {
	err := checkHost("::bad", "/{{x}}", &url.URL{Path: "/SECRET"})
	if e := asErr[*BadURLError](t, err); e.Path != "/{{x}}" {
		t.Errorf("Path = %q", e.Path)
	}
}
