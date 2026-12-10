package secretstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// File is a Store persisted as a JSON object {key: value}, file mode 0600 in a
// 0700 directory. It is the fallback when no OS keychain is available.
//
//	s := NewFile("/home/u/.config/lazyreq/secrets.json")
//	_ = s.Set(key, "valor")
type File struct {
	mu   sync.Mutex
	path string
}

// NewFile returns a File store at path (created on first Set).
//
//	s := NewFile(filepath.Join(dir, "secrets.json"))
func NewFile(path string) *File { return &File{path: path} }

// Get reads the value for key; a missing file or key gives ok=false.
//
//	v, ok, err := s.Get(key)
func (f *File) Get(key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	values, err := f.load()
	if err != nil {
		return "", false, err
	}
	v, ok := values[key]
	return v, ok, nil
}

// Set stores value under key, rewriting the file atomically.
//
//	err := s.Set(key, "valor")
func (f *File) Set(key, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	values, err := f.load()
	if err != nil {
		return err
	}
	values[key] = value
	return f.save(values)
}

// Delete removes key; a missing key is not an error.
//
//	err := s.Delete(key)
func (f *File) Delete(key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	values, err := f.load()
	if err != nil {
		return err
	}
	if _, ok := values[key]; !ok {
		return nil
	}
	delete(values, key)
	return f.save(values)
}

// load never echoes file content in errors: it may hold secrets.
func (f *File) load() (map[string]string, error) {
	raw, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler o arquivo de segredos %q: %v", f.path, rootCause(err))
	}
	values := map[string]string{}
	if json.Unmarshal(raw, &values) != nil {
		return nil, fmt.Errorf("arquivo de segredos %q inválido: esperado um objeto JSON {chave: valor}", f.path)
	}
	return values, nil
}

// save writes via temp file + rename in the same dir so a crash never leaves a
// half-written secrets file.
func (f *File) save(values map[string]string) error {
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("não foi possível criar o diretório de segredos %q (esperado: diretório gravável): %v", dir, rootCause(err))
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("não foi possível serializar os segredos de %q", f.path)
	}
	return writeAtomic(dir, f.path, raw)
}

func writeAtomic(dir, path string, raw []byte) error {
	tmp, err := os.CreateTemp(dir, ".secrets-*")
	if err != nil {
		return fmt.Errorf("não foi possível criar arquivo temporário em %q (esperado: diretório gravável): %v", dir, rootCause(err))
	}
	defer os.Remove(tmp.Name())
	if err := fillTemp(tmp, raw); err != nil {
		return fmt.Errorf("não foi possível gravar o arquivo de segredos temporário para %q: %v", path, rootCause(err))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("não foi possível substituir o arquivo de segredos %q: %v", path, rootCause(err))
	}
	return nil
}

// fillTemp writes, syncs and closes tmp with mode 0600.
func fillTemp(tmp *os.File, raw []byte) error {
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	return tmp.Close()
}

// rootCause returns the wrapped OS error, or err itself when nothing is wrapped.
func rootCause(err error) error {
	if inner := errors.Unwrap(err); inner != nil {
		return inner
	}
	return err
}
