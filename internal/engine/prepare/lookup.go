package prepare

import (
	"fmt"
	"sort"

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

// lookup resolves a variable through ResolveVar; a found secret's value is
// remembered in r.used so it can be masked.
func (r *resolver) lookup(name string) (string, bool) {
	st, secret, err := resolveVar(r.call, r.store, name)
	if err != nil && r.err == nil {
		r.err = err
	}
	if !st.Set {
		return "", false
	}
	if st.Secret && st.Source != SourceCall {
		r.used = append(r.used, secret)
		return secret, true
	}
	return r.valueOf(st, name), true
}

// valueOf is the literal override or the non-secret value of a found var.
func (r *resolver) valueOf(st VarStatus, name string) string {
	if st.Source == SourceCall {
		return r.call.Overrides[name]
	}
	return st.Value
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
	decl := declOf(r.call, name)
	mv.Description, mv.Example = decl.Description, decl.Example
	if mv.Secret {
		mv.Hint = r.secretHint(name)
	}
	return mv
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
