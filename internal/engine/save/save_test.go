package save

import (
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

func never(string) bool { return false }

func tagsTemplate() *collection.Request {
	return &collection.Request{Method: "GET", Path: "/campaigns/{{cid}}/tags"}
}

func source(mut func(*Source)) Source {
	s := Source{Template: tagsTemplate(), Collection: "aud", Status: 200, Body: []byte(`[]`)}
	if mut != nil {
		mut(&s)
	}
	return s
}

func input() Input {
	return Input{Collection: "aud", Name: "Listar tags", Description: "Lista tags."}
}

func wantErr(t *testing.T, err error, part string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Fatalf("erro = %v, esperava conter %q", err, part)
	}
}

func TestBuildRejectsNon2xx(t *testing.T) {
	src := source(func(s *Source) { s.Status = 404 })
	_, _, err := Build(src, input(), never, never)
	wantErr(t, err, "só é possível salvar execuções 2xx (esta retornou 404)")
}

func TestBuildRequiresNameAndDescription(t *testing.T) {
	in := input()
	in.Name = ""
	_, _, err := Build(source(nil), in, never, never)
	wantErr(t, err, "name é obrigatório")
}

func TestBuildRequiresDescription(t *testing.T) {
	in := input()
	in.Description = "  "
	_, _, err := Build(source(nil), in, never, never)
	wantErr(t, err, "description é obrigatória")
}

func TestBuildRejectsOtherCollection(t *testing.T) {
	in := input()
	in.Collection = "outra"
	_, _, err := Build(source(nil), in, never, never)
	wantErr(t, err, `a execução é da collection "aud", não de "outra"`)
}

func TestBuildRejectsSecretRefs(t *testing.T) {
	src := source(func(s *Source) { s.Template.Headers = map[string]string{"X": "{{api_token}}"} })
	secret := func(n string) bool { return n == "api_token" }
	_, _, err := Build(src, input(), never, secret)
	wantErr(t, err, "o request \"listar-tags\" usa segredos fora da auth e não pode ser salvo pela IA")
}

func TestBuildRejectsAuth(t *testing.T) {
	src := source(func(s *Source) { s.Template.Auth = &collection.Auth{Type: "bearer"} })
	_, _, err := Build(src, input(), never, never)
	wantErr(t, err, `o request "listar-tags" define a própria auth`)
	wantErr(t, err, "a IA não pode salvar auth")
}

func TestBuildVarsFromOverrides(t *testing.T) {
	src := source(func(s *Source) { s.Overrides = map[string]string{"cid": "42"} })
	req, id, err := Build(src, input(), never, never)
	if err != nil {
		t.Fatal(err)
	}
	if req.Vars["cid"].Example != "42" || id != "listar-tags" {
		t.Fatalf("vars = %+v, id = %q", req.Vars, id)
	}
	if req.Origin != "ai" || req.Verified || req.Examples[0].Name != "sucesso" {
		t.Fatalf("req = %+v", req)
	}
}

func TestBuildInputVarsWinAndKnownSkipped(t *testing.T) {
	src := source(func(s *Source) { s.Overrides = map[string]string{"cid": "42"} })
	in := input()
	in.ID = "meu-id"
	in.Vars = collection.Vars{"cid": {Description: "ID", Example: "7"}}
	req, id, err := Build(src, in, never, never)
	if err != nil || id != "meu-id" {
		t.Fatalf("id = %q, err = %v", id, err)
	}
	if got := req.Vars["cid"]; got.Description != "ID" || got.Example != "7" {
		t.Fatalf("cid = %+v", got)
	}
	req, _, _ = Build(src, input(), func(string) bool { return true }, never)
	if len(req.Vars) != 0 {
		t.Fatalf("var conhecida não deve ser declarada: %+v", req.Vars)
	}
}

func TestBuildExampleBodyParsedOrTruncated(t *testing.T) {
	req, _, _ := Build(source(nil), input(), never, never)
	if req.Examples[0].Body.Kind != jsonvalue.KindArray {
		t.Fatalf("body = %+v", req.Examples[0].Body)
	}
	long := strings.Repeat("é", 3000)
	src := source(func(s *Source) { s.Body = []byte(long) })
	req, _, _ = Build(src, input(), never, never)
	got := req.Examples[0].Body
	if got.Kind != jsonvalue.KindString || len(got.Str) > 4096 || len(got.Str)%2 != 0 {
		t.Fatalf("body = kind %v len %d", got.Kind, len(got.Str))
	}
}

func TestBuildBinaryBodyBecomesLabel(t *testing.T) {
	src := source(func(s *Source) { s.Body = []byte{0xff, 0xfe, 0x00, 0x01} })
	req, _, err := Build(src, input(), never, never)
	if err != nil {
		t.Fatal(err)
	}
	got := req.Examples[0].Body
	if got.Kind != jsonvalue.KindString || got.Str != "(binário, 4 bytes)" {
		t.Fatalf("body = %+v", got)
	}
}
