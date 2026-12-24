package main

import (
	"strings"
	"testing"
	"time"

	"github.com/mauro-01/2amradio/internal/catalog"
	"github.com/mauro-01/2amradio/internal/probe"
)

const testUUID = "b6fa9d93-97bf-48b0-8624-e8f84b817823"

// issueBody is what GitHub generates for the station report issue form.
const issueBody = `### Station ID

b6fa9d93-97bf-48b0-8624-e8f84b817823

### Station name

Anon.FM

### Stream URL

https://example.test/anon

### Problem

Plays but is silent

### Details

Volume up, no sound for two nights.
`

func okProbe() probe.Report {
	return probe.Report{
		URL:         "https://example.test/anon",
		HTTPStatus:  200,
		ContentType: "audio/mpeg",
		Result:      probe.ResultOK,
		CheckedAt:   time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC),
	}
}

func deadProbe() probe.Report {
	return probe.Report{
		URL:        "https://example.test/anon",
		HTTPStatus: 404,
		Result:     probe.ResultDead,
		Detail:     "unexpected status 404",
		CheckedAt:  time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC),
	}
}

func testStations() map[string]stationRef {
	return map[string]stationRef{
		testUUID: {ID: testUUID, Name: "Anon.FM", StreamURL: "https://example.test/anon"},
	}
}

func TestParseIssueBody(t *testing.T) {
	sections := parseIssueBody(issueBody)
	tests := []struct{ label, want string }{
		{"station id", testUUID},
		{"station name", "Anon.FM"},
		{"stream url", "https://example.test/anon"},
		{"problem", "Plays but is silent"},
		{"details", "Volume up, no sound for two nights."},
	}
	for _, tt := range tests {
		if got := sections[tt.label]; got != tt.want {
			t.Errorf("sections[%q] = %q, want %q", tt.label, got, tt.want)
		}
	}
	if len(sections) != len(tests) {
		t.Errorf("parsed %d sections, want %d: %v", len(sections), len(tests), sections)
	}
}

func TestProblemFromLabel(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"No audio", catalog.ProblemNoAudio},
		{"Plays but is silent", catalog.ProblemSilent},
		{"Wrong location", catalog.ProblemWrongLocation},
		{"Something else", catalog.ProblemOther},
		{"", catalog.ProblemOther},
		{"silent", catalog.ProblemSilent},
		{"no_audio", catalog.ProblemNoAudio},
	}
	for _, tt := range tests {
		if got := problemFromLabel(tt.in); got != tt.want {
			t.Errorf("problemFromLabel(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRecordReportStoresAndDeduplicates(t *testing.T) {
	reports := catalog.NewReports()
	now := time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC)
	quiet := func(string, ...any) {}
	ok := func(string) probe.Report { return okProbe() }

	comment, err := recordReport(reports, testStations(), issueBody, 7, ok, now, quiet)
	if err != nil {
		t.Fatalf("recordReport: %v", err)
	}

	entry, found := reports.Lookup(testUUID)
	if !found {
		t.Fatal("no entry stored")
	}
	if entry.Problems[0] != catalog.ProblemSilent {
		t.Errorf("Problems = %v, want silent", entry.Problems)
	}
	if entry.Status != catalog.StatusReported {
		t.Errorf("Status = %q, want reported (probe answered with audio)", entry.Status)
	}
	if entry.Reports != 1 || len(entry.Issues) != 1 || entry.Issues[0] != 7 {
		t.Errorf("Reports = %d, Issues = %v", entry.Reports, entry.Issues)
	}
	if entry.URL != "https://example.test/anon" {
		t.Errorf("URL = %q", entry.URL)
	}
	if entry.FirstReportedAt != "2026-12-25T03:00:00Z" || entry.LastReportedAt != "2026-12-25T03:00:00Z" {
		t.Errorf("timestamps = %q / %q", entry.FirstReportedAt, entry.LastReportedAt)
	}
	if !strings.Contains(comment, "Anon.FM") || !strings.Contains(comment, "reported") {
		t.Errorf("comment = %q", comment)
	}

	// Re-running the same issue must not double count.
	if _, err := recordReport(reports, testStations(), issueBody, 7, ok, now, quiet); err != nil {
		t.Fatalf("second recordReport: %v", err)
	}
	entry, _ = reports.Lookup(testUUID)
	if entry.Reports != 1 {
		t.Errorf("Reports = %d after re-running the same issue, want 1", entry.Reports)
	}

	// A different issue counts once more.
	if _, err := recordReport(reports, testStations(), issueBody, 8, ok, now, quiet); err != nil {
		t.Fatalf("third recordReport: %v", err)
	}
	entry, _ = reports.Lookup(testUUID)
	if entry.Reports != 2 || len(entry.Issues) != 2 {
		t.Errorf("Reports = %d, Issues = %v, want 2", entry.Reports, entry.Issues)
	}
}

func TestRecordReportConfirmsBrokenStreams(t *testing.T) {
	reports := catalog.NewReports()
	now := time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC)
	quiet := func(string, ...any) {}

	comment, err := recordReport(reports, testStations(), issueBody, 9, func(string) probe.Report { return deadProbe() }, now, quiet)
	if err != nil {
		t.Fatalf("recordReport: %v", err)
	}
	entry, _ := reports.Lookup(testUUID)
	if entry.Status != catalog.StatusConfirmedBroken {
		t.Errorf("Status = %q, want confirmed_broken", entry.Status)
	}
	if entry.LastProbe.Result != string(probe.ResultDead) {
		t.Errorf("LastProbe = %+v", entry.LastProbe)
	}
	if !strings.Contains(comment, "confirmed_broken") {
		t.Errorf("comment = %q, want the status", comment)
	}
}

