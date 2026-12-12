package imdb

import (
	"context"
	"fmt"
	"regexp"
)

const nameQuery = `query Name($id: ID!, $known: Int!) {
  name(id: $id) {
    id
    nameText { text }
    primaryProfessions { category { text } }
    birthDate { date dateComponents { year month day } }
    birthLocation { text }
    deathDate { date dateComponents { year month day } }
    deathLocation { text }
    bio { text { plainText } }
    primaryImage { url width height }
    meterRanking { currentRank }
    prestigiousAwardSummary { wins nominations award { text } }
    wins: awardNominations(first: 0, filter: { wins: WINS_ONLY }) { total }
    nominations: awardNominations(first: 0) { total }
    images(first: 0) { total }
    knownFor(first: $known) {
      edges { node {
        title { ...Card }
        summary { principalCategory { text } principalCharacters { name } }
      } }
    }
  }
}` + cardFields

type rawPersonDate struct {
	Date           string
	DateComponents *rawDate
}

func (d *rawPersonDate) String() string {
	if d == nil {
		return ""
	}
	if d.Date != "" {
		return d.Date
	}
	return d.DateComponents.String()
}

// Name fetches one person by their nm… id.
func (c *Client) Name(ctx context.Context, id string, knownFor int) (*Name, error) {
	if _, ok := NameID(id); !ok {
		return nil, fmt.Errorf("%q is not an IMDb name id (nm…)", id)
	}
	var data struct {
		Name *struct {
			ID                      string
			NameText                *rawText
			PrimaryProfessions      []struct{ Category *rawText }
			BirthDate               *rawPersonDate
			BirthLocation           *rawText
			DeathDate               *rawPersonDate
			DeathLocation           *rawText
			Bio                     *struct{ Text *rawPlain }
			PrimaryImage            *rawImage
			MeterRanking            *struct{ CurrentRank int }
			PrestigiousAwardSummary *rawPrestige
			Wins, Nominations       *rawTotal
			Images                  *rawTotal
			KnownFor                *struct {
				Edges []struct {
					Node struct {
						Title   *rawCard
						Summary *struct {
							PrincipalCategory   *rawText
							PrincipalCharacters []struct{ Name string }
						}
					}
				}
			}
		}
	}
	if err := c.Query(ctx, nameQuery, map[string]any{"id": id, "known": clamp(knownFor, 6, 50)}, &data); err != nil {
		return nil, err
	}
	r := data.Name
	if r == nil || r.NameText == nil {
		return nil, fmt.Errorf("name %s: %w", id, ErrNotFound)
	}
	n := &Name{
		ID:         id,
		Name:       text(r.NameText),
		Born:       r.BirthDate.String(),
		BirthPlace: text(r.BirthLocation),
		Died:       r.DeathDate.String(),
		DeathPlace: text(r.DeathLocation),
		URL:        NameURL(id),
	}
	for _, p := range r.PrimaryProfessions {
		if t := text(p.Category); t != "" {
			n.Professions = append(n.Professions, t)
		}
	}
	if r.Bio != nil {
		n.Bio = plain(r.Bio.Text)
	}
	if r.PrimaryImage != nil {
		n.Photo = r.PrimaryImage.URL
	}
	if r.MeterRanking != nil {
		n.Popularity = r.MeterRanking.CurrentRank
	}
	var wins, noms int
	if r.Wins != nil {
		wins = r.Wins.Total
	}
	if r.Nominations != nil {
		noms = r.Nominations.Total
	}
	n.Awards = awards(wins, noms, r.PrestigiousAwardSummary)
	if r.Images != nil {
		n.ImageCount = r.Images.Total
	}
	if r.KnownFor != nil {
		for _, e := range r.KnownFor.Edges {
			if e.Node.Title == nil {
				continue
			}
			k := KnownFor{TitleCard: e.Node.Title.card()}
			if s := e.Node.Summary; s != nil {
				k.Role = text(s.PrincipalCategory)
				for _, ch := range s.PrincipalCharacters {
					k.Characters = append(k.Characters, ch.Name)
				}
			}
			n.KnownFor = append(n.KnownFor, k)
		}
	}
	return n, nil
}

var category = regexp.MustCompile(`^[a-z_]{2,40}$`)

// Filmography fetches a page of a person's credits, newest first. category
// narrows it (actor, actress, director, writer, producer, composer, …);
// empty means all.
func (c *Client) Filmography(ctx context.Context, id, cat string, limit int, after string) (*Filmography, error) {
	if _, ok := NameID(id); !ok {
		return nil, fmt.Errorf("%q is not an IMDb name id (nm…)", id)
	}
	filter := ""
	if cat != "" {
		if !category.MatchString(cat) {
			return nil, fmt.Errorf("bad credit category %q (e.g. actor, actress, director, writer, producer)", cat)
		}
		filter = `, filter: { categories: ["` + cat + `"] }` // checked above: [a-z_] only
	}
	q := `query Filmography($id: ID!, $first: Int!, $after: ID) {
  name(id: $id) {
    nameText { text }
    credits(first: $first, after: $after` + filter + `) {
      total
      pageInfo { endCursor hasNextPage }
      edges { node {
        category { id text }
        title { ...Card }
        ... on Cast { characters { name } }
      } }
    }
  }
}` + cardFields
	var data struct {
		Name *struct {
			NameText *rawText
			Credits  *struct {
				Total    int
				PageInfo rawPageInfo
				Edges    []struct {
					Node struct {
						Category   *struct{ ID, Text string }
						Title      *rawCard
						Characters []struct{ Name string }
					}
				}
			}
		}
	}
	vars := map[string]any{"id": id, "first": clamp(limit, 50, 250)}
	if after != "" {
		vars["after"] = after
	}
	if err := c.Query(ctx, q, vars, &data); err != nil {
		return nil, err
	}
	if data.Name == nil || data.Name.NameText == nil {
		return nil, fmt.Errorf("name %s: %w", id, ErrNotFound)
	}
	out := &Filmography{NameID: id, Credits: []Credit{}}
	if cr := data.Name.Credits; cr != nil {
		out.Total, out.Next = cr.Total, next(cr.PageInfo)
		for _, e := range cr.Edges {
			if e.Node.Title == nil {
				continue
			}
			k := Credit{TitleCard: e.Node.Title.card()}
			if e.Node.Category != nil {
				k.Category = e.Node.Category.Text
			}
			for _, ch := range e.Node.Characters {
				k.Characters = append(k.Characters, ch.Name)
			}
			out.Credits = append(out.Credits, k)
		}
	}
	return out, nil
}
