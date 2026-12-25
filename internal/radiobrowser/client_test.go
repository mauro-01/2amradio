package radiobrowser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// mirror serves the given handler and records the User-Agent of every request.
type mirror struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newMirror(t *testing.T, h http.Handler) *mirror {
	t.Helper()
	m := &mirror{}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.seen = append(m.seen, r.Header.Get("User-Agent"))
		m.mu.Unlock()
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *mirror) agents() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.seen...)
}

func stationJSON(uuid, name string) string {
	return fmt.Sprintf(`[{"stationuuid":%q,"name":%q,"url":"https://example.test/stream","url_resolved":"https://example.test/stream","lastcheckok":1,"codec":"MP3","clickcount":7}]`, uuid, name)
}

func TestNewFillsDefaults(t *testing.T) {
	c := New(Options{})
	if c.userAgent != DefaultUserAgent {
		t.Errorf("userAgent = %q, want %q", c.userAgent, DefaultUserAgent)
	}
	if c.pageSize != defaultPageSize {
		t.Errorf("pageSize = %d, want %d", c.pageSize, defaultPageSize)
	}
	if len(c.baseURLs) == 0 {
		t.Error("baseURLs is empty, want defaults")
	}
	if c.http == nil {
		t.Error("http client is nil")
	}
}

func TestFetchSendsUserAgentAndSearchFilters(t *testing.T) {
	var gotQuery string
	m := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		fmt.Fprint(w, stationJSON("a", "Alpha"))
	}))

	c := New(Options{BaseURLs: []string{m.URL}, PageSize: 1, Limit: 1})
	stations, base, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if len(stations) != 1 || stations[0].UUID != "a" {
		t.Fatalf("stations = %+v, want one station with UUID a", stations)
	}
	if base != m.URL {
		t.Errorf("base = %q, want %q", base, m.URL)
	}
	for _, ua := range m.agents() {
		if ua != DefaultUserAgent {
			t.Errorf("User-Agent = %q, want %q", ua, DefaultUserAgent)
		}
	}
	for _, want := range []string{"hidebroken=true", "lastcheckok=1", "is_https=true", "order=clickcount", "reverse=true"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestFetchFallsBackToNextMirror(t *testing.T) {
	bad := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusServiceUnavailable)
	}))
	good := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, stationJSON("b", "Beta"))
	}))

	c := New(Options{BaseURLs: []string{bad.URL, good.URL}, PageSize: 10})
	stations, base, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if base != good.URL {
		t.Errorf("base = %q, want %q", base, good.URL)
	}
	if len(stations) != 1 || stations[0].UUID != "b" {
		t.Fatalf("stations = %+v, want one station with UUID b", stations)
	}
	if len(bad.agents()) != 1 {
		t.Errorf("bad mirror saw %d requests, want 1", len(bad.agents()))
	}
	if len(good.agents()) != 1 {
		t.Errorf("good mirror saw %d requests, want 1", len(good.agents()))
	}
}

func TestFetchFallsBackOnInvalidJSON(t *testing.T) {
	bad := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html>not json</html>")
	}))
	good := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, stationJSON("c", "Gamma"))
	}))

	c := New(Options{BaseURLs: []string{bad.URL, good.URL}, PageSize: 10})
	stations, _, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if len(stations) != 1 || stations[0].UUID != "c" {
		t.Fatalf("stations = %+v, want one station with UUID c", stations)
	}
}

func TestFetchErrorsWhenAllMirrorsFail(t *testing.T) {
	first := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	second := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusTeapot)
	}))

	c := New(Options{BaseURLs: []string{first.URL, second.URL}, PageSize: 10})
	_, _, err := c.FetchStations(context.Background())
	if err == nil {
		t.Fatal("expected an error when every mirror fails")
	}
	if !strings.Contains(err.Error(), first.URL) || !strings.Contains(err.Error(), second.URL) {
		t.Errorf("error %q should mention both mirrors", err)
	}
}

