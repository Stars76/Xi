// Package release looks up the newest published version of the app. It runs only when the user asks for
// it, or has turned the weekly check on.
package release

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const (
	// Page is where people download the app.
	Page = "https://github.com/Stars76/Xi/releases/latest"
	// Notes is where they read what has changed.
	Notes = "https://github.com/Stars76/Xi/releases"

	latestURL = "https://api.github.com/repos/Stars76/Xi/releases/latest"
	maxBody   = 1 << 20
)

// Release is a published version.
type Release struct {
	Version string // "3.2.0"
	Page    string // where to download it
}

// Client asks GitHub, which learns the app's name and version and nothing about the user.
type Client struct {
	URL        string
	HTTPClient *http.Client
	version    string
}

func NewClient(version string) *Client {
	return &Client{
		URL:        latestURL,
		HTTPClient: &http.Client{Timeout: 10 * time.Second, Transport: netproxy.Transport()},
		version:    version,
	}
}

// ErrNoRelease means that nothing has been published yet.
var ErrNoRelease = errors.New("release: nothing published yet")

// Latest returns the newest release that isn't a preview.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Xi/"+c.version)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Release{}, ErrNoRelease
	default:
		return Release{}, fmt.Errorf("release: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Tag  string `json:"tag_name"`
		Page string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return Release{}, err
	}
	rel := Release{Version: strings.TrimPrefix(body.Tag, "v"), Page: body.Page}
	if _, ok := parse(rel.Version); !ok {
		return Release{}, fmt.Errorf("release: %q is no version", body.Tag)
	}
	// The page is opened in the browser: nothing but the project's own will do.
	if !strings.HasPrefix(strings.ToLower(rel.Page), "https://github.com/stars76/xi/") {
		rel.Page = Page
	}
	return rel, nil
}

// Newer reports whether version a is newer than b. What is no version is never newer.
func Newer(a, b string) bool {
	x, okA := parse(a)
	y, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if c := cmp.Compare(x[i], y[i]); c != 0 {
			return c > 0
		}
	}
	return false
}

func parse(version string) (v [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
