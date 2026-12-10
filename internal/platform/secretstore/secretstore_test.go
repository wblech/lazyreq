package secretstore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestKey(t *testing.T) {
	if got := Key("global", "aud", "staging", "tok"); got != "lazyreq/global/aud/staging/tok" {
		t.Fatalf("Key = %q", got)
	}
	if got := Key("global", "aud", "", "tok"); got != "lazyreq/global/aud/_/tok" {
		t.Fatalf("Key sem env = %q", got)
	}
}

// exerciseStore runs the shared Store contract against any implementation.
func exerciseStore(t *testing.T, s Store) {
	t.Helper()
	if _, ok, err := s.Get("lazyreq/a/b/c/d"); ok || err != nil {
		t.Fatalf("Get ausente: ok=%v err=%v", ok, err)
	}
	if err := s.Set("lazyreq/a/b/c/d", "v1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if v, ok, err := s.Get("lazyreq/a/b/c/d"); v != "v1" || !ok || err != nil {
		t.Fatalf("Get: %q %v %v", v, ok, err)
	}
	if err := s.Delete("lazyreq/a/b/c/d"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, _ := s.Get("lazyreq/a/b/c/d"); ok {
		t.Fatal("Get após Delete deveria ser !ok")
	}
	if err := s.Delete("lazyreq/nao/existe/_/x"); err != nil {
		t.Fatalf("Delete inexistente: %v", err)
	}
}

func TestMemory(t *testing.T) { exerciseStore(t, NewMemory()) }

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "secrets.json")
	s := NewFile(path)
	exerciseStore(t, s)
	if err := s.Set("lazyreq/k", "persistido"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("perm arquivo = %v", info.Mode().Perm())
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("perm dir = %v", dir.Mode().Perm())
	}
	if v, ok, _ := NewFile(path).Get("lazyreq/k"); !ok || v != "persistido" {
		t.Fatalf("novo store leu %q %v", v, ok)
	}
}

func TestFileCorruptErrorHidesContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	if err := os.WriteFile(path, []byte("SEGREDO{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := NewFile(path).Get("lazyreq/k")
	if err == nil {
		t.Fatal("esperava erro de JSON inválido")
	}
	if strings.Contains(err.Error(), "SEGREDO") {
		t.Fatalf("erro vaza conteúdo: %v", err)
	}
}

func TestKeyringWithMock(t *testing.T) {
	keyring.MockInit()
	exerciseStore(t, NewKeyring())
	if err := keyring.Set("lazyreq", "a/b/c/d", "x"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := NewKeyring().Get("lazyreq/a/b/c/d"); !ok || v != "x" {
		t.Fatalf("user deveria ser a chave sem o prefixo lazyreq/: %q %v", v, ok)
	}
}

func TestProbeKeyringOK(t *testing.T) {
	keyring.MockInit()
	if err := ProbeKeyring(); err != nil {
		t.Fatalf("ProbeKeyring: %v", err)
	}
}

func TestProbeKeyringError(t *testing.T) {
	keyring.MockInitWithError(errors.New("no dbus"))
	if err := ProbeKeyring(); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestKeyringErrorsArePortugueseWithKey(t *testing.T) {
	keyring.MockInitWithError(errors.New("no dbus"))
	s := NewKeyring()
	key := Key("global", "aud", "", "tok")
	errs := map[string]error{
		"Set":    s.Set(key, "SEGREDO"),
		"Delete": s.Delete(key),
		"Probe":  ProbeKeyring(),
	}
	_, _, errs["Get"] = s.Get(key)
	for name, err := range errs {
		if err == nil {
			t.Fatalf("%s: esperava erro", name)
		}
		msg := err.Error()
		if !strings.Contains(msg, "não foi possível") || !strings.Contains(msg, "no dbus") || strings.Contains(msg, "SEGREDO") {
			t.Fatalf("%s: mensagem inesperada: %v", name, msg)
		}
	}
	if !strings.Contains(errs["Set"].Error(), "global/aud/_/tok") {
		t.Fatalf("Set sem a chave: %v", errs["Set"])
	}
}
