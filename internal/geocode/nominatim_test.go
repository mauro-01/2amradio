package geocode

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, body string, status int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)

	c := New("2amradio/0.1 (+https://github.com/mauro-01/2amradio)")
	c.BaseURL = srv.URL
	c.MinInterval = 0
	return c
}

func TestSearchReturnsPlace(t *testing.T) {
	body := `[{"display_name":"Moscow, Central Federal District, Russia","lat":"55.755826","lon":"37.617300"}]`

	var seenQuery, seenUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQuery = r.URL.RawQuery
		seenUA = r.Header.Get("User-Agent")
		fmt.Fprint(w, body)
	}))
	defer srv.Close()

	c := New("2amradio/0.1 (+https://github.com/mauro-01/2amradio)")
	c.BaseURL = srv.URL
	c.MinInterval = 0

	place, err := c.Search(context.Background(), "Radio Record, Russia")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if place.Latitude != 55.755826 || place.Longitude != 37.6173 {
		t.Errorf("coordinates = (%v, %v)", place.Latitude, place.Longitude)
	}
	if place.DisplayName != "Moscow, Central Federal District, Russia" {
		t.Errorf("DisplayName = %q", place.DisplayName)
	}
	if seenUA != "2amradio/0.1 (+https://github.com/mauro-01/2amradio)" {
		t.Errorf("User-Agent = %q", seenUA)
	}
	for _, want := range []string{"format=jsonv2", "limit=1", "q=Radio+Record%2C+Russia"} {
		if !strings.Contains(seenQuery, want) {
			t.Errorf("query %q missing %q", seenQuery, want)
		}
	}
}

func TestSearchReturnsErrNotFound(t *testing.T) {
	c := newTestClient(t, `[]`, http.StatusOK)
	if _, err := c.Search(context.Background(), "nowhere"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSearchEmptyQueryShortCircuits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the client made a request for an empty query")
	}))
	defer srv.Close()

	c := New("2amradio/0.1")
	c.BaseURL = srv.URL
	if _, err := c.Search(context.Background(), "   "); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSearchReportsHTTPStatus(t *testing.T) {
	c := newTestClient(t, "rate limited", http.StatusTooManyRequests)
	_, err := c.Search(context.Background(), "Berlin, Germany")
	if err == nil {
		t.Fatal("expected an error for HTTP 429")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want a status error", err)
	}
}

func TestSearchReportsInvalidJSON(t *testing.T) {
	c := newTestClient(t, "not json", http.StatusOK)
	if _, err := c.Search(context.Background(), "Berlin, Germany"); err == nil {
		t.Fatal("expected an error for an invalid response body")
	}
}

func TestSearchThrottlesRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"display_name":"Berlin","lat":"52.52","lon":"13.40"}]`)
	}))
	defer srv.Close()

	c := New("2amradio/0.1")
	c.BaseURL = srv.URL
	c.MinInterval = 1200 * time.Millisecond

	var waits []time.Duration
	c.Sleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}

	if _, err := c.Search(context.Background(), "Berlin"); err != nil {
		t.Fatalf("first Search: %v", err)
	}
	if len(waits) != 0 {
		t.Errorf("first request waited %v, want no wait", waits)
	}

	if _, err := c.Search(context.Background(), "Berlin"); err != nil {
		t.Fatalf("second Search: %v", err)
	}
	if len(waits) != 1 {
		t.Fatalf("waits = %v, want exactly one wait before the second request", waits)
	}
	if waits[0] <= 0 || waits[0] > c.MinInterval {
		t.Errorf("wait = %v, want a value in (0, %v]", waits[0], c.MinInterval)
	}
}
