package engine

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/wblech/lazyreq/internal/engine/envselect"
	"github.com/wblech/lazyreq/internal/engine/save"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/template"
)

// Get shows a request as YAML plus every variable it needs with its
// resolved value and origin in the effective env: secrets as "•••" and
// missing values as "FALTANDO".
// Example: text, err := eng.Get("aud/create-audience", "staging").
func (e *Engine) Get(id, envName string) (string, error) {
	ws, st, err := e.load()
	if err != nil {
		return "", err
	}
	col, req, err := ws.Find(id)
	if err != nil {
		return "", err
	}
	env, _, err := envselect.Select(col, envName, st)
	var required *envselect.RequiredError
	if err != nil && !errors.As(err, &required) {
		return "", err
	}
	return e.renderGet(varView{col: col, env: env, secrets: e.d.Secrets}, req)
}

// renderGet joins the request YAML and its resolved variable lines.
func (e *Engine) renderGet(view varView, req *collection.Request) (string, error) {
	data, err := yaml.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("serializando %q: %w", req.ID, err)
	}
	lines, err := varLines(view, req)
	if err != nil {
		return "", err
	}
	return string(data) + "\n" + envHeader(view.env) + "\nvars:\n" + strings.Join(lines, "\n"), nil
}

func envHeader(env *collection.Environment) string {
	if env == nil {
		return "# valores efetivos (sem env escolhido)"
	}
	return "# valores efetivos (env: " + env.Name + ")"
}

// varLines renders one line per variable the request (and its auth) uses.
func varLines(view varView, req *collection.Request) ([]string, error) {
	var lines []string
	for _, name := range usedVars(view.col, req) {
		state, err := view.resolve(name)
		if err != nil {
			return nil, err
		}
		lines = append(lines, "  "+getLine(view, req, name, state))
	}
	return lines, nil
}

func getLine(view varView, req *collection.Request, name string, s varState) string {
	switch {
	case s.Found && s.Secret:
		return fmt.Sprintf("%s = %s (%s)", name, maskedValue, s.Origin)
	case s.Found:
		return fmt.Sprintf("%s = %s (%s)", name, s.Value, s.Origin)
	}
	d := view.declOf(req, name)
	return fmt.Sprintf("%s = FALTANDO (%s; ex: %s)", name, d.Description, d.Example)
}

// usedVars lists the names referenced by the request and its effective auth.
func usedVars(col *collection.Collection, req *collection.Request) []string {
	names := save.Refs(req)
	auth := req.Auth
	if auth == nil || auth.Type == "" {
		auth = col.Auth
	}
	if auth == nil {
		return names
	}
	for _, s := range []string{auth.Token, auth.Username, auth.Password, auth.Value} {
		names = append(names, template.Refs(s)...)
	}
	return uniqueSorted(names)
}

func uniqueSorted(names []string) []string {
	vars := collection.Vars{}
	for _, n := range names {
		vars[n] = collection.VarDecl{}
	}
	return sortedVarNames(vars)
}
