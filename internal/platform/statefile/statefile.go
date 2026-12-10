// Package statefile persists the small user state of lazyreq (active
// environments) as state.json inside a state directory. It never logs.
package statefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const fileName = "state.json"

// State holds the globally active environment and the active environment of
// each collection (collection name -> environment name).
type State struct {
	DefaultEnv  string            `json:"default_env,omitempty"`
	Collections map[string]string `json:"collections,omitempty"`
}

// Load reads state.json from dir. A missing file yields the zero State.
//
//	st, err := statefile.Load("/home/u/.local/state/lazyreq")
func Load(dir string) (State, error) {
	path := filepath.Join(dir, fileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("não consegui ler o estado %q: %s", path, err)
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, fmt.Errorf("estado %q inválido (esperado JSON com default_env e collections): %s", path, err)
	}
	return s, nil
}

// Save writes s to dir/state.json, creating dir (0700); the file is 0600.
//
//	err := statefile.Save(dir, statefile.State{DefaultEnv: "dev"})
func Save(dir string, s State) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("não consegui criar o diretório de estado %q: %s", dir, err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("não consegui serializar o estado: %s", err)
	}
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("não consegui gravar o estado %q: %s", path, err)
	}
	return os.Chmod(path, 0o600)
}
