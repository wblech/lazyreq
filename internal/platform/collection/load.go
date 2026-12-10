package collection

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

const yamlExt = ".yaml"

// Load reads the global and local roots into a Workspace. A local collection
// replaces a global one of the same name entirely. Only I/O failures on a root
// return an error; a broken file becomes an Issue.
// Example: ws, err := collection.Load(collection.Paths{GlobalRoot: home}).
func Load(p Paths) (*Workspace, error) {
	ws := &Workspace{Collections: map[string]*Collection{}}
	if err := ws.loadRoot(p.GlobalRoot, ScopeGlobal, ScopeIDFor(ScopeGlobal, "")); err != nil {
		return nil, err
	}
	if p.LocalRoot == "" {
		return ws, nil
	}
	err := ws.loadRoot(p.LocalRoot, ScopeLocal, ScopeIDFor(ScopeLocal, p.LocalRoot))
	if err != nil {
		return nil, err
	}
	return ws, nil
}

func (w *Workspace) loadRoot(root string, scope Scope, scopeID string) error {
	if root == "" {
		return nil
	}
	base := filepath.Join(root, "collections")
	entries, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("não foi possível ler %q: %s", base, err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c := &Collection{Name: e.Name(), Scope: scope, ScopeID: scopeID, Dir: filepath.Join(base, e.Name())}
		w.loadCollection(c)
		w.Collections[c.Name] = c
	}
	return nil
}

func (w *Workspace) loadCollection(c *Collection) {
	c.Envs = map[string]*Environment{}
	c.Requests = map[string]*Request{}
	w.loadSettings(c)
	w.loadEnvironments(c)
	w.loadRequests(c)
}

func (w *Workspace) loadSettings(c *Collection) {
	path := filepath.Join(c.Dir, "collection"+yamlExt)
	if err := decodeFile(path, c); err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.addIssue(path, err)
	}
}

func (w *Workspace) loadEnvironments(c *Collection) {
	dir := filepath.Join(c.Dir, "environments")
	entries, err := os.ReadDir(dir)
	if err != nil {
		w.addUnlessMissing(dir, err)
		return
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != yamlExt {
			continue
		}
		w.loadEnvironmentFile(c, filepath.Join(dir, e.Name()))
	}
}

func (w *Workspace) loadEnvironmentFile(c *Collection, path string) {
	env := &Environment{Name: strings.TrimSuffix(filepath.Base(path), yamlExt)}
	if err := decodeFile(path, env); err != nil {
		w.addIssue(path, err)
		return
	}
	c.Envs[env.Name] = env
}

// addUnlessMissing skips a missing optional path quietly but reports any
// other failure (permissions, not a directory) as an Issue.
func (w *Workspace) addUnlessMissing(path string, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	w.addIssue(path, err)
}

func (w *Workspace) loadRequests(c *Collection) {
	dir := filepath.Join(c.Dir, "requests")
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		w.visitRequestPath(c, dir, path, d, err)
		return nil
	})
}

func (w *Workspace) visitRequestPath(c *Collection, dir, path string, d fs.DirEntry, err error) {
	if err != nil {
		w.addUnlessMissing(path, err)
		return
	}
	if path == dir && !d.IsDir() {
		w.addIssue(path, errors.New("esperado um diretório"))
		return
	}
	if d.IsDir() || filepath.Ext(path) != yamlExt {
		return
	}
	w.loadRequestFile(c, dir, path)
}

func (w *Workspace) loadRequestFile(c *Collection, dir, path string) {
	rel, _ := filepath.Rel(dir, path)
	id := c.Name + "/" + strings.TrimSuffix(filepath.ToSlash(rel), yamlExt)
	req := &Request{ID: id, Collection: c.Name}
	if err := decodeFile(path, req); err != nil {
		w.addIssue(path, err)
		return
	}
	c.Requests[id] = req
}

func (w *Workspace) addIssue(path string, err error) {
	reason := fmt.Sprintf("arquivo ignorado, YAML inválido ou ilegível: %s", err)
	w.Issues = append(w.Issues, Issue{Path: path, Reason: reason})
}

// decodeFile decodes YAML into out, ignoring unknown fields on purpose so
// files from future versions keep loading. An empty file is not an error.
func decodeFile(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	err = yaml.NewDecoder(f).Decode(out)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// Find returns the request with the given "<collection>/<request>" ID.
// Example: c, r, err := ws.Find("audiencias/create-audience").
func (w *Workspace) Find(id string) (*Collection, *Request, error) {
	name, _, _ := strings.Cut(id, "/")
	c, ok := w.Collections[name]
	if ok {
		if r, found := c.Requests[id]; found {
			return c, r, nil
		}
	}
	return nil, nil, fmt.Errorf("request não encontrado: %q (formato: <collection>/<request>)", id)
}
