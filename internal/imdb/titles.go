package imdb

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// clamp keeps a page size within what IMDb serves at once.
func clamp(n, def, most int) int {
	switch {
	case n <= 0:
		return def
	case n > most:
		return most
	}
	return n
}

// TitleOptions says how much of a title to fetch.
type TitleOptions struct {
	Cast     int // cast members, default 15
	Keywords int // keywords, default 10
}

const titleQuery = `query Title($id: ID!, $cast: Int!, $keywords: Int!) {
  title(id: $id) {
    ...Card
    releaseDate { day month year country { text } }
    metacritic { metascore { score } }
    meterRanking { currentRank }
    countriesOfOrigin { countries { text } }
    spokenLanguages { spokenLanguages { text } }
    principal: principalCredits { category { id text } credits { name { id nameText { text } } } }
    credits(first: $cast, filter: { categories: ["cast"] }) {
      total
      edges { node { name { id nameText { text } primaryImage { url } } ... on Cast { characters { name } } } }
    }
    prestigiousAwardSummary { wins nominations award { text } }
    wins: awardNominations(first: 0, filter: { wins: WINS_ONLY }) { total }
    nominations: awardNominations(first: 0) { total }
    productionBudget { budget { amount currency } }
    worldwide: lifetimeGross(boxOfficeArea: WORLDWIDE) { total { amount currency } }
    domestic: lifetimeGross(boxOfficeArea: DOMESTIC) { total { amount currency } }
    keywords(first: $keywords) { edges { node { text } } }
    episodes { seasons { number } episodes(first: 0) { total } }
    images(first: 0) { total }
    latestTrailer { id }
    series { series { id titleText { text } } episodeNumber { seasonNumber episodeNumber } }
  }
}` + cardFields

type rawMoney struct {
	Amount   int64
	Currency string
}

func (m *rawMoney) money() *Money {
	if m == nil || m.Amount == 0 {
		return nil
	}
	return &Money{Amount: m.Amount, Currency: m.Currency}
}

type rawTitle struct {
	rawCard
	Metacritic *struct {
		Metascore *struct{ Score int }
	}
	MeterRanking      *struct{ CurrentRank int }
	CountriesOfOrigin *struct{ Countries []rawText }
	SpokenLanguages   *struct{ SpokenLanguages []rawText }
	Principal         []struct {
		Category *struct{ ID, Text string }
		Credits  []rawCredit
	}
	Credits *struct {
		Total int
		Edges []struct{ Node rawCredit }
	}
	PrestigiousAwardSummary *rawPrestige
	Wins, Nominations       *rawTotal
	ProductionBudget        *struct{ Budget *rawMoney }
	Worldwide, Domestic     *struct{ Total *rawMoney }
	Keywords                *struct {
		Edges []struct{ Node rawText }
	}
	Episodes *struct {
		Seasons  []struct{ Number int }
		Episodes *rawTotal
	}
	Images        *rawTotal
	LatestTrailer *struct{ ID string }
	Series        *struct {
		Series *struct {
			ID        string
			TitleText *rawText
		}
		EpisodeNumber *struct{ SeasonNumber, EpisodeNumber int }
	}
}

