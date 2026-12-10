package engine

import (
	"fmt"
	"sort"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// maskedValue stands for a secret that is set.
const maskedValue = "•••"

// varState is where a variable stands in the effective environment.
type varState struct {
	Value  string
	Origin string
	Found  bool
	Secret bool
}

// varView resolves variables of one collection in one (possibly nil) env.
type varView struct {
	col     *collection.Collection
	env     *collection.Environment
	secrets secretstore.Store
}

// isSecret reports whether name is declared secret in the env or collection.
func (v varView) isSecret(name string) bool {
	if d, ok := v.col.Vars[name]; ok && d.Secret {
		return true
	}
	if v.env == nil {
		return false
	}
	d, ok := v.env.Vars[name]
	return ok && d.Secret
}

// resolve follows the engine precedence: env, then collection; secrets come
// from the store (env-scoped key first). Secret values are never copied out:
// a found secret has an empty Value.
func (v varView) resolve(name string) (varState, error) {
	if v.isSecret(name) {
		return v.resolveSecret(name)
	}
	if v.env != nil {
		if d, ok := v.env.Vars[name]; ok && d.Value != nil {
			return varState{Value: *d.Value, Origin: "env " + v.env.Name, Found: true}, nil
		}
	}
	if d, ok := v.col.Vars[name]; ok && d.Value != nil {
		return varState{Value: *d.Value, Origin: "collection", Found: true}, nil
	}
	return varState{}, nil
}

func (v varView) resolveSecret(name string) (varState, error) {
	scopes := []string{""}
	if v.env != nil {
		scopes = []string{v.env.Name, ""}
	}
	for _, scope := range scopes {
		key := secretstore.Key(v.col.ScopeID, v.col.Name, scope, name)
		val, ok, err := v.secrets.Get(key)
		if err != nil {
			return varState{}, fmt.Errorf("lendo segredo %q da collection %q: %w", name, v.col.Name, err)
		}
		if ok && val != "" {
			return varState{Origin: "segredo " + scopeLabel(scope), Found: true, Secret: true}, nil
		}
	}
	return varState{Secret: true}, nil
}

func scopeLabel(scope string) string {
	if scope == "" {
		return "da collection"
	}
	return "do env " + scope
}

// declOf prefers the request's declaration, then env, then collection, to
// describe a variable.
func (v varView) declOf(req *collection.Request, name string) collection.VarDecl {
	if d, ok := req.Vars[name]; ok {
		return d
	}
	if v.env != nil {
		if d, ok := v.env.Vars[name]; ok {
			return d
		}
	}
	return v.col.Vars[name]
}

// sortedVarNames merges the names of several declarations, sorted.
func sortedVarNames(sets ...collection.Vars) []string {
	seen := map[string]bool{}
	for _, vars := range sets {
		for name := range vars {
			seen[name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
