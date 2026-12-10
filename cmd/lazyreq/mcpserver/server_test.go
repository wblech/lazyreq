package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wblech/lazyreq/internal/engine"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/fakeapi"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// connect starts the server over in-memory transports and returns a client session.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	session, _, _ := connectAll(t)
	return session
}

// connectWithRuns also returns the engine's run log so tests can inspect what was sent.
func connectWithRuns(t *testing.T) (*mcp.ClientSession, *engine.RunLog) {
	t.Helper()
	session, runs, _ := connectAll(t)
	return session, runs
}

// connectAll also returns the fake API so tests can count the requests it got.
func connectAll(t *testing.T) (*mcp.ClientSession, *engine.RunLog, *fakeapi.CampaignAPI) {
	t.Helper()
	root := t.TempDir()
	api := fakeapi.NewCampaignAPI(t)
	api.WriteWorkspace(t, filepath.Join(root, "global"))
	secrets := secretstore.NewMemory()
	if err := secrets.Set(secretstore.Key("global", "aud", "", "api_token"), fakeapi.Token); err != nil {
		t.Fatal(err)
	}
	runs := engine.NewRunLog()
	eng := engine.New(engine.Deps{
		Paths:   collection.Paths{GlobalRoot: filepath.Join(root, "global"), StateDir: filepath.Join(root, "state")},
		Secrets: secrets,
		Runs:    runs,
	})
	ctx := context.Background()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := New(eng, "test").Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, runs, api
}

// call invokes a tool and returns its text and IsError flag.
func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: erro de protocolo: %v", name, err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("%s: esperava 1 conteúdo, veio %d", name, len(res.Content))
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: conteúdo não é texto: %T", name, res.Content[0])
	}
	return text.Text, res.IsError
}

func mustOK(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	text, isErr := call(t, s, name, args)
	if isErr {
		t.Fatalf("%s: erro de tool inesperado: %s", name, text)
	}
	return text
}

func mustContain(t *testing.T, label, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Fatalf("%s: esperava conter %q, veio:\n%s", label, want, text)
	}
}

func TestToolsListed(t *testing.T) {
	s := connect(t)
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	sort.Strings(got)
	want := []string{"env_status", "get", "list", "run", "run_raw", "save", "search"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tools = %v, esperava %v", got, want)
	}
}

func TestBodySchemasAcceptAnyJSON(t *testing.T) {
	s := connect(t)
	text, isErr := call(t, s, "run_raw", map[string]any{
		"collection": "aud", "method": "GET", "path": "/campaigns/42/tags", "env": "staging",
		"body": []any{1, 2},
	})
	if isErr {
		t.Fatalf("body array rejeitado pelo schema: %s", text)
	}
	text, isErr = call(t, s, "run_raw", map[string]any{
		"collection": "aud", "method": "GET", "path": "/campaigns/42/tags", "env": "staging",
		"body": "texto",
	})
	if isErr {
		t.Fatalf("body string rejeitado pelo schema: %s", text)
	}
}

func TestInstructions(t *testing.T) {
	s := connect(t)
	ins := s.InitializeResult().Instructions
	if ins != instructions {
		t.Fatalf("instructions = %q, esperava %q", ins, instructions)
	}
	mustContain(t, "instructions", ins, "search")
	mustContain(t, "instructions", ins, "save")
}

func TestSaveDescriptionMentionsLimits(t *testing.T) {
	s := connect(t)
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name != "save" {
			continue
		}
		mustContain(t, "save", tool.Description, "4 KB")
		mustContain(t, "save", tool.Description, "2xx")
		return
	}
	t.Fatal("tool save não encontrada")
}

