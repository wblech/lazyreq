package prepare

import (
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

func TestResolveVarSources(t *testing.T) {
	cases := []struct {
		name, variable string
		call           Call
		want           VarSource
	}{
		{"override", "tenant", Call{Overrides: map[string]string{"tenant": "zz"}}, SourceCall},
		{"env", "tenant", Call{Env: fixtureEnv()}, SourceEnv},
		{"collection", "tenant", Call{}, SourceCollection},
		{"missing", "ghost", Call{}, SourceMissing},
	}
	for _, c := range cases {
		c.call.Collection, c.call.Request = fixtureCollection(), getReq("/x")
		st, err := ResolveVar(c.call, fixtureStore(t), c.variable)
		if err != nil || st.Source != c.want {
			t.Errorf("%s: source = %q (err %v), queria %q", c.name, st.Source, err, c.want)
		}
	}
}

func TestResolveVarNeverReturnsSecret(t *testing.T) {
	call := Call{Collection: fixtureCollection(), Request: getReq("/x")}
	st, err := ResolveVar(call, fixtureStore(t), "api_token")
	if err != nil || !st.Set || !st.Secret || st.Source != SourceCollection {
		t.Fatalf("st = %+v, err = %v", st, err)
	}
	if strings.Contains(st.Value, "tok-SECRET") || st.Value != "" {
		t.Fatalf("segredo vazou em Value: %q", st.Value)
	}
}

func TestResolveVarSecretScopeAndMissing(t *testing.T) {
	store := secretstore.NewMemory()
	call := Call{Collection: fixtureCollection(), Request: getReq("/x"), Env: fixtureEnv()}
	if st, _ := ResolveVar(call, store, "api_token"); st.Set || st.Source != SourceMissing || !st.Secret {
		t.Fatalf("st = %+v", st)
	}
	_ = store.Set(secretstore.Key("global", "aud", "staging", "api_token"), "x")
	if st, _ := ResolveVar(call, store, "api_token"); !st.Set || st.Scope != "staging" || st.Source != SourceEnv {
		t.Fatalf("st = %+v", st)
	}
}

func collectionVar(v string) collection.VarDecl { return collection.VarDecl{Value: str(v)} }
