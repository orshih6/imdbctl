package imdb

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	titleID = regexp.MustCompile(`(?:^|/)(tt\d{7,10})(?:/|$|\?)`)
	nameID  = regexp.MustCompile(`(?:^|/)(nm\d{7,10})(?:/|$|\?)`)
)

// TitleID returns the tt… id in s, which may be the id itself or an IMDb
// link, and whether there was one.
func TitleID(s string) (string, bool) {
	if m := titleID.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1], true
	}
	return "", false
}

// NameID returns the nm… id in s (the id or an IMDb link).
func NameID(s string) (string, bool) {
	if m := nameID.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1], true
	}
	return "", false
}

// TitleURL is the title's page on imdb.com.
func TitleURL(id string) string { return "https://www.imdb.com/title/" + id + "/" }

// NameURL is the person's page on imdb.com.
func NameURL(id string) string { return "https://www.imdb.com/name/" + id + "/" }

// VideoURL is a video's page on imdb.com.
func VideoURL(id string) string { return "https://www.imdb.com/video/" + id + "/" }

// Resize returns an IMDb image link scaled to width pixels (height follows
// the aspect ratio). IMDb's image server does the scaling: the original stays
// at the link without a size. Other links, or width <= 0, come back as given.
func Resize(link string, width int) string {
	if width <= 0 || !IsImageURL(link) {
		return link
	}
	i := strings.LastIndex(link, "._V1_")
	if i < 0 {
		return link
	}
	ext := path.Ext(link)
	if ext == "" {
		ext = ".jpg"
	}
	return link[:i] + "._V1_QL75_UX" + strconv.Itoa(width) + "_" + ext
}

// IsImageURL reports whether link is on IMDb's image hosts, the only ones
// FetchImage fetches from.
func IsImageURL(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "m.media-amazon.com" || h == "ia.media-imdb.com" || strings.HasSuffix(h, ".media-imdb.com")
}

// maxImage caps a downloaded picture (IMDb's originals are up to ~10 MB).
const maxImage = 25 << 20

// FetchImage downloads an image from IMDb's image hosts and returns its bytes
// and MIME type. Links elsewhere are refused, so a link taken from site data
// cannot make it fetch anything else.
func (c *Client) FetchImage(ctx context.Context, link string) ([]byte, string, error) {
	if !IsImageURL(link) {
		return nil, "", fmt.Errorf("not an IMDb image link: %q", link)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, "", err
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := *c.HTTP
	hc.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if !IsImageURL(r.URL.String()) {
			return fmt.Errorf("refused a redirect off IMDb's image hosts")
		}
		return nil
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: image HTTP %d", ErrNetwork, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if len(b) > maxImage {
		return nil, "", fmt.Errorf("image larger than %d MB", maxImage>>20)
	}
	mime := http.DetectContentType(b)
	if !strings.HasPrefix(mime, "image/") {
		return nil, "", fmt.Errorf("not an image (%s)", mime)
	}
	return b, mime, nil
}
