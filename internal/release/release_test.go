package release

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"3.2.0", "3.1.0", true},
		{"3.10.0", "3.9.9", true},
		{"4.0.0", "3.9.9", true},
		{"v3.1.1", "3.1.0", true},
		{"3.1.0", "3.1.0", false},
		{"3.0.9", "3.1.0", false},
		{"preview", "3.1.0", false},
		{"3.2", "3.1.0", false},
		{"3.2.0-beta", "3.1.0", false},
		{"", "3.1.0", false},
	} {
		if got := Newer(tc.a, tc.b); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v", tc.a, tc.b, got)
		}
	}
}

func TestLatest(t *testing.T) {
	var status int
	var body, agent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := NewClient("3.1.0")
	c.URL = srv.URL

	status, body = 200, `{"tag_name":"v3.2.0","html_url":"https://github.com/Stars76/Xi/releases/tag/v3.2.0"}`
	got, err := c.Latest(context.Background())
	if want := (Release{"3.2.0", "https://github.com/Stars76/Xi/releases/tag/v3.2.0"}); err != nil || got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	if agent != "Xi/3.1.0" {
		t.Errorf("GitHub hears %q", agent)
	}

	// The link goes to the browser, so it has to be the project's.
	body = `{"tag_name":"v3.2.0","html_url":"https://evil.example/Xi.exe"}`
	if got, err := c.Latest(context.Background()); err != nil || got.Page != Page {
		t.Errorf("a strange link: %+v, %v", got, err)
	}

	status, body = 404, `{}`
	if _, err := c.Latest(context.Background()); !errors.Is(err, ErrNoRelease) {
		t.Errorf("nothing published: %v", err)
	}
	for _, bad := range []struct {
		status int
		body   string
	}{{403, `{"message":"rate limit"}`}, {200, `<html>`}, {200, `{"tag_name":"continuous"}`}} {
		status, body = bad.status, bad.body
		if got, err := c.Latest(context.Background()); err == nil {
			t.Errorf("%d %s: got %+v", bad.status, bad.body, got)
		}
	}
}
