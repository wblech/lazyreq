package jsonvalue

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) Value {
	t.Helper()
	v, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func mustMarshal(t *testing.T, v Value) string {
	t.Helper()
	b, err := v.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(b)
}

func TestParseRoundTrip(t *testing.T) {
	in := `{"b":1,"a":[true,null,"x"],"n":1.50}`
	if got := mustMarshal(t, mustParse(t, in)); got != in {
		t.Errorf("round trip = %s, want %s", got, in)
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{`{"a":`, `{"a":1} x`, ``, `[1,]`} {
		_, err := Parse([]byte(in))
		if err == nil || !strings.Contains(err.Error(), "JSON inválido") {
			t.Errorf("Parse(%q) err = %v, want JSON inválido", in, err)
		}
	}
}

func TestMergePatch(t *testing.T) {
	target := mustParse(t, `{"a":1,"b":{"c":2,"d":3}}`)
	patch := mustParse(t, `{"b":{"c":9,"d":null},"e":"x"}`)
	want := `{"a":1,"b":{"c":9},"e":"x"}`
	if got := mustMarshal(t, MergePatch(target, patch)); got != want {
		t.Errorf("MergePatch = %s, want %s", got, want)
	}
}

func TestMergePatchNonObject(t *testing.T) {
	got := MergePatch(mustParse(t, `{"a":1}`), String("x"))
	if s := mustMarshal(t, got); s != `"x"` {
		t.Errorf("MergePatch = %s, want \"x\"", s)
	}
}

func TestMapStrings(t *testing.T) {
	in := mustParse(t, `{"k{{a}}":["v{{a}}",1]}`)
	got, err := in.MapStrings(func(s string) (string, error) {
		return strings.ReplaceAll(s, "{{a}}", "Z"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if s := mustMarshal(t, got); s != `{"kZ":["vZ",1]}` {
		t.Errorf("MapStrings = %s", s)
	}
}

func TestMapStringsError(t *testing.T) {
	in := mustParse(t, `["a"]`)
	_, err := in.MapStrings(func(s string) (string, error) { return "", errFake{s} })
	if err == nil {
		t.Fatal("want error from f")
	}
}

type errFake struct{ s string }

func (e errFake) Error() string { return "fake " + e.s }

func TestStrings(t *testing.T) {
	got := mustParse(t, `{"k":["v",2],"j":{"m":"n"}}`).Strings()
	sort.Strings(got)
	if strings.Join(got, ",") != "j,k,m,n,v" {
		t.Errorf("Strings = %v", got)
	}
}

func TestGetAndConstructors(t *testing.T) {
	obj := Object(Member{"a", String("x")}, Member{"b", Array(Null())})
	if v, ok := obj.Get("a"); !ok || v.Str != "x" {
		t.Errorf("Get(a) = %v, %v", v, ok)
	}
	if _, ok := obj.Get("zz"); ok {
		t.Error("Get(zz) should be absent")
	}
	if _, ok := String("x").Get("a"); ok {
		t.Error("Get on non-object should be absent")
	}
	if s := mustMarshal(t, obj); s != `{"a":"x","b":[null]}` {
		t.Errorf("marshal = %s", s)
	}
}

func TestUnmarshalJSON(t *testing.T) {
	var v Value
	if err := v.UnmarshalJSON([]byte(`{"a":true}`)); err != nil {
		t.Fatal(err)
	}
	if got, ok := v.Get("a"); !ok || got.Kind != KindBool || !got.Bool {
		t.Errorf("got %v", got)
	}
}

func TestNumberHugeExponentRoundTrips(t *testing.T) {
	in := `{"n":1e400}`
	if got := mustMarshal(t, mustParse(t, in)); got != in {
		t.Errorf("round trip = %s, want %s", got, in)
	}
}

func TestMarshalRejectsNonJSONNumbers(t *testing.T) {
	for _, n := range []string{"NaN", "+1", "Inf", "0x1p3", "01", "1 ", ""} {
		v := Value{Kind: KindNumber, Number: json.Number(n)}
		if _, err := v.MarshalJSON(); err == nil {
			t.Errorf("MarshalJSON(%q) want error", n)
		}
	}
}
