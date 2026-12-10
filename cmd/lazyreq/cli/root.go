// Package cli holds the cobra commands of the lazyreq program. It receives
// every side-effecting dependency through Deps so tests can fake them.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wblech/lazyreq/internal/engine"
)

// Deps carries everything the commands touch outside the engine.
// Example: cli.Execute(cli.Deps{Engine: eng, Out: os.Stdout, ...}, os.Args[1:]).
type Deps struct {
	Engine     *engine.Engine
	In         io.Reader
	Out, Err   io.Writer
	IsTTY      bool
	Cwd        string
	ReadSecret func() (string, error)
	Confirm    func(prompt string) bool
	ExecClaude func(args ...string) error
	Executable func() (string, error)
	ServeMCP   func(ctx context.Context) error

	// lines is the single buffered reader over In, shared by every prompt.
	lines *bufio.Reader
}

// exitError carries an exit code out of a command; a nil err means the
// message was already printed.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }

func usageError(format string, args ...any) error {
	return &exitError{code: 2, err: fmt.Errorf(format, args...)}
}

// Execute runs the CLI and returns the exit code: 0 success, 1 error,
// 2 wrong usage (bad arguments, unknown command or client).
// Example: os.Exit(cli.Execute(deps, os.Args[1:])).
func Execute(d Deps, args []string) int {
	d.lines = sharedReader(d.In)
	root := newRoot(d)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	if err == nil {
		return 0
	}
	var exit *exitError
	if !errors.As(err, &exit) {
		exit = &exitError{code: 2, err: err}
	}
	if exit.err != nil {
		fmt.Fprintln(d.Err, "erro:", exit.err)
	}
	return exit.code
}

func newRoot(d Deps) *cobra.Command {
	root := &cobra.Command{
		Use:           "lazyreq",
		Short:         "Roda requests HTTP de collections YAML, com segredos no keychain",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE:          showHelp,
	}
	root.SetOut(d.Out)
	root.SetErr(d.Err)
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(initCmd(d), lsCmd(d), searchCmd(d), runCmd(d), envCmd(d), secretCmd(d), mcpCmd(d))
	return root
}

// failing turns a command's runtime error into exit code 1.
func failing(fn func(cmd *cobra.Command, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		err := fn(cmd, args)
		var exit *exitError
		if err == nil || errors.As(err, &exit) {
			return err
		}
		return &exitError{code: 1, err: err}
	}
}

// showHelp makes a command group print its help; with NoArgs, an unknown
// subcommand becomes a usage error (exit 2) instead of silent help.
func showHelp(cmd *cobra.Command, _ []string) error { return cmd.Help() }

// sharedReader reuses in when it is already a *bufio.Reader, so the caller's
// own prompts (Confirm) and ours never fight over buffered input.
func sharedReader(in io.Reader) *bufio.Reader {
	if r, ok := in.(*bufio.Reader); ok {
		return r
	}
	if in == nil {
		in = strings.NewReader("")
	}
	return bufio.NewReader(in)
}
