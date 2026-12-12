package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/orshih6/imdbctl/internal/imdb"
)

// Made-up data only. The poster link is empty so get_poster never fetches.
const titleJSON = `{"title":{"id":"tt0000001","titleText":{"text":"Test Film"},"titleType":{"id":"movie","text":"Movie"},
"releaseYear":{"year":2020},"ratingsSummary":{"aggregateRating":7.5,"voteCount":1234},"primaryImage":null,
"credits":{"total":1,"edges":[{"node":{"name":{"id":"nm0000001","nameText":{"text":"Ann Actor"}},"characters":[{"name":"Hero"}]}}]}}}`

func fakeIMDb(t *testing.T) *imdb.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OperationName string `json:"operationName"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &req)
		switch req.OperationName {
		case "Title":
			w.Write([]byte(`{"data":` + titleJSON + `}`))
		default:
			w.Write([]byte(`{"data":null,"errors":[{"message":"unexpected ` + req.OperationName + `"}]}`))
		}
	}))
	t.Cleanup(srv.Close)
	return imdb.New(srv.URL)
}

func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := New(fakeIMDb(t), "test").MCP().Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func textOf(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// Every tool only reads.
func TestAllToolsReadOnly(t *testing.T) {
	cs := connect(t)
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != len(New(nil, "").ToolNames()) || len(tools.Tools) < 10 {
		t.Fatalf("got %d tools", len(tools.Tools))
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
	}
}

func TestGetTitle(t *testing.T) {
	cs := connect(t)
	res := call(t, cs, "get_title", map[string]any{"title": "https://www.imdb.com/title/tt0000001/"})
	if res.IsError {
		t.Fatal(textOf(res))
	}
	var got imdb.Title
	if err := json.Unmarshal([]byte(textOf(res)), &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Test Film" || got.Rating.Score != 7.5 || len(got.Cast) != 1 || got.Cast[0].Characters[0] != "Hero" {
		t.Errorf("title: %+v", got)
	}
	if res := call(t, cs, "get_title", map[string]any{"title": " "}); !res.IsError {
		t.Error("empty title accepted")
	}
}

func TestPosterWithoutPicture(t *testing.T) {
	res := call(t, connect(t), "get_poster", map[string]any{"id": "tt0000001"})
	if res.IsError || !strings.Contains(textOf(res), "no picture") {
		t.Fatalf("got %s", textOf(res))
	}
}

func TestHTTPNeedsToken(t *testing.T) {
	if _, err := New(nil, "").Handler("short"); err == nil {
		t.Fatal("a short token was accepted")
	}
	h, err := New(fakeIMDb(t), "test").Handler("0123456789abcdef0123")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	for auth, want := range map[string]int{
		"":                             http.StatusUnauthorized,
		"0123456789abcdef0123":         http.StatusUnauthorized, // no Bearer prefix
		"Bearer wrong-token-000000000": http.StatusUnauthorized,
		"Bearer 0123456789abcdef0123":  http.StatusOK,
	} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("Authorization %q: HTTP %d, want %d", auth, res.StatusCode, want)
		}
	}
	res, err := http.Get(srv.URL + "/healthz")
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("healthz: %v %v", res, err)
	}
}
