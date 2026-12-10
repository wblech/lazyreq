// Package template substitutes {{name}} variables and {{$dynamic}} values
// in strings and JSON trees.
package template

import (
	"regexp"
	"strings"

	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

var placeholder = regexp.MustCompile(`\{\{\s*(\$?[A-Za-z0-9_.-]+)\s*\}\}`)

// Lookup resolves a variable name to its value; ok is false when undefined.
type Lookup func(name string) (string, bool)

// Escaper transforms a substituted value only (never the literal template
// text); nil means identity.
type Escaper func(string) string

// Render replaces {{name}} (inner spaces tolerated) and {{$dynamic}} in tpl.
// Substituted values are not reprocessed. missing lists undefined names,
// unique, in order of appearance; their placeholders are kept as is.
// Example: out, missing, err := Render("/c/{{id}}", lookup, url.PathEscape).
func Render(tpl string, lookup Lookup, escape Escaper) (out string, missing []string, err error) {
	var b strings.Builder
	last := 0
	for _, m := range placeholder.FindAllStringSubmatchIndex(tpl, -1) {
		b.WriteString(tpl[last:m[0]])
		last = m[1]
		piece, miss, perr := renderOne(tpl[m[0]:m[1]], tpl[m[2]:m[3]], lookup, escape)
		if perr != nil {
			return "", nil, perr
		}
		missing = append(missing, miss...)
		b.WriteString(piece)
	}
	b.WriteString(tpl[last:])
	return b.String(), uniqueOf(missing), nil
}

// renderOne returns the text for one placeholder: the (escaped) value, or
// the placeholder itself plus its name in missing when undefined.
func renderOne(raw, name string, lookup Lookup, escape Escaper) (string, []string, error) {
	val, found, err := resolve(name, lookup)
	if err != nil {
		return "", nil, err
	}
	if !found {
		return raw, []string{name}, nil
	}
	if escape != nil {
		val = escape(val)
	}
	return val, nil, nil
}

func uniqueOf(names []string) []string {
	var out []string
	for _, n := range names {
		out = appendUnique(out, n)
	}
	return out
}

func resolve(name string, lookup Lookup) (val string, found bool, err error) {
	if strings.HasPrefix(name, "$") {
		val, err = dynamicValue(name[1:])
		return val, err == nil, err
	}
	val, found = lookup(name)
	return val, found, nil
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// Refs returns the unique non-dynamic variable names used in tpl, in order.
// Example: Refs("{{a}} {{$uuid}}") == []string{"a"}.
func Refs(tpl string) []string {
	var refs []string
	for _, m := range placeholder.FindAllStringSubmatch(tpl, -1) {
		if !strings.HasPrefix(m[1], "$") {
			refs = appendUnique(refs, m[1])
		}
	}
	return refs
}

// RenderValue renders every object key and string leaf of v without
// escaping; missing is the unique union across all strings.
// Example: out, missing, err := RenderValue(body, lookup).
func RenderValue(v jsonvalue.Value, lookup Lookup) (jsonvalue.Value, []string, error) {
	var missing []string
	out, err := v.MapStrings(func(s string) (string, error) {
		r, miss, rerr := Render(s, lookup, nil)
		for _, name := range miss {
			missing = appendUnique(missing, name)
		}
		return r, rerr
	})
	return out, missing, err
}

// RefsValue returns the unique non-dynamic names referenced anywhere in v.
// Example: names := RefsValue(body).
func RefsValue(v jsonvalue.Value) []string {
	var refs []string
	for _, s := range v.Strings() {
		for _, name := range Refs(s) {
			refs = appendUnique(refs, name)
		}
	}
	return refs
}
