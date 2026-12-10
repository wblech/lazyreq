// Package engine is the facade the CLI and the MCP server share: it loads
// the workspace on every call, runs requests, saves them, reports the
// environment state and manages secrets. Every text it returns is masked.
package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wblech/lazyreq/internal/engine/search"
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

// searchLimit is how many hits Search returns.
const searchLimit = 10

// Deps are the collaborators an Engine needs, injected by cmd.
type Deps struct {
	Paths   collection.Paths
	Secrets secretstore.Store
	Runs    *RunLog
}

// Engine is the facade over the engine sub-packages.
//
//	eng := engine.New(engine.Deps{Paths: p, Secrets: store, Runs: engine.NewRunLog()})
type Engine struct{ d Deps }

// New builds an Engine; a nil Runs gets a fresh RunLog.
// Example: eng := engine.New(engine.Deps{Paths: paths, Secrets: store}).
func New(d Deps) *Engine {
	if d.Runs == nil {
		d.Runs = NewRunLog()
	}
	return &Engine{d: d}
}

// load reads the workspace and the state fresh from disk.
func (e *Engine) load() (*collection.Workspace, statefile.State, error) {
	ws, err := collection.Load(e.d.Paths)
	if err != nil {
		return nil, statefile.State{}, fmt.Errorf("carregando collections: %w", err)
	}
	st, err := statefile.Load(e.d.Paths.StateDir)
	if err != nil {
		return nil, statefile.State{}, fmt.Errorf("carregando estado: %w", err)
	}
	return ws, st, nil
}

// List renders the request listing of the workspace or of one collection.
// Example: text, err := eng.List("aud").
func (e *Engine) List(name string) (string, error) {
	ws, _, err := e.load()
	if err != nil {
		return "", err
	}
	return search.ListText(ws, name)
}

// Search returns the top 10 requests matching query, with descriptions.
// Example: text, err := eng.Search("criar audiência").
func (e *Engine) Search(query string) (string, error) {
	ws, _, err := e.load()
	if err != nil {
		return "", err
	}
	hits := search.Find(ws, query, searchLimit)
	if len(hits) == 0 {
		return fmt.Sprintf("nenhum request encontrado para %q; tente list", query), nil
	}
	lines := make([]string, 0, len(hits))
	for _, h := range hits {
		lines = append(lines, fmt.Sprintf("%s  %s %s\n    %s", h.ID, h.Method, h.Path, h.Description))
	}
	return strings.Join(lines, "\n"), nil
}

// collectionNames lists the workspace collections sorted.
func collectionNames(ws *collection.Workspace) []string {
	names := make([]string, 0, len(ws.Collections))
	for name := range ws.Collections {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// collectionByName finds a collection or returns the shared unknown-name error.
func collectionByName(ws *collection.Workspace, name string) (*collection.Collection, error) {
	if c, ok := ws.Collections[name]; ok {
		return c, nil
	}
	return nil, &search.UnknownCollectionError{Name: name, Available: collectionNames(ws)}
}
