package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/wblech/lazyreq/internal/platform/secretstore"
)

// fakeEnv is a named fake for os.Getenv.
type fakeEnv map[string]string

func (f fakeEnv) get(key string) string { return f[key] }

func TestDefaultPathsEnv(t *testing.T) {
	cwd := t.TempDir()
	got, err := DefaultPaths(cwd, fakeEnv{"LAZYREQ_HOME": "/x/home", "LAZYREQ_STATE": "/x/state"}.get)
	if err != nil {
		t.Fatal(err)
	}
	if got.GlobalRoot != "/x/home" || got.StateDir != "/x/state" {
		t.Fatalf("env não respeitado: %+v", got)
	}
	def, err := DefaultPaths(cwd, fakeEnv{"HOME": "/h"}.get)
	if err != nil {
		t.Fatal(err)
	}
	if def.GlobalRoot != "/h/.config/lazyreq" || def.StateDir != "/h/.local/state/lazyreq" {
		t.Fatalf("defaults errados: %+v", def)
	}
}

func TestDefaultPathsLocalRootAbsolute(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".lazyreq"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	got, err := DefaultPaths(".", fakeEnv{"HOME": "/h"}.get)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(root, ".lazyreq"))
	gotReal, _ := filepath.EvalSymlinks(got.LocalRoot)
	if !filepath.IsAbs(got.LocalRoot) || gotReal != want {
		t.Fatalf("LocalRoot = %q, esperado absoluto %q", got.LocalRoot, want)
	}
}

func TestOpenSecretStoreFallback(t *testing.T) {
	keyring.MockInitWithError(os.ErrPermission)
	dir := t.TempDir()
	var warn bytes.Buffer
	store := OpenSecretStore(dir, &warn)
	if _, ok := store.(*secretstore.File); !ok {
		t.Fatalf("esperava *secretstore.File, veio %T", store)
	}
	if !strings.Contains(warn.String(), "keychain indisponível") || !strings.Contains(warn.String(), filepath.Join(dir, "secrets.json")) {
		t.Fatalf("aviso inesperado: %q", warn.String())
	}
}

func TestOpenSecretStoreKeyring(t *testing.T) {
	keyring.MockInit()
	var warn bytes.Buffer
	if _, ok := OpenSecretStore(t.TempDir(), &warn).(*secretstore.Keyring); !ok || warn.Len() != 0 {
		t.Fatalf("esperava keyring sem aviso, warn=%q", warn.String())
	}
}

func TestDefaultPathsHomeFallback(t *testing.T) {
	t.Setenv("HOME", "/from/os")
	got, err := DefaultPaths(t.TempDir(), fakeEnv{}.get)
	if err != nil || got.GlobalRoot != "/from/os/.config/lazyreq" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestDefaultPathsNoHome(t *testing.T) {
	t.Setenv("HOME", "")
	if _, err := DefaultPaths(t.TempDir(), fakeEnv{}.get); err == nil || !strings.Contains(err.Error(), "LAZYREQ_HOME") {
		t.Fatalf("esperava erro citando LAZYREQ_HOME, veio %v", err)
	}
}

func TestConfirmFrom(t *testing.T) {
	cases := map[string]bool{"y\n": true, "Y\n": true, "s\n": true, "yes\n": true, "SIM\n": true,
		"\n": false, "n\n": false, "no\n": false, "talvez\n": false, "": false}
	for input, want := range cases {
		var out bytes.Buffer
		if got := confirmFrom(bufio.NewReader(strings.NewReader(input)), &out, "ok? "); got != want {
			t.Errorf("entrada %q: got %v, esperado %v", input, got, want)
		}
		if out.String() != "ok? " {
			t.Errorf("prompt = %q", out.String())
		}
	}
}
