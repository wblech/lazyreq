package prepare

import (
	"fmt"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// VarSource says where a variable got its value.
type VarSource string

// The sources, in precedence order. A request only declares variables (it
// carries no values), so there is no request source.
const (
	SourceCall       VarSource = "call"
	SourceEnv        VarSource = "env"
	SourceCollection VarSource = "collection"
	SourceMissing    VarSource = "missing"
)

// VarStatus is the state of one variable. Value is filled only for
// non-secret variables: a secret value never leaves this package except
// through Prepare's own rendering.
type VarStatus struct {
	Name   string
	Source VarSource
	Secret bool
	// Scope is the env name of a secret stored per env, "" for a
	// collection-wide secret or for non-secrets.
	Scope string
	Set   bool
	Value string
	Decl  collection.VarDecl
}

// ResolveVar reports where name stands for the call, with the same
// precedence and secret rules Prepare uses to render it (override, then
// secret store, env, collection). It never returns a secret value.
// Example: st, err := prepare.ResolveVar(call, store, "api_token"); st.Set.
func ResolveVar(call Call, secrets secretstore.Store, name string) (VarStatus, error) {
	st, _, err := resolveVar(call, secrets, name)
	return st, err
}

// resolveVar is the single resolution routine. The second result is the
// secret value (only for secrets) and must stay inside this package.
func resolveVar(call Call, secrets secretstore.Store, name string) (VarStatus, string, error) {
	st := VarStatus{Name: name, Source: SourceMissing, Secret: isSecret(call, name), Decl: declOf(call, name)}
	if v, ok := call.Overrides[name]; ok {
		return withValue(st, SourceCall, v), "", nil
	}
	if st.Secret {
		return secretStatus(call, secrets, st)
	}
	if call.Env != nil {
		if d, ok := call.Env.Vars[name]; ok && d.Value != nil {
			return withValue(st, SourceEnv, *d.Value), "", nil
		}
	}
	if d, ok := call.Collection.Vars[name]; ok && d.Value != nil {
		return withValue(st, SourceCollection, *d.Value), "", nil
	}
	return st, "", nil
}

func withValue(st VarStatus, src VarSource, value string) VarStatus {
	st.Source, st.Set = src, true
	if !st.Secret {
		st.Value = value
	}
	return st
}

// secretStatus reads the env-scoped key first and then the collection key.
// An empty stored secret counts as missing.
func secretStatus(call Call, secrets secretstore.Store, st VarStatus) (VarStatus, string, error) {
	col := call.Collection
	scopes := []string{""}
	if call.Env != nil {
		scopes = []string{call.Env.Name, ""}
	}
	for _, scope := range scopes {
		v, ok, err := secrets.Get(secretstore.Key(col.ScopeID, col.Name, scope, st.Name))
		if err != nil {
			return st, "", fmt.Errorf("lendo segredo %q da collection %q: %w", st.Name, col.Name, err)
		}
		if ok && v != "" {
			st.Source, st.Set, st.Scope = scopeSource(scope), true, scope
			return st, v, nil
		}
	}
	return st, "", nil
}

func scopeSource(scope string) VarSource {
	if scope == "" {
		return SourceCollection
	}
	return SourceEnv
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

// declOf prefers the request's own declaration, then env, then collection.
func declOf(call Call, name string) collection.VarDecl {
	if call.Request != nil {
		if d, ok := call.Request.Vars[name]; ok {
			return d
		}
	}
	if call.Env != nil {
		if d, ok := call.Env.Vars[name]; ok {
			return d
		}
	}
	return call.Collection.Vars[name]
}
