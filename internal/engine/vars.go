package engine

import (
	"sort"

	"github.com/wblech/lazyreq/internal/engine/prepare"
	"github.com/wblech/lazyreq/internal/platform/collection"
)

// maskedValue stands for a secret that is set.
const maskedValue = "•••"

// resolveStatus asks prepare for the state of name in the effective env.
// Get and EnvStatus go through here so they cannot disagree with Run.
func (e *Engine) resolveStatus(col *collection.Collection, env *collection.Environment, req *collection.Request, name string) (prepare.VarStatus, error) {
	call := prepare.Call{Collection: col, Request: req, Env: env}
	return prepare.ResolveVar(call, e.d.Secrets, name)
}

// originLabel says in words where a found variable came from.
func originLabel(env *collection.Environment, st prepare.VarStatus) string {
	switch {
	case st.Secret && st.Scope == "":
		return "segredo da collection"
	case st.Secret:
		return "segredo do env " + st.Scope
	case st.Source == prepare.SourceEnv && env != nil:
		return "env " + env.Name
	}
	return string(st.Source)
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
