package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wblech/lazyreq/internal/engine"
)

// maxRunAttempts bounds the prompt-and-retry loop (vars, then confirmation).
const maxRunAttempts = 4

func runCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run <collection/request> [--env X] [-v k=v]... [--verbose]",
		Short: "Executa um request (segredos sempre mascarados)",
		Args:  cobra.ExactArgs(1),
		RunE: failing(func(cmd *cobra.Command, args []string) error {
			in, err := runInput(cmd, args[0])
			if err != nil {
				return err
			}
			return runWithPrompts(cmd.Context(), d, in)
		}),
	}
	cmd.Flags().String("env", "", "environment a usar")
	cmd.Flags().StringArrayP("var", "v", nil, "override de variável, k=v (repetível)")
	cmd.Flags().Bool("verbose", false, "mostra headers da resposta")
	return cmd
}

func runInput(cmd *cobra.Command, id string) (engine.RunInput, error) {
	env, _ := cmd.Flags().GetString("env")
	verbose, _ := cmd.Flags().GetBool("verbose")
	pairs, _ := cmd.Flags().GetStringArray("var")
	vars := map[string]string{}
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return engine.RunInput{}, usageError("override %q inválido: esperado k=v", pair)
		}
		vars[name] = value
	}
	return engine.RunInput{Request: id, Env: env, Vars: vars, Verbose: verbose, FromCLI: true}, nil
}

// runWithPrompts runs the request, asking for missing non-secret vars and for
// confirmation of protected envs when a terminal is available. Prompts go to
// Err so stdout carries only the report.
func runWithPrompts(ctx context.Context, d Deps, in engine.RunInput) error {
	var last error
	for attempt := 0; attempt < maxRunAttempts; attempt++ {
		out, err := d.Engine.Run(ctx, in)
		if err == nil {
			fmt.Fprintln(d.Out, out.Text)
			return nil
		}
		last = err
		next, handled, perr := resolvePrompt(d, in, err)
		if perr != nil {
			return perr
		}
		if !handled {
			return err
		}
		in = next
	}
	return fmt.Errorf("desisti de %q após %d tentativas; último erro: %w", in.Request, maxRunAttempts, last)
}

// resolvePrompt fixes a recoverable error interactively; handled is false
// when the error must be reported as is, perr when the user aborted.
func resolvePrompt(d Deps, in engine.RunInput, err error) (next engine.RunInput, handled bool, perr error) {
	var missing *engine.MissingVarsError
	var protected *engine.ProtectedError
	switch {
	case errors.As(err, &missing):
		return promptMissing(d, in, missing)
	case errors.As(err, &protected):
		return confirmProtected(d, in, protected)
	}
	return in, false, nil
}

func promptMissing(d Deps, in engine.RunInput, e *engine.MissingVarsError) (engine.RunInput, bool, error) {
	if !d.IsTTY || hasSecret(e.Vars) {
		return in, false, nil
	}
	vars := make(map[string]string, len(in.Vars)+len(e.Vars))
	for k, v := range in.Vars {
		vars[k] = v
	}
	for _, v := range e.Vars {
		value, err := askVar(d, v)
		if err != nil {
			return in, false, err
		}
		vars[v.Name] = value
	}
	in.Vars = vars
	return in, true, nil
}

// askVar prompts for one variable; an empty answer or a read error aborts,
// because the engine would treat "" as a provided value.
func askVar(d Deps, v engine.MissingVar) (string, error) {
	fmt.Fprint(d.Err, varPrompt(v))
	answer, err := d.lines.ReadString('\n')
	value := strings.TrimSpace(answer)
	if err != nil && value == "" {
		return "", fmt.Errorf("lendo o valor de %q (esperado uma linha de texto): %w", v.Name, err)
	}
	if value == "" {
		return "", fmt.Errorf("valor vazio para %q; informe um valor ou passe -v %s=<valor>", v.Name, v.Name)
	}
	return value, nil
}

// varPrompt renders "<nome> (<description>, ex: <example>): ", omitting empty parts.
func varPrompt(v engine.MissingVar) string {
	var parts []string
	if v.Description != "" {
		parts = append(parts, v.Description)
	}
	if v.Example != "" {
		parts = append(parts, "ex: "+v.Example)
	}
	if len(parts) == 0 {
		return v.Name + ": "
	}
	return v.Name + " (" + strings.Join(parts, ", ") + "): "
}

func hasSecret(vars []engine.MissingVar) bool {
	for _, v := range vars {
		if v.Secret {
			return true
		}
	}
	return false
}

func confirmProtected(d Deps, in engine.RunInput, e *engine.ProtectedError) (engine.RunInput, bool, error) {
	if !d.IsTTY || e.Mode != "confirm" {
		return in, false, nil
	}
	prompt := fmt.Sprintf("environment %s protegido. Executar %s %s? [y/N] ", e.Env, e.Method, e.RequestID)
	if !d.Confirm(prompt) {
		return in, false, fmt.Errorf("execução cancelada: %s %s em %s não foi confirmado", e.Method, e.RequestID, e.Env)
	}
	in.Confirmed = true
	return in, true, nil
}
