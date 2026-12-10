package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func mcpCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve o MCP por stdio",
		Args:  cobra.NoArgs,
		RunE:  failing(func(cmd *cobra.Command, _ []string) error { return d.ServeMCP(cmd.Context()) }),
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "install <client>",
		Short: "Registra o lazyreq num cliente MCP (por enquanto: claude-code)",
		Args:  cobra.ExactArgs(1),
		RunE:  failing(func(_ *cobra.Command, args []string) error { return installMCP(d, args[0]) }),
	})
	return cmd
}

// installMCP registers this binary in Claude Code at user scope.
func installMCP(d Deps, client string) error {
	if client != "claude-code" {
		return usageError("cliente %q não suportado (por enquanto só claude-code)", client)
	}
	exe, err := d.Executable()
	if err != nil {
		return fmt.Errorf("descobrindo o caminho do binário: %w", err)
	}
	if err := d.ExecClaude("mcp", "add", "--scope", "user", "lazyreq", "--", exe, "mcp"); err != nil {
		return fmt.Errorf("rodando `claude mcp add` (esperado: CLI claude no PATH): %w", err)
	}
	fmt.Fprintln(d.Out, "lazyreq instalado no Claude Code (escopo user). Reinicie a sessão do Claude Code.")
	return nil
}
