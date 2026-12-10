package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// DefaultPaths resolves the global, local and state roots as absolute, cleaned
// paths (ScopeIDFor hashes the local path, so relative and absolute spellings
// must never differ). LAZYREQ_HOME and LAZYREQ_STATE win over the defaults
// ~/.config/lazyreq and ~/.local/state/lazyreq; HOME falls back to
// os.UserHomeDir, and an error is returned when no home can be found and the
// overrides are not both set.
// Example: p, err := DefaultPaths(cwd, os.Getenv).
func DefaultPaths(cwd string, getenv func(string) string) (collection.Paths, error) {
	global, state := getenv("LAZYREQ_HOME"), getenv("LAZYREQ_STATE")
	if global == "" || state == "" {
		home, err := homeDir(getenv)
		if err != nil {
			return collection.Paths{}, err
		}
		global = envOr(global, filepath.Join(home, ".config", "lazyreq"))
		state = envOr(state, filepath.Join(home, ".local", "state", "lazyreq"))
	}
	paths := collection.Paths{GlobalRoot: absClean(global), StateDir: absClean(state)}
	if local, ok := collection.FindLocalRoot(absClean(cwd)); ok {
		paths.LocalRoot = local
	}
	return paths, nil
}

func homeDir(getenv func(string) string) (string, error) {
	if home := getenv("HOME"); home != "" {
		return home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("sem HOME e sem diretório do usuário (%w); defina LAZYREQ_HOME e LAZYREQ_STATE com caminhos absolutos", err)
	}
	return home, nil
}

func envOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// absClean makes path absolute and cleaned; if the working directory is
// unreadable it settles for the cleaned input.
func absClean(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return abs
}

// OpenSecretStore picks the OS keychain when it works and otherwise a 0600
// file under stateDir, telling the user on warn.
// Example: store := OpenSecretStore(paths.StateDir, os.Stderr).
func OpenSecretStore(stateDir string, warn io.Writer) secretstore.Store {
	err := secretstore.ProbeKeyring()
	if err == nil {
		return secretstore.NewKeyring()
	}
	path := filepath.Join(stateDir, "secrets.json")
	fmt.Fprintf(warn, "aviso: keychain indisponível (%s); segredos em %s (permissão 0600)\n", err, path)
	return secretstore.NewFile(path)
}
