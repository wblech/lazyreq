package cli

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

func secretCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "secret", Short: "Grava e remove segredos no keychain", Args: cobra.NoArgs, RunE: showHelp}
	cmd.AddCommand(secretSubcmd(d, "set", "Grava um segredo (valor lido sem eco)", setSecret))
	cmd.AddCommand(secretSubcmd(d, "rm", "Remove um segredo", removeSecret))
	return cmd
}

// secretSubcmd builds "secret <verb> <collection>[/<env>] <var> [--global]".
func secretSubcmd(d Deps, verb, short string, act func(Deps, string, string, bool) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verb + " <collection>[/<env>] <var>",
		Short: short,
		Args:  cobra.ExactArgs(2),
		RunE: failing(func(cmd *cobra.Command, args []string) error {
			global, _ := cmd.Flags().GetBool("global")
			return act(d, args[0], args[1], global)
		}),
	}
	cmd.Flags().Bool("global", false, "usa a collection global mesmo havendo uma local com o mesmo nome")
	return cmd
}

func removeSecret(d Deps, ref, name string, global bool) error {
	key, err := d.Engine.DeleteSecret(ref, name, global)
	if err != nil {
		return err
	}
	fmt.Fprintln(d.Out, "segredo removido:", key)
	return nil
}

// setSecret reads the value without echo (TTY) or as one line of In and
// stores it; the value is never printed.
func setSecret(d Deps, ref, name string, global bool) error {
	value, err := readSecretValue(d)
	if err != nil {
		return err
	}
	key, err := d.Engine.SetSecret(ref, name, value, global)
	if err != nil {
		return err
	}
	fmt.Fprintln(d.Out, "segredo salvo:", key)
	return nil
}

func readSecretValue(d Deps) (string, error) {
	if d.IsTTY {
		fmt.Fprint(d.Err, "valor do segredo (sem eco): ")
		return d.ReadSecret()
	}
	line, err := bufio.NewReader(d.In).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("lendo o segredo da entrada padrão: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}
