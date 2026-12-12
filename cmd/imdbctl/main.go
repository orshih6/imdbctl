// Command imdbctl reads IMDb from the terminal: titles, ratings, release
// dates, cast, people, charts and posters. It is also an MCP server.
package main

import (
	"os"

	"github.com/orshih6/imdbctl/internal/cli"
)

func main() { os.Exit(cli.Execute()) }
