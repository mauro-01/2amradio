package catalog

import (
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

func TestBuildOrdersStationsByClicks(t *testing.T) {
	cat, stats := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})

	if cat.Count != 3 || len(cat.Stations) != 3 {
		t.Fatalf("Count = %d, len = %d, want 3", cat.Count, len(cat.Stations))
	}
	wantIDs := []string{"uuid-new-york", "uuid-unknown", "uuid-bavaria"}
	for i, want := range wantIDs {
		if cat.Stations[i].ID != want {
			t.Errorf("Stations[%d].ID = %q, want %q", i, cat.Stations[i].ID, want)
		}
	}
	if stats.Kept != 3 || stats.Fetched != 3 || stats.Unresolved != 1 {
		t.Errorf("stats = %+v, want kept 3, fetched 3, unresolved 1", stats)
	}
	if stats.Sources[SourceSubdivision] != 1 {
		t.Errorf("Sources[%s] = %d, want 1", SourceSubdivision, stats.Sources[SourceSubdivision])
	}
	if stats.Sources[SourceCountry] != 1 {
		t.Errorf("Sources[%s] = %d, want 1 (Germany is a single-zone country)", SourceCountry, stats.Sources[SourceCountry])
	}
	if stats.Sources[SourceUnknown] != 1 {
		t.Errorf("Sources[%s] = %d, want 1", SourceUnknown, stats.Sources[SourceUnknown])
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
	if cat.ExpiresAt != "2026-01-16T00:00:00Z" {
		t.Errorf("ExpiresAt = %q, want now + DefaultTTL (12h)", cat.ExpiresAt)
	}
}

func TestBuildComputesOffsetsAndKeepsUnknownStations(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow, TTL: 12 * time.Hour})

	newYork := cat.Stations[0]
	if newYork.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York", newYork.Timezone)
	}
	if newYork.TimezoneSource != SourceSubdivision {
		t.Errorf("TimezoneSource = %q, want %q", newYork.TimezoneSource, SourceSubdivision)
	}
	if newYork.UTCOffsetMinutes == nil || *newYork.UTCOffsetMinutes != -300 {
		t.Errorf("UTCOffsetMinutes = %v, want -300", newYork.UTCOffsetMinutes)
	}
	if newYork.UTCOffset == nil || *newYork.UTCOffset != "-05:00" {
		t.Errorf("UTCOffset = %v, want -05:00", newYork.UTCOffset)
	}

	unknown := cat.Stations[1]
	if unknown.Timezone != "" {
		t.Errorf("Timezone = %q, want empty", unknown.Timezone)
	}
	if unknown.TimezoneSource != SourceUnknown {
		t.Errorf("TimezoneSource = %q, want %q", unknown.TimezoneSource, SourceUnknown)
	}
	if unknown.UTCOffsetMinutes != nil || unknown.UTCOffset != nil {
		t.Errorf("offsets = (%v, %v), want both nil", unknown.UTCOffsetMinutes, unknown.UTCOffset)
	}

	bavaria := cat.Stations[2]
	if bavaria.Timezone != "Europe/Berlin" {
		t.Errorf("Timezone = %q, want Europe/Berlin", bavaria.Timezone)
	}
	if bavaria.UTCOffset == nil || *bavaria.UTCOffset != "+01:00" {
		t.Errorf("UTCOffset = %v, want +01:00", bavaria.UTCOffset)
	}
}

