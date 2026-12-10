// Package secretstore keeps secret values (tokens, passwords) outside the
// YAML collections: in the OS keychain, a 0600 file, or memory for tests.
package secretstore

import "strings"

// Store is the secret storage contract shared by every backend.
// Delete of a missing key is not an error.
//
//	var s Store = NewMemory()
//	_ = s.Set(Key("global", "aud", "", "tok"), "valor")
type Store interface {
	Get(key string) (value string, ok bool, err error)
	Set(key, value string) error
	Delete(key string) error
}

const keyPrefix = "lazyreq/"

// Key builds the canonical secret key; an empty env becomes "_".
//
//	Key("global", "aud", "staging", "tok") // "lazyreq/global/aud/staging/tok"
func Key(scopeID, collection, env, name string) string {
	if env == "" {
		env = "_"
	}
	return keyPrefix + strings.Join([]string{scopeID, collection, env, name}, "/")
}
