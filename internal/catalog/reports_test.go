package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadReportsMissingFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "station_reports.json")
	reports, err := LoadReports(path)
	if err != nil {
		t.Fatalf("LoadReports: %v", err)
	}
	if reports.Len() != 0 {
		t.Errorf("Len = %d, want 0", reports.Len())
	}
	if reports.Version != ReportsVersion {
		t.Errorf("Version = %d, want %d", reports.Version, ReportsVersion)
	}
	if reports.Dirty() {
		t.Error("fresh reports should not be dirty")
	}
}

func TestReportsSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "station_reports.json")
	reports := NewReports()

	if reports.Set("", StationReport{Problems: []string{ProblemSilent}}) {
		t.Error("Set accepted an empty UUID")
	}

	entry := StationReport{
		Problems:        []string{ProblemSilent},
		Reports:         2,
		Issues:          []int{12, 15},
		Status:          StatusReported,
		URL:             "https://example.test/stream",
		FirstReportedAt: "2026-12-24T21:40:00Z",
		LastReportedAt:  "2026-12-25T03:00:00Z",
		LastProbe:       ProbeSummary{At: "2026-12-25T03:00:01Z", HTTPStatus: 200, ContentType: "audio/mpeg", Result: "ok"},
	}
	if !reports.Set("uuid-1", entry) {
		t.Fatal("Set reported no change for a new entry")
	}
	if reports.Set("uuid-1", entry) {
		t.Error("Set reported a change for an identical entry")
	}
	if !reports.Dirty() {
		t.Error("Dirty = false after Set")
	}
	if err := reports.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if reports.Dirty() {
		t.Error("Dirty = true after Save")
	}

	reloaded, err := LoadReports(path)
	if err != nil {
		t.Fatalf("LoadReports: %v", err)
	}
	got, ok := reloaded.Lookup("uuid-1")
	if !ok {
		t.Fatal("uuid-1 missing after reload")
	}
	if got.Status != StatusReported || got.Reports != 2 || len(got.Issues) != 2 {
		t.Errorf("entry = %+v", got)
	}
	if got.LastProbe.Result != "ok" || got.LastProbe.HTTPStatus != 200 {
		t.Errorf("LastProbe = %+v", got.LastProbe)
	}

	if !reloaded.Remove("uuid-1") {
		t.Error("Remove reported no change for an existing entry")
	}
	if reloaded.Remove("uuid-1") {
		t.Error("Remove reported a change for a missing entry")
	}
	if reloaded.Len() != 0 {
		t.Errorf("Len = %d, want 0 after Remove", reloaded.Len())
	}
}

func TestReportsFlag(t *testing.T) {
	stream := "https://example.test/stream"

	tests := []struct {
		name       string
		entry      StationReport
		useEntry   bool
		streamURL  string
		wantOK     bool
		wantConf   bool
		wantReport int
	}{
		{
			name:     "no entry",
			useEntry: false,
			wantOK:   false,
		},
		{
			name: "reported by two listeners",
			entry: StationReport{
				Problems: []string{ProblemSilent}, Reports: 2, Status: StatusReported,
				URL: stream, LastReportedAt: "2026-12-25T03:00:00Z",
				LastProbe: ProbeSummary{Result: "ok"},
			},
			useEntry:   true,
			streamURL:  stream,
			wantOK:     true,
			wantConf:   false,
			wantReport: 2,
		},
		{
			name: "confirmed broken by the probe",
			entry: StationReport{
				Problems: []string{ProblemNoAudio}, Reports: 1, Status: StatusConfirmedBroken,
				URL: stream, LastProbe: ProbeSummary{Result: "dead"},
			},
			useEntry:   true,
			streamURL:  stream,
			wantOK:     true,
			wantConf:   true,
			wantReport: 1,
		},
		{
			name: "cleared after a later probe",
			entry: StationReport{
				Problems: []string{ProblemSilent}, Reports: 1, Status: StatusCleared, URL: stream,
			},
			useEntry:  true,
			streamURL: stream,
			wantOK:    false,
		},
		{
			name: "only a location complaint",
			entry: StationReport{
				Problems: []string{ProblemWrongLocation}, Reports: 1, Status: StatusReported, URL: stream,
			},
			useEntry:  true,
			streamURL: stream,
			wantOK:    false,
		},
		{
			name: "stream url changed since the report",
			entry: StationReport{
				Problems: []string{ProblemSilent}, Reports: 1, Status: StatusReported,
				URL: "https://old.example.test/stream",
			},
			useEntry:  true,
			streamURL: "https://new.example.test/stream",
			wantOK:    false,
		},
		{
			name: "entry without a stored url still flags",
			entry: StationReport{
				Problems: []string{ProblemSilent}, Status: StatusReported,
			},
			useEntry:   true,
			streamURL:  stream,
			wantOK:     true,
			wantReport: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := NewReports()
			if tt.useEntry {
				reports.Set("uuid-1", tt.entry)
			}
			flag, ok := reports.Flag("uuid-1", tt.streamURL)
			if ok != tt.wantOK {
				t.Fatalf("Flag ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if flag.Confirmed != tt.wantConf {
				t.Errorf("Confirmed = %v, want %v", flag.Confirmed, tt.wantConf)
			}
			if flag.Reports != tt.wantReport {
				t.Errorf("Reports = %d, want %d", flag.Reports, tt.wantReport)
			}
		})
	}
}

func TestReportsNilIsSafe(t *testing.T) {
	var reports *Reports
	if reports.Len() != 0 {
		t.Error("Len on nil is not 0")
	}
	if _, ok := reports.Lookup("uuid-1"); ok {
		t.Error("Lookup on nil returned an entry")
	}
	if reports.Set("uuid-1", StationReport{Problems: []string{ProblemSilent}}) {
		t.Error("Set on nil accepted an entry")
	}
	if _, ok := reports.Flag("uuid-1", "https://example.test/stream"); ok {
		t.Error("Flag on nil returned a flag")
	}
	if reports.Dirty() {
		t.Error("Dirty on nil is true")
	}
	if err := reports.Save(filepath.Join(t.TempDir(), "x.json")); err != nil {
		t.Errorf("Save on nil: %v", err)
	}
}

func TestLoadReportsRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "station_reports.json")
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := LoadReports(path); err == nil {
		t.Error("LoadReports accepted invalid JSON")
	}
}

func TestReportsFileIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "station_reports.json")
	reports := NewReports()
	reports.Set("uuid-b", StationReport{Problems: []string{ProblemOther}, Status: StatusReported})
	reports.Set("uuid-a", StationReport{Problems: []string{ProblemSilent}, Status: StatusReported})
	if err := reports.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var doc struct {
		Version  int                      `json:"version"`
		Stations map[string]StationReport `json:"stations"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("saved file is not valid JSON: %v", err)
	}
	if doc.Version != ReportsVersion || len(doc.Stations) != 2 {
		t.Errorf("doc = %+v", doc)
	}
	first := string(data)
	if err := reports.Save(path); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(second) != first {
		t.Error("saving twice produced different bytes")
	}
}
