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
	forms []string
}

// span is a half-open byte interval [start, end) of a secret occurrence.
type span struct{ start, end int }

// New builds a Masker for the given values. Empty values are ignored.
// Overlapping or adjacent occurrences collapse into a single placeholder, so
// no fragment of a secret survives.
//
//	m := mask.New("tok-123")
//	m.Apply("x tok-123") // "x •••"
func New(values ...string) *Masker {
	return &Masker{forms: collectForms(values)}
}

// Apply returns s with every secret form replaced by "•••". A nil Masker
// returns s unchanged.
//
//	mask.New("abc").Apply("k=abc") // "k=•••"
func (m *Masker) Apply(s string) string {
	if m == nil || len(m.forms) == 0 {
		return s
	}
	spans := mergeSpans(m.findSpans(s))
	if len(spans) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp.start])
		b.WriteString(placeholder)
		last = sp.end
	}
	b.WriteString(s[last:])
	return b.String()
}

// findSpans lists every occurrence (overlapping ones included) of every form.
func (m *Masker) findSpans(s string) []span {
	var spans []span
	for _, f := range m.forms {
		spans = append(spans, occurrences(s, f)...)
	}
	return spans
}

// occurrences lists every (possibly overlapping) position of form in s.
func occurrences(s, form string) []span {
	var spans []span
	for from := 0; from < len(s); {
		idx := strings.Index(s[from:], form)
		if idx < 0 {
			break
		}
		spans = append(spans, span{from + idx, from + idx + len(form)})
		from += idx + 1
	}
	return spans
}

// mergeSpans sorts spans and joins those that overlap or touch.
func mergeSpans(spans []span) []span {
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var merged []span
	for _, sp := range spans {
		n := len(merged)
		if n > 0 && sp.start <= merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, sp.end)
			continue
		}
		merged = append(merged, sp)
	}
	return merged
}

// collectForms returns the unique raw and JSON-escaped forms of all values.
func collectForms(values []string) []string {
	seen := map[string]bool{}
	var forms []string
	for _, v := range values {
		forms = appendUnique(forms, seen, valueForms(v))
	}
	return forms
}

// appendUnique adds the non-empty candidates not yet in seen.
func appendUnique(forms []string, seen map[string]bool, candidates []string) []string {
	for _, f := range candidates {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		forms = append(forms, f)
	}
	return forms
}

// valueForms lists the raw, JSON-escaped and double-JSON-escaped spellings
// of one value.
func valueForms(v string) []string {
	if v == "" {
		return nil
	}
	plain := jsonForm(v, false)
	// Go never escapes "/", but other encoders (PHP, Ruby) emit "\/".
	slashed := strings.ReplaceAll(plain, "/", `\/`)
	// A JSON string echoed inside another JSON string is escaped twice.
	twice := jsonForm(plain, false)
	twiceHTML := jsonForm(jsonForm(v, true), true)
	return []string{v, plain, jsonForm(v, true), slashed, twice, twiceHTML}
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
