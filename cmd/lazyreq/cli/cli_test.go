package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/engine"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/fakeapi"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

// fakeTerminal stands in for the user's terminal: scripted input, captured
// output, a canned secret and a canned answer to Confirm.
type fakeTerminal struct {
	in, out, err bytes.Buffer
	secret       string
	confirm      bool
	claudeArgs   []string
	mcpServed    bool
}

func (f *fakeTerminal) readSecret() (string, error) { return f.secret, nil }
func (f *fakeTerminal) ask(string) bool             { return f.confirm }
func (f *fakeTerminal) execClaude(args ...string) error {
	f.claudeArgs = args
	return nil
}
func (f *fakeTerminal) serve(context.Context) error { f.mcpServed = true; return nil }

type harness struct {
	term    *fakeTerminal
	api     *fakeapi.CampaignAPI
	secrets *secretstore.Memory
	paths   collection.Paths
	deps    Deps
}

func newHarness(t *testing.T, tty bool) *harness {
	t.Helper()
	root := t.TempDir()
	h := &harness{term: &fakeTerminal{}, api: fakeapi.NewCampaignAPI(t), secrets: secretstore.NewMemory()}
	h.api.WriteWorkspace(t, filepath.Join(root, "global"))
	h.paths = collection.Paths{GlobalRoot: filepath.Join(root, "global"), StateDir: filepath.Join(root, "state")}
	h.deps = Deps{
		Engine: engine.New(engine.Deps{Paths: h.paths, Secrets: h.secrets}),
		In:     &h.term.in, Out: &h.term.out, Err: &h.term.err, IsTTY: tty, Cwd: root,
		ReadSecret: h.term.readSecret, Confirm: h.term.ask, ExecClaude: h.term.execClaude,
		Executable: func() (string, error) { return "/bin/lazyreq", nil }, ServeMCP: h.term.serve,
	}
	return h
}

func (h *harness) setToken(t *testing.T) {
	t.Helper()
	if err := h.secrets.Set(secretstore.Key("global", "aud", "", "api_token"), fakeapi.Token); err != nil {
		t.Fatal(err)
	}
}

func TestRunPromptsMissing(t *testing.T) {
	h := newHarness(t, true)
	h.setToken(t)
	h.term.in.WriteString("42\n")
	code := Execute(h.deps, []string{"run", "aud/create-audience", "--env", "staging"})
	if code != 0 || !strings.Contains(h.term.out.String(), "201") {
		t.Fatalf("code=%d out=%q err=%q", code, h.term.out.String(), h.term.err.String())
	}
	if !strings.Contains(h.term.err.String(), "campaign_id (ID de uma campanha existente, ex: 42): ") {
		t.Fatalf("prompt deveria ir para Err: %q", h.term.err.String())
	}
	if strings.Contains(h.term.out.String(), "campaign_id (") {
		t.Fatalf("prompt vazou para stdout: %q", h.term.out.String())
	}
}

func TestRunMissingEmptyAnswerAborts(t *testing.T) {
	for _, input := range []string{"\n", ""} {
		h := newHarness(t, true)
		h.setToken(t)
		h.term.in.WriteString(input)
		code := Execute(h.deps, []string{"run", "aud/create-audience", "--env", "staging"})
		if code != 1 || h.api.Hits() != 0 || !strings.Contains(h.term.err.String(), `"campaign_id"`) {
			t.Fatalf("entrada %q: code=%d hits=%d err=%q", input, code, h.api.Hits(), h.term.err.String())
		}
	}
}

func TestRunMissingNoTTY(t *testing.T) {
	h := newHarness(t, false)
	h.setToken(t)
	code := Execute(h.deps, []string{"run", "aud/create-audience", "--env", "staging"})
	if code != 1 || !strings.Contains(h.term.err.String(), "campaign_id") {
		t.Fatalf("code=%d err=%q", code, h.term.err.String())
	}
}

func TestRunMissingSecretPrintsHint(t *testing.T) {
	h := newHarness(t, true)
	code := Execute(h.deps, []string{"run", "aud/create-audience", "--env", "staging", "-v", "campaign_id=42"})
	if code != 1 || !strings.Contains(h.term.err.String(), "api_token") || h.api.Hits() != 0 {
		t.Fatalf("code=%d err=%q hits=%d", code, h.term.err.String(), h.api.Hits())
	}
}

func TestRunConfirmProtected(t *testing.T) {
	args := []string{"run", "aud/create-audience", "--env", "prod", "-v", "campaign_id=42"}
	yes := newHarness(t, true)
	yes.setToken(t)
	yes.term.confirm = true
	if code := Execute(yes.deps, args); code != 0 || !strings.Contains(yes.term.out.String(), "201") {
		t.Fatalf("confirmado: code=%d out=%q err=%q", code, yes.term.out.String(), yes.term.err.String())
	}
	no := newHarness(t, true)
	no.setToken(t)
	if code := Execute(no.deps, args); code != 1 || no.api.Hits() != 0 {
		t.Fatalf("negado: code=%d hits=%d", code, no.api.Hits())
	}
	if !strings.Contains(no.term.err.String(), "execução cancelada") {
		t.Fatalf("esperava mensagem de cancelamento: %q", no.term.err.String())
	}
}

