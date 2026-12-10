// Package mask hides secret values in text before it reaches the AI or logs.
package mask

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// placeholder replaces every secret occurrence.
const placeholder = "•••"

// Masker replaces known secret values (and their JSON-escaped forms) in text.
type Masker struct {
	replacer *strings.Replacer
}

// New builds a Masker for the given values. Empty values are ignored and the
// longest forms are replaced first, so "Bearer tok" wins over "tok".
//
//	m := mask.New("tok-123")
//	m.Apply("x tok-123") // "x •••"
func New(values ...string) *Masker {
	forms := collectForms(values)
	sort.SliceStable(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	pairs := make([]string, 0, len(forms)*2)
	for _, f := range forms {
		pairs = append(pairs, f, placeholder)
	}
	return &Masker{replacer: strings.NewReplacer(pairs...)}
}

// Apply returns s with every secret form replaced by "•••".
//
//	mask.New("abc").Apply("k=abc") // "k=•••"
func (m *Masker) Apply(s string) string {
	return m.replacer.Replace(s)
}

// collectForms returns the unique raw and JSON-escaped forms of all values.
func collectForms(values []string) []string {
	seen := map[string]bool{}
	var forms []string
	for _, v := range values {
		if v == "" {
			continue
		}
		plain := jsonForm(v, false)
		// Go never escapes "/", but other encoders (PHP, Ruby) emit "\/".
		slashed := strings.ReplaceAll(plain, "/", `\/`)
		for _, f := range []string{v, plain, jsonForm(v, true), slashed} {
			if f == "" || seen[f] {
				continue
			}
			seen[f] = true
			forms = append(forms, f)
		}
	}
	return forms
}

// jsonForm is the JSON string encoding of v without the surrounding quotes.
func jsonForm(v string, escapeHTML bool) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(v); err != nil {
		return ""
	}
	out := strings.TrimSuffix(buf.String(), "\n")
	return out[1 : len(out)-1]
}
