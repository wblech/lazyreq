package statefile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "state")
	zero, err := Load(dir)
	if err != nil || !reflect.DeepEqual(zero, State{}) {
		t.Fatalf("Load sem arquivo = %+v, %v; quero zero, nil", zero, err)
	}
	want := State{DefaultEnv: "dev", Collections: map[string]string{"api": "staging"}}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load = %+v, %v; quero %+v", got, err, want)
	}
	assertPerm(t, dir, 0o700)
	assertPerm(t, filepath.Join(dir, "state.json"), 0o600)
}

func TestLoadInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("quero erro para JSON inválido")
	}
}

func assertPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("perm de %s = %o, quero %o", path, got, want)
	}
}
