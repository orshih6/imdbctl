package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/orshih6/imdbctl/internal/imdb"
)

// flagPosters adds each title's poster link under it in lists.
var flagPosters bool

func votes(n int) string {
	switch {
	case n >= 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e6)) + "M"
	case n >= 1_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e3)) + "K"
	}
	return fmt.Sprint(n)
}

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

func stars(r *imdb.Rating) string {
	if r == nil {
		return "★ –"
	}
	return fmt.Sprintf("★ %.1f (%s)", r.Score, votes(r.Votes))
}

func fmtRuntime(min int) string {
	switch {
	case min <= 0:
		return ""
	case min < 60:
		return fmt.Sprintf("%dm", min)
	case min%60 == 0:
		return fmt.Sprintf("%dh", min/60)
	}
	return fmt.Sprintf("%dh %dm", min/60, min%60)
}

func years(t imdb.TitleCard) string {
	switch {
	case t.Year == 0:
		return ""
	case t.EndYear != 0 && t.EndYear != t.Year:
		return fmt.Sprintf("%d–%d", t.Year, t.EndYear)
	case t.TypeID == "tvSeries" && t.EndYear == 0:
		return fmt.Sprintf("%d–", t.Year)
	}
	return fmt.Sprint(t.Year)
}

func names(ps []imdb.Person) string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return strings.Join(out, ", ")
}

func join(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " · ")
}