func TestRecordReportRejectsUnknownStations(t *testing.T) {
	reports := catalog.NewReports()
	now := time.Now()
	quiet := func(string, ...any) {}
	ok := func(string) probe.Report { return okProbe() }

	if _, err := recordReport(reports, testStations(), issueBody, 1, ok, now, quiet); err != nil {
		t.Fatalf("baseline recordReport: %v", err)
	}
	// The id is structurally fine but not in the catalog.
	if _, err := recordReport(reports, map[string]stationRef{}, issueBody, 2, ok, now, quiet); err == nil {
		t.Error("recordReport accepted a station that is not in the catalog")
	}
	// Malformed body.
	badBody := "### Station ID\n\nnot-a-uuid\n"
	if _, err := recordReport(reports, testStations(), badBody, 3, ok, now, quiet); err == nil {
		t.Error("recordReport accepted an invalid station id")
	}
	if reports.Len() != 1 {
		t.Errorf("reports = %d, want 1", reports.Len())
	}
}

func TestReprobeClearsFixedStations(t *testing.T) {
	reports := catalog.NewReports()
	old := time.Date(2026, time.December, 10, 3, 0, 0, 0, time.UTC)
	now := time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC)
	quiet := func(string, ...any) {}

	reports.Set(testUUID, catalog.StationReport{
		Problems: []string{catalog.ProblemSilent},
		Reports:  1,
		Status:   catalog.StatusConfirmedBroken,
		URL:      "https://example.test/anon",
		LastProbe: catalog.ProbeSummary{
			At:     old.Format(time.RFC3339),
			Result: string(probe.ResultDead),
		},
	})

	checked, cleared, err := reprobeEntries(reports, testStations(), 7*24*time.Hour, func(string) probe.Report {
		return okProbe()
	}, now, quiet)
	if err != nil {
		t.Fatalf("reprobeEntries: %v", err)
	}
	if checked != 1 || cleared != 1 {
		t.Errorf("checked = %d, cleared = %d, want 1 and 1", checked, cleared)
	}
	entry, _ := reports.Lookup(testUUID)
	if entry.Status != catalog.StatusCleared {
		t.Errorf("Status = %q, want cleared", entry.Status)
	}
	if entry.LastProbe.Result != string(probe.ResultOK) {
		t.Errorf("LastProbe = %+v", entry.LastProbe)
	}
	if _, ok := reports.Flag(testUUID, "https://example.test/anon"); ok {
		t.Error("a cleared report still flags the station")
	}
}

func TestReprobeSkipsRecentEntries(t *testing.T) {
	reports := catalog.NewReports()
	now := time.Date(2026, time.December, 25, 3, 0, 0, 0, time.UTC)
	quiet := func(string, ...any) {}

	reports.Set(testUUID, catalog.StationReport{
		Problems:  []string{catalog.ProblemSilent},
		Reports:   1,
		Status:    catalog.StatusReported,
		URL:       "https://example.test/anon",
		LastProbe: catalog.ProbeSummary{At: now.Add(-time.Hour).Format(time.RFC3339), Result: "ok"},
	})

	checked, _, err := reprobeEntries(reports, testStations(), 7*24*time.Hour, func(string) probe.Report {
		t.Error("probed an entry that was checked an hour ago")
		return okProbe()
	}, now, quiet)
	if err != nil {
		t.Fatalf("reprobeEntries: %v", err)
	}
	if checked != 0 {
		t.Errorf("checked = %d, want 0", checked)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("  short  ", 20); got != "short" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate(strings.Repeat("a", 30), 10); !strings.HasSuffix(got, "…") {
		t.Errorf("truncate(long) = %q, want an ellipsis", got)
	}
}
