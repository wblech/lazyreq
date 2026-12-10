package engine

import (
	"github.com/wblech/lazyreq/internal/engine/envselect"
	"github.com/wblech/lazyreq/internal/engine/prepare"
	"github.com/wblech/lazyreq/internal/engine/save"
	"github.com/wblech/lazyreq/internal/engine/search"
)

// These aliases let cmd handle typed engine errors with errors.As without
// importing engine sub-packages (POD: sub-packages are imported only by
// their parent).

// SaveInput is what the AI supplies to Engine.Save.
// Example: engine.SaveInput{Collection: "aud", Name: "Listar", Description: "Lista."}.
type SaveInput = save.Input

// MissingVarsError lists the variables a run still needs.
// Example: var m *engine.MissingVarsError; errors.As(err, &m).
type MissingVarsError = prepare.MissingVarsError

// MissingVar is one entry of MissingVarsError.
// Example: for _, v := range m.Vars { fmt.Println(v.Name) }.
type MissingVar = prepare.MissingVar

// ProtectedError means the environment protection refused a write.
// Example: var p *engine.ProtectedError; errors.As(err, &p).
type ProtectedError = prepare.ProtectedError

// EnvNotFoundError means the requested environment does not exist.
// Example: var n *engine.EnvNotFoundError; errors.As(err, &n).
type EnvNotFoundError = envselect.NotFoundError

// EnvRequiredError means several environments exist and none was chosen.
// Example: var r *engine.EnvRequiredError; errors.As(err, &r).
type EnvRequiredError = envselect.RequiredError

// UnknownCollectionError means the named collection does not exist.
// Example: var u *engine.UnknownCollectionError; errors.As(err, &u).
type UnknownCollectionError = search.UnknownCollectionError
