package prepare

import (
	"fmt"
	"strings"

	"github.com/wblech/lazyreq/internal/platform/collection"
)

// MissingVar describes one variable the request needs but has no value for.
type MissingVar struct {
	Name        string
	Description string
	Example     string
	Secret      bool
	Hint        string
}

// MissingVarsError lists every missing variable of a request at once.
type MissingVarsError struct{ Vars []MissingVar }

// Error lists one line per missing variable, with its description and example
// or, for secrets, the command that sets it.
func (e *MissingVarsError) Error() string {
	lines := []string{"variáveis faltando:"}
	for _, v := range e.Vars {
		lines = append(lines, "- "+v.line())
	}
	return strings.Join(lines, "\n")
}

func (v MissingVar) line() string {
	if v.Secret {
		return fmt.Sprintf("%s (segredo): rode `%s`", v.Name, v.Hint)
	}
	return fmt.Sprintf("%s: %s (ex: %s)", v.Name, v.Description, v.Example)
}

// ProtectedError means the environment protection refused a write.
type ProtectedError struct {
	Env       string
	Method    string
	RequestID string
	Mode      collection.Protection
}

// Error explains the refusal and, for confirm mode, how to run it by hand.
func (e *ProtectedError) Error() string {
	if e.Mode == collection.ProtectReadonly {
		return fmt.Sprintf("environment %q é somente leitura; %s não permitido (só GET, HEAD, OPTIONS)", e.Env, e.Method)
	}
	if e.RequestID == "" {
		return fmt.Sprintf("environment %q protegido; escrita só pelo terminal", e.Env)
	}
	return fmt.Sprintf("environment %q protegido; rode `lazyreq run %s --env %s` no terminal", e.Env, e.RequestID, e.Env)
}

// SecretOverrideError means a call tried to override a secret variable.
type SecretOverrideError struct{ Name string }

// Error names the variable that cannot be overridden.
func (e *SecretOverrideError) Error() string {
	return fmt.Sprintf("a variável %q é secreta e não aceita override", e.Name)
}

// SecretNotAllowedError means AI-supplied content references a secret.
type SecretNotAllowedError struct{ Name, Where string }

// Error names the secret and the field that referenced it.
func (e *SecretNotAllowedError) Error() string {
	return fmt.Sprintf("a IA não pode usar a variável secreta %q em %s; segredos só entram pela auth da collection", e.Name, e.Where)
}

// BadPathError means the request path is not a plain path under base_url.
type BadPathError struct{ Path string }

// Error shows the rejected path and the expected shape.
func (e *BadPathError) Error() string {
	return fmt.Sprintf("path inválido %q: precisa começar com / e não pode ser URL absoluta", e.Path)
}

// HostMismatchError means the final URL left the base_url scheme or host.
type HostMismatchError struct{ Got, Want string }

// Error shows the offending and the expected host.
func (e *HostMismatchError) Error() string {
	return fmt.Sprintf("a URL final saiu do host do base_url: %q (esperado %q)", e.Got, e.Want)
}

// UnsupportedAuthError means the auth type is not implemented.
type UnsupportedAuthError struct{ Type string }

// Error shows the rejected type and the supported ones.
func (e *UnsupportedAuthError) Error() string {
	return fmt.Sprintf("auth tipo %q não suportado nesta versão (use bearer, basic, apikey ou none)", e.Type)
}

// NoBaseURLError means neither the environment nor the collection has a base_url.
type NoBaseURLError struct{ Collection string }

// Error names the collection and what to configure.
func (e *NoBaseURLError) Error() string {
	return fmt.Sprintf("collection %q sem base_url: defina base_url no collection.yaml ou no environment", e.Collection)
}

// BadURLError means base_url and path could not form a valid URL. It carries
// only the unrendered template pieces, never rendered values, so a secret
// substituted into the path cannot leak through it.
type BadURLError struct{ Base, Path string }

// Error shows the template path and base_url and the expected shape.
func (e *BadURLError) Error() string {
	return fmt.Sprintf("não foi possível montar a URL a partir de base_url %q e path %q: esperado base_url absoluta (https://host) e path com escapes %%XX válidos", e.Base, e.Path)
}

// BodyPatchError means body_patch was given for a body that is not JSON.
type BodyPatchError struct{ Kind string }

// Error names the body kind that cannot take a patch.
func (e *BodyPatchError) Error() string {
	return fmt.Sprintf("body_patch só se aplica a body json (este request usa %s)", e.Kind)
}