func TestEndToEnd(t *testing.T) {
	s := connect(t)
	mustContain(t, "search", mustOK(t, s, "search", map[string]any{"query": "audiencia"}), "aud/create-audience")
	mustContain(t, "get", mustOK(t, s, "get", map[string]any{"request": "aud/create-audience", "env": "staging"}), "campaign_id = FALTANDO")

	out := mustOK(t, s, "run", map[string]any{
		"request": "aud/create-audience", "env": "staging",
		"vars": map[string]string{"campaign_id": "42"},
	})
	mustContain(t, "run", out, "201")
	mustContain(t, "run", out, "run_id: r_")
	if strings.Contains(out, fakeapi.Token) {
		t.Fatalf("run vazou o segredo:\n%s", out)
	}

	raw := mustOK(t, s, "run_raw", map[string]any{
		"collection": "aud", "method": "GET", "path": "/campaigns/42/tags", "env": "staging",
	})
	mustContain(t, "run_raw", raw, "200")
	m := regexp.MustCompile(`run_id: (r_[0-9a-f]+)`).FindStringSubmatch(raw)
	if m == nil {
		t.Fatalf("run_id ausente:\n%s", raw)
	}

	saved := mustOK(t, s, "save", map[string]any{
		"run_id": m[1], "collection": "aud", "name": "Listar tags",
		"description": "Lista tags da campanha.",
		"vars":        map[string]any{"campaign_id": map[string]string{"description": "ID da campanha", "example": "42"}},
	})
	mustContain(t, "save", saved, "aud/listar-tags")
	// the saved request had the literal 42 in its path, so it needs no vars
	again := mustOK(t, s, "run", map[string]any{"request": "aud/listar-tags", "env": "staging"})
	mustContain(t, "run salvo", again, "200")
	mustContain(t, "env_status", mustOK(t, s, "env_status", map[string]any{"collection": "aud"}), "api_token")
	mustContain(t, "list", mustOK(t, s, "list", map[string]any{"collection": "aud"}), "aud/listar-tags")
}

func TestErrorIsToolResult(t *testing.T) {
	s := connect(t)
	text, isErr := call(t, s, "run", map[string]any{"request": "x/y"})
	if !isErr {
		t.Fatalf("esperava IsError, veio: %s", text)
	}
	mustContain(t, "erro", text, "request não encontrado")
}

func TestParseOptionalJSON(t *testing.T) {
	if v, err := parseOptionalJSON(nil); v != nil || err != nil {
		t.Fatalf("nil => (%v, %v), esperava (nil, nil)", v, err)
	}
	if v, err := parseOptionalJSON(json.RawMessage("")); v != nil || err != nil {
		t.Fatalf("vazio => (%v, %v), esperava (nil, nil)", v, err)
	}
	for _, in := range []string{"null", " null ", "\n"} {
		if v, err := parseOptionalJSON(json.RawMessage(in)); v != nil || err != nil {
			t.Fatalf("%q => (%v, %v), esperava (nil, nil)", in, v, err)
		}
	}
	v, err := parseOptionalJSON(json.RawMessage(`{"a":1}`))
	if err != nil || v == nil {
		t.Fatalf(`{"a":1} => (%v, %v)`, v, err)
	}
	if _, ok := v.Get("a"); !ok {
		t.Fatalf("valor sem a chave a: %+v", v)
	}
	if _, err := parseOptionalJSON(json.RawMessage("{")); err == nil || !strings.Contains(err.Error(), "JSON inválido") {
		t.Fatalf(`"{" => erro %v, esperava conter "JSON inválido"`, err)
	}
}

func TestRunWithNullBodyPatchKeepsStoredBody(t *testing.T) {
	s, runs := connectWithRuns(t)
	out := mustOK(t, s, "run", map[string]any{
		"request": "aud/create-audience", "env": "staging",
		"vars":       map[string]string{"campaign_id": "42"},
		"body_patch": nil,
	})
	m := regexp.MustCompile(`run_id: (r_[0-9a-f]+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("run_id ausente:\n%s", out)
	}
	src, ok := runs.Get(m[1])
	if !ok || src.Template.Body == nil || src.Template.Body.JSON == nil {
		t.Fatalf("body da execução ausente: %+v", src.Template)
	}
	body := src.Template.Body.JSON
	for _, key := range []string{"name", "type"} {
		if _, found := body.Get(key); !found {
			t.Fatalf("body enviado perdeu %q (null substituiu o body?): %+v", key, body)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("ééé", 2); got != "éé…" {
		t.Fatalf("truncate cortou fora da fronteira de rune: %q", got)
	}
	if got := truncate("ab", 5); got != "ab" {
		t.Fatalf("truncate alterou texto curto: %q", got)
	}
}

// A confirm-protected env refuses writes from the AI: the tool reports an
// error and nothing is sent.
func TestRunOnProtectedEnvIsErrorAndSendsNothing(t *testing.T) {
	s, _, api := connectAll(t)
	text, isErr := call(t, s, "run", map[string]any{
		"request": "aud/create-audience", "env": "prod", "vars": map[string]any{"campaign_id": "42"},
	})
	if !isErr {
		t.Fatalf("esperava IsError, veio: %s", text)
	}
	mustContain(t, "run prod", text, "protegido")
	if api.Hits() != 0 {
		t.Fatalf("a API recebeu %d chamadas", api.Hits())
	}
}