// Title fetches one title by its tt… id.
func (c *Client) Title(ctx context.Context, id string, opts TitleOptions) (*Title, error) {
	if _, ok := TitleID(id); !ok {
		return nil, fmt.Errorf("%q is not an IMDb title id (tt…)", id)
	}
	var data struct{ Title *rawTitle }
	vars := map[string]any{"id": id, "cast": clamp(opts.Cast, 15, 250), "keywords": clamp(opts.Keywords, 10, 100)}
	if err := c.Query(ctx, titleQuery, vars, &data); err != nil {
		return nil, err
	}
	r := data.Title
	if r == nil || r.TitleText == nil {
		return nil, fmt.Errorf("title %s: %w", id, ErrNotFound)
	}
	t := &Title{TitleCard: r.card()}
	if r.ReleaseDate != nil {
		t.ReleaseCountry = text(r.ReleaseDate.Country)
	}
	if r.Metacritic != nil && r.Metacritic.Metascore != nil {
		t.Metascore = r.Metacritic.Metascore.Score
	}
	if r.MeterRanking != nil {
		t.Popularity = r.MeterRanking.CurrentRank
	}
	if r.CountriesOfOrigin != nil {
		for _, x := range r.CountriesOfOrigin.Countries {
			t.Countries = append(t.Countries, x.Text)
		}
	}
	if r.SpokenLanguages != nil {
		for _, x := range r.SpokenLanguages.SpokenLanguages {
			t.Languages = append(t.Languages, x.Text)
		}
	}
	for _, p := range r.Principal {
		if p.Category == nil {
			continue
		}
		var people []Person
		for _, cr := range p.Credits {
			people = append(people, cr.Name.person())
		}
		switch strings.ToLower(strings.TrimSuffix(p.Category.Text, "s")) {
		case "director":
			t.Directors = people
		case "writer":
			t.Writers = people
		case "creator":
			t.Creators = people
		}
	}
	if r.Credits != nil {
		t.CastTotal = r.Credits.Total
		for _, e := range r.Credits.Edges {
			m := CastMember{ID: e.Node.Name.ID, Name: text(e.Node.Name.NameText), Characters: e.Node.characters()}
			if e.Node.Name.PrimaryImage != nil {
				m.Photo = e.Node.Name.PrimaryImage.URL
			}
			t.Cast = append(t.Cast, m)
		}
	}
	var wins, noms int
	if r.Wins != nil {
		wins = r.Wins.Total
	}
	if r.Nominations != nil {
		noms = r.Nominations.Total
	}
	t.Awards = awards(wins, noms, r.PrestigiousAwardSummary)
	if r.ProductionBudget != nil {
		t.Budget = r.ProductionBudget.Budget.money()
	}
	if r.Worldwide != nil {
		t.GrossWorldwide = r.Worldwide.Total.money()
	}
	if r.Domestic != nil {
		t.GrossDomestic = r.Domestic.Total.money()
	}
	if r.Keywords != nil {
		for _, e := range r.Keywords.Edges {
			t.Keywords = append(t.Keywords, e.Node.Text)
		}
	}
	if r.Episodes != nil {
		for _, s := range r.Episodes.Seasons {
			t.Seasons = append(t.Seasons, s.Number)
		}
		if r.Episodes.Episodes != nil {
			t.EpisodeCount = r.Episodes.Episodes.Total
		}
	}
	if r.Images != nil {
		t.ImageCount = r.Images.Total
	}
	if r.LatestTrailer != nil && r.LatestTrailer.ID != "" {
		t.Trailer = VideoURL(r.LatestTrailer.ID)
	}
	if s := r.Series; s != nil && s.Series != nil {
		t.EpisodeOf = &EpisodeOf{SeriesID: s.Series.ID, SeriesTitle: text(s.Series.TitleText)}
		if s.EpisodeNumber != nil {
			t.EpisodeOf.Season, t.EpisodeOf.Episode = s.EpisodeNumber.SeasonNumber, s.EpisodeNumber.EpisodeNumber
		}
	}
	return t, nil
}

const castQuery = `query Cast($id: ID!, $first: Int!, $after: ID) {
  title(id: $id) {
    titleText { text }
    credits(first: $first, after: $after, filter: { categories: ["cast"] }) {
      total
      pageInfo { endCursor hasNextPage }
      edges { node { name { id nameText { text } primaryImage { url } } ... on Cast { characters { name } } } }
    }
  }
}`

// CastPage is a page of a title's cast.
type CastPage struct {
	TitleID string       `json:"title_id"`
	Title   string       `json:"title"`
	Total   int          `json:"total"`
	Cast    []CastMember `json:"cast"`
	Next    string       `json:"next,omitempty"`
}

