package cli

import (
	"strings"
	"testing"

	"github.com/orshih6/imdbctl/internal/imdb"
)

func TestFormatting(t *testing.T) {
	for n, want := range map[int]string{999: "999", 1234: "1.2K", 2000: "2K", 2897409: "2.9M"} {
		if got := votes(n); got != want {
			t.Errorf("votes(%d) = %s, want %s", n, got, want)
		}
	}
	if got := fmtRuntime(148); got != "2h 28m" {
		t.Errorf("runtime: %s", got)
	}
	if got := years(imdb.TitleCard{Year: 2008, EndYear: 2013}); got != "2008–2013" {
		t.Errorf("years: %s", got)
	}
	if got := years(imdb.TitleCard{Year: 2020, TypeID: "tvSeries"}); got != "2020–" {
		t.Errorf("running series: %s", got)
	}
	var b strings.Builder
	printTitle(&b, &imdb.Title{TitleCard: imdb.TitleCard{ID: "tt0000001", Title: "Test Film", Year: 2020,
		Rating: &imdb.Rating{Score: 7.5, Votes: 1234}, Poster: "https://m.media-amazon.com/p.jpg", URL: imdb.TitleURL("tt0000001")}})
	for _, want := range []string{"Test Film (2020)", "★ 7.5/10 from 1.2K votes", "Poster      https://m.media-amazon.com/p.jpg"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("printTitle lacks %q:\n%s", want, b.String())
		}
	}
}

func TestCommandsExist(t *testing.T) {
	root := rootCmd()
	for _, name := range []string{"search", "title", "cast", "episodes", "reviews", "images", "poster", "person", "credits", "chart", "coming", "discover", "mcp"} {
		if c, _, err := root.Find([]string{name}); err != nil || c.Name() != name {
			t.Errorf("no %s command", name)
		}
	}
}
