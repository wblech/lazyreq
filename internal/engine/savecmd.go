package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/wblech/lazyreq/internal/engine/save"
	"github.com/wblech/lazyreq/internal/platform/collection"
)

// Save persists a past execution of this session as a request of its
// collection (origin ai). It never overwrites a human-written request.
// Example: msg, err := eng.Save("r_7f3a", engine.SaveInput{Collection: "aud", Name: "Listar", Description: "Lista."}).
func (e *Engine) Save(runID string, in SaveInput) (string, error) {
	src, ok := e.d.Runs.Get(runID)
	if !ok {
		return "", fmt.Errorf("run_id %q não encontrado nesta sessão (as últimas %d execuções ficam em memória)", runID, maxRuns)
	}
	col, req, id, err := e.buildSaved(src, in)
	if err != nil {
		return "", err
	}
	path, err := collection.WriteRequest(col, id, req)
	if err != nil {
		return "", fmt.Errorf("gravando %s/%s: %w", col.Name, id, err)
	}
	return fmt.Sprintf("salvo em %s como %s/%s (origin: ai)", path, col.Name, id), nil
}

// buildSaved loads the target collection and builds the request to persist,
// refusing to overwrite a human-written file.
func (e *Engine) buildSaved(src save.Source, in SaveInput) (*collection.Collection, *collection.Request, string, error) {
	ws, _, err := e.load()
	if err != nil {
		return nil, nil, "", err
	}
	col, err := collectionByName(ws, src.Collection)
	if err != nil {
		return nil, nil, "", err
	}
	req, id, err := save.Build(src, in, declaredIn(col, false), declaredIn(col, true))
	if err != nil {
		return nil, nil, "", err
	}
	return col, req, id, refuseHumanFile(col, id)
}

// refuseHumanFile checks the id shape and the target FILE on disk: only a
// missing file or a readable origin-ai file may be written. A file that does
// not decode counts as human-owned, so broken YAML is never overwritten.
func refuseHumanFile(col *collection.Collection, id string) error {
	if err := checkSaveID(id); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(col.Dir, "requests", filepath.FromSlash(id)+".yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var existing collection.Request
	if err != nil || yaml.Unmarshal(data, &existing) != nil || existing.Origin != "ai" {
		return fmt.Errorf("já existe \"%s/%s\" escrito por humano (ou ilegível); escolha outro id", col.Name, id)
	}
	return nil
}

// checkSaveID rejects ids that are not already in clean relative form, so
// "./x" or "a/../x" cannot dodge the human-file check.
func checkSaveID(id string) error {
	clean := path.Clean(id)
	for _, seg := range strings.Split(id, "/") {
		if seg == "." || seg == ".." || seg == "" || clean != id {
			return fmt.Errorf("id inválido %q: esperado <pasta>/<nome> sem \".\", \"..\" nem barras duplicadas (ex.: listar-tags)", id)
		}
	}
	return nil
}

// declaredIn reports variables declared in the collection or any of its
// environments; with secretOnly, only secret declarations count.
func declaredIn(col *collection.Collection, secretOnly bool) save.Known {
	return func(name string) bool { return declaredAnywhere(col, name, secretOnly) }
}

func declaredAnywhere(col *collection.Collection, name string, secretOnly bool) bool {
	if matchesDecl(col.Vars, name, secretOnly) {
		return true
	}
	for _, env := range col.Envs {
		if matchesDecl(env.Vars, name, secretOnly) {
			return true
		}
	}
	return false
}

func matchesDecl(vars collection.Vars, name string, secretOnly bool) bool {
	d, ok := vars[name]
	return ok && (!secretOnly || d.Secret)
}