// Cast fetches a page of a title's full cast, in billing order.
func (c *Client) Cast(ctx context.Context, id string, limit int, after string) (*CastPage, error) {
	var data struct {
		Title *struct {
			TitleText *rawText
			Credits   *struct {
				Total    int
				PageInfo rawPageInfo
				Edges    []struct{ Node rawCredit }
			}
		}
	}
	vars := map[string]any{"id": id, "first": clamp(limit, 50, 250)}
	if after != "" {
		vars["after"] = after
	}
	if err := c.Query(ctx, castQuery, vars, &data); err != nil {
		return nil, err
	}
	if data.Title == nil || data.Title.TitleText == nil {
		return nil, fmt.Errorf("title %s: %w", id, ErrNotFound)
	}
	p := &CastPage{TitleID: id, Title: text(data.Title.TitleText), Cast: []CastMember{}}
	if cr := data.Title.Credits; cr != nil {
		p.Total, p.Next = cr.Total, next(cr.PageInfo)
		for _, e := range cr.Edges {
			m := CastMember{ID: e.Node.Name.ID, Name: text(e.Node.Name.NameText), Characters: e.Node.characters()}
			if e.Node.Name.PrimaryImage != nil {
				m.Photo = e.Node.Name.PrimaryImage.URL
			}
			p.Cast = append(p.Cast, m)
		}
	}
	return p, nil
}

// Episodes fetches a series' episodes: one season, or all when season is 0.
func (c *Client) Episodes(ctx context.Context, id string, season, limit int) (*Episodes, error) {
	filter := ""
	if season > 0 {
		// An int formatted here, never user text.
		filter = `, filter: { includeSeasons: ["` + strconv.Itoa(season) + `"] }`
	}
	q := `query Episodes($id: ID!, $first: Int!) {
  title(id: $id) {
    titleText { text }
    episodes {
      seasons { number }
      all: episodes(first: 0) { total }
      episodes(first: $first` + filter + `, sort: { by: EPISODE_THEN_RELEASE, order: ASC }) {
        edges { node { ...Card series { episodeNumber { seasonNumber episodeNumber } } } }
      }
    }
  }
}` + cardFields
	var data struct {
		Title *struct {
			TitleText *rawText
			Episodes  *struct {
				Seasons  []struct{ Number int }
				All      *rawTotal
				Episodes *struct {
					Edges []struct {
						Node struct {
							rawCard
							Series *struct {
								EpisodeNumber *struct{ SeasonNumber, EpisodeNumber int }
							}
						}
					}
				}
			}
		}
	}
	if err := c.Query(ctx, q, map[string]any{"id": id, "first": clamp(limit, 250, 250)}, &data); err != nil {
		return nil, err
	}
	if data.Title == nil || data.Title.TitleText == nil {
		return nil, fmt.Errorf("title %s: %w", id, ErrNotFound)
	}
	eps := data.Title.Episodes
	if eps == nil {
		return nil, fmt.Errorf("%s (%s) is not a series", text(data.Title.TitleText), id)
	}
	out := &Episodes{SeriesID: id, Seasons: []int{}, Episodes: []Episode{}}
	for _, s := range eps.Seasons {
		out.Seasons = append(out.Seasons, s.Number)
	}
	if eps.All != nil {
		out.Total = eps.All.Total
	}
	if eps.Episodes != nil {
		for _, e := range eps.Episodes.Edges {
			ep := Episode{TitleCard: e.Node.card()}
			if s := e.Node.Series; s != nil && s.EpisodeNumber != nil {
				ep.Season, ep.Episode = s.EpisodeNumber.SeasonNumber, s.EpisodeNumber.EpisodeNumber
			}
			out.Episodes = append(out.Episodes, ep)
		}
	}
	return out, nil
}

// ReviewSorts maps the sort names imdbctl accepts to IMDb's.
var ReviewSorts = map[string]string{
	"helpful": "HELPFULNESS_SCORE",
	"date":    "SUBMISSION_DATE",
	"rating":  "USER_RATING",
	"votes":   "TOTAL_VOTES",
}

