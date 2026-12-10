package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/wblech/lazyreq/internal/engine"
	"github.com/wblech/lazyreq/internal/platform/collection"
)

type listInput struct {
	Collection string `json:"collection,omitempty" jsonschema:"nome da collection; vazio lista todas"`
}

type searchInput struct {
	Query string `json:"query" jsonschema:"palavras do que você procura, ex: criar audiência"`
}

type getInput struct {
	Request string `json:"request" jsonschema:"id do request no formato collection/request"`
	Env     string `json:"env,omitempty" jsonschema:"environment; vazio usa o padrão"`
}

type runInput struct {
	Request   string            `json:"request" jsonschema:"id do request no formato collection/request"`
	Env       string            `json:"env,omitempty" jsonschema:"environment; vazio usa o padrão"`
	Vars      map[string]string `json:"vars,omitempty" jsonschema:"valores das variáveis do request"`
	BodyPatch json.RawMessage   `json:"body_patch,omitempty" jsonschema:"JSON merge patch (RFC 7386) aplicado sobre body.json"`
}

type runRawInput struct {
	Collection string            `json:"collection" jsonschema:"collection cujo base_url e auth serão usados"`
	Method     string            `json:"method" jsonschema:"método HTTP, ex: GET"`
	Path       string            `json:"path" jsonschema:"caminho relativo ao base_url, ex: /campaigns/{{campaign_id}}/tags"`
	Env        string            `json:"env,omitempty" jsonschema:"environment; vazio usa o padrão"`
	Headers    map[string]string `json:"headers,omitempty" jsonschema:"headers extras"`
	Query      map[string]string `json:"query,omitempty" jsonschema:"query string"`
	Body       json.RawMessage   `json:"body,omitempty" jsonschema:"corpo JSON: objeto, array ou string"`
	Vars       map[string]string `json:"vars,omitempty" jsonschema:"valores para templates {{var}}"`
}

// varDoc documents one variable of a saved request.
type varDoc struct {
	Description string `json:"description,omitempty" jsonschema:"o que a variável significa"`
	Example     string `json:"example,omitempty" jsonschema:"valor de exemplo"`
}

type saveInput struct {
	RunID       string            `json:"run_id" jsonschema:"run_id devolvido por run ou run_raw nesta sessão"`
	Collection  string            `json:"collection" jsonschema:"collection onde salvar"`
	Name        string            `json:"name" jsonschema:"nome legível do request"`
	Description string            `json:"description" jsonschema:"descrição útil para busca futura"`
	ID          string            `json:"id,omitempty" jsonschema:"id do arquivo; vazio deriva do nome"`
	Tags        []string          `json:"tags,omitempty" jsonschema:"tags de busca"`
	Vars        map[string]varDoc `json:"vars,omitempty" jsonschema:"documentação das variáveis usadas"`
}

type envStatusInput struct {
	Collection string `json:"collection,omitempty" jsonschema:"nome da collection; vazio mostra todas"`
}

// addTool registers fn under name. json.RawMessage fields get an
// accept-anything schema: the inferred default only allows null or arrays.
func addTool[In any](srv *mcp.Server, name, description string, fn func(context.Context, In) (string, error)) {
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{reflect.TypeOf(json.RawMessage(nil)): {}},
	})
	if err != nil {
		panic(fmt.Sprintf("schema da tool %q: %v", name, err))
	}
	mcp.AddTool(srv, &mcp.Tool{Name: name, Description: description, InputSchema: schema}, textTool(fn))
}

// registerTools adds the seven tools; descriptions come from design §5.7.
func registerTools(srv *mcp.Server, e *engine.Engine) {
	addTool(srv, "list", "Lista os requests de uma collection, uma linha por request; sem collection e com mais de 50 requests, mostra uma árvore com contagens.",
		func(_ context.Context, in listInput) (string, error) { return e.List(in.Collection) })
	addTool(srv, "search", "Busca requests por palavras e devolve os 10 melhores com descrição completa.",
		func(_ context.Context, in searchInput) (string, error) { return e.Search(in.Query) })
	addTool(srv, "get", "Mostra um request completo com suas vars, origem de cada valor e o que falta no env; segredos aparecem como •••.",
		func(_ context.Context, in getInput) (string, error) { return e.Get(in.Request, in.Env) })
	addTool(srv, "run", "Executa um request salvo; body_patch é um JSON merge patch (RFC 7386) sobre body.json.",
		func(ctx context.Context, in runInput) (string, error) { return runStored(ctx, e, in) })
	addTool(srv, "run_raw", "Executa uma request avulsa relativa ao base_url da collection, herdando a auth dela; templates {{var}} são permitidos.",
		func(ctx context.Context, in runRawInput) (string, error) { return runRaw(ctx, e, in) })
	addTool(srv, "save", saveDescription,
		func(_ context.Context, in saveInput) (string, error) { return saveRun(e, in) })
	addTool(srv, "env_status", "Mostra o environment efetivo por collection, as vars com valor e segredos como ••• ou \"não definido\".",
		func(_ context.Context, in envStatusInput) (string, error) { return e.EnvStatus(in.Collection) })
}

const saveDescription = "Salva como request da collection uma execução desta sessão (pelo run_id). " +
	"Só requests que retornaram 2xx nesta sessão podem ser salvos; o body de exemplo é mascarado e cortado em 4 KB."

func runStored(ctx context.Context, e *engine.Engine, in runInput) (string, error) {
	patch, err := parseOptionalJSON(in.BodyPatch)
	if err != nil {
		return "", err
	}
	out, err := e.Run(ctx, engine.RunInput{Request: in.Request, Env: in.Env, Vars: in.Vars, BodyPatch: patch})
	if err != nil {
		return "", err
	}
	return out.Text, nil
}

func runRaw(ctx context.Context, e *engine.Engine, in runRawInput) (string, error) {
	body, err := parseOptionalJSON(in.Body)
	if err != nil {
		return "", err
	}
	out, err := e.RunRaw(ctx, engine.RawInput{
		Collection: in.Collection, Method: in.Method, Path: in.Path, Env: in.Env,
		Headers: in.Headers, Query: in.Query, Vars: in.Vars, Body: body,
	})
	if err != nil {
		return "", err
	}
	return out.Text, nil
}

func saveRun(e *engine.Engine, in saveInput) (string, error) {
	return e.Save(in.RunID, engine.SaveInput{
		Collection: in.Collection, Name: in.Name, Description: in.Description,
		ID: in.ID, Tags: in.Tags, Vars: declsOf(in.Vars),
	})
}

// declsOf converts tool var docs into collection declarations (never secret:
// the engine rejects secrets saved by the AI).
func declsOf(docs map[string]varDoc) collection.Vars {
	if len(docs) == 0 {
		return nil
	}
	vars := make(collection.Vars, len(docs))
	for name, d := range docs {
		vars[name] = collection.VarDecl{Description: d.Description, Example: d.Example}
	}
	return vars
}
