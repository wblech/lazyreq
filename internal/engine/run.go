package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/wblech/lazyreq/internal/engine/envselect"
	"github.com/wblech/lazyreq/internal/engine/prepare"
	"github.com/wblech/lazyreq/internal/engine/report"
	"github.com/wblech/lazyreq/internal/engine/save"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/httpexec"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/mask"
)

// RunInput is one stored-request execution. FromCLI lifts the AI restrictions
// (origin ai checks and input checks): only a human at the terminal sets it.
//
//	in := engine.RunInput{Request: "aud/create", Env: "staging", Vars: map[string]string{"id": "42"}}
type RunInput struct {
	Request, Env       string
	Vars               map[string]string
	BodyPatch          *jsonvalue.Value
	Confirmed, Verbose bool
	FromCLI            bool
}

// RawInput is an ad-hoc request relative to the collection base_url. It
// always runs under the AI restrictions.
//
//	in := engine.RawInput{Collection: "aud", Method: "GET", Path: "/ping"}
type RawInput struct {
	Collection, Method, Path, Env string
	Headers, Query, Vars          map[string]string
	Body                          *jsonvalue.Value
	Verbose                       bool
}

// RunOutput is the masked report of an execution and its run_id.
//
//	out.Text // "GET /ping → 200 OK ...\nrun_id: r_7f3a"; out.RunID == "r_7f3a"
type RunOutput struct {
	Text, RunID string
	Status      int
}

// Run executes a stored request ("<collection>/<request>"). Requests with
// origin "ai" run under the AI restrictions unless FromCLI is set.
// Example: out, err := eng.Run(ctx, engine.RunInput{Request: "aud/create", Env: "staging"}).
func (e *Engine) Run(ctx context.Context, in RunInput) (*RunOutput, error) {
	ws, st, err := e.load()
	if err != nil {
		return nil, err
	}
	col, req, err := ws.Find(in.Request)
	if err != nil {
		return nil, err
	}
	env, _, err := envselect.Select(col, in.Env, st)
	if err != nil {
		return nil, err
	}
	call := prepare.Call{
		Collection: col, Request: req, Env: env, Overrides: in.Vars, BodyPatch: in.BodyPatch,
		FromAI: !in.FromCLI && req.Origin == "ai", AIInputs: !in.FromCLI, Confirmed: in.Confirmed,
	}
	return e.execute(ctx, call, in.Verbose)
}

// RunRaw executes an ad-hoc request that inherits the collection auth. The
// AI restrictions always apply, so it can never use secrets outside auth.
// Example: out, err := eng.RunRaw(ctx, engine.RawInput{Collection: "aud", Method: "GET", Path: "/ping"}).
func (e *Engine) RunRaw(ctx context.Context, in RawInput) (*RunOutput, error) {
	ws, st, err := e.load()
	if err != nil {
		return nil, err
	}
	col, err := collectionByName(ws, in.Collection)
	if err != nil {
		return nil, err
	}
	env, _, err := envselect.Select(col, in.Env, st)
	if err != nil {
		return nil, err
	}
	req, err := rawRequest(in)
	if err != nil {
		return nil, err
	}
	call := prepare.Call{Collection: col, Request: req, Env: env, Overrides: in.Vars, FromAI: true, AIInputs: true}
	return e.execute(ctx, call, in.Verbose)
}

// rawRequest builds the template of an ad-hoc request.
func rawRequest(in RawInput) (*collection.Request, error) {
	body, err := rawBody(in.Body)
	if err != nil {
		return nil, err
	}
	return &collection.Request{
		Collection: in.Collection, Method: in.Method, Path: in.Path,
		Headers: in.Headers, Query: in.Query, Body: body, Origin: "ai",
	}, nil
}

// rawBody maps an objects/array to a JSON body and a string to a text body.
func rawBody(v *jsonvalue.Value) (*collection.Body, error) {
	if v == nil {
		return nil, nil
	}
	switch v.Kind {
	case jsonvalue.KindObject, jsonvalue.KindArray:
		return &collection.Body{JSON: v}, nil
	case jsonvalue.KindString:
		text := v.Str
		return &collection.Body{Text: &text}, nil
	}
	return nil, fmt.Errorf("body inválido (recebi %s): esperado objeto, array ou string JSON", kindName(v.Kind))
}

func kindName(k jsonvalue.Kind) string {
	names := map[jsonvalue.Kind]string{
		jsonvalue.KindNull: "null", jsonvalue.KindBool: "booleano", jsonvalue.KindNumber: "número",
	}
	return names[k]
}

// execute prepares, sends and reports. Every error after Prepare succeeds is
// masked, since the transport error text carries the full URL.
func (e *Engine) execute(ctx context.Context, call prepare.Call, verbose bool) (*RunOutput, error) {
	p, err := prepare.Prepare(call, e.d.Secrets)
	if err != nil {
		return nil, err
	}
	m := mask.New(p.SecretValues...)
	resp, err := httpexec.Do(ctx, httpexec.Outgoing{
		Request: p.HTTP, Timeout: p.Timeout, BlockCrossHostRedirect: p.CarriesSecret,
	})
	if err != nil {
		return nil, errors.New(m.Apply(fmt.Sprintf("falha ao executar %s %s: %s", p.HTTP.Method, p.HTTP.URL.RequestURI(), err)))
	}
	return e.record(call, p, resp, m, verbose), nil
}

// record logs the run (masked body) and formats the report.
func (e *Engine) record(call prepare.Call, p *prepare.Prepared, resp *httpexec.Response, m *mask.Masker, verbose bool) *RunOutput {
	src := save.Source{
		Template: p.Template, Collection: call.Collection.Name, Status: resp.Status,
		Body: []byte(m.Apply(string(resp.Body))), Overrides: copyOverrides(call.Overrides),
	}
	id := e.d.Runs.Add(src)
	meta := report.Meta{Method: p.HTTP.Method, Path: p.HTTP.URL.RequestURI(), EnvName: p.EnvName, RunID: id, Verbose: verbose}
	return &RunOutput{Text: report.Format(resp, meta, m), RunID: id, Status: resp.Status}
}

func copyOverrides(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
