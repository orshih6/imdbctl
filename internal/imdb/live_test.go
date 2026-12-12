//go:build live

package imdb

import (
	"context"
	"encoding/json"
	"testing"
)

// go test -tags live ./internal/imdb/ -v: calls the real IMDb API.
func TestLive(t *testing.T) {
	c := New("")
	ctx := context.Background()
	show := func(name string, v any, err error) {
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		b, _ := json.Marshal(v)
		if len(b) > 600 {
			b = append(b[:600], "…"...)
		}
		t.Logf("%s: %s", name, b)
	}
	ti, err := c.Title(ctx, "tt1375666", TitleOptions{Cast: 3})
	show("title", ti, err)
	if err == nil && (ti.Rating == nil || ti.Poster == "" || len(ti.Directors) == 0 || ti.Awards == nil || ti.GrossWorldwide == nil) {
		t.Errorf("title missing fields: %+v", ti)
	}
	tv, err := c.Title(ctx, "tt0903747", TitleOptions{Cast: 2})
	show("tv", tv, err)
	ep, err := c.Title(ctx, "tt0959621", TitleOptions{Cast: 1})
	show("episode", ep.EpisodeOf, err)
	cp, err := c.Cast(ctx, "tt1375666", 3, "")
	show("cast", cp, err)
	if cp != nil && cp.Next != "" {
		cp2, err := c.Cast(ctx, "tt1375666", 2, cp.Next)
		show("cast page 2", cp2, err)
	}
	eps, err := c.Episodes(ctx, "tt0903747", 2, 3)
	show("episodes", eps, err)
	_, err = c.Episodes(ctx, "tt1375666", 0, 3)
	t.Logf("episodes of a movie: %v", err)
	rv, err := c.Reviews(ctx, "tt1375666", 2, "date", false, "")
	show("reviews", rv, err)
	im, err := c.Images(ctx, "tt1375666", 2, "")
	show("images", im, err)
	nim, err := c.Images(ctx, "nm0634240", 2, "")
	show("name images", nim, err)
	n, err := c.Name(ctx, "nm0634240", 3)
	show("name", n, err)
	f, err := c.Filmography(ctx, "nm0634240", "director", 3, "")
	show("filmography", f, err)
	fa, err := c.Filmography(ctx, "nm0000138", "", 3, "")
	show("filmography all", fa, err)
	s, err := c.Search(ctx, "nolan", "", 4)
	show("search", s, err)
	ch, err := c.Chart(ctx, "top", 2)
	show("chart", ch, err)
	cs, err := c.ComingSoon(ctx, true, "", 2, "")
	show("coming tv", cs, err)
	d, err := c.Discover(ctx, Filter{Genres: []string{"Sci-Fi"}, Types: []string{"movie"}, From: "2020", To: "2024", MinRating: 8, MinVotes: 50000, Sort: "rating", Limit: 3})
	show("discover", d, err)
	d2, err := c.Discover(ctx, Filter{Countries: []string{"mn"}, Limit: 2, After: d.Next})
	show("discover mn", d2, err)
	_, err = c.Title(ctx, "tt9999999999", TitleOptions{})
	t.Logf("missing title: %v", err)
	id, err := c.FindTitle(ctx, "the matrix")
	show("find", id, err)
	img, mime, err := c.FetchImage(ctx, Resize(ti.Poster, 300))
	show("fetch", []any{len(img), mime}, err)
}
