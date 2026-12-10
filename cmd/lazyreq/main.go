// Command lazyreq runs HTTP requests from YAML collections, as a CLI and as
// an MCP server, keeping secrets in the OS keychain.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/wblech/lazyreq/cmd/lazyreq/cli"
	"github.com/wblech/lazyreq/cmd/lazyreq/mcpserver"
	"github.com/wblech/lazyreq/internal/engine"
)

var version = "dev"

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro: lendo o diretório atual:", err)
		os.Exit(1)
	}
	deps, err := realDeps(cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
	os.Exit(cli.Execute(deps, os.Args[1:]))
}

// realDeps wires the production dependencies.
func realDeps(cwd string) (cli.Deps, error) {
	paths, err := DefaultPaths(cwd, os.Getenv)
	if err != nil {
		return cli.Deps{}, err
	}
	eng := engine.New(engine.Deps{Paths: paths, Secrets: OpenSecretStore(paths.StateDir, os.Stderr)})
	stdin := bufio.NewReader(os.Stdin)
	return cli.Deps{
		Engine: eng, In: stdin, Out: os.Stdout, Err: os.Stderr, Cwd: cwd,
		IsTTY:      term.IsTerminal(int(os.Stdin.Fd())),
		ReadSecret: readSecretNoEcho,
		Confirm:    func(prompt string) bool { return confirmFrom(stdin, os.Stderr, prompt) },
		ExecClaude: execClaude,
		Executable: absoluteExecutable,
		ServeMCP: func(ctx context.Context) error {
			ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
			defer stop()
			return mcpserver.Serve(ctx, eng, version)
		},
	}, nil
}

func readSecretNoEcho() (string, error) {
	raw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return string(raw), err
}

// confirmFrom prints prompt on out and reads one line from in; only y, s,
// yes or sim (any case) mean yes, everything else, including EOF, is no.
// Example: ok := confirmFrom(stdin, os.Stderr, "Executar? [y/N] ").
func confirmFrom(in *bufio.Reader, out io.Writer, prompt string) bool {
	fmt.Fprint(out, prompt)
	answer, _ := in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "s", "yes", "sim":
		return true
	}
	return false
}

func execClaude(args ...string) error {
	cmd := exec.Command("claude", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func absoluteExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Abs(exe)
}
