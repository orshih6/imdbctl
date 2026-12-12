package imdb

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func errorsIs(err, target error) bool     { return errors.Is(err, target) }
func errorsAs(err error, target any) bool { return errors.As(err, target) }
func contains(s, sub string) bool         { return strings.Contains(s, sub) }

func TestIDs(t *testing.T) {
	for in, want := range map[string]string{
		"tt1375666":                                   "tt1375666",
		"https://www.imdb.com/title/tt1375666/":       "tt1375666",
		"https://m.imdb.com/title/tt12345678/?ref_=x": "tt12345678",
		"inception":                                   "",
		"xtt1375666":                                  "",
	} {
		got, ok := TitleID(in)
		if got != want || ok != (want != "") {
			t.Errorf("TitleID(%q) = %q, %v", in, got, ok)
		}
	}
	if id, ok := NameID("https://www.imdb.com/name/nm0634240/bio/"); !ok || id != "nm0634240" {
		t.Errorf("NameID: %q %v", id, ok)
	}
}

func TestResize(t *testing.T) {
	in := "https://m.media-amazon.com/images/M/MV5Babc@._V1_.jpg"
	if got := Resize(in, 300); got != "https://m.media-amazon.com/images/M/MV5Babc@._V1_QL75_UX300_.jpg" {
		t.Errorf("Resize: %s", got)
	}
	if got := Resize("https://m.media-amazon.com/images/M/x@._V1_CR1,1,3266,4899_.jpg", 200); got != "https://m.media-amazon.com/images/M/x@._V1_QL75_UX200_.jpg" {
		t.Errorf("Resize crop: %s", got)
	}
	if Resize(in, 0) != in || Resize("https://example.com/a._V1_.jpg", 300) != "https://example.com/a._V1_.jpg" {
		t.Error("Resize changed what it should leave")
	}
}

func TestFetchImageOnlyFromIMDb(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	c := New("")
	for _, link := range []string{srv.URL + "/a.jpg", "http://m.media-amazon.com/a.jpg", "https://m.media-amazon.com.evil.test/a.jpg",
		"https://user@m.media-amazon.com/a.jpg", "https://m.media-amazon.com:8443/a.jpg", "file:///etc/passwd"} {
		if _, _, err := c.FetchImage(t.Context(), link); err == nil {
			t.Errorf("fetched %s", link)
		}
	}
	if hit {
		t.Error("a request reached a host that is not IMDb's")
	}
	if !IsImageURL("https://m.media-amazon.com/images/M/a.jpg") {
		t.Error("IMDb's image host refused")
	}
}
