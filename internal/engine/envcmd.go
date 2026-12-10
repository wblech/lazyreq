package engine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wblech/lazyreq/internal/engine/envselect"
	"github.com/wblech/lazyreq/internal/engine/prepare"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

// EnvStatus reports, per collection (or only for name), the effective env
// and its variables; secrets show as "•••" or "não definido".
// Example: text, err := eng.EnvStatus("") // "aud [global] env: staging (collection)".
func (e *Engine) EnvStatus(name string) (string, error) {
	ws, st, err := e.load()
	if err != nil {
		return "", err
	}
	names, err := statusTargets(ws, name)
	if err != nil {
		return "", err
	}
	blocks := make([]string, 0, len(names))
	for _, n := range names {
		block, err := e.statusBlock(ws.Collections[n], st)
		if err != nil {
			return "", err
		}
		blocks = append(blocks, block)
	}
	return strings.Join(blocks, "\n\n"), nil
}

// statusTargets is every collection, or just name when given and known.
func statusTargets(ws *collection.Workspace, name string) ([]string, error) {
	if name == "" {
		return collectionNames(ws), nil
	}
	_, err := collectionByName(ws, name)
	return []string{name}, err
}

func (e *Engine) statusBlock(col *collection.Collection, st statefile.State) (string, error) {
	env, src, err := envselect.Select(col, "", st)
	head := fmt.Sprintf("%s [%s]", col.Name, col.Scope)
	var required *envselect.RequiredError
	if errors.As(err, &required) {
		choose := "\n  env: precisa escolher (disponíveis: " + strings.Join(required.Available, ", ") + ")"
		return head + choose + e.statusVars(col, nil), nil
	}
	if err != nil {
		return "", err
	}
	label := "—"
	if env != nil {
		label = env.Name
	}
	return fmt.Sprintf("%s env: %s (%s)%s", head, label, src, e.statusVars(col, env)), nil
}

// statusVars renders one line per declared variable of col and env.
func (e *Engine) statusVars(col *collection.Collection, env *collection.Environment) string {
	sets := []collection.Vars{col.Vars}
	if env != nil {
		sets = append(sets, env.Vars)
	}
	var b strings.Builder
	for _, name := range sortedVarNames(sets...) {
		st, err := e.resolveStatus(col, env, &collection.Request{}, name)
		b.WriteString("\n  " + name + " = " + statusValue(st, err))
	}
	return b.String()
}

func statusValue(st prepare.VarStatus, err error) string {
	switch {
	case err != nil:
		return "erro ao ler segredo: " + err.Error()
	case !st.Set:
		return "não definido"
	case st.Secret:
		return maskedValue
	}
	return st.Value
}

// UseEnv makes env the active environment of collectionName, or the global
// default when collectionName is empty. With a collection, the env must exist.
// Example: err := eng.UseEnv("staging", "aud").
func (e *Engine) UseEnv(env, collectionName string) error {
	ws, st, err := e.load()
	if err != nil {
		return err
	}
	if collectionName == "" {
		st.DefaultEnv = env
		return statefile.Save(e.d.Paths.StateDir, st)
	}
	col, err := collectionByName(ws, collectionName)
	if err != nil {
		return err
	}
	if _, _, err := envselect.Select(col, env, statefile.State{}); err != nil {
		return err
	}
	return statefile.Save(e.d.Paths.StateDir, withCollectionEnv(st, collectionName, env))
}

// withCollectionEnv returns st with env active for the collection.
func withCollectionEnv(st statefile.State, collectionName, env string) statefile.State {
	if st.Collections == nil {
		st.Collections = map[string]string{}
	}
	st.Collections[collectionName] = env
	return st
}

// SetSecret stores value for the variable name of ref ("<col>[/<env>]") and
// returns the secret key. The workspace decides the scope (local wins) unless
// forceGlobal.
// Example: key, err := eng.SetSecret("aud/staging", "api_token", "tok", false).
func (e *Engine) SetSecret(ref, name, value string, forceGlobal bool) (string, error) {
	if value == "" {
		return "", fmt.Errorf("valor vazio para %q; informe o segredo", name)
	}
	key, err := e.secretKey(ref, name, forceGlobal)
	if err != nil {
		return "", err
	}
	if err := e.d.Secrets.Set(key, value); err != nil {
		return "", fmt.Errorf("gravando segredo %q: %w", name, err)
	}
	return key, nil
}

// DeleteSecret removes the secret of name for ref and returns its key.
// Example: key, err := eng.DeleteSecret("aud", "api_token", false).
func (e *Engine) DeleteSecret(ref, name string, forceGlobal bool) (string, error) {
	key, err := e.secretKey(ref, name, forceGlobal)
	if err != nil {
		return "", err
	}
	if err := e.d.Secrets.Delete(key); err != nil {
		return "", fmt.Errorf("removendo segredo %q: %w", name, err)
	}
	return key, nil
}

// secretKey resolves ref against the workspace and builds the store key.
func (e *Engine) secretKey(ref, name string, forceGlobal bool) (string, error) {
	paths := e.d.Paths
	if forceGlobal {
		paths.LocalRoot = ""
	}
	ws, err := collection.Load(paths)
	if err != nil {
		return "", fmt.Errorf("carregando collections: %w", err)
	}
	colName, envName, _ := strings.Cut(ref, "/")
	col, err := collectionByName(ws, colName)
	if err != nil {
		return "", err
	}
	if err := requireEnv(col, envName); err != nil {
		return "", err
	}
	return secretstore.Key(col.ScopeID, col.Name, envName, name), nil
}

// requireEnv checks that env exists in col; an empty env means collection level.
func requireEnv(col *collection.Collection, env string) error {
	if env == "" {
		return nil
	}
	_, _, err := envselect.Select(col, env, statefile.State{})
	return err
}
