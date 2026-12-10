package jsonvalue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
)

// Parse decodes b into a Value, keeping key order and number text.
// Example: v, err := jsonvalue.Parse([]byte(`{"a":1.50}`)).
func Parse(b []byte) (Value, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	v, err := readValue(dec)
	if err != nil {
		return Null(), invalid(dec, err.Error())
	}
	if _, err := dec.Token(); err != io.EOF {
		return Null(), invalid(dec, "conteúdo extra depois do valor, esperado fim do texto")
	}
	return v, nil
}

func invalid(dec *json.Decoder, reason string) error {
	return fmt.Errorf("JSON inválido em %d: %s", dec.InputOffset(), reason)
}

func readValue(dec *json.Decoder) (Value, error) {
	tok, err := dec.Token()
	if err != nil {
		return Null(), err
	}
	return fromToken(dec, tok)
}

// fromToken takes json.Token (an interface in encoding/json's API) only here.
func fromToken(dec *json.Decoder, tok json.Token) (Value, error) {
	switch t := tok.(type) {
	case json.Delim:
		return readContainer(dec, t)
	case bool:
		return Value{Kind: KindBool, Bool: t}, nil
	case json.Number:
		return Value{Kind: KindNumber, Number: t}, nil
	case string:
		return String(t), nil
	}
	return Null(), nil
}

func readContainer(dec *json.Decoder, open json.Delim) (Value, error) {
	if open == '[' {
		return readArray(dec)
	}
	return readObject(dec)
}

func readArray(dec *json.Decoder) (Value, error) {
	items := []Value{}
	for dec.More() {
		it, err := readValue(dec)
		if err != nil {
			return Null(), err
		}
		items = append(items, it)
	}
	_, err := dec.Token()
	return Array(items...), err
}

func readObject(dec *json.Decoder) (Value, error) {
	members := []Member{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return Null(), err
		}
		val, err := readValue(dec)
		if err != nil {
			return Null(), err
		}
		members = append(members, Member{Key: keyTok.(string), Value: val})
	}
	_, err := dec.Token()
	return Object(members...), err
}

// UnmarshalJSON lets Value be a field of any struct handled by encoding/json.
func (v *Value) UnmarshalJSON(b []byte) error {
	parsed, err := Parse(b)
	if err != nil {
		return err
	}
	*v = parsed
	return nil
}

// MarshalJSON writes the compact JSON text, keeping key order and number text.
// Example: b, err := json.Marshal(v).
func (v Value) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	if err := v.write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (v Value) write(buf *bytes.Buffer) error {
	switch v.Kind {
	case KindBool:
		fmt.Fprintf(buf, "%t", v.Bool)
	case KindNumber:
		return writeNumber(buf, v.Number)
	case KindString:
		return writeString(buf, v.Str)
	case KindArray:
		return v.writeArray(buf)
	case KindObject:
		return v.writeObject(buf)
	default:
		buf.WriteString("null")
	}
	return nil
}

// numberGrammar is the RFC 8259 number production; ParseFloat is not used
// because it rejects 1e400 (valid JSON) and accepts NaN, Inf and +1 (invalid).
var numberGrammar = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

func writeNumber(buf *bytes.Buffer, n json.Number) error {
	if !numberGrammar.MatchString(string(n)) {
		return fmt.Errorf("número JSON inválido %q: esperado literal numérico como 1 ou 1.50", string(n))
	}
	buf.WriteString(string(n))
	return nil
}

// writeString avoids json.Marshal's HTML escaping so <, > and & stay readable.
func writeString(buf *bytes.Buffer, s string) error {
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return err
	}
	buf.Truncate(buf.Len() - 1) // Encode appends a newline
	return nil
}

func (v Value) writeArray(buf *bytes.Buffer) error {
	buf.WriteByte('[')
	for i, it := range v.Items {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := it.write(buf); err != nil {
			return err
		}
	}
	buf.WriteByte(']')
	return nil
}

func (v Value) writeObject(buf *bytes.Buffer) error {
	buf.WriteByte('{')
	for i, m := range v.Members {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := writeString(buf, m.Key); err != nil {
			return err
		}
		buf.WriteByte(':')
		if err := m.Value.write(buf); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}
