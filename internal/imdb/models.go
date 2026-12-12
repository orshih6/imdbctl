package imdb

import (
	"fmt"
	"strings"
)

// Rating is IMDb's user rating: the weighted average out of 10 and the vote count.
type Rating struct {
	Score float64 `json:"score"`
	Votes int     `json:"votes"`
}

// Person is a name with its IMDb id.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Image is a picture on IMDb's image server.
type Image struct {
	URL     string `json:"url"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Caption string `json:"caption,omitempty"`
}

// Money is an amount in a currency (box office, budget).
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func (m *Money) String() string {
	if m == nil {
		return ""
	}
	n := fmt.Sprint(m.Amount)
	var b strings.Builder
	for i, r := range n {
		if i > 0 && (len(n)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if m.Currency == "USD" {
		return "$" + b.String()
	}
	return b.String() + " " + m.Currency
}

// TitleCard is what a list shows of a title: enough to choose one.
type TitleCard struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"original_title,omitempty"`
	Type          string   `json:"type,omitempty"`    // Movie, TV Series, …
	TypeID        string   `json:"type_id,omitempty"` // movie, tvSeries, …
	Year          int      `json:"year,omitempty"`
	EndYear       int      `json:"end_year,omitempty"`
	Released      string   `json:"released,omitempty"` // YYYY-MM-DD, or less when IMDb knows less
	Runtime       int      `json:"runtime_minutes,omitempty"`
	Certificate   string   `json:"certificate,omitempty"`
	Rating        *Rating  `json:"rating,omitempty"`
	Genres        []string `json:"genres,omitempty"`
	Plot          string   `json:"plot,omitempty"`
	Stars         []Person `json:"stars,omitempty"`
	Poster        string   `json:"poster,omitempty"`
	URL           string   `json:"url"`
	Rank          int      `json:"rank,omitempty"` // place in a chart
}

// CastMember is one actor in a title's cast.
type CastMember struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Characters []string `json:"characters,omitempty"`
	Photo      string   `json:"photo,omitempty"`
}

// Awards counts a title's or person's award wins and nominations.
type Awards struct {
	Wins        int    `json:"wins"`
	Nominations int    `json:"nominations"`
	Highlight   string `json:"highlight,omitempty"` // e.g. "Won 4 Oscars"
}

// EpisodeOf places an episode in its series.
type EpisodeOf struct {
	SeriesID    string `json:"series_id"`
	SeriesTitle string `json:"series_title"`
	Season      int    `json:"season,omitempty"`
	Episode     int    `json:"episode,omitempty"`
}

// Title is everything imdbctl shows about one title.
type Title struct {
	TitleCard
	ReleaseCountry string       `json:"release_country,omitempty"`
	Metascore      int          `json:"metascore,omitempty"`
	Popularity     int          `json:"popularity_rank,omitempty"`
	Countries      []string     `json:"countries,omitempty"`
	Languages      []string     `json:"languages,omitempty"`
	Directors      []Person     `json:"directors,omitempty"`
	Writers        []Person     `json:"writers,omitempty"`
	Creators       []Person     `json:"creators,omitempty"`
	Cast           []CastMember `json:"cast,omitempty"`
	CastTotal      int          `json:"cast_total,omitempty"`
	Awards         *Awards      `json:"awards,omitempty"`
	Budget         *Money       `json:"budget,omitempty"`
	GrossWorldwide *Money       `json:"gross_worldwide,omitempty"`
	GrossDomestic  *Money       `json:"gross_us_canada,omitempty"`
	Keywords       []string     `json:"keywords,omitempty"`
	Seasons        []int        `json:"seasons,omitempty"`
	EpisodeCount   int          `json:"episode_count,omitempty"`
	ImageCount     int          `json:"image_count,omitempty"`
	Trailer        string       `json:"trailer,omitempty"`
	EpisodeOf      *EpisodeOf   `json:"episode_of,omitempty"`
}

// Episode is one episode of a series.
type Episode struct {
	TitleCard
	Season  int `json:"season,omitempty"`
	Episode int `json:"episode,omitempty"`
}

// Episodes is a series' season list and the episodes asked for.
type Episodes struct {
	SeriesID string    `json:"series_id"`
	Seasons  []int     `json:"seasons"`
	Total    int       `json:"total"` // all episodes of the series
	Episodes []Episode `json:"episodes"`
}

// NameCard is what a list shows of a person.
type NameCard struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Professions []string `json:"professions,omitempty"`
	KnownFor    string   `json:"known_for,omitempty"`
	Photo       string   `json:"photo,omitempty"`
	URL         string   `json:"url"`
}

// KnownFor is a title a person is known for and what they did in it.
type KnownFor struct {
	TitleCard
	Role       string   `json:"role,omitempty"`
	Characters []string `json:"characters,omitempty"`
}

// Name is everything imdbctl shows about one person.
type Name struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Professions []string   `json:"professions,omitempty"`
	Born        string     `json:"born,omitempty"`
	BirthPlace  string     `json:"birth_place,omitempty"`
	Died        string     `json:"died,omitempty"`
	DeathPlace  string     `json:"death_place,omitempty"`
	Bio         string     `json:"bio,omitempty"`
	Photo       string     `json:"photo,omitempty"`
	Popularity  int        `json:"popularity_rank,omitempty"`
	Awards      *Awards    `json:"awards,omitempty"`
	KnownFor    []KnownFor `json:"known_for,omitempty"`
	ImageCount  int        `json:"image_count,omitempty"`
	URL         string     `json:"url"`
}

// Credit is one title in a person's filmography.
type Credit struct {
	TitleCard
	Category   string   `json:"category"`
	Characters []string `json:"characters,omitempty"`
}

// Filmography is a page of a person's credits.
type Filmography struct {
	NameID  string   `json:"name_id"`
	Total   int      `json:"total"`
	Credits []Credit `json:"credits"`
	Next    string   `json:"next,omitempty"` // cursor for the following page
}

// SearchHit is a title or a person found by a search.
type SearchHit struct {
	Kind  string     `json:"kind"` // title or name
	Title *TitleCard `json:"title,omitempty"`
	Name  *NameCard  `json:"name,omitempty"`
}

// TitlePage is a page of titles from a chart, a discover search or the
// release calendar.
type TitlePage struct {
	Total  int         `json:"total,omitempty"`
	Titles []TitleCard `json:"titles"`
	Next   string      `json:"next,omitempty"`
}

// Review is a user review.
type Review struct {
	Author    string `json:"author"`
	Rating    int    `json:"rating,omitempty"` // out of 10
	Headline  string `json:"headline,omitempty"`
	Text      string `json:"text"`
	Date      string `json:"date,omitempty"`
	Spoiler   bool   `json:"spoiler,omitempty"`
	Helpful   int    `json:"helpful_votes,omitempty"`
	Unhelpful int    `json:"unhelpful_votes,omitempty"`
}

// Reviews is a page of a title's user reviews.
type Reviews struct {
	TitleID string   `json:"title_id"`
	Total   int      `json:"total"`
	Reviews []Review `json:"reviews"`
	Next    string   `json:"next,omitempty"`
}

// Images is a page of a title's or person's pictures.
type Images struct {
	ID     string  `json:"id"`
	Total  int     `json:"total"`
	Images []Image `json:"images"`
	Next   string  `json:"next,omitempty"`
}
