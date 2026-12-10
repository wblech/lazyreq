package mask

import "testing"

func TestMaskBasic(t *testing.T) {
	got := New("abc123").Apply("x abc123 y")
	if got != "x ••• y" {
		t.Fatalf("got %q", got)
	}
}

func TestMaskIgnoresEmpty(t *testing.T) {
	if got := New("").Apply("abc"); got != "abc" {
		t.Fatalf("got %q", got)
	}
}

func TestMaskLongestFirst(t *testing.T) {
	got := New("tok", "Bearer tok").Apply("Authorization: Bearer tok")
	if got != "Authorization: •••" {
		t.Fatalf("got %q", got)
	}
}

func TestMaskJSONEscaped(t *testing.T) {
	m := New(`a/b"c`)
	for _, in := range []string{`{"t":"a\/b\"c"}`, `{"t":"a/b\"c"}`, `{"t":"a/b"c"}`} {
		if got := m.Apply(in); got != `{"t":"•••"}` {
			t.Errorf("in %q got %q", in, got)
		}
	}
}

func TestMaskJSONHTMLEscaped(t *testing.T) {
	m := New("a<b>&c")
	for _, in := range []string{`a<b>&c`, `a\u003cb\u003e\u0026c`} {
		if got := m.Apply(in); got != "•••" {
			t.Errorf("in %q got %q", in, got)
		}
	}
}

func TestMaskOverlappingSecretsLeaveNoFragment(t *testing.T) {
	if got := New("xab", "abcdef").Apply("xabcdef"); got != "•••" {
		t.Fatalf("got %q", got)
	}
}

func TestMaskNilSafe(t *testing.T) {
	var nilMasker *Masker
	if got := nilMasker.Apply("abc"); got != "abc" {
		t.Fatalf("nil: %q", got)
	}
	if got := (&Masker{}).Apply("abc"); got != "abc" {
		t.Fatalf("zero: %q", got)
	}
}

// A JSON string echoed inside another JSON string (log lines, error
// envelopes) is escaped twice.
func TestMaskDoubleJSONEscaped(t *testing.T) {
	secret := `a"b\c<d`
	once := jsonForm(secret, false)
	twice := jsonForm(once, false)
	twiceHTML := jsonForm(jsonForm(secret, true), true)
	m := New(secret)
	for _, form := range []string{twice, twiceHTML} {
		in := `{"msg":"` + form + `"}`
		if got := m.Apply(in); got != `{"msg":"•••"}` {
			t.Errorf("in %q got %q", in, got)
		}
	}
}
