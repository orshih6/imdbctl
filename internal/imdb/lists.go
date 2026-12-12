package imdb

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Search finds titles and people by name. kind is "title", "name" or ""
// for both.
func (c *Client) Search(ctx context.Context, query, kind string, limit int) ([]SearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("empty search")
	}
	var types string
	switch kind {
	case "", "all":
		types = "TITLE, NAME"
	case "title":
		types = "TITLE"
	case "name":
		types = "NAME"
	default:
		return nil, fmt.Errorf("unknown search kind %q (title, name or all)", kind)
	}
	q := `query Search($q: String!, $first: Int!) {
  mainSearch(first: $first, options: { searchTerm: $q, type: [` + types + `] }) {
    edges { node { entity {
      __typename
      ... on Title { ...Card }
      ... on Name {
        id nameText { text } primaryImage { url }
        primaryProfessions { category { text } }
        knownFor(first: 1) { edges { node { title { titleText { text } releaseYear { year } } } } }
      }
    } } }
  }
}` + cardFields
	var data struct {
		MainSearch *struct {
			Edges []struct {
				Node struct {
					Entity struct {
						Typename string `json:"__typename"`
						rawCard
						NameText           *rawText
						PrimaryProfessions []struct{ Category *rawText }
						KnownFor           *struct {
							Edges []struct {
								Node struct {
									Title *struct {
										TitleText   *rawText
										ReleaseYear *struct{ Year *int }
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if err := c.Query(ctx, q, map[string]any{"q": query, "first": clamp(limit, 10, 50)}, &data); err != nil {
		return nil, err
	}
	hits := []SearchHit{}
	if data.MainSearch == nil {
		return hits, nil
	}
	for _, e := range data.MainSearch.Edges {
		en := e.Node.Entity
		switch en.Typename {
		case "Title":
			card := en.card()
			hits = append(hits, SearchHit{Kind: "title", Title: &card})
		case "Name":
			n := &NameCard{ID: en.ID, Name: text(en.NameText), URL: NameURL(en.ID)}
			if en.PrimaryImage != nil {
				n.Photo = en.PrimaryImage.URL
			}
			for _, p := range en.PrimaryProfessions {
				if t := text(p.Category); t != "" {
					n.Professions = append(n.Professions, t)
				}
			}
			if k := en.KnownFor; k != nil && len(k.Edges) > 0 && k.Edges[0].Node.Title != nil {
				t := k.Edges[0].Node.Title
				n.KnownFor = text(t.TitleText)
				if t.ReleaseYear != nil && t.ReleaseYear.Year != nil {
					n.KnownFor += fmt.Sprintf(" (%d)", *t.ReleaseYear.Year)
				}
			}
			hits = append(hits, SearchHit{Kind: "name", Name: n})
		}
	}
	return hits, nil
}

// Charts maps the chart names imdbctl accepts to IMDb's.
var Charts = map[string]string{
	"top":           "TOP_RATED_MOVIES",
	"popular":       "MOST_POPULAR_MOVIES",
	"top-tv":        "TOP_RATED_TV_SHOWS",
	"popular-tv":    "MOST_POPULAR_TV_SHOWS",
	"bottom":        "LOWEST_RATED_MOVIES",
	"top-english":   "TOP_RATED_ENGLISH_MOVIES",
	"top-indian":    "TOP_RATED_INDIAN_MOVIES",
	"top-malayalam": "TOP_RATED_MALAYALAM_MOVIES",
	"top-tamil":     "TOP_RATED_TAMIL_MOVIES",
	"top-telugu":    "TOP_RATED_TELUGU_MOVIES",
}

// ChartNames lists Charts' keys in order.
func ChartNames() []string {
	names := make([]string, 0, len(Charts))
	for k := range Charts {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Chart fetches one of IMDb's charts (Top 250, Most Popular, …) in rank order.
func (c *Client) Chart(ctx context.Context, name string, limit int) (*TitlePage, error) {
	kind, ok := Charts[name]
	if !ok {
		return nil, fmt.Errorf("unknown chart %q (%s)", name, strings.Join(ChartNames(), ", "))
	}
	q := `query Chart($first: Int!) {
  chartTitles(first: $first, chart: { chartType: ` + kind + ` }) {
    total
    edges { currentRank node { ...Card } }
  }
}` + cardFields
	var data struct {
		ChartTitles *struct {
			Total int
			Edges []struct {
				CurrentRank int
				Node        rawCard
			}
		}
	}
	if err := c.Query(ctx, q, map[string]any{"first": clamp(limit, 25, 250)}, &data); err != nil {
		return nil, err
	}
	p := &TitlePage{Titles: []TitleCard{}}
	if data.ChartTitles != nil {
		p.Total = data.ChartTitles.Total
		for _, e := range data.ChartTitles.Edges {
			card := e.Node.card()
			card.Rank = e.CurrentRank
			p.Titles = append(p.Titles, card)
		}
	}
	return p, nil
}

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ComingSoon lists titles releasing on or after from (YYYY-MM-DD; today when
// empty), soonest first. tv picks TV instead of films.
func (c *Client) ComingSoon(ctx context.Context, tv bool, from string, limit int, after string) (*TitlePage, error) {
	if from == "" {
		from = time.Now().Format("2006-01-02")
	}
	if !isoDate.MatchString(from) {
		return nil, fmt.Errorf("date %q is not YYYY-MM-DD", from)
	}
	kind := "MOVIE"
	if tv {
		kind = "TV"
	}
	q := `query ComingSoon($from: Date!, $first: Int!, $after: ID) {
  comingSoon(first: $first, after: $after, comingSoonType: ` + kind + `, releasingOnOrAfter: $from) {
    pageInfo { endCursor hasNextPage }
    edges { node { ...Card } }
  }
}` + cardFields
	var data struct {
		ComingSoon *struct {
			PageInfo rawPageInfo
			Edges    []struct{ Node rawCard }
		}
	}
	vars := map[string]any{"from": from, "first": clamp(limit, 25, 100)}
	if after != "" {
		vars["after"] = after
	}
	if err := c.Query(ctx, q, vars, &data); err != nil {
		return nil, err
	}
	p := &TitlePage{Titles: []TitleCard{}}
	if data.ComingSoon != nil {
		p.Next = next(data.ComingSoon.PageInfo)
		for _, e := range data.ComingSoon.Edges {
			p.Titles = append(p.Titles, e.Node.card())
		}
	}
	return p, nil
}

// Filter narrows a discover search (IMDb's advanced title search).
type Filter struct {
	Title     string   // words in the title
	Genres    []string // all of them: Action, Comedy, Sci-Fi, …
	Types     []string // any of them: movie, tvSeries, tvMiniSeries, tvMovie, short, tvEpisode, video, videoGame, …
	Keywords  []string // any of them, e.g. time-travel
	Languages []string // any primary language, ISO 639 code: en, ko, mn, …
	Countries []string // any country of origin, ISO 3166 code: US, KR, MN, …
	From, To  string   // release dates, YYYY or YYYY-MM-DD
	MinRating float64
	MaxRating float64
	MinVotes  int
	Sort      string // see DiscoverSorts; popularity when empty
	Asc       bool
	Limit     int
	After     string
	Adult     bool // include adult titles (left out by default)
}

// DiscoverSorts maps the sort names imdbctl accepts to IMDb's.
var DiscoverSorts = map[string]string{
	"popularity": "POPULARITY",
	"rating":     "USER_RATING",
	"votes":      "USER_RATING_COUNT",
	"date":       "RELEASE_DATE",
	"year":       "YEAR",
	"title":      "TITLE_REGIONAL",
	"runtime":    "RUNTIME",
	"boxoffice":  "BOX_OFFICE_GROSS_DOMESTIC",
	"metascore":  "METACRITIC_SCORE",
}

func dateBound(s string, end bool) (string, error) {
	switch {
	case s == "":
		return "", nil
	case isoDate.MatchString(s):
		return s, nil
	case regexp.MustCompile(`^\d{4}$`).MatchString(s):
		if end {
			return s + "-12-31", nil
		}
		return s + "-01-01", nil
	}
	return "", fmt.Errorf("date %q is not YYYY or YYYY-MM-DD", s)
}

// Constraints builds IMDb's constraint object; it goes to the API as a variable.
func (f Filter) Constraints() (map[string]any, error) {
	c := map[string]any{}
	if t := strings.TrimSpace(f.Title); t != "" {
		c["titleTextConstraint"] = map[string]any{"searchTerm": t}
	}
	if len(f.Genres) > 0 {
		c["genreConstraint"] = map[string]any{"allGenreIds": f.Genres}
	}
	if len(f.Types) > 0 {
		c["titleTypeConstraint"] = map[string]any{"anyTitleTypeIds": f.Types}
	}
	if len(f.Keywords) > 0 {
		c["keywordConstraint"] = map[string]any{"anyKeywords": f.Keywords}
	}
	if len(f.Languages) > 0 {
		c["languageConstraint"] = map[string]any{"anyPrimaryLanguages": f.Languages}
	}
	if len(f.Countries) > 0 {
		up := make([]string, len(f.Countries))
		for i, x := range f.Countries {
			up[i] = strings.ToUpper(x)
		}
		c["originCountryConstraint"] = map[string]any{"anyPrimaryCountries": up}
	}
	from, err := dateBound(f.From, false)
	if err != nil {
		return nil, err
	}
	to, err := dateBound(f.To, true)
	if err != nil {
		return nil, err
	}
	if from != "" || to != "" {
		r := map[string]any{}
		if from != "" {
			r["start"] = from
		}
		if to != "" {
			r["end"] = to
		}
		c["releaseDateConstraint"] = map[string]any{"releaseDateRange": r}
	}
	if f.MinRating > 0 || f.MaxRating > 0 || f.MinVotes > 0 {
		u := map[string]any{}
		if f.MinRating > 0 || f.MaxRating > 0 {
			r := map[string]any{}
			if f.MinRating > 0 {
				r["min"] = f.MinRating
			}
			if f.MaxRating > 0 {
				r["max"] = f.MaxRating
			}
			u["aggregateRatingRange"] = r
		}
		if f.MinVotes > 0 {
			u["ratingsCountRange"] = map[string]any{"min": f.MinVotes}
		}
		c["userRatingsConstraint"] = u
	}
	if !f.Adult {
		c["explicitContentConstraint"] = map[string]any{"explicitContentFilter": "EXCLUDE_ADULT"}
	}
	return c, nil
}

// Discover runs IMDb's advanced title search.
func (c *Client) Discover(ctx context.Context, f Filter) (*TitlePage, error) {
	sortName := f.Sort
	if sortName == "" {
		sortName = "popularity"
	}
	by, ok := DiscoverSorts[sortName]
	if !ok {
		names := make([]string, 0, len(DiscoverSorts))
		for k := range DiscoverSorts {
			names = append(names, k)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("unknown sort %q (%s)", sortName, strings.Join(names, ", "))
	}
	// Popularity ranks 1 first; everything else reads best biggest first.
	order := "DESC"
	if (by == "POPULARITY" || by == "TITLE_REGIONAL") != f.Asc {
		order = "ASC"
	}
	cons, err := f.Constraints()
	if err != nil {
		return nil, err
	}
	q := `query Discover($c: AdvancedTitleSearchConstraints, $first: Int!, $after: String) {
  advancedTitleSearch(first: $first, after: $after, constraints: $c, sort: { sortBy: ` + by + `, sortOrder: ` + order + ` }) {
    total
    pageInfo { endCursor hasNextPage }
    edges { node { title { ...Card } } }
  }
}` + cardFields
	var data struct {
		AdvancedTitleSearch *struct {
			Total    int
			PageInfo rawPageInfo
			Edges    []struct {
				Node struct{ Title *rawCard }
			}
		}
	}
	vars := map[string]any{"c": cons, "first": clamp(f.Limit, 25, 250)}
	if f.After != "" {
		vars["after"] = f.After
	}
	if err := c.Query(ctx, q, vars, &data); err != nil {
		return nil, err
	}
	p := &TitlePage{Titles: []TitleCard{}}
	if s := data.AdvancedTitleSearch; s != nil {
		p.Total, p.Next = s.Total, next(s.PageInfo)
		for _, e := range s.Edges {
			if e.Node.Title != nil {
				p.Titles = append(p.Titles, e.Node.Title.card())
			}
		}
	}
	return p, nil
}

// FindTitle resolves an id, an IMDb link or a name to a title id: a name is
// searched and the first title found is taken.
func (c *Client) FindTitle(ctx context.Context, s string) (string, error) {
	if id, ok := TitleID(s); ok {
		return id, nil
	}
	hits, err := c.Search(ctx, s, "title", 1)
	if err != nil {
		return "", err
	}
	if len(hits) == 0 || hits[0].Title == nil {
		return "", fmt.Errorf("no title matches %q: %w", s, ErrNotFound)
	}
	return hits[0].Title.ID, nil
}

// FindName resolves an id, an IMDb link or a name to a person's id.
func (c *Client) FindName(ctx context.Context, s string) (string, error) {
	if id, ok := NameID(s); ok {
		return id, nil
	}
	hits, err := c.Search(ctx, s, "name", 1)
	if err != nil {
		return "", err
	}
	if len(hits) == 0 || hits[0].Name == nil {
		return "", fmt.Errorf("no person matches %q: %w", s, ErrNotFound)
	}
	return hits[0].Name.ID, nil
}
