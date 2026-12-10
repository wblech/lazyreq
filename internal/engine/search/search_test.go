package search

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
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
	got, _ := ListText(ws, "")
	if !strings.Contains(got, "avisos:") || !strings.Contains(got, "- /tmp/bad.yaml: yaml inválido") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestListEmpty(t *testing.T) {
	got, _ := ListText(&collection.Workspace{}, "")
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