func TestBuildAppliesOverridesAndCoordinates(t *testing.T) {
	raw := buildFixture()
	ov := NewOverrides()
	lat, lon := 40.71, -74.01
	ov.Set("uuid-unknown", Override{
		Timezone:  "America/Chicago",
		Source:    "manual",
		Latitude:  &lat,
		Longitude: &lon,
	})

	cat, stats := Build(raw, BuildOptions{Now: testNow, TTL: 12 * time.Hour, Overrides: ov})

	if stats.Unresolved != 0 {
		t.Errorf("Unresolved = %d, want 0", stats.Unresolved)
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
		if s.Latitude == nil || *s.Latitude != lat {
			t.Errorf("Latitude = %v, want %v from the override", s.Latitude, lat)
		}
	}
	if !found {
		t.Fatal("uuid-unknown missing from the catalog")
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
	if cat.Count != 3 {
		t.Errorf("Count = %d, want 3", cat.Count)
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

func TestMarshalKeepsHTMLReadable(t *testing.T) {
	raw := buildFixture()
	raw[0].Name = "Rock & Roll <3"
	cat, _ := Build(raw, BuildOptions{Now: testNow})

	data, err := Marshal(cat)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(data), "Rock & Roll <3") {
		t.Errorf("JSON escaped HTML characters: %s", data)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Error("JSON does not end with a newline")
	}
}

func TestBuildKeepsFlaggedStationsAndPublishesTheWarning(t *testing.T) {
	raw := buildFixture() // uuid-new-york (100 clicks), uuid-unknown (50), uuid-bavaria (5)

	reports := NewReports()
	reports.Set("uuid-new-york", StationReport{
		Problems:       []string{ProblemSilent},
		Reports:        2,
		Status:         StatusReported,
		URL:            "https://example.test/stream",
		LastReportedAt: "2026-12-25T03:00:00Z",
		LastProbe:      ProbeSummary{Result: "ok"},
	})
	reports.Set("uuid-bavaria", StationReport{
		Problems:  []string{ProblemNoAudio},
		Reports:   1,
		Status:    StatusConfirmedBroken,
		URL:       "https://example.test/bavaria",
		LastProbe: ProbeSummary{Result: "dead"},
	})

	cat, stats := Build(raw, BuildOptions{Now: testNow, TTL: 12 * time.Hour, Reports: reports})

	if cat.Count != 3 {
		t.Fatalf("Count = %d, want 3: reports must never drop a station", cat.Count)
	}
	if stats.Flagged != 2 || stats.Confirmed != 1 {
		t.Errorf("stats flagged=%d confirmed=%d, want 2 and 1", stats.Flagged, stats.Confirmed)
	}

	byID := map[string]Station{}
	for _, s := range cat.Stations {
		byID[s.ID] = s
	}

	newYork := byID["uuid-new-york"]
	if newYork.Report == nil {
		t.Fatal("uuid-new-york has no report flag")
	}
	if newYork.Report.Confirmed {
		t.Error("uuid-new-york flag should not be confirmed")
	}
	if newYork.Report.Reports != 2 || len(newYork.Report.Problems) != 1 || newYork.Report.Problems[0] != ProblemSilent {
		t.Errorf("flag = %+v", *newYork.Report)
	}

	bavaria := byID["uuid-bavaria"]
	if bavaria.Report == nil || !bavaria.Report.Confirmed {
		t.Errorf("bavaria flag = %+v, want confirmed", bavaria.Report)
	}
	if bavaria.Report.Probe != "dead" {
		t.Errorf("bavaria probe = %q, want dead", bavaria.Report.Probe)
	}

	if byID["uuid-unknown"].Report != nil {
		t.Errorf("uuid-unknown should have no flag, got %+v", *byID["uuid-unknown"].Report)
	}

	// Sorting is unchanged: reports never reorder or hide anything.
	if cat.Stations[0].ID != "uuid-new-york" {
		t.Errorf("first station = %q, want uuid-new-york (clicks order untouched)", cat.Stations[0].ID)
	}
}

func TestBuildPublishesReportURL(t *testing.T) {
	cat, _ := Build(buildFixture(), BuildOptions{Now: testNow, ReportURL: "https://example.test/issues/new"})
	if cat.ReportURL != "https://example.test/issues/new" {
		t.Errorf("ReportURL = %q", cat.ReportURL)
	}

	without, _ := Build(buildFixture(), BuildOptions{Now: testNow})
	if without.ReportURL != "" {
		t.Errorf("ReportURL = %q, want empty when reporting is disabled", without.ReportURL)
	}
	data, err := Marshal(without)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(data), "report_url") {
		t.Error("report_url should be omitted when empty")
	}
}

func TestBuildLimitsTagsAndLanguages(t *testing.T) {
	s := healthyStation()
	s.UUID = "uuid-tags"
	s.Tags = "a,b,c,d,e,f,g,h,i,j,k,l,m,n"
	s.LanguageCodes = "aa,bb,cc,dd,ee,ff,gg,hh,ii,jj"

	cat, _ := Build([]radiobrowser.Station{s}, BuildOptions{Now: testNow})
	if got := len(cat.Stations[0].Tags); got != maxTags {
		t.Errorf("tags = %d, want %d", got, maxTags)
	}
	if got := len(cat.Stations[0].LanguageCodes); got != maxLanguages {
		t.Errorf("language codes = %d, want %d", got, maxLanguages)
	}
}
