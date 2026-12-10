// Package search finds requests by accent-insensitive weighted substring
// matching and renders the `list` output.
package search

import (
	"sort"
	"strings"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/textnorm"
)

// Scoring weights per matched field.
const (
	weightName  = 5
	weightDesc  = 3
	weightRoute = 2
	weightKeys  = 1
	weightGroup = 1
	minTermLen  = 2
)

// Result is one ranked search hit.
type Result struct {
	ID, Method, Path, Description string
	Scope                         collection.Scope
	Score                         int
}

// Find returns up to limit requests matching query, best score first and by
// ID on ties. Terms shorter than 2 characters are ignored. A negative limit
// means unlimited; a limit of 0 returns no results.
// Example: Find(ws, "audiencia", 10) finds "Criar audiência".
func Find(ws *collection.Workspace, query string, limit int) []Result {
	terms := splitTerms(query)
	var out []Result
	for _, c := range ws.Collections {
		out = append(out, findIn(c, terms)...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if limit >= 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func findIn(c *collection.Collection, terms []string) []Result {
	var out []Result
	for _, r := range c.Requests {
		score := scoreRequest(c, r, terms)
		if score > 0 {
			out = append(out, Result{r.ID, r.Method, r.Path, r.Description, c.Scope, score})
		}
	}
	return out
}

func splitTerms(query string) []string {
	var terms []string
	for _, t := range strings.Fields(textnorm.Normalize(query)) {
		if len([]rune(t)) >= minTermLen {
			terms = append(terms, t)
		}
	}
	return terms
}

func scoreRequest(c *collection.Collection, r *collection.Request, terms []string) int {
	total := 0
	for _, t := range terms {
		total += scoreTerm(c, r, t)
	}
	return total
}

func scoreTerm(c *collection.Collection, r *collection.Request, term string) int {
	score := 0
	add := func(w int, text string) {
		if strings.Contains(textnorm.Normalize(text), term) {
			score += w
		}
	}
	add(weightName, r.Name)
	for _, tag := range r.Tags {
		add(weightName, tag)
	}
	add(weightDesc, r.Description)
	add(weightRoute, r.Method+" "+r.Path)
	add(weightKeys, strings.Join(requestKeys(r), " "))
	add(weightGroup, c.Name)
	add(weightGroup, Folder(r))
	return score
}

func requestKeys(r *collection.Request) []string {
	var keys []string
	if r.Body != nil {
		if r.Body.JSON != nil {
			keys = append(keys, r.Body.JSON.Strings()...)
		}
		for k := range r.Body.Form {
			keys = append(keys, k)
		}
	}
	for k := range r.Query {
		keys = append(keys, k)
	}
	for k := range r.Vars {
		keys = append(keys, k)
	}
	return keys
}

// Folder returns the folder of a request: the part of its ID between the
// collection name and the last "/", or "" for top-level requests.
// Example: Folder(&Request{ID: "aud/admin/purge", Collection: "aud"}) == "admin".
func Folder(r *collection.Request) string {
	rest := strings.TrimPrefix(r.ID, r.Collection+"/")
	i := strings.LastIndex(rest, "/")
	if i < 0 {
		return ""
	}
	return rest[:i]
}
