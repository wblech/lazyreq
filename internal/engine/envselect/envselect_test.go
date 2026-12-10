package envselect

import (
	"errors"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

func col(names ...string) *collection.Collection {
	c := &collection.Collection{Name: "api", Envs: map[string]*collection.Environment{}}
	for _, n := range names {
		c.Envs[n] = &collection.Environment{Name: n}
	}
	return c
}

func mustSelect(t *testing.T, c *collection.Collection, explicit string, st statefile.State, wantEnv string, wantSrc Source) {
	t.Helper()
	env, src, err := Select(c, explicit, st)
	if err != nil || env == nil || env.Name != wantEnv || src != wantSrc {
		t.Fatalf("Select = %v, %q, %v; quero %q, %q", env, src, err, wantEnv, wantSrc)
	}
}

func TestSelectExplicit(t *testing.T) {
	st := statefile.State{Collections: map[string]string{"api": "local"}}
	mustSelect(t, col("local", "staging"), "staging", st, "staging", SourceCall)
}

func TestSelectExplicitMissing(t *testing.T) {
	_, _, err := Select(col("dev", "local"), "prod", statefile.State{})
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Env != "prod" || nf.Collection != "api" {
		t.Fatalf("err = %v; quero *NotFoundError", err)
	}
	want := `environment "prod" não existe na collection "api" (disponíveis: dev, local)`
	if err.Error() != want {
		t.Fatalf("msg = %q; quero %q", err.Error(), want)
	}
}

func TestSelectCollectionActive(t *testing.T) {
	st := statefile.State{Collections: map[string]string{"api": "local"}, DefaultEnv: "staging"}
	mustSelect(t, col("local", "staging"), "", st, "local", SourceCollection)
	st.Collections["api"] = "gone"
	_, _, err := Select(col("local", "staging"), "", st)
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("err = %v; quero *NotFoundError", err)
	}
}

func TestSelectGlobalDefaultSkipped(t *testing.T) {
	mustSelect(t, col("dev"), "", statefile.State{DefaultEnv: "staging"}, "dev", SourceSingle)
}

func TestSelectGlobalDefaultUsed(t *testing.T) {
	mustSelect(t, col("dev", "staging"), "", statefile.State{DefaultEnv: "staging"}, "staging", SourceGlobal)
}

func TestSelectRequired(t *testing.T) {
	_, _, err := Select(col("prod", "dev"), "", statefile.State{DefaultEnv: "x"})
	var re *RequiredError
	if !errors.As(err, &re) || re.Collection != "api" {
		t.Fatalf("err = %v; quero *RequiredError", err)
	}
	if !strings.Contains(err.Error(), "dev, prod") {
		t.Fatalf("msg = %q; quero conter \"dev, prod\"", err.Error())
	}
}

func TestSelectNone(t *testing.T) {
	env, src, err := Select(col(), "", statefile.State{})
	if env != nil || src != SourceNone || err != nil {
		t.Fatalf("Select = %v, %q, %v; quero nil, nenhum, nil", env, src, err)
	}
}
