package collection

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

const localDirName = ".lazyreq"

// FindLocalRoot walks up from cwd looking for a .lazyreq directory.
// Example: root, ok := collection.FindLocalRoot("/work/app/cmd").
func FindLocalRoot(cwd string) (string, bool) {
	dir := cwd
	for {
		candidate := filepath.Join(dir, localDirName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// ScopeIDFor returns "global", or "local-" plus 12 hex chars of the sha256 of
// the directory that holds .lazyreq, so secrets of different projects differ.
// Example: id := collection.ScopeIDFor(collection.ScopeLocal, "/work/app/.lazyreq").
func ScopeIDFor(scope Scope, localRoot string) string {
	if scope == ScopeGlobal {
		return string(ScopeGlobal)
	}
	sum := sha256.Sum256([]byte(filepath.Dir(localRoot)))
	return "local-" + hex.EncodeToString(sum[:])[:12]
}
