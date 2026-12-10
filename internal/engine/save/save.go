// Package save turns a finished execution (in its template form, with the
// response already masked) into a request definition the AI may persist.
// It never sees resolved values, so secrets cannot reach the YAML.
package save

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/template"
	"github.com/wblech/lazyreq/internal/platform/textnorm"
)

// maxExampleBytes is the largest response body kept as an example.
const maxExampleBytes = 4096

// Source is one finished execution: the unrendered template, the collection
// it ran in, the response status, the MASKED response body and the literal
// (non-secret) variable overrides of the call.
type Source struct {
	Template   *collection.Request
	Collection string
	Status     int
	Body       []byte
	Overrides  map[string]string
}

// Input is what the AI supplies when saving: names, tags and per-var docs.
//
//	in := save.Input{Collection: "aud", Name: "Listar tags", Description: "Lista tags."}
type Input struct {
	Collection, Name, Description, ID string
	Tags                              []string
	Vars                              collection.Vars
}

// Known reports whether a variable name satisfies some condition (declared
// in the collection or in any of its environments).
//
//	var known save.Known = func(name string) bool { return name == "tenant" }
type Known func(name string) bool

// Build validates src and in and returns the request to persist plus its id.
// known marks variables already declared in the collection or its envs;
// secret marks secret declarations.
//
//	req, id, err := save.Build(src, save.Input{Collection: "aud", Name: "Listar", Description: "..."}, known, secret)
func Build(src Source, in Input, known, secret Known) (*collection.Request, string, error) {
	if err := validate(src, in); err != nil {
		return nil, "", err
	}
	refs := Refs(src.Template)
	id, err := requestID(in)
	if err != nil {
		return nil, "", err
	}
	if src.Template.Auth != nil {
		return nil, "", fmt.Errorf("o request %q define a própria auth (override de auth), e a IA não pode salvar auth; use a auth da collection", id)
	}
	if anyMatch(refs, secret) {
		return nil, "", fmt.Errorf("o request %q usa segredos fora da auth e não pode ser salvo pela IA", id)
	}
	return assemble(src, in, refs, known), id, nil
}

// requestID is the explicit id or the slug of the name.
func requestID(in Input) (string, error) {
	if in.ID != "" {
		return in.ID, nil
	}
	if id := textnorm.Slugify(in.Name); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("name %q não gera um id; informe id (ex.: listar-tags)", in.Name)
}

func validate(src Source, in Input) error {
	if src.Status < 200 || src.Status > 299 {
		return fmt.Errorf("só é possível salvar execuções 2xx (esta retornou %d)", src.Status)
	}
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("name é obrigatório")
	}
	if strings.TrimSpace(in.Description) == "" {
		return fmt.Errorf("description é obrigatória")
	}
	if in.Collection != src.Collection {
		return fmt.Errorf("a execução é da collection %q, não de %q", src.Collection, in.Collection)
	}
	return nil
}

func assemble(src Source, in Input, refs []string, known Known) *collection.Request {
	t := src.Template
	return &collection.Request{
		Name: in.Name, Description: in.Description, Tags: in.Tags,
		Method: t.Method, Path: t.Path, Headers: t.Headers, Query: t.Query, Body: t.Body,
		Vars:     declareVars(src, in, refs, known),
		Examples: []collection.Example{{Name: "sucesso", Status: src.Status, Body: exampleBody(src.Body)}},
		Origin:   "ai",
	}
}

// declareVars documents every ref the collection does not already know, and
// any ref the template or the AI documented explicitly.
func declareVars(src Source, in Input, refs []string, known Known) collection.Vars {
	out := collection.Vars{}
	for _, name := range refs {
		base, declared := src.Template.Vars[name]
		given, documented := in.Vars[name]
		if known(name) && !declared && !documented {
			continue
		}
		out[name] = mergeDecl(base, given, src.Overrides[name])
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mergeDecl lets the AI's docs win over the template's, and falls back to the
// override value as the example.
func mergeDecl(base, given collection.VarDecl, override string) collection.VarDecl {
	d := base
	if given.Description != "" {
		d.Description = given.Description
	}
	if given.Example != "" {
		d.Example = given.Example
	}
	if d.Example == "" {
		d.Example = override
	}
	return d
}

func anyMatch(names []string, f Known) bool {
	for _, n := range names {
		if f(n) {
			return true
		}
	}
	return false
}

// Refs lists the unique variable names referenced anywhere in r (path,
// headers, query and body), sorted. Auth is not inspected.
// Example: save.Refs(&collection.Request{Path: "/a/{{id}}"}) == []string{"id"}.
func Refs(r *collection.Request) []string {
	seen := map[string]bool{}
	for _, s := range templateStrings(r) {
		for _, name := range template.Refs(s) {
			seen[name] = true
		}
	}
	if r.Body != nil && r.Body.JSON != nil {
		for _, name := range template.RefsValue(*r.Body.JSON) {
			seen[name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func templateStrings(r *collection.Request) []string {
	out := []string{r.Path}
	for _, m := range []map[string]string{r.Headers, r.Query} {
		out = append(out, mapValues(m)...)
	}
	if r.Body == nil {
		return out
	}
	if r.Body.Text != nil {
		out = append(out, *r.Body.Text)
	}
	return append(out, mapValues(r.Body.Form)...)
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// exampleBody parses the masked body as JSON; anything else (or anything over
// the limit, whose cut would be invalid JSON) is kept as truncated text.
func exampleBody(body []byte) jsonvalue.Value {
	if !utf8.Valid(body) {
		// YAML cannot hold invalid UTF-8; same label as the report.
		return jsonvalue.String(fmt.Sprintf("(binário, %d bytes)", len(body)))
	}
	text := textnorm.CutOnRune(string(body), maxExampleBytes)
	if v, err := jsonvalue.Parse([]byte(text)); err == nil {
		return v
	}
	return jsonvalue.String(text)
}