// Reviews fetches a page of a title's user reviews, most helpful first by default.
func (c *Client) Reviews(ctx context.Context, id string, limit int, sort string, asc bool, after string) (*Reviews, error) {
	if sort == "" {
		sort = "helpful"
	}
	by, ok := ReviewSorts[sort]
	if !ok {
		return nil, fmt.Errorf("unknown review sort %q (helpful, date, rating, votes)", sort)
	}
	order := "DESC"
	if asc {
		order = "ASC"
	}
	q := `query Reviews($id: ID!, $first: Int!, $after: ID) {
  title(id: $id) {
    titleText { text }
    reviews(first: $first, after: $after, sort: { by: ` + by + `, order: ` + order + ` }) {
      total
      pageInfo { endCursor hasNextPage }
      edges { node {
        author { nickName } authorRating summary { originalText }
        text { originalText { plainText } } submissionDate spoiler
        helpfulness { upVotes downVotes }
      } }
    }
  }
}`
	var data struct {
		Title *struct {
			TitleText *rawText
			Reviews   *struct {
				Total    int
				PageInfo rawPageInfo
				Edges    []struct {
					Node struct {
						Author         *struct{ NickName string }
						AuthorRating   int
						Summary        *struct{ OriginalText string }
						Text           *struct{ OriginalText *rawPlain }
						SubmissionDate string
						Spoiler        bool
						Helpfulness    *struct{ UpVotes, DownVotes int }
					}
				}
			}
		}
	}
	vars := map[string]any{"id": id, "first": clamp(limit, 10, 50)}
	if after != "" {
		vars["after"] = after
	}
	if err := c.Query(ctx, q, vars, &data); err != nil {
		return nil, err
	}
	if data.Title == nil || data.Title.TitleText == nil {
		return nil, fmt.Errorf("title %s: %w", id, ErrNotFound)
	}
	out := &Reviews{TitleID: id, Reviews: []Review{}}
	if rv := data.Title.Reviews; rv != nil {
		out.Total, out.Next = rv.Total, next(rv.PageInfo)
		for _, e := range rv.Edges {
			n := e.Node
			r := Review{Rating: n.AuthorRating, Date: n.SubmissionDate, Spoiler: n.Spoiler}
			if n.Author != nil {
				r.Author = n.Author.NickName
			}
			if n.Summary != nil {
				r.Headline = strings.TrimSpace(n.Summary.OriginalText)
			}
			if n.Text != nil {
				r.Text = plain(n.Text.OriginalText)
			}
			if n.Helpfulness != nil {
				r.Helpful, r.Unhelpful = n.Helpfulness.UpVotes, n.Helpfulness.DownVotes
			}
			out.Reviews = append(out.Reviews, r)
		}
	}
	return out, nil
}

// Images fetches a page of pictures of a title (tt…) or a person (nm…).
func (c *Client) Images(ctx context.Context, id string, limit int, after string) (*Images, error) {
	field := "title"
	if _, ok := NameID(id); ok {
		field = "name"
	} else if _, ok := TitleID(id); !ok {
		return nil, fmt.Errorf("%q is not an IMDb id (tt… or nm…)", id)
	}
	q := `query Images($id: ID!, $first: Int!, $after: ID) {
  item: ` + field + `(id: $id) {
    id
    images(first: $first, after: $after) {
      total
      pageInfo { endCursor hasNextPage }
      edges { node { url width height caption { plainText } } }
    }
  }
}`
	var data struct {
		Item *struct {
			ID     string
			Images *struct {
				Total    int
				PageInfo rawPageInfo
				Edges    []struct{ Node rawImage }
			}
		}
	}
	vars := map[string]any{"id": id, "first": clamp(limit, 20, 250)}
	if after != "" {
		vars["after"] = after
	}
	if err := c.Query(ctx, q, vars, &data); err != nil {
		return nil, err
	}
	if data.Item == nil || data.Item.Images == nil {
		return nil, fmt.Errorf("%s: %w", id, ErrNotFound)
	}
	out := &Images{ID: id, Total: data.Item.Images.Total, Next: next(data.Item.Images.PageInfo), Images: []Image{}}
	for _, e := range data.Item.Images.Edges {
		out.Images = append(out.Images, Image{URL: e.Node.URL, Width: e.Node.Width, Height: e.Node.Height, Caption: plain(e.Node.Caption)})
	}
	return out, nil
}
