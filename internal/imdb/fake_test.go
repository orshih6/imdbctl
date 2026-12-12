package imdb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Made-up titles and people only.
const cardJSON = `{"id":"tt0000001","titleText":{"text":"Test Film"},"originalTitleText":{"text":"Test Film"},
"titleType":{"id":"movie","text":"Movie"},"releaseYear":{"year":2020,"endYear":null},
"releaseDate":{"day":5,"month":3,"year":2020,"country":{"text":"Testland"}},"runtime":{"seconds":5400},
"certificate":{"rating":"PG"},"ratingsSummary":{"aggregateRating":7.5,"voteCount":1234},
"primaryImage":{"url":"https://m.media-amazon.com/images/M/test@._V1_.jpg","width":100,"height":150},
"genres":{"genres":[{"text":"Drama"}]},"plot":{"plotText":{"plainText":"A test plot."}},
"stars":[{"credits":[{"name":{"id":"nm0000001","nameText":{"text":"Ann Actor"}}}]}]}`

type fakeAPI struct {
	mu    sync.Mutex
	calls []gqlRequest
	// answers maps an operation name to its data JSON.
	answers map[string]string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req gqlRequest
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &req)
	f.mu.Lock()
	f.calls = append(f.calls, req)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	data, ok := f.answers[req.OperationName]
	if !ok {
		w.Write([]byte(`{"errors":[{"message":"unknown operation"}],"data":null}`))
		return
	}
	w.Write([]byte(`{"data":` + data + `}`))
}

