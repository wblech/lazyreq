// Package envselect chooses the environment a request runs against, following
// the order: call argument, collection-active, global default, single env.
package envselect

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wblech/lazyreq/internal/platform/collection"
	"github.com/wblech/lazyreq/internal/platform/statefile"
)

// Source tells where the chosen environment came from.
type Source string

// The possible selection sources.
const (
	SourceCall       Source = "chamada"
	SourceCollection Source = "collection"
	SourceGlobal     Source = "global"
	SourceSingle     Source = "único"
	SourceNone       Source = "nenhum"
)

// NotFoundError means a requested environment is not in the collection.
type NotFoundError struct {
	Env        string
	Collection string
	Available  []string
}

// Error describes the missing environment and the available ones.
func (e *NotFoundError) Error() string {
	return fmt.Sprintf("environment %q não existe na collection %q (disponíveis: %s)",
		e.Env, e.Collection, strings.Join(e.Available, ", "))
}

// RequiredError means several environments exist and none was chosen.
type RequiredError struct {
	Collection string
	Available  []string
}

// Error asks the caller to pass env and lists the available ones.
func (e *RequiredError) Error() string {
	return fmt.Sprintf("a collection %q tem vários environments; passe env (disponíveis: %s)",
		e.Collection, strings.Join(e.Available, ", "))
}

// Select picks the environment of c. explicit and the collection-active env
// must exist (NotFoundError); an absent global default is skipped; with one
// env it is used; with none it returns (nil, SourceNone, nil); with several
// and no choice it returns a *RequiredError.
//
//	env, src, err := envselect.Select(col, "", st)
func Select(c *collection.Collection, explicit string, st statefile.State) (*collection.Environment, Source, error) {
	if explicit != "" {
		return named(c, explicit, SourceCall)
	}
	if active := st.Collections[c.Name]; active != "" {
		return named(c, active, SourceCollection)
	}
	if env, ok := c.Envs[st.DefaultEnv]; ok && st.DefaultEnv != "" {
		return env, SourceGlobal, nil
	}
	return fallback(c)
}

func named(c *collection.Collection, name string, src Source) (*collection.Environment, Source, error) {
	env, ok := c.Envs[name]
	if !ok {
		return nil, src, &NotFoundError{Env: name, Collection: c.Name, Available: names(c)}
	}
	return env, src, nil
}

func fallback(c *collection.Collection) (*collection.Environment, Source, error) {
	switch len(c.Envs) {
	case 0:
		return nil, SourceNone, nil
	case 1:
		for _, env := range c.Envs {
			return env, SourceSingle, nil
		}
	}
	return nil, SourceNone, &RequiredError{Collection: c.Name, Available: names(c)}
}

func names(c *collection.Collection) []string {
	out := make([]string, 0, len(c.Envs))
	for name := range c.Envs {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
