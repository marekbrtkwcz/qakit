package cli

import (
	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/mcp"
)

func newMCPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "🔌 Run the qakit Model Context Protocol (MCP) server over stdio",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			srv := mcp.NewServer(resolvedVersion())
			return srv.Serve(cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}
