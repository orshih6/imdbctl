package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/orshih6/imdbctl/internal/imdb"
)

func searchCmd() *cobra.Command {
	var limit int
	var titles, people bool
	cmd := &cobra.Command{
		Use:     "search WORDS…",
		Short:   "Find titles and people by name",
		Example: "  imdbctl search inception\n  imdbctl search nolan --people\n  imdbctl search dune --titles --posters",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			kind := ""
			switch {
			case titles && !people:
				kind = "title"
			case people && !titles:
				kind = "name"
			}
			hits, err := a.client.Search(a.ctx, strings.Join(args, " "), kind, limit)
			if err != nil {
				return err
			}
			return a.emit(hits, func(w io.Writer) {
				if len(hits) == 0 {
					fmt.Fprintln(w, "(nothing found)")
				}
				for _, h := range hits {
					if h.Title != nil {
						cardLine(w, "", *h.Title)
						continue
					}
					n := h.Name
					fmt.Fprintf(w, "%-11s %s  %s\n", n.ID, pad(n.Name, 48), join(strings.Join(n.Professions, ", "), n.KnownFor))
					if flagPosters && n.Photo != "" {
						fmt.Fprintf(w, "%11s photo %s\n", "", n.Photo)
					}
				}
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 10, "results, at most 50")
	cmd.Flags().BoolVar(&titles, "titles", false, "titles only")
	cmd.Flags().BoolVar(&people, "people", false, "people only")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show poster and photo links")
	return cmd
}

func titleCmd() *cobra.Command {
	var cast, keywords int
	cmd := &cobra.Command{
		Use:     "title ID|LINK|NAME",
		Aliases: []string{"show", "info"},
		Short:   "Everything about a title: rating, dates, cast, awards, box office, poster",
		Example: "  imdbctl title tt1375666\n  imdbctl title \"breaking bad\"\n  imdbctl title https://www.imdb.com/title/tt0133093/ --json",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindTitle(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			t, err := a.client.Title(a.ctx, id, imdb.TitleOptions{Cast: cast, Keywords: keywords})
			if err != nil {
				return err
			}
			return a.emit(t, func(w io.Writer) { printTitle(w, t) })
		}),
	}
	cmd.Flags().IntVar(&cast, "cast", 15, "cast members to show, at most 250")
	cmd.Flags().IntVar(&keywords, "keywords", 10, "keywords to show, at most 100")
	return cmd
}

func castCmd() *cobra.Command {
	var limit int
	var after string
	cmd := &cobra.Command{
		Use:     "cast ID|LINK|NAME",
		Short:   "A title's full cast with their characters",
		Example: "  imdbctl cast tt1375666 -n 100",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindTitle(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			p, err := a.client.Cast(a.ctx, id, limit, after)
			if err != nil {
				return err
			}
			return a.emit(p, func(w io.Writer) {
				fmt.Fprintf(w, "%s: %d of %d\n\n", p.Title, len(p.Cast), p.Total)
				for _, c := range p.Cast {
					fmt.Fprintf(w, "%-11s %s %s\n", c.ID, pad(c.Name, 28), strings.Join(c.Characters, " / "))
					if flagPosters && c.Photo != "" {
						fmt.Fprintf(w, "%11s photo %s\n", "", c.Photo)
					}
				}
				nextHint(w, p.Next)
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 50, "people, at most 250")
	cmd.Flags().StringVar(&after, "after", "", "cursor from the previous page")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show photo links")
	return cmd
}

func episodesCmd() *cobra.Command {
	var season, limit int
	cmd := &cobra.Command{
		Use:     "episodes ID|LINK|NAME",
		Short:   "A series' episodes with air dates and ratings",
		Example: "  imdbctl episodes \"breaking bad\" --season 5\n  imdbctl episodes tt0903747 --json",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindTitle(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			e, err := a.client.Episodes(a.ctx, id, season, limit)
			if err != nil {
				return err
			}
			return a.emit(e, func(w io.Writer) {
				fmt.Fprintf(w, "%d seasons, %d episodes\n\n", len(e.Seasons), e.Total)
				for _, ep := range e.Episodes {
					fmt.Fprintf(w, "S%02dE%02d  %-11s %s  %s  %s\n", ep.Season, ep.Episode, ep.ID, pad(cut(ep.Title, 40), 40), pad(stars(ep.Rating), 14), ep.Released)
					if flagPosters && ep.Poster != "" {
						fmt.Fprintf(w, "%19s image %s\n", "", ep.Poster)
					}
				}
			})
		}),
	}
	cmd.Flags().IntVarP(&season, "season", "s", 0, "only this season (default all)")
	cmd.Flags().IntVarP(&limit, "limit", "n", 250, "episodes, at most 250")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show episode image links")
	return cmd
}

func reviewsCmd() *cobra.Command {
	var limit int
	var sort, after string
	var asc, full bool
	cmd := &cobra.Command{
		Use:     "reviews ID|LINK|NAME",
		Short:   "User reviews of a title",
		Example: "  imdbctl reviews tt1375666 --sort date -n 5",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindTitle(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			r, err := a.client.Reviews(a.ctx, id, limit, sort, asc, after)
			if err != nil {
				return err
			}
			return a.emit(r, func(w io.Writer) {
				fmt.Fprintf(w, "%d reviews\n", r.Total)
				for _, rv := range r.Reviews {
					score := "–"
					if rv.Rating > 0 {
						score = fmt.Sprintf("%d/10", rv.Rating)
					}
					spoiler := ""
					if rv.Spoiler {
						spoiler = " [spoiler]"
					}
					fmt.Fprintf(w, "\n★ %s  %s%s\n%s · %s · %d found it helpful\n", score, rv.Headline, spoiler, rv.Author, rv.Date, rv.Helpful)
					body := rv.Text
					if !full {
						body = cut(body, 400)
					}
					fmt.Fprintln(w, body)
				}
				nextHint(w, r.Next)
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 10, "reviews, at most 50")
	cmd.Flags().StringVar(&sort, "sort", "helpful", "helpful, date, rating or votes")
	cmd.Flags().BoolVar(&asc, "asc", false, "lowest or oldest first")
	cmd.Flags().BoolVar(&full, "full", false, "whole texts, not the first 400 characters")
	cmd.Flags().StringVar(&after, "after", "", "cursor from the previous page")
	return cmd
}

// download saves each link into dir as name-N.jpg (or name.jpg for one).
func download(a *app, dir, name string, links []string, width int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, link := range links {
		b, mime, err := a.client.FetchImage(a.ctx, imdb.Resize(link, width))
		if err != nil {
			return err
		}
		ext := ".jpg"
		switch mime {
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		}
		file := name
		if len(links) > 1 {
			file = fmt.Sprintf("%s-%03d", name, i+1)
		}
		path := filepath.Join(dir, file+ext)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			return err
		}
		fmt.Fprintln(a.errOut, "saved", path)
	}
	return nil
}

// findAny resolves a title or person: nm… ids and links are people,
// everything else is a title.
func findAny(a *app, s string) (string, error) {
	if id, ok := imdb.NameID(s); ok {
		return id, nil
	}
	return a.client.FindTitle(a.ctx, s)
}

func imagesCmd() *cobra.Command {
	var limit, width int
	var after, dir string
	cmd := &cobra.Command{
		Use:   "images ID|LINK|NAME",
		Short: "Pictures of a title (tt…) or person (nm…): stills, posters, photos",
		Long: "Lists picture links with their size and caption. --download saves them;\n" +
			"--width has IMDb's image server scale them first (the links without it are the originals).",
		Example: "  imdbctl images tt1375666 -n 50\n  imdbctl images nm0634240 --download ./nolan --width 800",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := findAny(a, strings.Join(args, " "))
			if err != nil {
				return err
			}
			p, err := a.client.Images(a.ctx, id, limit, after)
			if err != nil {
				return err
			}
			if width > 0 {
				for i := range p.Images {
					p.Images[i].URL = imdb.Resize(p.Images[i].URL, width)
				}
			}
			if dir != "" {
				links := make([]string, len(p.Images))
				for i, im := range p.Images {
					links[i] = im.URL
				}
				if err := download(a, dir, id, links, 0); err != nil {
					return err
				}
			}
			return a.emit(p, func(w io.Writer) {
				fmt.Fprintf(w, "%d of %d pictures\n\n", len(p.Images), p.Total)
				for _, im := range p.Images {
					fmt.Fprintf(w, "%s\n  %dx%d  %s\n", im.URL, im.Width, im.Height, im.Caption)
				}
				nextHint(w, p.Next)
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "pictures, at most 250")
	cmd.Flags().IntVar(&width, "width", 0, "scale to this width in pixels")
	cmd.Flags().StringVar(&after, "after", "", "cursor from the previous page")
	cmd.Flags().StringVar(&dir, "download", "", "save the pictures into this folder")
	return cmd
}

func posterCmd() *cobra.Command {
	var width int
	var dir string
	cmd := &cobra.Command{
		Use:     "poster ID|LINK|NAME…",
		Short:   "The poster of a title (or a person's photo): the link, or saved with --download",
		Example: "  imdbctl poster inception\n  imdbctl poster tt1375666 tt0133093 --download ./posters --width 600",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			// Several ids, or one name of several words.
			queries := args
			if len(args) > 1 {
				for _, s := range args {
					_, t := imdb.TitleID(s)
					_, n := imdb.NameID(s)
					if !t && !n {
						queries = []string{strings.Join(args, " ")}
						break
					}
				}
			}
			type poster struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				URL   string `json:"url"`
			}
			var out []poster
			for _, q := range queries {
				id, err := findAny(a, q)
				if err != nil {
					return err
				}
				var p poster
				if strings.HasPrefix(id, "nm") {
					n, err := a.client.Name(a.ctx, id, 1)
					if err != nil {
						return err
					}
					p = poster{ID: id, Title: n.Name, URL: n.Photo}
				} else {
					t, err := a.client.Title(a.ctx, id, imdb.TitleOptions{Cast: 1, Keywords: 1})
					if err != nil {
						return err
					}
					p = poster{ID: id, Title: heading(t.TitleCard), URL: t.Poster}
				}
				if p.URL == "" {
					fmt.Fprintf(a.errOut, "%s (%s) has no picture on IMDb\n", p.Title, id)
					continue
				}
				p.URL = imdb.Resize(p.URL, width)
				if dir != "" {
					if err := download(a, dir, id, []string{p.URL}, 0); err != nil {
						return err
					}
				}
				out = append(out, p)
			}
			return a.emit(out, func(w io.Writer) {
				for _, p := range out {
					fmt.Fprintf(w, "%-11s %s\n%11s %s\n", p.ID, p.Title, "", p.URL)
				}
			})
		}),
	}
	cmd.Flags().IntVar(&width, "width", 0, "scale to this width in pixels")
	cmd.Flags().StringVar(&dir, "download", "", "save into this folder as <id>.jpg")
	return cmd
}

func personCmd() *cobra.Command {
	var known int
	cmd := &cobra.Command{
		Use:     "person ID|LINK|NAME",
		Aliases: []string{"name"},
		Short:   "A person: birth, bio, awards, photo and what they are known for",
		Example: "  imdbctl person \"christopher nolan\"\n  imdbctl person nm0000138 --json",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindName(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			n, err := a.client.Name(a.ctx, id, known)
			if err != nil {
				return err
			}
			return a.emit(n, func(w io.Writer) { printName(w, n) })
		}),
	}
	cmd.Flags().IntVar(&known, "known-for", 6, "titles they are known for, at most 50")
	return cmd
}

func creditsCmd() *cobra.Command {
	var limit int
	var as, after string
	cmd := &cobra.Command{
		Use:     "credits ID|LINK|NAME",
		Aliases: []string{"filmography"},
		Short:   "A person's filmography, newest first",
		Example: "  imdbctl credits \"christopher nolan\" --as director\n  imdbctl credits nm0000138 --as actor -n 100",
		Args:    cobra.MinimumNArgs(1),
		RunE: run(func(a *app, args []string) error {
			id, err := a.client.FindName(a.ctx, strings.Join(args, " "))
			if err != nil {
				return err
			}
			f, err := a.client.Filmography(a.ctx, id, as, limit, after)
			if err != nil {
				return err
			}
			return a.emit(f, func(w io.Writer) {
				fmt.Fprintf(w, "%d of %d credits\n\n", len(f.Credits), f.Total)
				for _, c := range f.Credits {
					role := c.Category
					if len(c.Characters) > 0 {
						role += ": " + strings.Join(c.Characters, " / ")
					}
					fmt.Fprintf(w, "%-11s %s  %s  %s\n", c.ID, pad(cut(heading(c.TitleCard), 44), 44), pad(stars(c.Rating), 14), join(c.Type, role))
					if flagPosters && c.Poster != "" {
						fmt.Fprintf(w, "%11s poster %s\n", "", c.Poster)
					}
				}
				nextHint(w, f.Next)
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 50, "credits, at most 250")
	cmd.Flags().StringVar(&as, "as", "", "only this kind: actor, actress, director, writer, producer, composer, …")
	cmd.Flags().StringVar(&after, "after", "", "cursor from the previous page")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show poster links")
	return cmd
}

func chartCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:       "chart [NAME]",
		Short:     "IMDb charts: Top 250, Most Popular, top TV, …",
		Long:      "Charts: " + strings.Join(imdb.ChartNames(), ", ") + ". Default top (the Top 250 movies).",
		Example:   "  imdbctl chart\n  imdbctl chart popular -n 20 --posters\n  imdbctl chart top-tv --json",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: imdb.ChartNames(),
		RunE: run(func(a *app, args []string) error {
			name := "top"
			if len(args) == 1 {
				name = args[0]
			}
			p, err := a.client.Chart(a.ctx, name, limit)
			if err != nil {
				return err
			}
			return a.emit(p, func(w io.Writer) { cards(w, p.Titles, true) })
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 25, "titles, at most 250")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show poster links")
	return cmd
}

func comingCmd() *cobra.Command {
	var limit int
	var tv bool
	var from, after string
	cmd := &cobra.Command{
		Use:     "coming",
		Short:   "Release calendar: films (or --tv) coming out from today",
		Example: "  imdbctl coming\n  imdbctl coming --tv --from 2027-01-01",
		Args:    cobra.NoArgs,
		RunE: run(func(a *app, _ []string) error {
			p, err := a.client.ComingSoon(a.ctx, tv, from, limit, after)
			if err != nil {
				return err
			}
			return a.emit(p, func(w io.Writer) {
				cards(w, p.Titles, false)
				nextHint(w, p.Next)
			})
		}),
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 25, "titles, at most 100")
	cmd.Flags().BoolVar(&tv, "tv", false, "TV instead of films")
	cmd.Flags().StringVar(&from, "from", "", "first release date, YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&after, "after", "", "cursor from the previous page")
	cmd.Flags().BoolVar(&flagPosters, "posters", false, "show poster links")
	return cmd
}

func discoverCmd() *cobra.Command {
	var f imdb.Filter
	var year string
	cmd := &cobra.Command{
		Use:   "discover",
		Short: "Find titles by genre, year, rating, votes, language, country, keyword",
		Long: "IMDb's advanced title search. Genres must all match; types, keywords, languages and\n" +
			"countries match any. Sorts: popularity (default), rating, votes, date, year, title,\n" +
			"runtime, boxoffice, metascore. For the next page pass the same filters with --after.",
		Example: "  imdbctl discover --genre Sci-Fi --type movie --year 2020-2024 --min-rating 8 --min-votes 50000 --sort rating\n" +
			"  imdbctl discover --country MN --sort votes\n" +
			"  imdbctl discover --keyword time-travel --type tvSeries",
		Args: cobra.NoArgs,
		RunE: run(func(a *app, _ []string) error {
			if year != "" {
				from, to, ok := strings.Cut(year, "-")
				if len(year) == 10 || strings.Count(year, "-") > 1 {
					return fmt.Errorf("--year takes YYYY or YYYY-YYYY; use --from/--to for dates")
				}
				f.From, f.To = from, from
				if ok {
					f.To = to
				}
			}
			p, err := a.client.Discover(a.ctx, f)
			if err != nil {
				return err
			}
			return a.emit(p, func(w io.Writer) {
				fmt.Fprintf(w, "%d titles match\n\n", p.Total)
				cards(w, p.Titles, true)
				nextHint(w, p.Next)
			})
		}),
	}
	fl := cmd.Flags()
	fl.StringVar(&f.Title, "title", "", "words in the title")
	fl.StringSliceVar(&f.Genres, "genre", nil, "genre (repeat or comma-separate): Action, Comedy, Drama, Sci-Fi, Horror, …")
	fl.StringSliceVar(&f.Types, "type", nil, "movie, tvSeries, tvMiniSeries, tvMovie, tvSpecial, short, video, videoGame, tvEpisode")
	fl.StringSliceVar(&f.Keywords, "keyword", nil, "IMDb keyword, e.g. time-travel")
	fl.StringSliceVar(&f.Languages, "language", nil, "primary language code: en, ko, ja, mn, …")
	fl.StringSliceVar(&f.Countries, "country", nil, "country of origin code: US, KR, JP, MN, …")
	fl.StringVar(&year, "year", "", "release year or range: 2010 or 2010-2019")
	fl.StringVar(&f.From, "from", "", "released on or after (YYYY or YYYY-MM-DD)")
	fl.StringVar(&f.To, "to", "", "released on or before (YYYY or YYYY-MM-DD)")
	fl.Float64Var(&f.MinRating, "min-rating", 0, "lowest IMDb rating")
	fl.Float64Var(&f.MaxRating, "max-rating", 0, "highest IMDb rating")
	fl.IntVar(&f.MinVotes, "min-votes", 0, "fewest votes")
	fl.StringVar(&f.Sort, "sort", "popularity", "popularity, rating, votes, date, year, title, runtime, boxoffice, metascore")
	fl.BoolVar(&f.Asc, "asc", false, "reverse the sort (worst, oldest or least popular first)")
	fl.IntVarP(&f.Limit, "limit", "n", 25, "titles, at most 250")
	fl.StringVar(&f.After, "after", "", "cursor from the previous page")
	fl.BoolVar(&f.Adult, "adult", false, "include adult titles")
	fl.BoolVar(&flagPosters, "posters", false, "show poster links")
	return cmd
}
