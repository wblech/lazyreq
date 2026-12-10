package prepare

import (
	"fmt"
	"sort"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
	"github.com/wblech/lazyreq/internal/platform/template"
)

// resolver renders templates for one call, remembering which variables were
// missing and which secret values ended up in the output.
type resolver struct {
	call    Call
	store   secretstore.Store
	used    []string
	missing []string
	err     error
}

// isSecret reports whether name is declared secret in the collection or env.
func isSecret(call Call, name string) bool {
	if d, ok := call.Collection.Vars[name]; ok && d.Secret {
		return true
	}
	if call.Env == nil {
		return false
	}
	d, ok := call.Env.Vars[name]
	return ok && d.Secret
}

// lookup resolves a variable: override, then env, then collection.
func (r *resolver) lookup(name string) (string, bool) {
	if v, ok := r.call.Overrides[name]; ok {
		return v, true
	}
	if isSecret(r.call, name) {
		return r.secretValue(name)
	}
	if r.call.Env != nil {
		if d, ok := r.call.Env.Vars[name]; ok && d.Value != nil {
			return *d.Value, true
		}
	}
	if d, ok := r.call.Collection.Vars[name]; ok && d.Value != nil {
		return *d.Value, true
	}
	return "", false
}

// secretValue reads the env-scoped key first and then the collection key.
// An empty stored secret counts as missing.
func (r *resolver) secretValue(name string) (string, bool) {
	col := r.call.Collection
	envs := []string{""}
	if r.call.Env != nil {
		envs = []string{r.call.Env.Name, ""}
	}
	for _, env := range envs {
		v, ok, err := r.store.Get(secretstore.Key(col.ScopeID, col.Name, env, name))
		if err != nil && r.err == nil {
			r.err = fmt.Errorf("lendo segredo %q da collection %q: %w", name, col.Name, err)
		}
		if ok && v != "" {
			r.used = append(r.used, v)
			return v, true
		}
	}
	return "", false
}

// render expands tpl; the first failure is kept in r.err.
func (r *resolver) render(tpl string, esc template.Escaper) string {
	out, miss, err := template.Render(tpl, r.lookup, esc)
	r.note(miss, err)
	return out
}

func (r *resolver) note(miss []string, err error) {
	if err != nil && r.err == nil {
		r.err = err
	}
	for _, name := range miss {
		r.missing = appendName(r.missing, name)
	}
}

func appendName(list []string, name string) []string {
	for _, x := range list {
		if x == name {
			return list
		}
	}
	return append(list, name)
}

// finish returns the first hard error, or a MissingVarsError for every
// variable that had no value.
func (r *resolver) finish() error {
	if r.err != nil {
		return r.err
	}
	if len(r.missing) == 0 {
		return nil
	}
	vars := make([]MissingVar, 0, len(r.missing))
	for _, name := range r.missing {
		vars = append(vars, r.describe(name))
	}
	return &MissingVarsError{Vars: vars}
}

func (r *resolver) describe(name string) MissingVar {
	mv := MissingVar{Name: name, Secret: isSecret(r.call, name)}
	decl := r.declOf(name)
	mv.Description, mv.Example = decl.Description, decl.Example
	if mv.Secret {
		mv.Hint = r.secretHint(name)
	}
	return mv
}

// declOf prefers the request's own declaration, then env, then collection.
func (r *resolver) declOf(name string) collection.VarDecl {
	if d, ok := r.call.Request.Vars[name]; ok {
		return d
	}
	if r.call.Env != nil {
		if d, ok := r.call.Env.Vars[name]; ok {
			return d
		}
	}
	return r.call.Collection.Vars[name]
}

func (r *resolver) secretHint(name string) string {
	target := r.call.Collection.Name
	if r.call.Env != nil {
		if d, ok := r.call.Env.Vars[name]; ok && d.Secret {
			target += "/" + r.call.Env.Name
		}
	}
	return fmt.Sprintf("lazyreq secret set %s %s", target, name)
}

// sortedKeys gives deterministic iteration over header, query and form maps.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
