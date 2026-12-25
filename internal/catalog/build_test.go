package catalog

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

var testNow = time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)

func buildFixture() []radiobrowser.Station {
	newYork := healthyStation()
	newYork.UUID = "uuid-new-york"
	newYork.Name = "New York Night"
	newYork.CountryCode = "US"
	newYork.ISO31662 = "US-NY"
	newYork.State = "New York"
	newYork.Clicks = 100

	unknown := healthyStation()
	unknown.UUID = "uuid-unknown"
	unknown.Name = "Somewhere Radio"
	unknown.CountryCode = "US" // multi-zone country, no state, no coordinates
	unknown.ISO31662 = ""
	unknown.State = ""
	unknown.GeoLat, unknown.GeoLong = nil, nil
	unknown.Clicks = 50
	unknown.URL = "https://example.test/unknown"
	unknown.URLResolved = "https://example.test/unknown"

	bavaria := healthyStation()
	bavaria.UUID = "uuid-bavaria"
	bavaria.Name = "Bavaria Late"
	bavaria.Clicks = 5
	bavaria.URL = "https://example.test/bavaria"
	bavaria.URLResolved = "https://example.test/bavaria"

	return []radiobrowser.Station{unknown, bavaria, newYork}
}

func TestBuildPublishesResolvedStationsOnly(t *testing.T) {
	cat, stats := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})

	if cat.SchemaVersion != SchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", cat.SchemaVersion, SchemaVersion)
	}
	if cat.Count != 2 || len(cat.Stations) != 2 {
		t.Fatalf("Count = %d, len = %d, want 2 (the station without a timezone is not published)", cat.Count, len(cat.Stations))
	}
	for _, s := range cat.Stations {
		if s.ID == "uuid-unknown" {
			t.Error("the catalog holds a station without a usable timezone")
		}
	}
	if stats.Fetched != 3 || stats.Kept != 2 || stats.Unresolved != 1 {
		t.Errorf("stats = kept %d, fetched %d, unresolved %d; want 2, 3, 1", stats.Kept, stats.Fetched, stats.Unresolved)
	}
	if len(stats.UnresolvedStations) != 1 || stats.UnresolvedStations[0].ID != "uuid-unknown" {
		t.Errorf("UnresolvedStations = %+v, want uuid-unknown", stats.UnresolvedStations)
	}
	if stats.Sources[SourceSubdivision] != 1 || stats.Sources[SourceCountry] != 1 || stats.Sources[SourceUnknown] != 1 {
		t.Errorf("Sources = %v, want one subdivision, one country, one unknown", stats.Sources)
	}
	if cat.Stations[0].ID != "uuid-new-york" || cat.Stations[1].ID != "uuid-bavaria" {
		t.Errorf("stations = %q, %q, want the most-clicked bucket first", cat.Stations[0].ID, cat.Stations[1].ID)
	}
}

// A handful of extra clicks must not reshuffle the published order: stations
// within one click bucket are ordered by name, and the buckets themselves are
// ordered by popularity.
func TestBuildOrdersByClickBucketThenName(t *testing.T) {
	low := healthyStation()
	low.UUID = "uuid-low"
	low.Name = "A Low"
	low.Clicks = 0

	midB := healthyStation()
	midB.UUID = "uuid-mid-b"
	midB.Name = "B Mid"
	midB.URL, midB.URLResolved = "https://example.test/mid-b", "https://example.test/mid-b"
	midB.Clicks = 30

	midA := healthyStation()
	midA.UUID = "uuid-mid-a"
	midA.Name = "A Mid"
	midA.URL, midA.URLResolved = "https://example.test/mid-a", "https://example.test/mid-a"
	midA.Clicks = 35 // same bucket as midB (25..99)

	high := healthyStation()
	high.UUID = "uuid-high"
	high.Name = "Z High"
	high.URL, high.URLResolved = "https://example.test/high", "https://example.test/high"
	high.Clicks = 600

	cat, _ := Build([]radiobrowser.Station{low, midB, midA, high}, BuildOptions{Now: testNow})
	want := []string{"uuid-high", "uuid-mid-a", "uuid-mid-b", "uuid-low"}
	for i, id := range want {
		if cat.Stations[i].ID != id {
			t.Fatalf("Stations[%d] = %q, want order %v", i, cat.Stations[i].ID, want)
		}
	}
}

