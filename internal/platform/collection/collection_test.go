package collection

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

const audienciasYAML = `description: API de campanhas
base_url: https://api.local:8080/v1
timeout: 45s
auth:
  type: bearer
  token: "{{api_token}}"
vars:
  api_token: { secret: true }
  tenant: acme
`

func loadGlobal(t *testing.T, files map[string]string) *Workspace {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, files)
	ws, err := Load(Paths{GlobalRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestLoadGlobalCollection(t *testing.T) {
	ws := loadGlobal(t, map[string]string{
		"collections/audiencias/collection.yaml":               audienciasYAML,
		"collections/audiencias/environments/staging.yaml":     "base_url: https://s.api\nprotected: readonly\n",
		"collections/audiencias/requests/create-audience.yaml": "name: Criar\nmethod: POST\npath: /a\n",
		"collections/audiencias/requests/admin/purge.yaml":     "method: DELETE\npath: /p\n",
	})
	c := ws.Collections["audiencias"]
	if c == nil || len(ws.Issues) != 0 {
		t.Fatalf("collection = %v, issues = %v", c, ws.Issues)
	}
	if c.Scope != ScopeGlobal || c.ScopeID != "global" || c.BaseURL == "" || c.Timeout.Seconds() != 45 {
		t.Errorf("collection header = %+v", c)
	}
	if v := c.Vars["tenant"]; v.Value == nil || *v.Value != "acme" {
		t.Errorf("tenant = %+v", v)
	}
	if !c.Vars["api_token"].Secret || c.Auth == nil || c.Auth.Token != "{{api_token}}" {
		t.Errorf("secret/auth = %+v %+v", c.Vars["api_token"], c.Auth)
	}
	if c.Envs["staging"].Protected != ProtectReadonly || c.Envs["staging"].Name != "staging" {
		t.Errorf("staging = %+v", c.Envs["staging"])
	}
	r := c.Requests["audiencias/admin/purge"]
	if r == nil || r.ID != "audiencias/admin/purge" || r.Collection != "audiencias" || len(c.Requests) != 2 {
		t.Errorf("requests = %v", c.Requests)
	}
}

func TestLoadBodyJSON(t *testing.T) {
	ws := loadGlobal(t, map[string]string{
		"collections/c/requests/r.yaml": "method: POST\nbody:\n  json: {name: \"t-{{x}}\", n: 1, q: \"42\", ok: true, z: ~}\n",
	})
	body := ws.Collections["c"].Requests["c/r"].Body
	if body == nil || body.JSON == nil {
		t.Fatalf("body = %+v issues = %v", body, ws.Issues)
	}
	if v, _ := body.JSON.Get("name"); v.Str != "t-{{x}}" {
		t.Errorf("name = %+v", v)
	}
	wantKinds := map[string]jsonvalue.Kind{"n": jsonvalue.KindNumber, "q": jsonvalue.KindString, "ok": jsonvalue.KindBool, "z": jsonvalue.KindNull}
	for k, want := range wantKinds {
		if v, _ := body.JSON.Get(k); v.Kind != want {
			t.Errorf("%s kind = %v, want %v", k, v.Kind, want)
		}
	}
}

func TestLoadIgnoresUnknownFields(t *testing.T) {
	ws := loadGlobal(t, map[string]string{
		"collections/c/requests/r.yaml": "method: GET\npath: /x\nasserts:\n  - status == 200\ncapture:\n  id: $.id\nseq: 1\nscripts_unsupported: |\n  js\n",
	})
	if len(ws.Issues) != 0 || ws.Collections["c"].Requests["c/r"] == nil {
		t.Errorf("issues = %v", ws.Issues)
	}
}

func TestProtectedFalse(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/c/environments/dev.yaml": "protected: false\n"})
	if env := ws.Collections["c"].Envs["dev"]; env == nil || env.Protected != ProtectNone || len(ws.Issues) != 0 {
		t.Errorf("env = %+v issues = %v", env, ws.Issues)
	}
}

func TestProtectedInvalid(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/c/environments/dev.yaml": "protected: maybe\n"})
	if len(ws.Issues) != 1 || !strings.Contains(ws.Issues[0].Reason, "maybe") {
		t.Errorf("issues = %v", ws.Issues)
	}
}

func TestLocalReplacesGlobal(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeTree(t, global, map[string]string{
		"collections/api/requests/a.yaml": "method: GET\n",
		"collections/api/requests/b.yaml": "method: GET\n",
	})
	local := filepath.Join(project, ".lazyreq")
	writeTree(t, local, map[string]string{"collections/api/requests/c.yaml": "method: GET\n"})
	ws, err := Load(Paths{GlobalRoot: global, LocalRoot: local})
	if err != nil {
		t.Fatal(err)
	}
	c := ws.Collections["api"]
	if c.Scope != ScopeLocal || len(c.Requests) != 1 {
		t.Errorf("collection = %+v", c)
	}
	if !regexp.MustCompile(`^local-[0-9a-f]{12}$`).MatchString(c.ScopeID) {
		t.Errorf("ScopeID = %q", c.ScopeID)
	}
}

func TestMalformedFileIsolated(t *testing.T) {
	ws := loadGlobal(t, map[string]string{
		"collections/c/requests/bad.yaml":  "method: [",
		"collections/c/requests/good.yaml": "method: GET\n",
	})
	if len(ws.Issues) != 1 || !strings.HasSuffix(ws.Issues[0].Path, "bad.yaml") || ws.Issues[0].Reason == "" {
		t.Fatalf("issues = %v", ws.Issues)
	}
	if ws.Collections["c"].Requests["c/good"] == nil {
		t.Error("good request should load")
	}
}

func TestDirWithoutCollectionYAMLIsCollection(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/bare/requests/r.yaml": "method: GET\n"})
	if ws.Collections["bare"] == nil || len(ws.Issues) != 0 {
		t.Errorf("collections = %v issues = %v", ws.Collections, ws.Issues)
	}
}

func TestLoadMissingRootsIsEmpty(t *testing.T) {
	ws, err := Load(Paths{GlobalRoot: filepath.Join(t.TempDir(), "nope")})
	if err != nil || len(ws.Collections) != 0 {
		t.Errorf("ws = %+v err = %v", ws, err)
	}
}

func TestFindLocalRoot(t *testing.T) {
	tmp := t.TempDir()
	deep := filepath.Join(tmp, "a", "b")
	for _, d := range []string{deep, filepath.Join(tmp, ".lazyreq")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := FindLocalRoot(deep)
	if !ok || got != filepath.Join(tmp, ".lazyreq") {
		t.Errorf("FindLocalRoot = %q, %v", got, ok)
	}
	if _, ok := FindLocalRoot(t.TempDir()); ok {
		t.Error("expected no local root")
	}
}

func TestScopeIDFor(t *testing.T) {
	if got := ScopeIDFor(ScopeGlobal, "/x/.lazyreq"); got != "global" {
		t.Errorf("global = %q", got)
	}
	a, b := ScopeIDFor(ScopeLocal, "/p1/.lazyreq"), ScopeIDFor(ScopeLocal, "/p2/.lazyreq")
	if a == b || len(a) != len("local-")+12 {
		t.Errorf("ids = %q %q", a, b)
	}
}

func TestFindNotFound(t *testing.T) {
	ws := loadGlobal(t, nil)
	_, _, err := ws.Find("x/y")
	if err == nil || !strings.Contains(err.Error(), `"x/y"`) {
		t.Errorf("err = %v", err)
	}
}

func TestFindFound(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/c/requests/d/r.yaml": "method: GET\n"})
	c, r, err := ws.Find("c/d/r")
	if err != nil || c.Name != "c" || r.ID != "c/d/r" {
		t.Errorf("c=%v r=%v err=%v", c, r, err)
	}
}

func fullRequest() *Request {
	body := jsonvalue.Object(
		jsonvalue.Member{Key: "name", Value: jsonvalue.String("t-{{x}}")},
		jsonvalue.Member{Key: "code", Value: jsonvalue.String("42")},
		jsonvalue.Member{Key: "n", Value: jsonvalue.Value{Kind: jsonvalue.KindNumber, Number: "1.50"}},
		jsonvalue.Member{Key: "ok", Value: jsonvalue.Value{Kind: jsonvalue.KindBool, Bool: true}},
		jsonvalue.Member{Key: "z", Value: jsonvalue.Null()},
		jsonvalue.Member{Key: "l", Value: jsonvalue.Array(jsonvalue.String("a"))},
	)
	val := "v1"
	return &Request{Name: "N", Description: "D", Tags: []string{"a", "b"}, Method: "POST", Path: "/a/{{id}}",
		Headers: map[string]string{"X-A": "1"}, Query: map[string]string{"q": "x"},
		Body: &Body{JSON: &body},
		Vars: Vars{
			"id":   {Description: "ID", Example: "42"},
			"tok":  {Secret: true},
			"dflt": {Value: &val, Description: "d"},
		},
		Auth:     &Auth{Type: "apikey", In: "header", Name: "X-Key", Value: "{{k}}"},
		Examples: []Example{{Name: "ok", Status: 201, Body: jsonvalue.Object(jsonvalue.Member{Key: "id", Value: jsonvalue.String("a1")})}},
		Origin:   "ai", Verified: true}
}

func roundTrip(t *testing.T, id string, in *Request) *Request {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "collections", "c")
	path, err := WriteRequest(&Collection{Name: "c", Dir: dir}, id, in)
	if err != nil {
		t.Fatal(err)
	}
	assertNoEmptyKeys(t, path)
	ws, err := Load(Paths{GlobalRoot: root})
	if err != nil || len(ws.Issues) != 0 {
		t.Fatalf("err = %v issues = %v", err, ws.Issues)
	}
	got := ws.Collections["c"].Requests["c/"+id]
	if got == nil {
		t.Fatalf("request c/%s not loaded", id)
	}
	got.ID, got.Collection = "", ""
	return got
}

func TestWriteRequestRoundTrip(t *testing.T) {
	text, form := "raw {{x}}", map[string]string{"a": "1", "b": "2"}
	cases := map[string]*Request{
		"admin/full": fullRequest(),
		"text":       {Method: "POST", Body: &Body{Text: &text}},
		"form":       {Method: "POST", Body: &Body{Form: form}},
	}
	for id, in := range cases {
		if got := roundTrip(t, id, in); !reflect.DeepEqual(got, in) {
			t.Errorf("%s: got %+v want %+v", id, got, in)
		}
	}
}

func assertNoEmptyKeys(t *testing.T, path string) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	for _, bad := range []string{"headers:", "query:", "tags:", "vars:", "auth:", "{}", "[]"} {
		if strings.Contains(string(raw), bad) && !strings.Contains(path, "full") {
			t.Errorf("file contains %q:\n%s", bad, raw)
		}
	}
}

func TestBoolCaseVariants(t *testing.T) {
	ws := loadGlobal(t, map[string]string{
		"collections/c/requests/r.yaml": "body:\n  json: {a: True, b: TRUE, c: False}\n",
	})
	j := ws.Collections["c"].Requests["c/r"].Body.JSON
	for k, want := range map[string]bool{"a": true, "b": true, "c": false} {
		if v, _ := j.Get(k); v.Kind != jsonvalue.KindBool || v.Bool != want {
			t.Errorf("%s = %+v, want %v", k, v, want)
		}
	}
}

func TestProtectedNonScalarIsIssue(t *testing.T) {
	for _, in := range []string{"protected: {level: readonly}\n", "protected: [readonly]\n"} {
		ws := loadGlobal(t, map[string]string{"collections/c/environments/dev.yaml": in})
		if len(ws.Issues) != 1 || !strings.Contains(ws.Issues[0].Reason, "protected inválido") {
			t.Errorf("%q: issues = %v", in, ws.Issues)
		}
	}
}

func TestUnreadableEnvironmentsDirIsIssue(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/c/environments": "not a dir"})
	if len(ws.Issues) != 1 || !strings.HasSuffix(ws.Issues[0].Path, "environments") {
		t.Errorf("issues = %v", ws.Issues)
	}
}

func TestUnreadableRequestsDirIsIssue(t *testing.T) {
	ws := loadGlobal(t, map[string]string{"collections/c/requests": "not a dir"})
	if len(ws.Issues) != 1 || !strings.HasSuffix(ws.Issues[0].Path, "requests") {
		t.Errorf("issues = %v", ws.Issues)
	}
}

func TestWriteRequestRejectsDegenerateIDs(t *testing.T) {
	for _, id := range []string{".", "a/", "", "a/."} {
		_, err := WriteRequest(&Collection{Dir: t.TempDir()}, id, &Request{})
		if err == nil || !strings.Contains(err.Error(), "id de request inválido") {
			t.Errorf("id %q: err = %v", id, err)
		}
	}
}

func TestWriteRequestRejectsEscape(t *testing.T) {
	_, err := WriteRequest(&Collection{Dir: t.TempDir()}, "../x", &Request{})
	if err == nil || !strings.Contains(err.Error(), "../x") {
		t.Errorf("err = %v", err)
	}
}

// Integers must not be written with a !!float tag.
func TestWriteRequestNumberTags(t *testing.T) {
	num := func(lit string) jsonvalue.Value {
		return jsonvalue.Value{Kind: jsonvalue.KindNumber, Number: json.Number(lit)}
	}
	body := jsonvalue.Object(
		jsonvalue.Member{Key: "i", Value: num("42")}, jsonvalue.Member{Key: "neg", Value: num("-7")},
		jsonvalue.Member{Key: "f", Value: num("1.50")}, jsonvalue.Member{Key: "e", Value: num("1e3")},
	)
	root := t.TempDir()
	c := &Collection{Name: "c", Dir: filepath.Join(root, "collections", "c")}
	path, err := WriteRequest(c, "n", &Request{Method: "POST", Body: &Body{JSON: &body}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if strings.Contains(text, "i: !!float") || strings.Contains(text, "neg: !!float") || !strings.Contains(text, "i: 42") {
		t.Fatalf("inteiro com tag float:\n%s", text)
	}
	if !strings.Contains(text, "f: 1.50") || !strings.Contains(text, "e: 1e3") {
		t.Fatalf("float escrito errado:\n%s", text)
	}
	got := roundTrip(t, "n", &Request{Method: "POST", Body: &Body{JSON: &body}})
	if !reflect.DeepEqual(got.Body.JSON, &body) {
		t.Fatalf("round trip: %+v", got.Body.JSON)
	}
}
