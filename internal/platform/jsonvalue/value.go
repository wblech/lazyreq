// Package jsonvalue is a typed JSON tree that keeps object key order and
// number text, so free-form JSON (bodies, schemas) never needs `any`.
package jsonvalue

import "encoding/json"

// Kind tells which field of Value is meaningful.
type Kind int

// The JSON value kinds. KindNull is the zero value on purpose.
const (
	KindNull Kind = iota
	KindBool
	KindNumber
	KindString
	KindArray
	KindObject
)

// Member is one key/value pair of an object.
type Member struct {
	Key   string
	Value Value
}

// Value is a JSON value. Members keeps the source key order.
type Value struct {
	Kind    Kind
	Bool    bool
	Number  json.Number
	Str     string
	Items   []Value
	Members []Member
}

// Null returns the JSON null value.
func Null() Value { return Value{Kind: KindNull} }

// String returns a JSON string value, e.g. jsonvalue.String("x").
func String(s string) Value { return Value{Kind: KindString, Str: s} }

// Object returns an object with the members in the given order,
// e.g. jsonvalue.Object(jsonvalue.Member{Key: "a", Value: jsonvalue.Null()}).
func Object(m ...Member) Value { return Value{Kind: KindObject, Members: m} }

// Array returns an array of the given values, e.g. jsonvalue.Array(jsonvalue.Null()).
func Array(v ...Value) Value { return Value{Kind: KindArray, Items: v} }

// Get returns the member named key; ok is false for missing keys and for
// non-objects. Example: name, ok := obj.Get("name").
func (v Value) Get(key string) (Value, bool) {
	if v.Kind != KindObject {
		return Null(), false
	}
	for _, m := range v.Members {
		if m.Key == key {
			return m.Value, true
		}
	}
	return Null(), false
}

// Strings returns every object key and string leaf, depth first. It is used
// to extract {{refs}} from a whole document. Example: refs := body.Strings().
func (v Value) Strings() []string {
	var out []string
	v.collectStrings(&out)
	return out
}

func (v Value) collectStrings(out *[]string) {
	switch v.Kind {
	case KindString:
		*out = append(*out, v.Str)
	case KindArray:
		for _, it := range v.Items {
			it.collectStrings(out)
		}
	case KindObject:
		for _, m := range v.Members {
			*out = append(*out, m.Key)
			m.Value.collectStrings(out)
		}
	}
}

// MapStrings applies f to every object key and string leaf and returns the
// new tree; the first error from f aborts. Example:
// out, err := v.MapStrings(render).
func (v Value) MapStrings(f func(string) (string, error)) (Value, error) {
	switch v.Kind {
	case KindString:
		s, err := f(v.Str)
		return String(s), err
	case KindArray:
		return mapItems(v, f)
	case KindObject:
		return mapMembers(v, f)
	}
	return v, nil
}

func mapItems(v Value, f func(string) (string, error)) (Value, error) {
	items := make([]Value, len(v.Items))
	for i, it := range v.Items {
		mapped, err := it.MapStrings(f)
		if err != nil {
			return Null(), err
		}
		items[i] = mapped
	}
	return Array(items...), nil
}

func mapMembers(v Value, f func(string) (string, error)) (Value, error) {
	members := make([]Member, len(v.Members))
	for i, m := range v.Members {
		key, err := f(m.Key)
		if err != nil {
			return Null(), err
		}
		val, err := m.Value.MapStrings(f)
		if err != nil {
			return Null(), err
		}
		members[i] = Member{Key: key, Value: val}
	}
	return Object(members...), nil
}