func pad(s string, n int) string {
	if w := utf8.RuneCountInString(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func line(w io.Writer, label, value string) {
	if value != "" {
		fmt.Fprintf(w, "%-11s %s\n", label, value)
	}
}

func heading(t imdb.TitleCard) string {
	s := t.Title
	if y := years(t); y != "" {
		s += " (" + y + ")"
	}
	return s
}

// cardLine prints one title in a list.
func cardLine(w io.Writer, prefix string, t imdb.TitleCard) {
	fmt.Fprintf(w, "%s%-11s %s  %s  %s\n", prefix, t.ID, pad(cut(heading(t), 48), 48), pad(stars(t.Rating), 14),
		join(t.Type, strings.Join(t.Genres, ", "), t.Released))
	if flagPosters && t.Poster != "" {
		fmt.Fprintf(w, "%s%11s poster %s\n", strings.Repeat(" ", len(prefix)), "", t.Poster)
	}
}

func cards(w io.Writer, ts []imdb.TitleCard, ranked bool) {
	if len(ts) == 0 {
		fmt.Fprintln(w, "(none)")
		return
	}
	for i, t := range ts {
		n := i + 1
		if t.Rank > 0 {
			n = t.Rank
		}
		prefix := ""
		if ranked {
			prefix = fmt.Sprintf("%4d. ", n)
		}
		cardLine(w, prefix, t)
	}
}

func nextHint(w io.Writer, next string) {
	if next != "" {
		fmt.Fprintf(w, "\nmore: --after %s\n", next)
	}
}

func printTitle(w io.Writer, t *imdb.Title) {
	fmt.Fprintln(w, heading(t.TitleCard))
	if t.OriginalTitle != "" {
		fmt.Fprintf(w, "(original title: %s)\n", t.OriginalTitle)
	}
	fmt.Fprintln(w, join(t.Type, t.Certificate, fmtRuntime(t.Runtime)))
	score := stars(t.Rating)
	if t.Rating != nil {
		score = fmt.Sprintf("★ %.1f/10 from %s votes", t.Rating.Score, votes(t.Rating.Votes))
	}
	var meta, pop string
	if t.Metascore > 0 {
		meta = fmt.Sprintf("Metascore %d", t.Metascore)
	}
	if t.Popularity > 0 {
		pop = fmt.Sprintf("Popularity #%d", t.Popularity)
	}
	fmt.Fprintln(w, join(score, meta, pop))
	fmt.Fprintln(w)
	if e := t.EpisodeOf; e != nil {
		line(w, "Episode of", fmt.Sprintf("%s (%s), S%d E%d", e.SeriesTitle, e.SeriesID, e.Season, e.Episode))
	}
	released := t.Released
	if released != "" && t.ReleaseCountry != "" {
		released += " (" + t.ReleaseCountry + ")"
	}
	line(w, "Released", released)
	line(w, "Genres", strings.Join(t.Genres, ", "))
	line(w, "Created by", names(t.Creators))
	line(w, "Director", names(t.Directors))
	line(w, "Writer", names(t.Writers))
	line(w, "Stars", names(t.Stars))
	line(w, "Countries", strings.Join(t.Countries, ", "))
	line(w, "Languages", strings.Join(t.Languages, ", "))
	if len(t.Seasons) > 0 {
		line(w, "Seasons", fmt.Sprintf("%d (%d episodes)", len(t.Seasons), t.EpisodeCount))
	}
	if a := t.Awards; a != nil {
		line(w, "Awards", join(a.Highlight, fmt.Sprintf("%d wins, %d nominations", a.Wins, a.Nominations)))
	}
	line(w, "Budget", t.Budget.String())
	line(w, "Gross", join(prefixed("worldwide ", t.GrossWorldwide.String()), prefixed("US & Canada ", t.GrossDomestic.String())))
	line(w, "Keywords", strings.Join(t.Keywords, ", "))
	if t.Plot != "" {
		fmt.Fprintf(w, "\n%s\n", t.Plot)
	}
	if len(t.Cast) > 0 {
		fmt.Fprintf(w, "\nCast (%d of %d)\n", len(t.Cast), t.CastTotal)
		for _, c := range t.Cast {
			fmt.Fprintf(w, "  %-11s %s %s\n", c.ID, pad(c.Name, 26), strings.Join(c.Characters, " / "))
		}
	}
	fmt.Fprintln(w)
	line(w, "Poster", t.Poster)
	line(w, "Trailer", t.Trailer)
	if t.ImageCount > 0 {
		line(w, "Images", fmt.Sprintf("%d (imdbctl images %s)", t.ImageCount, t.ID))
	}
	line(w, "IMDb", t.URL)
}

func prefixed(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

func printName(w io.Writer, n *imdb.Name) {
	fmt.Fprintln(w, n.Name)
	fmt.Fprintln(w, strings.Join(n.Professions, ", "))
	fmt.Fprintln(w)
	line(w, "Born", join(n.Born, n.BirthPlace))
	line(w, "Died", join(n.Died, n.DeathPlace))
	if n.Popularity > 0 {
		line(w, "Popularity", fmt.Sprintf("#%d", n.Popularity))
	}
	if a := n.Awards; a != nil {
		line(w, "Awards", join(a.Highlight, fmt.Sprintf("%d wins, %d nominations", a.Wins, a.Nominations)))
	}
	if n.Bio != "" {
		bio := n.Bio
		if i := strings.Index(bio, "\n\n"); i > 0 {
			bio = bio[:i] + " […]" // the first paragraph; --json has it all
		}
		fmt.Fprintf(w, "\n%s\n", bio)
	}
	if len(n.KnownFor) > 0 {
		fmt.Fprintln(w, "\nKnown for")
		for _, k := range n.KnownFor {
			role := k.Role
			if len(k.Characters) > 0 {
				role += ": " + strings.Join(k.Characters, " / ")
			}
			fmt.Fprintf(w, "  %-11s %s  %s  %s\n", k.ID, pad(cut(heading(k.TitleCard), 40), 40), pad(stars(k.Rating), 14), role)
		}
	}
	fmt.Fprintln(w)
	line(w, "Photo", n.Photo)
	if n.ImageCount > 0 {
		line(w, "Images", fmt.Sprintf("%d (imdbctl images %s)", n.ImageCount, n.ID))
	}
	line(w, "IMDb", n.URL)
}
