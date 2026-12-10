package prepare

import (
	"net/url"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
	"github.com/wblech/lazyreq/internal/platform/template"
)

// renderedBody is the body text and the Content-Type that goes with it.
type renderedBody struct {
	text        string
	contentType string
}

func bodyContentFields(js *jsonvalue.Value, text *string, form map[string]string) []aiField {
	var fields []aiField
	if js != nil {
		fields = append(fields, aiField{"body", template.RefsValue(*js)})
	}
	if text != nil {
		fields = append(fields, aiField{"body", template.Refs(*text)})
	}
	return append(fields, mapFields("body form", form)...)
}

// renderBody expands the body of tpl; a nil body renders to nothing.
func renderBody(r *resolver, b *collection.Body) renderedBody {
	switch {
	case b == nil:
		return renderedBody{}
	case b.JSON != nil:
		return renderJSONBody(r, *b.JSON)
	case b.Text != nil:
		return renderedBody{r.render(*b.Text, nil), "text/plain"}
	case len(b.Form) > 0:
		return renderedBody{renderForm(r, b.Form), "application/x-www-form-urlencoded"}
	}
	return renderedBody{}
}

func renderJSONBody(r *resolver, v jsonvalue.Value) renderedBody {
	out, miss, err := template.RenderValue(v, r.lookup)
	r.note(miss, err)
	raw, merr := out.MarshalJSON()
	r.note(nil, merr)
	return renderedBody{string(raw), "application/json"}
}

func renderForm(r *resolver, form map[string]string) string {
	values := url.Values{}
	for _, k := range sortedKeys(form) {
		values.Set(k, r.render(form[k], nil))
	}
	return values.Encode()
}