func newFake(t *testing.T, answers map[string]string) (*Client, *fakeAPI) {
	t.Helper()
	f := &fakeAPI{answers: answers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New(srv.URL)
	c.RetryWait = time.Millisecond
	return c, f
}

// FakeAnswers is a full set of answers for tests in other packages.
func fakeAnswers() map[string]string {
	return map[string]string{
		"Title": `{"title":` + cardJSON[:len(cardJSON)-1] + `,
"metacritic":{"metascore":{"score":70}},"meterRanking":{"currentRank":42},
"countriesOfOrigin":{"countries":[{"text":"Testland"}]},"spokenLanguages":{"spokenLanguages":[{"text":"English"}]},
"principal":[{"category":{"id":"director","text":"Director"},"credits":[{"name":{"id":"nm0000002","nameText":{"text":"Dee Rector"}}}]},
 {"category":{"id":"writer","text":"Writers"},"credits":[{"name":{"id":"nm0000003","nameText":{"text":"Wren Writer"}}}]}],
"credits":{"total":2,"edges":[{"node":{"name":{"id":"nm0000001","nameText":{"text":"Ann Actor"},"primaryImage":{"url":"https://m.media-amazon.com/images/M/a@._V1_.jpg"}},"characters":[{"name":"Hero"}]}}]},
"prestigiousAwardSummary":{"wins":1,"nominations":2,"award":{"text":"Oscar"}},
"wins":{"total":3},"nominations":{"total":9},
"productionBudget":{"budget":{"amount":1000000,"currency":"USD"}},
"worldwide":{"total":{"amount":5000000,"currency":"USD"}},"domestic":null,
"keywords":{"edges":[{"node":{"text":"testing"}}]},"episodes":null,"images":{"total":12},
"latestTrailer":{"id":"vi0000001"},"series":null}}`,
		"Search": `{"mainSearch":{"edges":[{"node":{"entity":{"__typename":"Title",` + cardJSON[1:] + `}},
{"node":{"entity":{"__typename":"Name","id":"nm0000001","nameText":{"text":"Ann Actor"},"primaryImage":null,
"primaryProfessions":[{"category":{"text":"Actress"}}],"knownFor":{"edges":[{"node":{"title":{"titleText":{"text":"Test Film"},"releaseYear":{"year":2020}}}}]}}}}]}}`,
		"Chart": `{"chartTitles":{"total":250,"edges":[{"currentRank":1,"node":` + cardJSON + `}]}}`,
	}
}

func TestTitleDecodes(t *testing.T) {
	c, _ := newFake(t, fakeAnswers())
	ti, err := c.Title(t.Context(), "tt0000001", TitleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ti.Title != "Test Film" || ti.OriginalTitle != "" || ti.Year != 2020 || ti.Released != "2020-03-05" || ti.Runtime != 90 {
		t.Errorf("card: %+v", ti.TitleCard)
	}
	if ti.Rating == nil || ti.Rating.Score != 7.5 || ti.Rating.Votes != 1234 {
		t.Errorf("rating: %+v", ti.Rating)
	}
	if len(ti.Directors) != 1 || ti.Directors[0].Name != "Dee Rector" || len(ti.Writers) != 1 {
		t.Errorf("principal: %+v %+v", ti.Directors, ti.Writers)
	}
	if len(ti.Cast) != 1 || ti.Cast[0].Characters[0] != "Hero" || ti.CastTotal != 2 {
		t.Errorf("cast: %+v", ti.Cast)
	}
	if ti.Awards == nil || ti.Awards.Highlight != "Won 1 Oscar" || ti.Awards.Nominations != 9 {
		t.Errorf("awards: %+v", ti.Awards)
	}
	if ti.Budget.String() != "$1,000,000" || ti.GrossDomestic != nil || ti.Trailer != "https://www.imdb.com/video/vi0000001/" {
		t.Errorf("money/trailer: %v %v %v", ti.Budget, ti.GrossDomestic, ti.Trailer)
	}
	if ti.Poster == "" || ti.ReleaseCountry != "Testland" || ti.Metascore != 70 || ti.Popularity != 42 {
		t.Errorf("rest: %+v", ti)
	}
}

func TestTitleNotFound(t *testing.T) {
	c, _ := newFake(t, map[string]string{"Title": `{"title":{"id":"tt0000009","titleText":null}}`})
	if _, err := c.Title(t.Context(), "tt0000009", TitleOptions{}); err == nil || !errorsIs(err, ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	if _, err := c.Title(t.Context(), "inception", TitleOptions{}); err == nil {
		t.Fatal("a name is not an id")
	}
}

// User text must reach IMDb as a variable, never inside the query.
func TestSearchSendsWordsAsVariables(t *testing.T) {
	c, f := newFake(t, fakeAnswers())
	evil := `x" }) { __typename } mutation { y`
	hits, err := c.Search(t.Context(), evil, "", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].Kind != "title" || hits[1].Name.KnownFor != "Test Film (2020)" {
		t.Errorf("hits: %+v", hits)
	}
	req := f.calls[0]
	if req.Variables["q"] != evil || contains(req.Query, evil) {
		t.Errorf("search words leaked into the query: %q", req.Query)
	}
}

func TestEnumsAreChecked(t *testing.T) {
	c, f := newFake(t, fakeAnswers())
	ctx := t.Context()
	if _, err := c.Chart(ctx, "TOP_RATED_MOVIES) { x }", 1); err == nil {
		t.Error("chart accepted a raw name")
	}
	if _, err := c.Discover(ctx, Filter{Sort: "bogus"}); err == nil {
		t.Error("discover accepted a bad sort")
	}
	if _, err := c.Reviews(ctx, "tt0000001", 1, "x", false, ""); err == nil {
		t.Error("reviews accepted a bad sort")
	}
	if _, err := c.Filmography(ctx, "nm0000001", `actor"]}){x}`, 1, ""); err == nil {
		t.Error("filmography accepted a bad category")
	}
	if _, err := c.Search(ctx, "a", "people", 1); err == nil {
		t.Error("search accepted a bad kind")
	}
	if _, err := c.ComingSoon(ctx, false, "tomorrow", 1, ""); err == nil {
		t.Error("coming accepted a bad date")
	}
	if len(f.calls) != 0 {
		t.Errorf("%d requests were sent for bad input", len(f.calls))
	}
	p, err := c.Chart(ctx, "top", 1)
	if err != nil || len(p.Titles) != 1 || p.Titles[0].Rank != 1 {
		t.Errorf("chart: %+v %v", p, err)
	}
}

func TestConstraints(t *testing.T) {
	cons, err := Filter{Genres: []string{"Drama"}, Countries: []string{"mn"}, From: "2010", To: "2019", MinRating: 7, MinVotes: 100}.Constraints()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(cons)
	want := `{"explicitContentConstraint":{"explicitContentFilter":"EXCLUDE_ADULT"},"genreConstraint":{"allGenreIds":["Drama"]},"originCountryConstraint":{"anyPrimaryCountries":["MN"]},"releaseDateConstraint":{"releaseDateRange":{"end":"2019-12-31","start":"2010-01-01"}},"userRatingsConstraint":{"aggregateRatingRange":{"min":7},"ratingsCountRange":{"min":100}}}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	if _, err := (Filter{From: "last year"}).Constraints(); err == nil {
		t.Error("bad date accepted")
	}
}

func TestQueryErrors(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte(`{"data":null,"errors":[{"message":"boom"}]}`))
	}))
	defer srv.Close()
	c := New(srv.URL)
	c.RetryWait = time.Millisecond
	err := c.Query(t.Context(), "query X { a }", nil, nil)
	var apiErr *APIError
	if !errorsAs(err, &apiErr) || apiErr.Message != "boom" || n != 2 {
		t.Fatalf("want retry then API error, got %v after %d calls", err, n)
	}
}
