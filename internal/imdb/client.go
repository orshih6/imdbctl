// Package imdb reads public title and people data from IMDb through the
// GraphQL API its own website uses (caching.graphql.imdb.com). It needs no key
// and only ever reads.
//
// IMDb allows this data for limited, personal and non-commercial use only; see
// https://help.imdb.com/article/imdb/general-information/can-i-use-imdb-data-in-my-software/G5JTRESSHJBBHTGX
package imdb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// DefaultEndpoint is the GraphQL endpoint www.imdb.com calls.
const DefaultEndpoint = "https://caching.graphql.imdb.com/"

// maxBody caps an answer; the largest ones (250 chart rows) are well under it.
const maxBody = 16 << 20

var (
	// ErrNotFound means IMDb has no title or person with that id.
	ErrNotFound = errors.New("not found on IMDb")
	// ErrNetwork means IMDb could not be reached or answered with a server error.
	ErrNetwork = errors.New("IMDb could not be reached")
)

// APIError is an error IMDb's GraphQL server returned.
type APIError struct{ Message string }

func (e *APIError) Error() string { return "IMDb: " + e.Message }

// Client calls IMDb's GraphQL API. The zero value is not usable; use New.
type Client struct {
	Endpoint  string
	HTTP      *http.Client
	Language  string // Accept-Language, e.g. en-US: the language of titles and plots
	UserAgent string
	// RetryWait is the pause before the one retry of a failed read.
	RetryWait time.Duration
}

// New returns a client for endpoint, or DefaultEndpoint when it is empty.
func New(endpoint string) *Client {
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Client{
		Endpoint:  endpoint,
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		Language:  "en-US",
		UserAgent: "imdbctl",
		RetryWait: time.Second,
	}
}

type gqlRequest struct {
	OperationName string         `json:"operationName,omitempty"`
	Query         string         `json:"query"`
	Variables     map[string]any `json:"variables,omitempty"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

var opName = regexp.MustCompile(`^\s*query\s+([A-Za-z0-9_]+)`)

// Query runs a GraphQL query and decodes its data into out. User input must
// go in vars, never into the query text. Every call is a read, so a network
// failure, a 429 or a 5xx is retried once.
func (c *Client) Query(ctx context.Context, query string, vars map[string]any, out any) error {
	req := gqlRequest{Query: query, Variables: vars}
	if m := opName.FindStringSubmatch(query); m != nil {
		req.OperationName = m[1]
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	var raw []byte
	for attempt := 0; ; attempt++ {
		var retry bool
		raw, retry, err = c.post(ctx, body)
		if err == nil || !retry || attempt == 1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.RetryWait):
		}
	}
	if err != nil {
		return err
	}
	var resp gqlResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("%w: unreadable answer: %v", ErrNetwork, err)
	}
	// IMDb answers partial data with errors for fields it cannot fill (a
	// missing box office figure, say): keep the data and drop those errors.
	if len(resp.Data) == 0 || string(resp.Data) == "null" {
		if len(resp.Errors) > 0 {
			msgs := make([]string, 0, len(resp.Errors))
			for _, e := range resp.Errors {
				msgs = append(msgs, e.Message)
			}
			return &APIError{Message: strings.Join(msgs, "; ")}
		}
		return &APIError{Message: "empty answer"}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(resp.Data, out)
}

func (c *Client) post(ctx context.Context, body []byte) (raw []byte, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-imdb-client-name", "imdb-web-next-localized")
	if c.Language != "" {
		req.Header.Set("Accept-Language", c.Language)
		req.Header.Set("x-imdb-user-language", c.Language)
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, true, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer res.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, true, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return nil, true, fmt.Errorf("%w: HTTP %d", ErrNetwork, res.StatusCode)
	case res.StatusCode == http.StatusForbidden:
		return nil, false, &APIError{Message: "refused the request (HTTP 403); try again later"}
	case res.StatusCode >= 400 && !strings.HasPrefix(strings.TrimSpace(string(raw)), "{"):
		return nil, false, &APIError{Message: fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	return raw, false, nil
}
