// Package cli implements imdbctl's commands.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/orshih6/imdbctl/internal/imdb"
)

// Exit statuses scripts can rely on.
const (
	exitNotFound  = 3   // no such title or person
	exitAPI       = 4   // IMDb refused the request
	exitNetwork   = 5   // IMDb could not be reached
	exitInterrupt = 130 // SIGINT
)

var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 12 {
				return s.Value[:12]
			}
		}
	}
	return "dev"
}

var (
	flagJSON bool
	flagLang string
)

type app struct {
	ctx    context.Context
	client *imdb.Client
	out    io.Writer
	errOut io.Writer
}

func newApp(ctx context.Context, out, errOut io.Writer) *app {
	c := imdb.New(os.Getenv("IMDBCTL_ENDPOINT"))
	c.UserAgent = "imdbctl/" + buildVersion()
	if flagLang != "" {
		c.Language = flagLang
	}
	return &app{ctx: ctx, client: c, out: out, errOut: errOut}
}

// run wraps a command body with the app it needs.
func run(fn func(a *app, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return fn(newApp(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr()), args)
	}
}

func (a *app) json(v any) error {
	enc := json.NewEncoder(a.out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// emit prints v as JSON with --json, or with text otherwise.
func (a *app) emit(v any, text func(io.Writer)) error {
	if flagJSON {
		return a.json(v)
	}
	text(a.out)
	return nil
}

func rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "imdbctl",
		Short: "IMDb from the terminal: titles, ratings, release dates, cast, posters, people, charts",
		Long: "imdbctl reads IMDb through the GraphQL API its website uses: no account, no key.\n" +
			"It only reads. Titles and people take an id (tt…/nm…), an imdb.com link, or a name\n" +
			"to search for. IMDb allows this data for personal, non-commercial use only.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       buildVersion(),
	}
	root.PersistentFlags().BoolVar(&flagJSON, "json", false, "print JSON instead of text")
	root.PersistentFlags().StringVar(&flagLang, "lang", "", "language for titles and plots (Accept-Language), default en-US")
	root.AddCommand(searchCmd(), titleCmd(), castCmd(), episodesCmd(), reviewsCmd(), imagesCmd(), posterCmd(),
		personCmd(), creditsCmd(), chartCmd(), comingCmd(), discoverCmd(), mcpCmd())
	return root
}

// Execute runs imdbctl and returns its exit status.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := rootCmd().ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, "imdbctl:", err)
	var apiErr *imdb.APIError
	switch {
	case ctx.Err() != nil:
		return exitInterrupt
	case errors.Is(err, imdb.ErrNotFound):
		return exitNotFound
	case errors.Is(err, imdb.ErrNetwork):
		return exitNetwork
	case errors.As(err, &apiErr):
		return exitAPI
	}
	return 1
}
