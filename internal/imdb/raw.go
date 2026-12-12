package imdb

import (
	"fmt"
	"strings"
)

// Shapes of IMDb's GraphQL answers. Go's JSON decoder matches field names
// without regard to case, so the fields need no tags.

type rawText struct{ Text string }

type rawPlain struct{ PlainText string }

type rawImage struct {
	URL     string
	Width   int
	Height  int
	Caption *rawPlain
}

type rawDate struct {
	Day, Month, Year *int
	Country          *rawText
}

type rawName struct {
	ID           string
	NameText     *rawText
	PrimaryImage *rawImage
}

type rawTotal struct{ Total int }

type rawPageInfo struct {
	EndCursor   string
	HasNextPage bool
}

type rawCredit struct {
	Name       rawName
	Characters []struct{ Name string }
}

type rawCard struct {
	ID                string
	TitleText         *rawText
	OriginalTitleText *rawText
	TitleType         *struct{ ID, Text string }
	ReleaseYear       *struct{ Year, EndYear *int }
	ReleaseDate       *rawDate
	Runtime           *struct{ Seconds int }
	Certificate       *struct{ Rating string }
	RatingsSummary    *struct {
		AggregateRating *float64
		VoteCount       int
	}
	PrimaryImage *rawImage
	Genres       *struct{ Genres []rawText }
	Plot         *struct{ PlotText *rawPlain }
	Stars        []struct{ Credits []rawCredit }
}

// cardFields is what every list asks of a title.
const cardFields = `
fragment Card on Title {
  id
  titleText { text }
  originalTitleText { text }
  titleType { id text }
  releaseYear { year endYear }
  releaseDate { day month year }
  runtime { seconds }
  certificate { rating }
  ratingsSummary { aggregateRating voteCount }
  primaryImage { url width height }
  genres { genres { text } }
  plot { plotText { plainText } }
  stars: principalCredits(filter: { categories: ["cast"] }) { credits { name { id nameText { text } } } }
}`

func text(t *rawText) string {
	if t == nil {
		return ""
	}
	return strings.TrimSpace(t.Text)
}

func plain(p *rawPlain) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.PlainText)
}

func (d *rawDate) String() string {
	if d == nil || d.Year == nil {
		return ""
	}
	s := fmt.Sprintf("%04d", *d.Year)
	if d.Month != nil {
		s += fmt.Sprintf("-%02d", *d.Month)
		if d.Day != nil {
			s += fmt.Sprintf("-%02d", *d.Day)
		}
	}
	return s
}

func (n rawName) person() Person { return Person{ID: n.ID, Name: text(n.NameText)} }

func (c *rawCard) card() TitleCard {
	t := TitleCard{
		ID:            c.ID,
		Title:         text(c.TitleText),
		OriginalTitle: text(c.OriginalTitleText),
		Released:      c.ReleaseDate.String(),
		URL:           TitleURL(c.ID),
	}
	if t.OriginalTitle == t.Title {
		t.OriginalTitle = ""
	}
	if c.TitleType != nil {
		t.Type, t.TypeID = c.TitleType.Text, c.TitleType.ID
	}
	if y := c.ReleaseYear; y != nil {
		if y.Year != nil {
			t.Year = *y.Year
		}
		if y.EndYear != nil {
			t.EndYear = *y.EndYear
		}
	}
	if c.Runtime != nil {
		t.Runtime = (c.Runtime.Seconds + 30) / 60
	}
	if c.Certificate != nil {
		t.Certificate = c.Certificate.Rating
	}
	if r := c.RatingsSummary; r != nil && r.AggregateRating != nil {
		t.Rating = &Rating{Score: *r.AggregateRating, Votes: r.VoteCount}
	}
	if c.PrimaryImage != nil {
		t.Poster = c.PrimaryImage.URL
	}
	if c.Genres != nil {
		for _, g := range c.Genres.Genres {
			t.Genres = append(t.Genres, g.Text)
		}
	}
	if c.Plot != nil {
		t.Plot = plain(c.Plot.PlotText)
	}
	for _, group := range c.Stars {
		for _, cr := range group.Credits {
			t.Stars = append(t.Stars, cr.Name.person())
		}
	}
	return t
}

func (c rawCredit) characters() []string {
	var out []string
	for _, ch := range c.Characters {
		if ch.Name != "" {
			out = append(out, ch.Name)
		}
	}
	return out
}

func next(p rawPageInfo) string {
	if p.HasNextPage {
		return p.EndCursor
	}
	return ""
}

func awards(wins, noms int, prestige *rawPrestige) *Awards {
	if wins == 0 && noms == 0 {
		return nil
	}
	a := &Awards{Wins: wins, Nominations: noms}
	if p := prestige; p != nil && p.Award != nil && p.Award.Text != "" {
		name := p.Award.Text
		switch {
		case p.Wins > 0:
			a.Highlight = fmt.Sprintf("Won %d %s", p.Wins, plural(name, p.Wins))
		case p.Nominations > 0:
			a.Highlight = fmt.Sprintf("Nominated for %d %s", p.Nominations, plural(name, p.Nominations))
		}
	}
	return a
}

type rawPrestige struct {
	Wins, Nominations int
	Award             *rawText
}

func plural(word string, n int) string {
	if n == 1 || strings.HasSuffix(word, "s") {
		return word
	}
	return word + "s"
}
