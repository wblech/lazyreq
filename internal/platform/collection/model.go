// Package collection reads and writes lazyreq YAML collections (global and
// project-local scopes) into typed Go values. It never logs and never reads
// environment variables: callers pass the roots in Paths.
package collection

import (
	"time"

	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

// Scope tells whether a collection came from the global or project root.
type Scope string

// The two collection scopes.
const (
	ScopeGlobal Scope = "global"
	ScopeLocal  Scope = "local"
)

// VarDecl declares a variable. A secret has no Value in YAML: the value lives
// in the secret store. The short form `tenant: acme` sets only Value.
type VarDecl struct {
	Value       *string `yaml:"value,omitempty"`
	Secret      bool    `yaml:"secret,omitempty"`
	Description string  `yaml:"description,omitempty"`
	Example     string  `yaml:"example,omitempty"`
}

// Vars maps a variable name to its declaration.
type Vars map[string]VarDecl

// Auth configures authentication. Type "" means "inherit"; "none" disables it.
type Auth struct {
	Type     string `yaml:"type,omitempty"`
	Token    string `yaml:"token,omitempty"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`
	In       string `yaml:"in,omitempty"`
	Name     string `yaml:"name,omitempty"`
	Value    string `yaml:"value,omitempty"`
}

// Body is a request body: exactly one of JSON, Text or Form is normally set.
type Body struct {
	JSON *jsonvalue.Value
	Text *string
	Form map[string]string
}

// Example is a documented sample response of a request.
type Example struct {
	Name   string
	Status int
	Body   jsonvalue.Value
}

// Protection limits which requests an environment lets through.
type Protection string

// The protection levels; ProtectNone is the zero value.
const (
	ProtectNone     Protection = ""
	ProtectConfirm  Protection = "confirm"
	ProtectReadonly Protection = "readonly"
)

// Request is one HTTP request definition. ID and Collection are derived from
// the file location and are not stored in YAML.
type Request struct {
	ID          string            `yaml:"-"`
	Collection  string            `yaml:"-"`
	Name        string            `yaml:"name,omitempty"`
	Description string            `yaml:"description,omitempty"`
	Tags        []string          `yaml:"tags,omitempty"`
	Method      string            `yaml:"method,omitempty"`
	Path        string            `yaml:"path,omitempty"`
	Headers     map[string]string `yaml:"headers,omitempty"`
	Query       map[string]string `yaml:"query,omitempty"`
	Body        *Body             `yaml:"body,omitempty"`
	Vars        Vars              `yaml:"vars,omitempty"`
	Auth        *Auth             `yaml:"auth,omitempty"`
	Examples    []Example         `yaml:"examples,omitempty"`
	Origin      string            `yaml:"origin,omitempty"`
	Verified    bool              `yaml:"verified,omitempty"`
}

// Environment is environments/<name>.yaml of a collection.
type Environment struct {
	Name      string     `yaml:"-"`
	BaseURL   string     `yaml:"base_url,omitempty"`
	Protected Protection `yaml:"protected,omitempty"`
	Vars      Vars       `yaml:"vars,omitempty"`
}

// Collection is a directory of requests plus its collection.yaml settings.
type Collection struct {
	Name        string                  `yaml:"-"`
	Scope       Scope                   `yaml:"-"`
	ScopeID     string                  `yaml:"-"`
	Dir         string                  `yaml:"-"`
	Description string                  `yaml:"description,omitempty"`
	BaseURL     string                  `yaml:"base_url,omitempty"`
	Timeout     time.Duration           `yaml:"timeout,omitempty"`
	Auth        *Auth                   `yaml:"auth,omitempty"`
	Vars        Vars                    `yaml:"vars,omitempty"`
	Envs        map[string]*Environment `yaml:"-"`
	Requests    map[string]*Request     `yaml:"-"`
}

// Issue reports a file that could not be loaded; loading continues without it.
type Issue struct {
	Path   string
	Reason string
}

// Workspace is everything Load found, keyed by collection name.
type Workspace struct {
	Collections map[string]*Collection
	Issues      []Issue
}

// Paths are the roots a Load works on. LocalRoot is the .lazyreq directory,
// or "" when the project has none.
type Paths struct {
	GlobalRoot string
	LocalRoot  string
	StateDir   string
}
