package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mauro-01/2amradio/internal/catalog"
	"github.com/mauro-01/2amradio/internal/geocode"
	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// fakeSearcher stands in for the Nominatim client.
type fakeSearcher struct {
	places map[string]geocode.Place
	err    error
	calls  []string
}

func (f *fakeSearcher) Search(_ context.Context, query string) (geocode.Place, error) {
	f.calls = append(f.calls, query)
	if f.err != nil {
		return geocode.Place{}, f.err
	}
	place, ok := f.places[query]
	if !ok {
		return geocode.Place{}, geocode.ErrNotFound
	}
	return place, nil
}

func quietLog(string, ...any) {}

// unknownStation returns a station nothing can place: RU is multi-zone, so the
// country fallback does not apply, and there is no state or coordinates.
func unknownStation(uuid, name string, clicks int) radiobrowser.Station {
	return radiobrowser.Station{
		UUID:        uuid,
		Name:        name,
		URL:         "https://example.test/" + uuid,
		URLResolved: "https://example.test/" + uuid,
		Country:     "Russia",
		CountryCode: "RU",
		Codec:       "MP3",
		LastCheckOK: 1,
		Clicks:      clicks,
	}
}

func TestSearchQueries(t *testing.T) {
	tests := []struct {
		name string
		in   radiobrowser.Station
		want []string
	}{
		{
			name: "state first, then name variants",
			in:   radiobrowser.Station{Name: "Anon.FM", State: "Moskva", Country: "The Russian Federation"},
			want: []string{
				"Moskva, The Russian Federation",
				"Anon.FM, Moskva, The Russian Federation",
				"Anon.FM, The Russian Federation",
			},
		},
		{
			name: "no state",
			in:   radiobrowser.Station{Name: "Night FM", Country: "Russia"},
			want: []string{"Night FM, Russia"},
		},
		{
			name: "no location hints",
			in:   radiobrowser.Station{Name: "  Night FM  "},
			want: []string{"Night FM"},
		},
		{
			name: "country alone is not worth a lookup",
			in:   radiobrowser.Station{Country: "Germany"},
			want: nil,
		},
		{
			name: "nothing at all",
			in:   radiobrowser.Station{},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := searchQueries(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("searchQueries = %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("query %d = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestEnrichStationsUsesStateHintFirst(t *testing.T) {
	ov := catalog.NewOverrides()
	station := unknownStation("uuid-1", "Anon.FM", 10)
	station.State = "Moskva"
	station.Country = "The Russian Federation"

	searcher := &fakeSearcher{places: map[string]geocode.Place{
		"Moskva, The Russian Federation": {
			DisplayName: "Moscow, Central Federal District, Russia",
			Latitude:    55.755826,
			Longitude:   37.6173,
		},
	}}

	added := enrichStations(context.Background(), []radiobrowser.Station{station}, ov, searcher, 5, time.Now(), quietLog)
	if added != 1 {
		t.Fatalf("added = %d, want 1", added)
	}
	if len(searcher.calls) != 1 {
		t.Fatalf("calls = %v, want the run to stop after the first successful query", searcher.calls)
	}
	if searcher.calls[0] != "Moskva, The Russian Federation" {
		t.Errorf("first query = %q, want the state hint", searcher.calls[0])
	}
	entry, ok := ov.Lookup("uuid-1")
	if !ok || entry.Timezone != "Europe/Moscow" {
		t.Errorf("override = %+v (found %v), want Europe/Moscow", entry, ok)
	}
}

func TestEnrichStationsStoresOverrideOnce(t *testing.T) {
	ov := catalog.NewOverrides()
	station := unknownStation("uuid-1", "Moscow FM", 10)

	searcher := &fakeSearcher{places: map[string]geocode.Place{
		"Moscow FM, Russia": {
			DisplayName: "Moscow, Central Federal District, Russia",
			Latitude:    55.755826,
			Longitude:   37.6173,
		},
	}}

	now := time.Date(2026, time.December, 24, 20, 0, 0, 0, time.UTC)
	added := enrichStations(context.Background(), []radiobrowser.Station{station}, ov, searcher, 5, now, quietLog)
	if added != 1 {
		t.Fatalf("added = %d, want 1", added)
	}
	if len(searcher.calls) != 1 {
		t.Fatalf("calls = %v, want a single lookup", searcher.calls)
	}

	entry, ok := ov.Lookup("uuid-1")
	if !ok {
		t.Fatal("no override stored for uuid-1")
	}
	if entry.Timezone != "Europe/Moscow" {
		t.Errorf("Timezone = %q, want Europe/Moscow", entry.Timezone)
	}
	if entry.Source != "nominatim" {
		t.Errorf("Source = %q, want nominatim", entry.Source)
	}
	if entry.Place == "" {
		t.Error("Place is empty, want the geocoder display name")
	}
	if entry.UpdatedAt != "2026-12-24T20:00:00Z" {
		t.Errorf("UpdatedAt = %q", entry.UpdatedAt)
	}
	if entry.Latitude == nil || *entry.Latitude != 55.755826 {
		t.Errorf("Latitude = %v", entry.Latitude)
	}

	// A second run must not repeat the lookup: the station now resolves from the
	// stored override.
	again := enrichStations(context.Background(), []radiobrowser.Station{station}, ov, searcher, 5, now, quietLog)
	if again != 0 {
		t.Errorf("second run added %d overrides, want 0", again)
	}
	if len(searcher.calls) != 1 {
		t.Errorf("calls after second run = %v, want still 1", searcher.calls)
	}
}

func TestEnrichStationsPrefersMostClickedAndHonoursBudget(t *testing.T) {
	ov := catalog.NewOverrides()
	popular := unknownStation("uuid-popular", "Popular FM", 500)
	rare := unknownStation("uuid-rare", "Rare FM", 5)

	searcher := &fakeSearcher{places: map[string]geocode.Place{
		"Popular FM, Russia": {DisplayName: "Moscow, Russia", Latitude: 55.75, Longitude: 37.62},
		"Rare FM, Russia":    {DisplayName: "Moscow, Russia", Latitude: 55.75, Longitude: 37.62},
	}}

	added := enrichStations(context.Background(), []radiobrowser.Station{rare, popular}, ov, searcher, 1, time.Now(), quietLog)
	if added != 1 {
		t.Fatalf("added = %d, want 1", added)
	}
	if len(searcher.calls) != 1 || searcher.calls[0] != "Popular FM, Russia" {
		t.Errorf("calls = %v, want only the most clicked station", searcher.calls)
	}
	if _, ok := ov.Lookup("uuid-rare"); ok {
		t.Error("the budget was spent on the wrong station")
	}
}

func TestEnrichStationsSkipsUnmatchedStations(t *testing.T) {
	ov := catalog.NewOverrides()
	station := unknownStation("uuid-1", "Obscure FM", 10)
	searcher := &fakeSearcher{places: map[string]geocode.Place{}}

	if added := enrichStations(context.Background(), []radiobrowser.Station{station}, ov, searcher, 5, time.Now(), quietLog); added != 0 {
		t.Errorf("added = %d, want 0 for an unmatched station", added)
	}
	if len(searcher.calls) != 1 {
		t.Errorf("calls = %v, want 1", searcher.calls)
	}
	if ov.Len() != 0 {
		t.Errorf("overrides = %d, want 0", ov.Len())
	}
}

func TestEnrichStationsStopsOnError(t *testing.T) {
	ov := catalog.NewOverrides()
	first := unknownStation("uuid-1", "First FM", 50)
	second := unknownStation("uuid-2", "Second FM", 10)
	searcher := &fakeSearcher{err: errors.New("rate limited")}

	if added := enrichStations(context.Background(), []radiobrowser.Station{first, second}, ov, searcher, 5, time.Now(), quietLog); added != 0 {
		t.Errorf("added = %d, want 0", added)
	}
	if len(searcher.calls) != 1 {
		t.Errorf("calls = %v, want the run to stop after the first error", searcher.calls)
	}
}

func TestEnrichStationsIgnoresPlaceWithoutKnownZone(t *testing.T) {
	ov := catalog.NewOverrides()
	station := unknownStation("uuid-1", "Tokyo FM", 10)
	searcher := &fakeSearcher{places: map[string]geocode.Place{
		"Tokyo FM, Russia": {DisplayName: "Zürich, Switzerland", Latitude: 47.37, Longitude: 8.54},
	}}

	// RU has no reference point near Zürich, so nothing is stored.
	if added := enrichStations(context.Background(), []radiobrowser.Station{station}, ov, searcher, 5, time.Now(), quietLog); added != 0 {
		t.Errorf("added = %d, want 0", added)
	}
	if ov.Len() != 0 {
		t.Errorf("overrides = %d, want 0", ov.Len())
	}
}

func TestFormatCountsSortsByCountThenName(t *testing.T) {
	got := formatCounts(map[string]int{"b": 2, "a": 2, "c": 5})
	if got != "c=5 a=2 b=2" {
		t.Errorf("formatCounts = %q, want %q", got, "c=5 a=2 b=2")
	}
	if got := formatCounts(nil); got != "none" {
		t.Errorf("formatCounts(nil) = %q, want none", got)
	}
}

func TestMirrorListUsesExplicitMirrors(t *testing.T) {
	got := mirrorList(context.Background(), "https://one.test/, https://two.test", false, quietLog)
	if len(got) != 2 || got[0] != "https://one.test" || got[1] != "https://two.test" {
		t.Errorf("mirrorList = %v", got)
	}
}

func TestMirrorListFallsBackToStaticMirrors(t *testing.T) {
	got := mirrorList(context.Background(), "", false, quietLog)
	if len(got) != len(radiobrowser.DefaultBaseURLs) {
		t.Fatalf("mirrorList = %v, want the static defaults", got)
	}
	for i, want := range radiobrowser.DefaultBaseURLs {
		if got[i] != want {
			t.Errorf("mirror %d = %q, want %q", i, got[i], want)
		}
	}
}
