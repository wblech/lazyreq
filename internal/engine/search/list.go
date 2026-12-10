package search

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/textnorm"
)

const treeThreshold = 50

// UnknownCollectionError reports a collection name that does not exist.
type UnknownCollectionError struct {
	Name      string
	Available []string
}

// Error describes the unknown name and the available ones, in Portuguese.
// Example: `collection não encontrada: "x" (disponíveis: a, b)`.
func (e *UnknownCollectionError) Error() string {
	return fmt.Sprintf("collection não encontrada: %q (disponíveis: %s)", e.Name, strings.Join(e.Available, ", "))
}

// ListText renders the request listing for the whole workspace, or for the
// collection name when given. Above 50 requests (and no name) it renders a
// per-collection tree instead of one line per request.
// Example: ListText(ws, "") => "aud/create  POST /x — Cria  [global]\n".
func ListText(ws *collection.Workspace, name string) (string, error) {
	cols, err := selectCollections(ws, name)
	if err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "nenhuma collection; crie uma em ~/.config/lazyreq/collections/<nome>/ ou rode lazy init\n" + issuesText(ws), nil
	}
	var b strings.Builder
	if name == "" && countRequests(cols) > treeThreshold {
		writeTree(&b, cols)
	} else {
		writeLines(&b, cols)
	}
	b.WriteString(issuesText(ws))
	return b.String(), nil
}

func selectCollections(ws *collection.Workspace, name string) ([]*collection.Collection, error) {
	var cols []*collection.Collection
	for n, c := range ws.Collections {
		if name == "" || n == name {
			cols = append(cols, c)
		}
	}
	if name != "" && len(cols) == 0 {
		return nil, &UnknownCollectionError{Name: name, Available: collectionNames(ws)}
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].Name < cols[j].Name })
	return cols, nil
}

func collectionNames(ws *collection.Workspace) []string {
	names := make([]string, 0, len(ws.Collections))
	for n := range ws.Collections {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func countRequests(cols []*collection.Collection) int {
	n := 0
	for _, c := range cols {
		n += len(c.Requests)
	}
	return n
}

func writeLines(b *strings.Builder, cols []*collection.Collection) {
	type line struct{ id, text string }
	var lines []line
	for _, c := range cols {
		for _, r := range c.Requests {
			lines = append(lines, line{r.ID, requestLine(c, r)})
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].id < lines[j].id })
	for _, l := range lines {
		b.WriteString(l.text + "\n")
	}
}

func requestLine(c *collection.Collection, r *collection.Request) string {
	desc := ""
	if s := textnorm.FirstSentence(r.Description); s != "" {
		desc = " — " + s
	}
	return fmt.Sprintf("%s  %s %s%s  [%s]", r.ID, r.Method, r.Path, desc, c.Scope)
}

func writeTree(b *strings.Builder, cols []*collection.Collection) {
	for _, c := range cols {
		fmt.Fprintf(b, "%s [%s] (%d requests)\n", c.Name, c.Scope, len(c.Requests))
		folders := map[string]int{}
		for _, r := range c.Requests {
			if f := Folder(r); f != "" {
				folders[f]++
			}
		}
		names := make([]string, 0, len(folders))
		for f := range folders {
			names = append(names, f)
		}
		sort.Strings(names)
		for _, f := range names {
			fmt.Fprintf(b, "  %s/ (%d)\n", f, folders[f])
		}
	}
	b.WriteString("muitos requests; use search para encontrar o que precisa\n")
}

func issuesText(ws *collection.Workspace) string {
	if len(ws.Issues) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("avisos:\n")
	for _, i := range ws.Issues {
		fmt.Fprintf(&b, "- %s: %s\n", i.Path, i.Reason)
	}
	return b.String()
}