// A page that fails mid-pagination must fail the fetch instead of returning a
// truncated catalog as if it were the whole pool.
func TestFetchFailsWhenALaterPageFails(t *testing.T) {
	m := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "0" {
			fmt.Fprint(w, stationJSON("a", "Alpha"))
			return
		}
		http.Error(w, "boom", http.StatusServiceUnavailable)
	}))

	c := New(Options{BaseURLs: []string{m.URL}, PageSize: 1})
	stations, _, err := c.FetchStations(context.Background())
	if err == nil {
		t.Fatalf("FetchStations returned %d stations and no error, want a failure", len(stations))
	}
	if !strings.Contains(err.Error(), "offset 1") {
		t.Errorf("error %q should say which page failed", err)
	}
}

func TestFetchFallsBackOnTimeout(t *testing.T) {
	slow := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, stationJSON("slow", "Slow"))
	}))
	fast := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, stationJSON("fast", "Fast"))
	}))

	c := New(Options{
		BaseURLs:          []string{slow.URL, fast.URL},
		PageSize:          10,
		PerRequestTimeout: 50 * time.Millisecond,
	})
	stations, base, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if base != fast.URL {
		t.Errorf("base = %q, want %q", base, fast.URL)
	}
	if len(stations) != 1 || stations[0].UUID != "fast" {
		t.Fatalf("stations = %+v, want the fast mirror's station", stations)
	}
}

type pageReq struct{ offset, limit int }

type pageLog struct {
	mu   sync.Mutex
	reqs []pageReq
}

func (p *pageLog) add(r pageReq) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reqs = append(p.reqs, r)
}

func (p *pageLog) all() []pageReq {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]pageReq(nil), p.reqs...)
}

// pagedMirror serves total numbered stations, honouring limit/offset.
func pagedMirror(t *testing.T, total int) (*mirror, *pageLog) {
	t.Helper()
	log := &pageLog{}
	m := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		log.add(pageReq{offset: offset, limit: limit})

		start := min(offset, total)
		end := min(start+limit, total)
		out := make([]Station, 0, end-start)
		for i := start; i < end; i++ {
			out = append(out, Station{UUID: fmt.Sprintf("id-%02d", i), Name: "S"})
		}
		data, _ := json.Marshal(out)
		w.Write(data)
	}))
	return m, log
}

func TestFetchStationsPaginatesUntilLimit(t *testing.T) {
	m, log := pagedMirror(t, 12)

	c := New(Options{BaseURLs: []string{m.URL}, PageSize: 5, Limit: 8})
	stations, _, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if len(stations) != 8 {
		t.Fatalf("got %d stations, want 8", len(stations))
	}
	want := []pageReq{{0, 5}, {5, 3}}
	got := log.all()
	if len(got) != len(want) {
		t.Fatalf("requests = %+v, want %+v", got, want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("request %d = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestFetchStationsStopsOnShortPage(t *testing.T) {
	m, log := pagedMirror(t, 3)

	c := New(Options{BaseURLs: []string{m.URL}, PageSize: 5})
	stations, _, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if len(stations) != 3 {
		t.Fatalf("got %d stations, want 3", len(stations))
	}
	if got := log.all(); len(got) != 1 {
		t.Fatalf("made %d requests, want 1: %+v", len(got), got)
	}
}

func TestFetchStationsDeduplicatesUUIDs(t *testing.T) {
	m := newMirror(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"stationuuid":"dup","name":"One"},{"stationuuid":"dup","name":"Two"}]`)
	}))
	c := New(Options{BaseURLs: []string{m.URL}, PageSize: 5})
	stations, _, err := c.FetchStations(context.Background())
	if err != nil {
		t.Fatalf("FetchStations: %v", err)
	}
	if len(stations) != 1 {
		t.Fatalf("got %d stations, want 1 after dedupe", len(stations))
	}
}

func TestDiscoverDeduplicatesMirrorNames(t *testing.T) {
	hc := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := `[{"name":"de1.api.radio-browser.info","ip":"1.2.3.4"},{"name":"FI1.api.radio-browser.info","ip":"5.6.7.8"},{"name":"de1.api.radio-browser.info","ip":"::1"}]`
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{},
			Request:    req,
		}, nil
	})}

	got, err := Discover(context.Background(), hc, "")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	want := []string{"https://de1.api.radio-browser.info", "https://fi1.api.radio-browser.info"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mirror %d = %q, want %q", i, got[i], want[i])
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
