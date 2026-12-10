package secretstore

import (
	"errors"
	"fmt"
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
		return "", false, keyringError("ler", key, err)
	}
	return v, true, nil
}

// Set writes the secret for key.
//
//	err := NewKeyring().Set(key, "valor")
func (*Keyring) Set(key, value string) error {
	err := keyring.Set(keyringService, keyringUser(key), value)
	if err != nil {
		return keyringError("gravar", key, err)
	}
	return nil
}

// Delete removes the secret for key; a missing entry is not an error.
//
//	err := NewKeyring().Delete(key)
func (*Keyring) Delete(key string) error {
	err := keyring.Delete(keyringService, keyringUser(key))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	if err != nil {
		return keyringError("remover", key, err)
	}
	return nil
}

// keyringError never includes the secret value, only the key and the cause.
func keyringError(action, key string, cause error) error {
	return fmt.Errorf("não foi possível %s %q no chaveiro do sistema (serviço %s): %v", action, keyringUser(key), keyringService, cause)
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
	return keyringError("consultar", probeUser, err)
}
