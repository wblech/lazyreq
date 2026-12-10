package collection

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// WriteRequest saves r as <c.Dir>/requests/<id>.yaml, creating parent
// directories, and returns the file path. id is relative to requests/ (without
// the collection prefix), e.g. "admin/purge".
// Example: path, err := collection.WriteRequest(c, "admin/purge", req).
func WriteRequest(c *Collection, id string, r *Request) (string, error) {
	if !filepath.IsLocal(id) || degenerateName(id) {
		return "", fmt.Errorf("id de request inválido: %q (esperado: caminho relativo dentro de requests/, ex.: admin/purge)", id)
	}
	path := filepath.Join(c.Dir, "requests", filepath.FromSlash(id)+yamlExt)
	data, err := encodeYAML(r)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func encodeYAML(r *Request) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// degenerateName catches ids like "a/" or "." that have no file name.
func degenerateName(id string) bool {
	return strings.HasSuffix(id, "/") || filepath.Base(id) == "."
}
