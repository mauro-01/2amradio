package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
)

// ReportsVersion is the schema version of data/station_reports.json.
const ReportsVersion = 1

// Report statuses.
const (
	// StatusReported means listeners complained and the stream probe did not
	// disprove them (it answered with audio, or was not checked yet).
	StatusReported = "reported"
	// StatusConfirmedBroken means the stream probe failed: the server does not
	// answer with audio.
	StatusConfirmedBroken = "confirmed_broken"
	// StatusCleared means a later probe succeeded; the entry stays for history
	// but no longer flags the station.
	StatusCleared = "cleared"
)

// Report problems, matching the values used by the issue form.
const (
	ProblemNoAudio       = "no_audio"
	ProblemSilent        = "silent"
	ProblemWrongLocation = "wrong_location"
	ProblemOther         = "other"
)

// ProbeSummary is the last stream check recorded for a station.
type ProbeSummary struct {
	At          string `json:"at,omitempty"`
	HTTPStatus  int    `json:"http_status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Result      string `json:"result,omitempty"`
}

// StationReport is everything we know about the complaints for one station.
type StationReport struct {
	Problems        []string     `json:"problems,omitempty"`
	Reports         int          `json:"reports,omitempty"`
	Issues          []int        `json:"issues,omitempty"`
	Status          string       `json:"status,omitempty"`
	URL             string       `json:"url,omitempty"`
	FirstReportedAt string       `json:"first_reported_at,omitempty"`
	LastReportedAt  string       `json:"last_reported_at,omitempty"`
	Note            string       `json:"note,omitempty"`
	LastProbe       ProbeSummary `json:"last_probe,omitempty"`
}

// ReportFlag is the published summary of a station's reports. It never removes
// a station; the frontend shows it as a warning.
type ReportFlag struct {
	Reports        int      `json:"reports"`
	Problems       []string `json:"problems,omitempty"`
	Confirmed      bool     `json:"confirmed"`
	LastReportedAt string   `json:"last_reported_at,omitempty"`
	Probe          string   `json:"probe,omitempty"`
}

// Reports is the content of data/station_reports.json, keyed by station UUID.
type Reports struct {
	Version  int                      `json:"version"`
	Stations map[string]StationReport `json:"stations"`

	dirty bool
}

// NewReports returns an empty reports document.
func NewReports() *Reports {
	return &Reports{Version: ReportsVersion, Stations: map[string]StationReport{}}
}

// LoadReports reads path, returning an empty document when the file does not
// exist yet.
func LoadReports(path string) (*Reports, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewReports(), nil
	}
	if err != nil {
		return nil, err
	}
	var reports Reports
	if err := json.Unmarshal(data, &reports); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if reports.Stations == nil {
		reports.Stations = map[string]StationReport{}
	}
	if reports.Version == 0 {
		reports.Version = ReportsVersion
	}
	return &reports, nil
}

// Lookup returns the stored report for a station UUID.
func (r *Reports) Lookup(uuid string) (StationReport, bool) {
	if r == nil || uuid == "" {
		return StationReport{}, false
	}
	entry, ok := r.Stations[uuid]
	return entry, ok
}

// Set stores a report and reports whether anything changed.
func (r *Reports) Set(uuid string, entry StationReport) bool {
	if r == nil || uuid == "" {
		return false
	}
	if existing, ok := r.Stations[uuid]; ok && reflect.DeepEqual(existing, entry) {
		return false
	}
	if r.Stations == nil {
		r.Stations = map[string]StationReport{}
	}
	r.Stations[uuid] = entry
	r.dirty = true
	return true
}

// Remove drops an entry entirely.
func (r *Reports) Remove(uuid string) bool {
	if r == nil || uuid == "" {
		return false
	}
	if _, ok := r.Stations[uuid]; !ok {
		return false
	}
	delete(r.Stations, uuid)
	r.dirty = true
	return true
}

// Dirty reports whether Set or Remove changed anything since loading.
func (r *Reports) Dirty() bool { return r != nil && r.dirty }

// Len returns the number of stored reports.
func (r *Reports) Len() int {
	if r == nil {
		return 0
	}
	return len(r.Stations)
}

// Flag returns the warning to publish for a station, if any. It returns false
// when there is nothing to show: no entry, a cleared entry, a report that is
// only about the location (not the stream), or an entry recorded for a
// different stream URL than the one we would play.
func (r *Reports) Flag(uuid, streamURL string) (ReportFlag, bool) {
	entry, ok := r.Lookup(uuid)
	if !ok {
		return ReportFlag{}, false
	}
	if entry.Status == StatusCleared {
		return ReportFlag{}, false
	}
	if entry.URL != "" && streamURL != "" && entry.URL != streamURL {
		// The station's stream changed since the report: it is stale.
		return ReportFlag{}, false
	}
	problems := audioProblems(entry.Problems)
	if len(problems) == 0 {
		return ReportFlag{}, false
	}
	reports := entry.Reports
	if reports == 0 {
		reports = 1
	}
	return ReportFlag{
		Reports:        reports,
		Problems:       problems,
		Confirmed:      entry.Status == StatusConfirmedBroken,
		LastReportedAt: entry.LastReportedAt,
		Probe:          entry.LastProbe.Result,
	}, true
}

// audioProblems keeps the problems that are about the stream, dropping
// location complaints which are handled through location_overrides.json.
func audioProblems(problems []string) []string {
	out := make([]string, 0, len(problems))
	for _, problem := range problems {
		if problem == "" || problem == ProblemWrongLocation {
			continue
		}
		out = append(out, problem)
	}
	return out
}

// Save writes the reports document atomically, with sorted keys.
func (r *Reports) Save(path string) error {
	if r == nil {
		return nil
	}
	if r.Version == 0 {
		r.Version = ReportsVersion
	}
	if r.Stations == nil {
		r.Stations = map[string]StationReport{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return err
	}
	if err := WriteFileAtomic(path, buf.Bytes()); err != nil {
		return err
	}
	r.dirty = false
	return nil
}
