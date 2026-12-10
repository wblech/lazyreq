package template

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

// mapLookup is a named fake Lookup backed by a map.
type mapLookup map[string]string

func (m mapLookup) get(name string) (string, bool) {
	v, ok := m[name]
	return v, ok
}

func TestRenderBasic(t *testing.T) {
	out, missing, err := Render("/c/{{id}}/a", mapLookup{"id": "42"}.get, nil)
	if err != nil || out != "/c/42/a" || len(missing) != 0 {
		t.Fatalf("got %q %v %v", out, missing, err)
	}
}

func TestRenderMissing(t *testing.T) {
	_, missing, err := Render("{{a}}-{{b}}-{{a}}", mapLookup{}.get, nil)
	if err != nil || !reflect.DeepEqual(missing, []string{"a", "b"}) {
		t.Fatalf("got %v %v", missing, err)
	}
}

func TestRenderNoRecursion(t *testing.T) {
	out, _, _ := Render("{{x}}", mapLookup{"x": "{{y}}", "y": "boom"}.get, nil)
	if out != "{{y}}" {
		t.Fatalf("got %q", out)
	}
}

func TestRenderEscapeOnlyValues(t *testing.T) {
	out, _, _ := Render("/a b/{{v}}", mapLookup{"v": "x/y"}.get, url.PathEscape)
	if out != "/a b/x%2Fy" {
		t.Fatalf("got %q", out)
	}
}

func TestRenderDynamic(t *testing.T) {
	out, _, err := Render("{{$uuid}} {{$uuid}}", mapLookup{}.get, nil)
	parts := strings.Fields(out)
	if err != nil || len(parts) != 2 || len(parts[0]) != 36 || parts[0] == parts[1] {
		t.Fatalf("got %q %v", out, err)
	}
	email, _, _ := Render("{{$randomEmail}}", mapLookup{}.get, nil)
	if !strings.HasSuffix(email, "@example.com") || len(email) != 8+len("@example.com") {
		t.Fatalf("got %q", email)
	}
}

func TestRenderDynamicShapes(t *testing.T) {
	out, _, err := Render("{{$timestamp}} {{$isoTimestamp}} {{$randomInt}}", mapLookup{}.get, nil)
	if err != nil || len(strings.Fields(out)) != 3 || !strings.Contains(out, "Z ") {
		t.Fatalf("got %q %v", out, err)
	}
}

func TestRenderUnknownDynamic(t *testing.T) {
	_, _, err := Render("{{$nope}}", mapLookup{}.get, nil)
	var unknown *UnknownDynamicError
	if !errors.As(err, &unknown) || unknown.Name != "nope" {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "$nope") {
		t.Fatalf("message lacks name: %v", err)
	}
}

func TestRefs(t *testing.T) {
	got := Refs("{{ a }} {{$uuid}} {{b}} {{a}}")
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %v", got)
	}
}

func TestRenderValue(t *testing.T) {
	v, err := jsonvalue.Parse([]byte(`{"name":"t-{{n}}","k":1}`))
	if err != nil {
		t.Fatal(err)
	}
	out, missing, err := RenderValue(v, mapLookup{"n": "7"}.get)
	if err != nil || len(missing) != 0 {
		t.Fatalf("got %v %v", missing, err)
	}
	name, _ := out.Get("name")
	k, _ := out.Get("k")
	if name.Str != "t-7" || k.Kind != jsonvalue.KindNumber {
		t.Fatalf("got %+v %+v", name, k)
	}
}

func TestRefsValue(t *testing.T) {
	v, _ := jsonvalue.Parse([]byte(`{"{{k}}":["{{a}}","{{$uuid}}","{{a}}"]}`))
	if got := RefsValue(v); !reflect.DeepEqual(got, []string{"k", "a"}) {
		t.Fatalf("got %v", got)
	}
}
