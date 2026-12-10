package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wblech/lazyreq/internal/engine/envselect"
	"github.com/wblech/lazyreq/internal/engine/prepare"
	"github.com/wblech/lazyreq/internal/engine/save"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/fakeapi"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

type fixture struct {
	eng     *Engine
	api     *fakeapi.CampaignAPI
	secrets *secretstore.Memory
	paths   collection.Paths
	runs    *RunLog
}

func newFixture(t *testing.T, withToken bool) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{api: fakeapi.NewCampaignAPI(t), secrets: secretstore.NewMemory(), runs: NewRunLog()}
	f.api.WriteWorkspace(t, filepath.Join(root, "global"))
	f.paths = collection.Paths{GlobalRoot: filepath.Join(root, "global"), StateDir: filepath.Join(root, "state")}
	if withToken {
		f.setToken(t)
	}
	f.eng = New(Deps{Paths: f.paths, Secrets: f.secrets, Runs: f.runs})
	return f
}

func (f *fixture) setToken(t *testing.T) {
	t.Helper()
	if err := f.secrets.Set(secretstore.Key("global", "aud", "", "api_token"), fakeapi.Token); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) writeFile(t *testing.T, rel, content string) {
	t.Helper()
	path := filepath.Join(f.paths.GlobalRoot, "collections", "aud", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) runCreate(t *testing.T) *RunOutput {
	t.Helper()
	out, err := f.eng.Run(context.Background(), RunInput{
		Request: "aud/create-audience", Env: "staging", Vars: map[string]string{"campaign_id": "42"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *fixture) reload(t *testing.T) *collection.Workspace {
	t.Helper()
	ws, err := collection.Load(f.paths)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func (f *fixture) rawTags(t *testing.T) *RunOutput {
	t.Helper()
	out, err := f.eng.RunRaw(context.Background(), RawInput{
		Collection: "aud", Method: "GET", Path: "/campaigns/{{cid}}/tags", Env: "staging",
		Vars: map[string]string{"cid": "42"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunAndLog(t *testing.T) {
	f := newFixture(t, true)
	out := f.runCreate(t)
	if out.Status != 201 || !strings.Contains(out.Text, "run_id: r_") {
		t.Fatalf("out = %+v", out)
	}
	if _, ok := f.runs.Get(out.RunID); !ok {
		t.Fatalf("run %q não está no log", out.RunID)
	}
	if strings.Contains(out.Text, fakeapi.Token) || !strings.Contains(out.Text, "•••") {
		t.Fatalf("texto vazou ou não mascarou: %s", out.Text)
	}
	src, _ := f.runs.Get(out.RunID)
	if strings.Contains(string(src.Body), fakeapi.Token) {
		t.Fatalf("body do log não mascarado: %s", src.Body)
	}
}

func TestRunMissingVars(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.eng.Run(context.Background(), RunInput{Request: "aud/create-audience", Env: "staging"})
	var miss *prepare.MissingVarsError
	if !errors.As(err, &miss) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunNetworkErrorIsMasked(t *testing.T) {
	f := newFixture(t, true)
	f.writeFile(t, "collection.yaml", "base_url: http://127.0.0.1:1/"+fakeapi.Token+"\nauth:\n  type: bearer\n  token: \"{{api_token}}\"\nvars:\n  api_token:\n    secret: true\n")
	_, err := f.eng.Run(context.Background(), RunInput{
		Request: "aud/create-audience", Env: "staging", Vars: map[string]string{"campaign_id": "42"},
	})
	if err == nil || strings.Contains(err.Error(), fakeapi.Token) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunRawBadPath(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.eng.RunRaw(context.Background(), RawInput{Collection: "aud", Method: "GET", Path: "https://evil/x", Env: "staging"})
	var bad *prepare.BadPathError
	if !errors.As(err, &bad) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunRawRefusesSecret(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.eng.RunRaw(context.Background(), RawInput{
		Collection: "aud", Method: "GET", Path: "/campaigns/1/tags", Env: "staging",
		Headers: map[string]string{"X": "{{api_token}}"},
	})
	var denied *prepare.SecretNotAllowedError
	if !errors.As(err, &denied) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunRawBodyKinds(t *testing.T) {
	f := newFixture(t, true)
	body := jsonvalue.Value{Kind: jsonvalue.KindNumber, Number: "42"}
	_, err := f.eng.RunRaw(context.Background(), RawInput{Collection: "aud", Method: "POST", Path: "/x", Env: "staging", Body: &body})
	if err == nil || !strings.Contains(err.Error(), "body") {
		t.Fatalf("err = %v", err)
	}
	_, err = f.eng.RunRaw(context.Background(), RawInput{Collection: "nope", Method: "GET", Path: "/x"})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveFromRaw(t *testing.T) {
	f := newFixture(t, true)
	run := f.rawTags(t)
	msg, err := f.eng.Save(run.RunID, SaveInput{Collection: "aud", Name: "Listar tags", Description: "Lista as tags."})
	if err != nil || !strings.Contains(msg, "aud/listar-tags (origin: ai)") {
		t.Fatalf("msg = %q, err = %v", msg, err)
	}
	req := f.reload(t).Collections["aud"].Requests["aud/listar-tags"]
	if req == nil || req.Origin != "ai" || req.Path != "/campaigns/{{cid}}/tags" {
		t.Fatalf("req = %+v", req)
	}
	if req.Vars["cid"].Example != "42" || req.Examples[0].Status != 200 {
		t.Fatalf("vars/examples = %+v / %+v", req.Vars, req.Examples)
	}
	data, _ := os.ReadFile(filepath.Join(f.paths.GlobalRoot, "collections", "aud", "requests", "listar-tags.yaml"))
	if strings.Contains(string(data), fakeapi.Token) {
		t.Fatalf("segredo no arquivo: %s", data)
	}
}

func TestSaveThenRun(t *testing.T) {
	f := newFixture(t, true)
	if _, err := f.eng.Save(f.rawTags(t).RunID, SaveInput{Collection: "aud", Name: "Listar tags", Description: "Lista."}); err != nil {
		t.Fatal(err)
	}
	out, err := f.eng.Run(context.Background(), RunInput{Request: "aud/listar-tags", Env: "staging", Vars: map[string]string{"cid": "42"}})
	if err != nil || out.Status != 200 {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
}

func TestSaveFromRunWithPatch(t *testing.T) {
	f := newFixture(t, true)
	patch, _ := jsonvalue.Parse([]byte(`{"type":"dynamic"}`))
	out, err := f.eng.Run(context.Background(), RunInput{
		Request: "aud/create-audience", Env: "staging", Vars: map[string]string{"campaign_id": "42"}, BodyPatch: &patch,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.eng.Save(out.RunID, SaveInput{Collection: "aud", Name: "Criar dinâmica", Description: "Cria audiência dinâmica."}); err != nil {
		t.Fatal(err)
	}
	req := f.reload(t).Collections["aud"].Requests["aud/criar-dinamica"]
	typ, _ := req.Body.JSON.Get("type")
	if typ.Str != "dynamic" {
		t.Fatalf("body = %+v", req.Body.JSON)
	}
}

func TestSaveRefusesHumanFile(t *testing.T) {
	f := newFixture(t, true)
	out := f.runCreate(t)
	_, err := f.eng.Save(out.RunID, SaveInput{Collection: "aud", Name: "x", Description: "y", ID: "create-audience"})
	if err == nil || !strings.Contains(err.Error(), "escrito por humano") {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveUnknownRunID(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.eng.Save("r_0000", SaveInput{Collection: "aud", Name: "x", Description: "y"})
	if err == nil || !strings.Contains(err.Error(), `run_id "r_0000" não encontrado nesta sessão`) {
		t.Fatalf("err = %v", err)
	}
}

func TestAIRequestStrict(t *testing.T) {
	f := newFixture(t, true)
	f.writeFile(t, "requests/ai-tags.yaml", "origin: ai\nmethod: GET\npath: /campaigns/42/tags\nheaders:\n  X-T: \"{{api_token}}\"\n")
	in := RunInput{Request: "aud/ai-tags", Env: "staging"}
	_, err := f.eng.Run(context.Background(), in)
	var denied *prepare.SecretNotAllowedError
	if !errors.As(err, &denied) {
		t.Fatalf("err = %v", err)
	}
	in.FromCLI = true
	if out, err := f.eng.Run(context.Background(), in); err != nil || out.Status != 200 {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
}

func TestProtectedEnvError(t *testing.T) {
	f := newFixture(t, true)
	_, err := f.eng.Run(context.Background(), RunInput{Request: "aud/create-audience", Env: "prod", Vars: map[string]string{"campaign_id": "1"}})
	var prot *ProtectedError
	if !errors.As(err, &prot) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetShowsMissingAndMasked(t *testing.T) {
	f := newFixture(t, true)
	text, err := f.eng.Get("aud/create-audience", "staging")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"api_token = •••", "campaign_id = FALTANDO", "vars:", "POST"} {
		if !strings.Contains(text, want) {
			t.Fatalf("faltou %q em:\n%s", want, text)
		}
	}
	if strings.Contains(text, fakeapi.Token) {
		t.Fatalf("vazou segredo:\n%s", text)
	}
}

func TestEnvStatus(t *testing.T) {
	f := newFixture(t, true)
	if err := f.eng.UseEnv("staging", "aud"); err != nil {
		t.Fatal(err)
	}
	text, err := f.eng.EnvStatus("")
	if err != nil || !strings.Contains(text, "aud [global] env: staging") || !strings.Contains(text, "api_token = •••") {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	bare := newFixture(t, false)
	_ = bare.eng.UseEnv("staging", "aud")
	text, _ = bare.eng.EnvStatus("aud")
	if !strings.Contains(text, "api_token = não definido") {
		t.Fatalf("text = %q", text)
	}
}

func TestEnvStatusRequiresChoice(t *testing.T) {
	f := newFixture(t, true)
	text, err := f.eng.EnvStatus("")
	if err != nil || !strings.Contains(text, "env: precisa escolher (disponíveis: prod, staging)") {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if _, err := f.eng.EnvStatus("nope"); err == nil {
		t.Fatal("esperava erro de collection desconhecida")
	}
}

func TestUseEnv(t *testing.T) {
	f := newFixture(t, true)
	if err := f.eng.UseEnv("staging", "aud"); err != nil {
		t.Fatal(err)
	}
	st, _ := statefile.Load(f.paths.StateDir)
	if st.Collections["aud"] != "staging" {
		t.Fatalf("state = %+v", st)
	}
	var nf *envselect.NotFoundError
	if err := f.eng.UseEnv("nope", "aud"); !errors.As(err, &nf) {
		t.Fatalf("err = %v", err)
	}
	if err := f.eng.UseEnv("prod", ""); err != nil {
		t.Fatal(err)
	}
	if st, _ = statefile.Load(f.paths.StateDir); st.DefaultEnv != "prod" {
		t.Fatalf("state = %+v", st)
	}
}

func TestSetSecretCollectionLevel(t *testing.T) {
	f := newFixture(t, false)
	key, err := f.eng.SetSecret("aud", "api_token", "x", false)
	if err != nil || key != "lazyreq/global/aud/_/api_token" {
		t.Fatalf("key = %q, err = %v", key, err)
	}
	if v, ok, _ := f.secrets.Get(key); !ok || v != "x" {
		t.Fatalf("segredo não gravado: %q %v", v, ok)
	}
	if _, err := f.eng.SetSecret("aud", "api_token", "", false); err == nil || !strings.Contains(err.Error(), "valor vazio") {
		t.Fatalf("err = %v", err)
	}
	if key, err = f.eng.DeleteSecret("aud/staging", "api_token", false); err != nil || !strings.HasSuffix(key, "/aud/staging/api_token") {
		t.Fatalf("key = %q, err = %v", key, err)
	}
	if _, err := f.eng.SetSecret("nada", "t", "v", false); err == nil {
		t.Fatal("esperava collection desconhecida")
	}
}

func TestListAndSearch(t *testing.T) {
	f := newFixture(t, true)
	text, err := f.eng.List("")
	if err != nil || !strings.Contains(text, "aud/create-audience") {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	text, _ = f.eng.Search("audiencia")
	if !strings.Contains(text, "aud/create-audience  POST /campaigns/{{campaign_id}}/audiences\n    Cria audiência") {
		t.Fatalf("text = %q", text)
	}
	text, _ = f.eng.Search("zzzz")
	if text != `nenhum request encontrado para "zzzz"; tente list` {
		t.Fatalf("text = %q", text)
	}
}

func sourceOf(status int) save.Source {
	return save.Source{Collection: "aud", Status: status}
}

func TestRunLogIDsAreUniqueAndShaped(t *testing.T) {
	log := NewRunLog()
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		id := log.Add(sourceOf(i))
		if len(id) != 6 || !strings.HasPrefix(id, "r_") || seen[id] {
			t.Fatalf("id inválido ou repetido: %q", id)
		}
		seen[id] = true
	}
}

func TestRunLogEvictsOldest(t *testing.T) {
	log := NewRunLog()
	first := log.Add(sourceOf(0))
	for i := 1; i <= 50; i++ {
		log.Add(sourceOf(i))
	}
	if _, ok := log.Get(first); ok {
		t.Fatal("a execução mais antiga deveria ter saído")
	}
}

func TestRunHumanRequestPatchSecretRefused(t *testing.T) {
	f := newFixture(t, true)
	patch, _ := jsonvalue.Parse([]byte(`{"name":"{{api_token}}"}`))
	in := RunInput{Request: "aud/create-audience", Env: "staging", Vars: map[string]string{"campaign_id": "42"}, BodyPatch: &patch}
	_, err := f.eng.Run(context.Background(), in)
	var denied *prepare.SecretNotAllowedError
	if !errors.As(err, &denied) || denied.Where != "body_patch" {
		t.Fatalf("err = %v", err)
	}
	in.FromCLI = true
	if _, err := f.eng.Run(context.Background(), in); err != nil {
		t.Fatalf("FromCLI deveria permitir: %v", err)
	}
}

func TestSaveRefusesDirtyIDs(t *testing.T) {
	f := newFixture(t, true)
	out := f.runCreate(t)
	for _, id := range []string{"./create-audience", "x/../create-audience", "../up", "a//b"} {
		_, err := f.eng.Save(out.RunID, SaveInput{Collection: "aud", Name: "x", Description: "y", ID: id})
		if err == nil || !strings.Contains(err.Error(), "id inválido") {
			t.Fatalf("id %q: err = %v", id, err)
		}
	}
}

func TestSaveRefusesBrokenYAMLTarget(t *testing.T) {
	f := newFixture(t, true)
	f.writeFile(t, "requests/quebrado.yaml", "name: [unclosed\n")
	_, err := f.eng.Save(f.rawTags(t).RunID, SaveInput{Collection: "aud", Name: "x", Description: "y", ID: "quebrado"})
	if err == nil || !strings.Contains(err.Error(), "escrito por humano") {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveOverwritesAIFile(t *testing.T) {
	f := newFixture(t, true)
	in := SaveInput{Collection: "aud", Name: "Listar tags", Description: "Lista."}
	for i := 0; i < 2; i++ {
		if _, err := f.eng.Save(f.rawTags(t).RunID, in); err != nil {
			t.Fatalf("salvar %d: %v", i, err)
		}
	}
}

// Get and Run must report the same variables as missing, including the
// ones that only appear in the auth block (name of an apikey header).
func TestGetAndRunAgreeOnMissing(t *testing.T) {
	f := newFixture(t, false)
	f.writeFile(t, "collection.yaml", "base_url: "+f.api.URL()+"/v1\nauth:\n  type: apikey\n  in: header\n  name: \"{{hdr}}\"\n  value: \"{{api_token}}\"\nvars:\n  api_token:\n    secret: true\n")
	_, err := f.eng.Run(context.Background(), RunInput{Request: "aud/create-audience", Env: "staging"})
	var miss *prepare.MissingVarsError
	if !errors.As(err, &miss) {
		t.Fatalf("err = %v", err)
	}
	text, err := f.eng.Get("aud/create-audience", "staging")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range miss.Vars {
		if !strings.Contains(text, v.Name+" = FALTANDO") {
			t.Fatalf("Run acusou %q faltando, Get não:\n%s", v.Name, text)
		}
	}
	if got := strings.Count(text, "= FALTANDO"); got != len(miss.Vars) {
		t.Fatalf("Get lista %d faltando, Run %d:\n%s", got, len(miss.Vars), text)
	}
}

// A human-authored request run through the MCP path (inputs from the AI)
// must not smuggle a secret in through an override value.
func TestRunAIInputsRefuseSecretInOverrideValue(t *testing.T) {
	f := newFixture(t, true)
	in := RunInput{Request: "aud/create-audience", Env: "staging", Vars: map[string]string{"campaign_id": "{{api_token}}"}}
	_, err := f.eng.Run(context.Background(), in)
	var denied *prepare.SecretNotAllowedError
	if !errors.As(err, &denied) || denied.Where != "override campaign_id" || denied.Name != "api_token" {
		t.Fatalf("err = %v", err)
	}
	if f.api.Hits() != 0 {
		t.Fatalf("a request foi enviada (%d hits)", f.api.Hits())
	}
}

// With credentials on the request, a redirect to another host is returned as
// the 3xx and not followed, so the token never reaches the other host.
func TestRunCrossHostRedirectNotFollowed(t *testing.T) {
	var otherHits atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { otherHits.Add(1) }))
	t.Cleanup(other.Close)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}))
	t.Cleanup(origin.Close)
	f := newFixture(t, true)
	f.writeFile(t, "collection.yaml", "base_url: "+origin.URL+"/v1\nauth:\n  type: bearer\n  token: \"{{api_token}}\"\nvars:\n  api_token:\n    secret: true\n")
	out := f.rawTags(t)
	if out.Status != http.StatusFound || !strings.Contains(out.Text, "redirect para outro host não seguido") {
		t.Fatalf("out = %+v", out)
	}
	if otherHits.Load() != 0 {
		t.Fatalf("o outro host recebeu %d chamadas", otherHits.Load())
	}
}
