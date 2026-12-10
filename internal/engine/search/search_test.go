package search

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

func req(coll, id string, mut func(*collection.Request)) *collection.Request {
	r := &collection.Request{ID: id, Collection: coll, Name: id, Method: "GET", Path: "/x"}
	if mut != nil {
		mut(r)
	}
	return r
}

func workspace(reqs ...*collection.Request) *collection.Workspace {
	c := &collection.Collection{Name: "aud", Scope: collection.ScopeGlobal, Requests: map[string]*collection.Request{}}
	for _, r := range reqs {
		c.Requests[r.ID] = r
	}
	return &collection.Workspace{Collections: map[string]*collection.Collection{"aud": c}}
}

func audience() *collection.Request {
	return req("aud", "aud/create-audience", func(r *collection.Request) {
		r.Name = "Criar audiência"
		r.Method = "POST"
		r.Path = "/campaigns/{{campaign_id}}/audiences"
		r.Description = "Cria audiência numa campanha existente. Requer id."
	})
}

func TestFindAccentInsensitive(t *testing.T) {
	got := Find(workspace(audience()), "audiencia", 10)
	if len(got) != 1 || got[0].ID != "aud/create-audience" {
		t.Fatalf("got %+v", got)
	}
}

func TestFindPartial(t *testing.T) {
	if got := Find(workspace(audience()), "audien", 10); len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestFindWeights(t *testing.T) {
	a := req("aud", "aud/a", func(r *collection.Request) { r.Name = "campanha" })
	b := req("aud", "aud/b", func(r *collection.Request) { r.Description = "campanha" })
	got := Find(workspace(b, a), "campanha", 10)
	if len(got) != 2 || got[0].ID != "aud/a" || got[0].Score <= got[1].Score {
		t.Fatalf("got %+v", got)
	}
}

func TestFindLimit(t *testing.T) {
	var rs []*collection.Request
	for i := 0; i < 15; i++ {
		rs = append(rs, req("aud", fmt.Sprintf("aud/r%02d", i), func(r *collection.Request) { r.Name = "alvo" }))
	}
	if got := Find(workspace(rs...), "alvo", 10); len(got) != 10 {
		t.Fatalf("len = %d", len(got))
	}
}

func TestListLines(t *testing.T) {
	got, err := ListText(workspace(audience()), "")
	if err != nil {
		t.Fatal(err)
	}
	want := "aud/create-audience  POST /campaigns/{{campaign_id}}/audiences — Cria audiência numa campanha existente  [global]"
	if !strings.Contains(got, want) {
		t.Fatalf("missing line in:\n%s", got)
	}
}

func TestListTree(t *testing.T) {
	var rs []*collection.Request
	for i := 0; i < 51; i++ {
		id := fmt.Sprintf("aud/r%02d", i)
		if i%2 == 0 {
			id = fmt.Sprintf("aud/admin/r%02d", i)
		}
		rs = append(rs, req("aud", id, nil))
	}
	got, err := ListText(workspace(rs...), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"aud [global] (51 requests)", "  admin/ (26)", "use search"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestListShowsIssues(t *testing.T) {
	ws := workspace(audience())
	ws.Issues = []collection.Issue{{Path: "/tmp/bad.yaml", Reason: "yaml inválido"}}
	got, err := ListText(ws, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "avisos:") || !strings.Contains(got, "- /tmp/bad.yaml: yaml inválido") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestListEmpty(t *testing.T) {
	got, err := ListText(&collection.Workspace{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "nenhuma collection; crie uma em ~/.config/lazyreq/collections/<nome>/ ou rode lazy init") {
		t.Fatalf("got %q", got)
	}
}

func TestListUnknownCollection(t *testing.T) {
	_, err := ListText(workspace(audience()), "zzz")
	var uc *UnknownCollectionError
	if !errors.As(err, &uc) || uc.Name != "zzz" {
		t.Fatalf("err = %v", err)
	}
	if want := `collection não encontrada: "zzz" (disponíveis: aud)`; err.Error() != want {
		t.Fatalf("msg = %q", err.Error())
	}
}

func ids(rs []Result) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return strings.Join(out, ",")
}

func TestFindKeyWeights(t *testing.T) {
	body := jsonvalue.Object(jsonvalue.Member{Key: "segmento", Value: jsonvalue.String("x")})
	cases := map[string]func(*collection.Request){
		"body":  func(r *collection.Request) { r.Body = &collection.Body{JSON: &body} },
		"form":  func(r *collection.Request) { r.Body = &collection.Body{Form: map[string]string{"segmento": "1"}} },
		"query": func(r *collection.Request) { r.Query = map[string]string{"segmento": "1"} },
		"var":   func(r *collection.Request) { r.Vars = collection.Vars{"segmento": {}} },
	}
	for name, mut := range cases {
		got := Find(workspace(req("aud", "aud/k", mut)), "segmento", 10)
		if len(got) != 1 || got[0].Score != 1 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestFindCollectionAndFolderWeights(t *testing.T) {
	r := req("aud", "aud/admin/purge", func(r *collection.Request) { r.Name = "zzz" })
	if got := Find(workspace(r), "admin", 10); len(got) != 1 || got[0].Score != 1 {
		t.Fatalf("folder: %+v", got)
	}
	if got := Find(workspace(r), "aud", 10); len(got) != 1 || got[0].Score != 1 {
		t.Fatalf("collection: %+v", got)
	}
}

func TestFindTwoCollections(t *testing.T) {
	ws := workspace(req("aud", "aud/a", func(r *collection.Request) { r.Name = "alvo" }))
	ws.Collections["bil"] = &collection.Collection{Name: "bil", Scope: collection.ScopeLocal, Requests: map[string]*collection.Request{
		"bil/b": req("bil", "bil/b", func(r *collection.Request) { r.Name = "alvo" }),
	}}
	got := Find(ws, "alvo", 10)
	if ids(got) != "aud/a,bil/b" || got[1].Scope != collection.ScopeLocal {
		t.Fatalf("got %+v", got)
	}
}

func TestFindTieBreakByID(t *testing.T) {
	mk := func(id string) *collection.Request {
		return req("aud", id, func(r *collection.Request) { r.Name = "alvo" })
	}
	if got := Find(workspace(mk("aud/c"), mk("aud/a"), mk("aud/b")), "alvo", 10); ids(got) != "aud/a,aud/b,aud/c" {
		t.Fatalf("got %s", ids(got))
	}
}

func TestListOmitsEmptyDescription(t *testing.T) {
	got, err := ListText(workspace(req("aud", "aud/x", nil)), "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "—") || !strings.Contains(got, "aud/x  GET /x  [global]") {
		t.Fatalf("got %q", got)
	}
}

func TestListNoRequestsHint(t *testing.T) {
	got, err := ListText(workspace(), "")
	if err != nil || !strings.Contains(got, "nenhum request") {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestUnknownCollectionNoneAvailable(t *testing.T) {
	_, err := ListText(&collection.Workspace{}, "zzz")
	if err == nil || !strings.Contains(err.Error(), "(disponíveis: nenhuma)") {
		t.Fatalf("err = %v", err)
	}
}
