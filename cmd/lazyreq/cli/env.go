package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func envCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "env", Short: "Escolhe e mostra o environment", Args: cobra.NoArgs, RunE: showHelp}
	cmd.AddCommand(envUseCmd(d), envStatusCmd(d))
	return cmd
}

func envUseCmd(d Deps) *cobra.Command {
	use := &cobra.Command{
		Use:   "use <env> [--collection X]",
		Short: "Define o environment padrão (global ou de uma collection)",
		Args:  cobra.ExactArgs(1),
		RunE: failing(func(cmd *cobra.Command, args []string) error {
			name, _ := cmd.Flags().GetString("collection")
			if err := d.Engine.UseEnv(args[0], name); err != nil {
				return err
			}
			fmt.Fprintln(d.Out, "environment ativo:", args[0])
			return nil
		}),
	}
	use.Flags().String("collection", "", "aplica só a esta collection")
	return use
}

func envStatusCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "status [collection]",
		Short: "Mostra env ativo e variáveis (segredos mascarados)",
		Args:  cobra.MaximumNArgs(1),
		RunE: failing(func(_ *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return printResult(d, func() (string, error) { return d.Engine.EnvStatus(name) })
		}),
	}
}
