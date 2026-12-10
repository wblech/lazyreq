package collection

import (
	"os"
	"path/filepath"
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

func TestWriteRequestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c := &Collection{Name: "c", Dir: dir}
	body := jsonvalue.Object(
		jsonvalue.Member{Key: "name", Value: jsonvalue.String("t-{{x}}")},
		jsonvalue.Member{Key: "code", Value: jsonvalue.String("42")},
		jsonvalue.Member{Key: "n", Value: jsonvalue.Value{Kind: jsonvalue.KindNumber, Number: "1.50"}},
	)
	in := &Request{Name: "N", Description: "D", Method: "POST", Path: "/a", Body: &Body{JSON: &body},
		Examples: []Example{{Name: "ok", Status: 201, Body: jsonvalue.Object(jsonvalue.Member{Key: "id", Value: jsonvalue.String("a1")})}},
		Origin:   "ai", Verified: true}
	path, err := WriteRequest(c, "admin/new", in)
	if err != nil || path != filepath.Join(dir, "requests", "admin", "new.yaml") {
		t.Fatalf("path = %q err = %v", path, err)
	}
	assertNoEmptyKeys(t, path)
	assertReloaded(t, dir, in)
}

func assertNoEmptyKeys(t *testing.T, path string) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	for _, bad := range []string{"headers:", "query:", "tags:", "vars:", "auth:", "{}", "[]"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("file contains %q:\n%s", bad, raw)
		}
	}
}

func assertReloaded(t *testing.T, dir string, want *Request) {
	t.Helper()
	root := t.TempDir()
	dst := filepath.Join(root, "collections", "c")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dst); err != nil {
		t.Fatal(err)
	}
	ws, err := Load(Paths{GlobalRoot: root})
	if err != nil || len(ws.Issues) != 0 {
		t.Fatalf("err = %v issues = %v", err, ws.Issues)
	}
	got := ws.Collections["c"].Requests["c/admin/new"]
	gj, _ := got.Body.JSON.MarshalJSON()
	wj, _ := want.Body.JSON.MarshalJSON()
	if string(gj) != string(wj) || string(wj) != `{"name":"t-{{x}}","code":"42","n":1.50}` {
		t.Errorf("body = %s want %s", gj, wj)
	}
	eb, _ := got.Examples[0].Body.MarshalJSON()
	if got.Name != "N" || got.Method != "POST" || !got.Verified || got.Origin != "ai" ||
		got.Examples[0].Status != 201 || string(eb) != `{"id":"a1"}` {
		t.Errorf("got = %+v", got)
	}
}

func TestWriteRequestRejectsEscape(t *testing.T) {
	_, err := WriteRequest(&Collection{Dir: t.TempDir()}, "../x", &Request{})
	if err == nil || !strings.Contains(err.Error(), "../x") {
		t.Errorf("err = %v", err)
	}
}
