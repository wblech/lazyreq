package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func initCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Cria .lazyreq/collections/ no diretório atual",
		Args:  cobra.NoArgs,
		RunE:  failing(func(*cobra.Command, []string) error { return initLocal(d) }),
	}
}

// initLocal creates <cwd>/.lazyreq/collections, or says it already exists.
func initLocal(d Deps) error {
	dir := filepath.Join(d.Cwd, ".lazyreq", "collections")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		fmt.Fprintln(d.Out, "já existe:", dir)
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("criando %q: %w", dir, err)
	}
	fmt.Fprintln(d.Out, "criado:", dir)
	return nil
}

func lsCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "ls [collection]",
		Short: "Lista collections e requests",
		Args:  cobra.MaximumNArgs(1),
		RunE: failing(func(_ *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return printResult(d, func() (string, error) { return d.Engine.List(name) })
		}),
	}
}

func searchCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "search <query...>",
		Short: "Busca requests por nome, descrição e path",
		Args:  cobra.MinimumNArgs(1),
		RunE: failing(func(_ *cobra.Command, args []string) error {
			return printResult(d, func() (string, error) { return d.Engine.Search(strings.Join(args, " ")) })
		}),
	}
}

// printResult prints the text of an engine query on Out.
func printResult(d Deps, query func() (string, error)) error {
	text, err := query()
	if err != nil {
		return err
	}
	fmt.Fprintln(d.Out, text)
	return nil
}
