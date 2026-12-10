package secretstore

import (
	"errors"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "lazyreq"
	probeUser      = "__probe__"
)

// Keyring is the OS-keychain Store (service "lazyreq").
//
//	s := NewKeyring()
//	_ = s.Set(Key("global", "aud", "", "tok"), "valor")
type Keyring struct{}

// NewKeyring returns a Store backed by the OS keychain.
//
//	s := NewKeyring()
func NewKeyring() *Keyring { return &Keyring{} }

func keyringUser(key string) string { return strings.TrimPrefix(key, keyPrefix) }

// Get reads the secret for key; a missing entry gives ok=false.
//
//	v, ok, err := NewKeyring().Get(key)
func (*Keyring) Get(key string) (string, bool, error) {
	v, err := keyring.Get(keyringService, keyringUser(key))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// Set writes the secret for key.
//
//	err := NewKeyring().Set(key, "valor")
func (*Keyring) Set(key, value string) error {
	return keyring.Set(keyringService, keyringUser(key), value)
}

// Delete removes the secret for key; a missing entry is not an error.
//
//	err := NewKeyring().Delete(key)
func (*Keyring) Delete(key string) error {
	err := keyring.Delete(keyringService, keyringUser(key))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// ProbeKeyring reports whether the OS keychain is usable. Not-found counts as
// usable; the caller (cmd) decides whether to fall back to File.
//
//	if err := ProbeKeyring(); err != nil { /* use File */ }
func ProbeKeyring() error {
	_, err := keyring.Get(keyringService, probeUser)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
