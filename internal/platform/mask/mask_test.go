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
	for _, in := range []string{`a<b>&c`, `a<b>&c`} {
		if got := m.Apply(in); got != "•••" {
			t.Errorf("in %q got %q", in, got)
		}
	}
}
