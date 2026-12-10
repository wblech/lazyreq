package prepare

import (
	"github.com/wblech/lazyreq/internal/platform/template"
)

// aiField is one place where AI-supplied text may carry {{refs}}.
type aiField struct {
	where string
	refs  []string
}

// checkAISecrets refuses secrets in anything the AI controls. The collection
// auth block is the only door for secrets, so it is not inspected here.
func checkAISecrets(call Call) error {
	if !call.FromAI {
		return nil
	}
	if call.Request.Auth != nil {
		return &SecretNotAllowedError{Name: "auth", Where: "auth"}
	}
	for _, f := range aiFields(call) {
		if name, ok := firstSecret(call, f.refs); ok {
			return &SecretNotAllowedError{Name: name, Where: f.where}
		}
	}
	return nil
}

func firstSecret(call Call, refs []string) (string, bool) {
	for _, name := range refs {
		if isSecret(call, name) {
			return name, true
		}
	}
	return "", false
}

func aiFields(call Call) []aiField {
	r := call.Request
	fields := []aiField{{"path", template.Refs(r.Path)}}
	fields = append(fields, mapFields("header", r.Headers)...)
	fields = append(fields, mapFields("query", r.Query)...)
	fields = append(fields, bodyFields(call)...)
	return append(fields, mapFields("override", call.Overrides)...)
}

func mapFields(kind string, m map[string]string) []aiField {
	var fields []aiField
	for _, k := range sortedKeys(m) {
		fields = append(fields, aiField{kind + " " + k, template.Refs(m[k])})
	}
	return fields
}

func bodyFields(call Call) []aiField {
	var fields []aiField
	if b := call.Request.Body; b != nil {
		fields = append(fields, bodyContentFields(b.JSON, b.Text, b.Form)...)
	}
	if call.BodyPatch != nil {
		fields = append(fields, aiField{"body_patch", template.RefsValue(*call.BodyPatch)})
	}
	return fields
}