// The published station holds only what the page reads: no favicons, no
// coordinates, no click counts, and no limited/full catalog envelope either.
func TestBuildPublishesOnlyPageFields(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow, API: "https://mirror.test"})
	data, err := Marshal(cat)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("catalog JSON: %v", err)
	}
	for _, forbidden := range []string{"variant", "total_count", "full", "version"} {
		if _, ok := doc[forbidden]; ok {
			t.Errorf("envelope holds %q, want the single catalog only", forbidden)
		}
	}
	for _, want := range []string{"schema_version", "generated_at", "expires_at", "source", "count", "stations"} {
		if _, ok := doc[want]; !ok {
			t.Errorf("envelope is missing %q", want)
		}
	}

	var stations []map[string]json.RawMessage
	if err := json.Unmarshal(doc["stations"], &stations); err != nil {
		t.Fatalf("stations: %v", err)
	}
	for _, forbidden := range []string{
		"homepage", "favicon", "country_code", "subdivision_code", "latitude",
		"longitude", "utc_offset", "language_codes", "clicks",
	} {
		if _, ok := stations[0][forbidden]; ok {
			t.Errorf("station holds %q, which the page never reads", forbidden)
		}
	}
	for _, want := range []string{
		"id", "name", "stream_url", "country", "state", "tags", "codec",
		"bitrate_kbps", "timezone", "timezone_source", "utc_offset_minutes",
	} {
		if _, ok := stations[0][want]; !ok {
			t.Errorf("station is missing %q", want)
		}
	}
}

func TestBuildWritesUTCMetadata(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 6 * time.Hour})

	if cat.SchemaVersion != SchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", cat.SchemaVersion, SchemaVersion)
	}
	if cat.GeneratedAt != "2026-01-15T12:00:00Z" {
		t.Errorf("GeneratedAt = %q", cat.GeneratedAt)
	}
	if cat.ExpiresAt != "2026-01-15T18:00:00Z" {
		t.Errorf("ExpiresAt = %q", cat.ExpiresAt)
	}
}

func TestBuildNormalizesTimestampsToUTC(t *testing.T) {
	loc := time.FixedZone("UTC+2", 2*60*60)
	local := time.Date(2026, time.January, 15, 14, 0, 0, 0, loc)

	cat, _ := Build(buildFixture(), BuildOptions{Now: local, TTL: 12 * time.Hour})
	if cat.GeneratedAt != "2026-01-15T12:00:00Z" {
		t.Errorf("GeneratedAt = %q, want the UTC instant", cat.GeneratedAt)
	}
	if cat.ExpiresAt != "2026-01-16T00:00:00Z" {
		t.Errorf("ExpiresAt = %q, want the UTC instant", cat.ExpiresAt)
	}
}

func TestBuildDefaultsTTL(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow})
	if cat.ExpiresAt != "2026-01-16T12:00:00Z" {
		t.Errorf("ExpiresAt = %q, want now + DefaultTTL (24h)", cat.ExpiresAt)
	}
}

func TestBuildComputesOffsets(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})

	newYork := cat.Stations[0]
	if newYork.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York", newYork.Timezone)
	}
	if newYork.TimezoneSource != SourceSubdivision {
		t.Errorf("TimezoneSource = %q, want %q", newYork.TimezoneSource, SourceSubdivision)
	}
	if newYork.UTCOffsetMinutes != -300 {
		t.Errorf("UTCOffsetMinutes = %d, want -300", newYork.UTCOffsetMinutes)
	}

	bavaria := cat.Stations[1]
	if bavaria.Timezone != "Europe/Berlin" {
		t.Errorf("Timezone = %q, want Europe/Berlin", bavaria.Timezone)
	}
	if bavaria.TimezoneSource != SourceCountry {
		t.Errorf("TimezoneSource = %q, want %q", bavaria.TimezoneSource, SourceCountry)
	}
	if bavaria.UTCOffsetMinutes != 60 {
		t.Errorf("UTCOffsetMinutes = %d, want 60", bavaria.UTCOffsetMinutes)
	}
}

