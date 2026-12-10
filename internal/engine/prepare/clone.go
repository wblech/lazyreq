package prepare

import (
	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

// copyRequest deep-copies r so consumers of Prepared.Template can never
// mutate the loaded request.
func copyRequest(r *collection.Request) *collection.Request {
	cp := *r
	cp.Headers = cloneMap(r.Headers)
	cp.Query = cloneMap(r.Query)
	cp.Tags = append([]string(nil), r.Tags...)
	cp.Vars = cloneVars(r.Vars)
	cp.Body = cloneBody(r.Body)
	cp.Examples = cloneExamples(r.Examples)
	if r.Auth != nil {
		a := *r.Auth
		cp.Auth = &a
	}
	return &cp
}

func cloneBody(b *collection.Body) *collection.Body {
	if b == nil {
		return nil
	}
	cp := collection.Body{Form: cloneMap(b.Form)}
	if b.JSON != nil {
		v := cloneValue(*b.JSON)
		cp.JSON = &v
	}
	if b.Text != nil {
		t := *b.Text
		cp.Text = &t
	}
	return &cp
}

func cloneVars(vars collection.Vars) collection.Vars {
	if vars == nil {
		return nil
	}
	out := make(collection.Vars, len(vars))
	for k, d := range vars {
		if d.Value != nil {
			v := *d.Value
			d.Value = &v
		}
		out[k] = d
	}
	return out
}

func cloneExamples(list []collection.Example) []collection.Example {
	out := append([]collection.Example(nil), list...)
	for i := range out {
		out[i].Body = cloneValue(out[i].Body)
	}
	return out
}

func cloneValue(v jsonvalue.Value) jsonvalue.Value {
	cp := v
	if v.Items != nil {
		cp.Items = make([]jsonvalue.Value, len(v.Items))
		for i, it := range v.Items {
			cp.Items[i] = cloneValue(it)
		}
	}
	if v.Members != nil {
		cp.Members = make([]jsonvalue.Member, len(v.Members))
		for i, m := range v.Members {
			cp.Members[i] = jsonvalue.Member{Key: m.Key, Value: cloneValue(m.Value)}
		}
	}
	return cp
}
