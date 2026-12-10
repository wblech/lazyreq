package cli

import (
	"bufio"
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
// confirmation of protected envs when a terminal is available.
func runWithPrompts(ctx context.Context, d Deps, in engine.RunInput) error {
	lines := bufio.NewReader(d.In)
	for attempt := 0; attempt < maxRunAttempts; attempt++ {
		out, err := d.Engine.Run(ctx, in)
		if err == nil {
			fmt.Fprintln(d.Out, out.Text)
			return nil
		}
		next, handled := resolvePrompt(d, lines, in, err)
		if !handled {
			return err
		}
		in = next
	}
	return fmt.Errorf("desisti de %q após %d tentativas", in.Request, maxRunAttempts)
}

// resolvePrompt fixes a recoverable error interactively; handled is false
// when the error must be reported as is.
func resolvePrompt(d Deps, lines *bufio.Reader, in engine.RunInput, err error) (engine.RunInput, bool) {
	var missing *engine.MissingVarsError
	var protected *engine.ProtectedError
	switch {
	case errors.As(err, &missing):
		return promptMissing(d, lines, in, missing)
	case errors.As(err, &protected):
		return confirmProtected(d, in, protected)
	}
	return in, false
}

func promptMissing(d Deps, lines *bufio.Reader, in engine.RunInput, e *engine.MissingVarsError) (engine.RunInput, bool) {
	if !d.IsTTY || hasSecret(e.Vars) {
		return in, false
	}
	vars := make(map[string]string, len(in.Vars)+len(e.Vars))
	for k, v := range in.Vars {
		vars[k] = v
	}
	for _, v := range e.Vars {
		fmt.Fprintf(d.Out, "%s (%s, ex: %s): ", v.Name, v.Description, v.Example)
		answer, _ := lines.ReadString('\n')
		vars[v.Name] = strings.TrimSpace(answer)
	}
	in.Vars = vars
	return in, true
}

func hasSecret(vars []engine.MissingVar) bool {
	for _, v := range vars {
		if v.Secret {
			return true
		}
	}
	return false
}

func confirmProtected(d Deps, in engine.RunInput, e *engine.ProtectedError) (engine.RunInput, bool) {
	if !d.IsTTY || e.Mode != "confirm" {
		return in, false
	}
	prompt := fmt.Sprintf("environment %s protegido. Executar %s %s? [y/N] ", e.Env, e.Method, e.RequestID)
	if !d.Confirm(prompt) {
		return in, false
	}
	in.Confirmed = true
	return in, true
}
