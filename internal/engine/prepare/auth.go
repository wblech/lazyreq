package prepare

import (
	"encoding/base64"
	"net/http"
	"net/url"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/template"
)

// effectiveAuth picks the request auth over the collection's; "none" and an
// absent block both yield nil. Unknown types are refused.
func effectiveAuth(call Call) (*collection.Auth, error) {
	auth := call.Collection.Auth
	if a := call.Request.Auth; a != nil && a.Type != "" {
		auth = a
	}
	if auth == nil || auth.Type == "" || auth.Type == "none" {
		return nil, nil
	}
	switch auth.Type {
	case "bearer", "basic", "apikey":
		return auth, nil
	}
	return nil, &UnsupportedAuthError{Type: auth.Type}
}

// renderAuth expands every template field of the auth block.
func renderAuth(r *resolver, a *collection.Auth) collection.Auth {
	token := r.render(a.Token, nil)
	if a.Type == "bearer" && token == "" {
		r.markEmpty(a.Token, "token")
	}
	return collection.Auth{
		Type:     a.Type,
		Token:    token,
		Username: r.render(a.Username, nil),
		Password: r.render(a.Password, nil),
		In:       a.In,
		Name:     r.render(a.Name, nil),
		Value:    r.render(a.Value, nil),
	}
}

// applyAuth writes the credentials into the request or its query and returns
// the derived secret strings that must be masked.
func applyAuth(a collection.Auth, req *http.Request, query url.Values) []string {
	switch a.Type {
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+a.Token)
		if a.Token == "" {
			return nil
		}
		return []string{a.Token, "Bearer " + a.Token}
	case "basic":
		req.SetBasicAuth(a.Username, a.Password)
		creds := base64.StdEncoding.EncodeToString([]byte(a.Username + ":" + a.Password))
		return []string{a.Password, creds, "Basic " + creds}
	}
	if a.In == "query" {
		query.Set(a.Name, a.Value)
	} else {
		req.Header.Set(a.Name, a.Value)
	}
	return []string{a.Value}
}

// markEmpty reports an auth field that rendered to nothing as missing, the
// same way an empty stored secret is: by the variables that came up empty or,
// when the template has none, by the field name. Without it a bearer auth
// would send "Authorization: Bearer " with no token.
func (r *resolver) markEmpty(tpl, field string) {
	names := []string{}
	for _, name := range template.Refs(tpl) {
		if v, _ := r.lookup(name); v == "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		names = []string{field}
	}
	r.note(names, nil)
}