func TestRunBadVarFlag(t *testing.T) {
	h := newHarness(t, true)
	if code := Execute(h.deps, []string{"run", "aud/create-audience", "-v", "semigual"}); code != 2 {
		t.Fatalf("code=%d err=%q", code, h.term.err.String())
	}
}

func TestSecretSet(t *testing.T) {
	h := newHarness(t, false)
	h.term.in.WriteString("abc\n")
	code := Execute(h.deps, []string{"secret", "set", "aud/staging", "api_token"})
	got, ok, _ := h.secrets.Get(secretstore.Key("global", "aud", "staging", "api_token"))
	if code != 0 || !ok || got != "abc" {
		t.Fatalf("code=%d ok=%v got=%q err=%q", code, ok, got, h.term.err.String())
	}
	if strings.Contains(h.term.out.String(), "abc") || strings.Contains(h.term.err.String(), "abc") {
		t.Fatalf("valor vazou: out=%q err=%q", h.term.out.String(), h.term.err.String())
	}
}

func TestSecretSetTTYUsesReadSecret(t *testing.T) {
	h := newHarness(t, true)
	h.term.secret = "xyz"
	Execute(h.deps, []string{"secret", "set", "aud", "api_token"})
	if got, _, _ := h.secrets.Get(secretstore.Key("global", "aud", "", "api_token")); got != "xyz" {
		t.Fatalf("got=%q", got)
	}
}

func TestSecretSetCollectionLevel(t *testing.T) {
	h := newHarness(t, false)
	h.term.in.WriteString("abc\n")
	Execute(h.deps, []string{"secret", "set", "aud", "api_token"})
	if _, ok, _ := h.secrets.Get(secretstore.Key("global", "aud", "", "api_token")); !ok {
		t.Fatal("chave da collection não gravada")
	}
	if !strings.Contains(h.term.out.String(), "segredo salvo: ") {
		t.Fatalf("out=%q", h.term.out.String())
	}
}

func TestSecretRm(t *testing.T) {
	h := newHarness(t, false)
	h.setToken(t)
	code := Execute(h.deps, []string{"secret", "rm", "aud", "api_token"})
	_, ok, _ := h.secrets.Get(secretstore.Key("global", "aud", "", "api_token"))
	if code != 0 || ok || !strings.Contains(h.term.out.String(), "segredo removido: ") {
		t.Fatalf("code=%d ok=%v out=%q", code, ok, h.term.out.String())
	}
}

func TestEnvUse(t *testing.T) {
	h := newHarness(t, false)
	if code := Execute(h.deps, []string{"env", "use", "staging", "--collection", "aud"}); code != 0 {
		t.Fatalf("code=%d err=%q", code, h.term.err.String())
	}
	st, err := statefile.Load(h.paths.StateDir)
	if err != nil || st.Collections["aud"] != "staging" {
		t.Fatalf("state=%+v err=%v", st, err)
	}
}

func TestEnvStatusLsSearch(t *testing.T) {
	h := newHarness(t, false)
	for _, args := range [][]string{{"env", "status"}, {"ls"}, {"search", "criar", "audiência"}} {
		h.term.out.Reset()
		if code := Execute(h.deps, args); code != 0 || !strings.Contains(h.term.out.String(), "aud") {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, h.term.out.String(), h.term.err.String())
		}
	}
}

func TestMCPServe(t *testing.T) {
	h := newHarness(t, false)
	if code := Execute(h.deps, []string{"mcp"}); code != 0 || !h.term.mcpServed {
		t.Fatalf("code=%d served=%v", code, h.term.mcpServed)
	}
}

func TestMCPInstall(t *testing.T) {
	h := newHarness(t, false)
	code := Execute(h.deps, []string{"mcp", "install", "claude-code"})
	want := []string{"mcp", "add", "--scope", "user", "lazyreq", "--", "/bin/lazyreq", "mcp"}
	if code != 0 || !reflect.DeepEqual(h.term.claudeArgs, want) {
		t.Fatalf("code=%d args=%v", code, h.term.claudeArgs)
	}
	if !strings.Contains(h.term.out.String(), "lazyreq instalado no Claude Code (escopo user)") {
		t.Fatalf("out=%q", h.term.out.String())
	}
}

func TestMCPInstallUnknownClient(t *testing.T) {
	h := newHarness(t, false)
	code := Execute(h.deps, []string{"mcp", "install", "vim"})
	if code != 2 || !strings.Contains(h.term.err.String(), `cliente "vim" não suportado`) {
		t.Fatalf("code=%d err=%q", code, h.term.err.String())
	}
}

func TestUsageErrorExits2(t *testing.T) {
	h := newHarness(t, false)
	if code := Execute(h.deps, []string{"run"}); code != 2 {
		t.Fatalf("code=%d", code)
	}
	if code := Execute(h.deps, []string{"naoexiste"}); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestInit(t *testing.T) {
	h := newHarness(t, false)
	if code := Execute(h.deps, []string{"init"}); code != 0 {
		t.Fatalf("code=%d err=%q", code, h.term.err.String())
	}
	if info, err := os.Stat(filepath.Join(h.deps.Cwd, ".lazyreq", "collections")); err != nil || !info.IsDir() {
		t.Fatalf("diretório não criado: %v", err)
	}
	h.term.out.Reset()
	Execute(h.deps, []string{"init"})
	if !strings.Contains(h.term.out.String(), "já existe") {
		t.Fatalf("out=%q", h.term.out.String())
	}
}