func TestBuildAppliesOverrides(t *testing.T) {
	ov := NewOverrides()
	ov.Set("uuid-unknown", Override{Timezone: "America/Chicago", Source: "manual"})

	cat, stats := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour, Overrides: ov})

	if stats.Unresolved != 0 || len(stats.UnresolvedStations) != 0 {
		t.Errorf("unresolved = %d (%d listed), want 0", stats.Unresolved, len(stats.UnresolvedStations))
	}
	if cat.Count != 3 {
		t.Fatalf("Count = %d, want 3", cat.Count)
	}
	var found bool
	for _, s := range cat.Stations {
		if s.ID != "uuid-unknown" {
			continue
		}
		found = true
		if s.Timezone != "America/Chicago" {
			t.Errorf("Timezone = %q, want America/Chicago", s.Timezone)
		}
		if s.TimezoneSource != SourceOverride {
			t.Errorf("TimezoneSource = %q, want %q", s.TimezoneSource, SourceOverride)
		}
	}
	if !found {
		t.Fatal("uuid-unknown missing from the catalog after the override")
	}
}

func TestBuildDropsFilteredStations(t *testing.T) {
	raw := buildFixture()
	broken := healthyStation()
	broken.UUID = "uuid-broken"
	broken.URL = "http://example.test/stream"
	broken.URLResolved = "http://example.test/stream"
	raw = append(raw, broken)

	cat, stats := Build(raw, BuildOptions{Now: testNow})
	if cat.Count != 2 {
		t.Errorf("Count = %d, want 2", cat.Count)
	}
	if stats.Dropped[DropStreamURL] != 1 {
		t.Errorf("Dropped[%s] = %d, want 1", DropStreamURL, stats.Dropped[DropStreamURL])
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	first, _ := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})
	second, _ := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})

	a, err := Marshal(first)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	b, err := Marshal(second)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(a) != string(b) {
		t.Error("two identical builds produced different JSON")
	}
}

func TestMarshalOneStationPerLine(t *testing.T) {
	raw := buildFixture()
	raw[2].Name = "Rock & Roll <3"
	cat, _ := Build(raw, BuildOptions{Now: testNow})
	cat.GzipBytes = 1234

	data, err := Marshal(cat)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "Rock & Roll <3") {
		t.Errorf("JSON escaped HTML characters: %s", text)
	}
	if !strings.HasSuffix(text, "}\n") {
		t.Error("JSON does not end with a closing brace and a newline")
	}
	// One line per station plus the envelope lines (gzip_bytes included).
	if got, want := strings.Count(text, "\n"), len(cat.Stations)+10; got != want {
		t.Errorf("JSON has %d lines, want %d (envelope + one line per station)", got, want)
	}
	for _, s := range cat.Stations {
		if !strings.Contains(text, `    {"id":"`+s.ID+`"`) {
			t.Errorf("no single-line entry for station %s", s.ID)
		}
	}
	if !strings.Contains(text, `"gzip_bytes": 1234`) {
		t.Errorf("gzip_bytes missing from the envelope: %s", text)
	}

	var back Catalog
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("catalog JSON does not round-trip: %v", err)
	}
	if back.Count != cat.Count || len(back.Stations) != len(cat.Stations) {
		t.Errorf("round-trip = count %d, %d stations; want %d, %d", back.Count, len(back.Stations), cat.Count, len(cat.Stations))
	}
	if back.GzipBytes != 1234 {
		t.Errorf("GzipBytes = %d, want 1234", back.GzipBytes)
	}
}

func TestBuildLimitsTags(t *testing.T) {
	s := healthyStation()
	s.UUID = "uuid-tags"
	s.Tags = "a,b,c,d,e,f,g,h,i,j,k,l,m,n"

	cat, _ := Build([]radiobrowser.Station{s}, BuildOptions{Now: testNow})
	if got := len(cat.Stations[0].Tags); got != maxTags {
		t.Errorf("tags = %d, want %d", got, maxTags)
	}
}

func TestEmptyHours(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow})

	got := EmptyHours(cat.Stations)
	if len(got) != 22 {
		t.Fatalf("EmptyHours = %v, want 22 empty hours (only 01 and 07 are covered)", got)
	}
	seen := map[int]bool{}
	for _, h := range got {
		seen[h] = true
	}
	if seen[1] || seen[7] {
		t.Errorf("EmptyHours = %v, want 01 and 07 covered (Berlin +01:00, New York -05:00)", got)
	}
	if !seen[0] || !seen[2] || !seen[23] {
		t.Errorf("EmptyHours = %v, want 00, 02 and 23 empty", got)
	}
}
