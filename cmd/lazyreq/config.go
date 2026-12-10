package main

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// DefaultPaths resolves the global, local and state roots as absolute, cleaned
// paths (ScopeIDFor hashes the local path, so relative and absolute spellings
// must never differ). LAZYREQ_HOME and LAZYREQ_STATE win over the defaults
// ~/.config/lazyreq and ~/.local/state/lazyreq.
// Example: p := DefaultPaths(cwd, os.Getenv).
func DefaultPaths(cwd string, getenv func(string) string) collection.Paths {
	home := getenv("HOME")
	paths := collection.Paths{
		GlobalRoot: absClean(envOr(getenv, "LAZYREQ_HOME", filepath.Join(home, ".config", "lazyreq"))),
		StateDir:   absClean(envOr(getenv, "LAZYREQ_STATE", filepath.Join(home, ".local", "state", "lazyreq"))),
	}
	if local, ok := collection.FindLocalRoot(absClean(cwd)); ok {
		paths.LocalRoot = local
	}
	return paths
}

func envOr(getenv func(string) string, key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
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
