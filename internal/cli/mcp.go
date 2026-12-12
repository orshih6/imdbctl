package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/orshih6/imdbctl/internal/mcpserver"
)

// mcpTokenEnv holds the bearer token the --http mode requires.
const mcpTokenEnv = "IMDBCTL_MCP_TOKEN"

func mcpCmd() *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve imdbctl as an MCP server (stdio, or streamable HTTP with --http)",
		Long: "Runs a Model Context Protocol server for Claude or another MCP client. Every tool\n" +
			"only reads.\n\n" +
			"--http ADDR serves streamable HTTP at /mcp instead of stdio. Every request needs\n" +
			"\"Authorization: Bearer $" + mcpTokenEnv + "\" (at least 16 characters); GET /healthz\n" +
			"answers \"ok\" without it.\n\nTools: " +
			strings.Join(mcpserver.New(nil, "").ToolNames(), ", "),
		Example: "  claude mcp add imdb -- imdbctl mcp\n" +
			"  IMDBCTL_MCP_TOKEN=$(openssl rand -hex 24) imdbctl mcp --http :8814",
		Args: cobra.NoArgs,
		RunE: run(func(a *app, _ []string) error {
			srv := mcpserver.New(a.client, buildVersion())
			if addr == "" {
				return srv.RunStdio(a.ctx)
			}
			token := os.Getenv(mcpTokenEnv)
			if len(token) < mcpserver.MinTokenLen {
				return fmt.Errorf("--http needs %s set to a token of at least %d characters", mcpTokenEnv, mcpserver.MinTokenLen)
			}
			fmt.Fprintf(a.errOut, "imdbctl mcp: serving streamable HTTP on %s/mcp\n", addr)
			return srv.ServeHTTP(a.ctx, addr, token)
		}),
	}
	cmd.Flags().StringVar(&addr, "http", "", "serve streamable HTTP on this address (e.g. :8814) instead of stdio")
	return cmd
}
