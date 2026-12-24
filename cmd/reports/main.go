// Command reports records listener complaints about stations.
//
// The station-report workflow runs it for every new report issue:
//
//	go run ./cmd/reports -from-issue /tmp/issue.md -issue 12 -comment-file /tmp/comment.md
//
// It can also re-check old entries so stations that were fixed stop being
// flagged:
//
//	go run ./cmd/reports -reprobe -older-than 168h
//
// Nothing here removes a station: reports only add a warning to the catalog.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mauro-01/2amradio/internal/catalog"
	"github.com/mauro-01/2amradio/internal/probe"
)

const (
	defaultReportsPath = "data/station_reports.json"
	defaultCatalogPath = "data/catalog.json"
	defaultOlderThan   = 7 * 24 * time.Hour
	maxNoteLength      = 500
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// stationRef is the bit of a catalog station that a report needs.
type stationRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StreamURL string `json:"stream_url"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "reports:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("reports", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fromIssue := fs.String("from-issue", "", "path to an issue body to record as a report")
	issue := fs.Int("issue", 0, "issue number the report came from (deduplicates re-runs)")
	commentFile := fs.String("comment-file", "", "write the markdown summary here instead of stdout")
	reportsPath := fs.String("reports", defaultReportsPath, "path of the station reports file")
	catalogPath := fs.String("catalog", defaultCatalogPath, "path of the catalog to look stations up in")
	reprobe := fs.Bool("reprobe", false, "re-check stored reports and clear the ones that work again")
	olderThan := fs.Duration("older-than", defaultOlderThan, "with -reprobe: only re-check entries probed longer ago than this")
	probeTimeout := fs.Duration("probe-timeout", probe.DefaultTimeout, "timeout for a single stream probe")
	verbose := fs.Bool("v", false, "log progress to stderr")

	if err := fs.Parse(args); err != nil {
		return err
	}
	logf := func(format string, args ...any) {
		if *verbose {
			fmt.Fprintf(stderr, format+"\n", args...)
		}
	}

	reports, err := catalog.LoadReports(*reportsPath)
	if err != nil {
		return fmt.Errorf("load reports: %w", err)
	}
	stations, err := loadStations(*catalogPath)
	if err != nil {
		return err
	}

	ctx := context.Background()
	prober := func(url string) probe.Report {
		return probe.Stream(ctx, url, probe.Options{Timeout: *probeTimeout})
	}

	switch {
	case *fromIssue != "":
		body, err := os.ReadFile(*fromIssue)
		if err != nil {
			return err
		}
		summary, err := recordReport(reports, stations, string(body), *issue, prober, time.Now().UTC(), logf)
		if err != nil {
			return err
		}
		if err := reports.Save(*reportsPath); err != nil {
			return fmt.Errorf("save reports: %w", err)
		}
		if *commentFile != "" {
			return os.WriteFile(*commentFile, []byte(summary), 0o644)
		}
		fmt.Fprint(stdout, summary)
		return nil

	case *reprobe:
		checked, cleared, err := reprobeEntries(reports, stations, *olderThan, prober, time.Now().UTC(), logf)
		if err != nil {
			return err
		}
		if reports.Dirty() {
			if err := reports.Save(*reportsPath); err != nil {
				return fmt.Errorf("save reports: %w", err)
			}
		}
		fmt.Fprintf(stdout, "reprobed %d report(s), cleared %d\n", checked, cleared)
		return nil

	default:
		return errors.New("nothing to do: pass -from-issue <file> or -reprobe")
	}
}

// loadStations reads the catalog so reports are always matched against the
// stream URL we actually publish (never an arbitrary URL from an issue body).
func loadStations(path string) (map[string]stationRef, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	var doc struct {
		Stations []stationRef `json:"stations"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	out := make(map[string]stationRef, len(doc.Stations))
	for _, station := range doc.Stations {
		if station.ID != "" {
			out[station.ID] = station
		}
	}
	return out, nil
}

// parseIssueBody extracts the "### Label" sections GitHub generates from an
// issue form, keyed by the lowercased label.
func parseIssueBody(body string) map[string]string {
	sections := map[string]string{}
	label := ""
	var lines []string

	flush := func() {
		if label == "" {
			return
		}
		sections[strings.ToLower(label)] = strings.TrimSpace(strings.Join(lines, "\n"))
	}

	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "### ") {
			flush()
			label = strings.TrimSpace(strings.TrimPrefix(line, "### "))
			lines = lines[:0]
			continue
		}
		if label != "" {
			lines = append(lines, line)
		}
	}
	flush()
	return sections
}

// problemFromLabel maps the issue form's dropdown text (or a raw problem code)
// to one of the stored problem codes.
func problemFromLabel(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch {
	case v == "":
		return catalog.ProblemOther
	case strings.Contains(v, "wrong"), strings.Contains(v, "location"), v == catalog.ProblemWrongLocation:
		return catalog.ProblemWrongLocation
	case strings.Contains(v, "silent"), strings.Contains(v, "no sound"), v == catalog.ProblemSilent:
		return catalog.ProblemSilent
	case strings.Contains(v, "no audio"), v == catalog.ProblemNoAudio:
		return catalog.ProblemNoAudio
	default:
		return catalog.ProblemOther
	}
}

// recordReport turns one issue body into a stored report and returns the
// markdown summary to post back on the issue.
func recordReport(reports *catalog.Reports, stations map[string]stationRef, body string, issue int, prober func(string) probe.Report, now time.Time, logf func(string, ...any)) (string, error) {
	sections := parseIssueBody(body)

	id := strings.TrimSpace(sections["station id"])
	if !uuidPattern.MatchString(id) {
		return "", fmt.Errorf("no valid station id in the issue body (got %q)", id)
	}
	station, ok := stations[id]
	if !ok {
		return "", fmt.Errorf("station %s is not in the catalog", id)
	}

	problem := problemFromLabel(sections["problem"])
	note := truncate(sections["details"], maxNoteLength)

	logf("probing %s (%s)", station.Name, station.StreamURL)
	result := prober(station.StreamURL)

	existing, _ := reports.Lookup(id)
	updated := applyReport(existing, station, problem, issue, result, note, now)
	if reports.Set(id, updated) {
		logf("stored %s for %s: %d report(s)", updated.Status, station.Name, updated.Reports)
	}
	return summary(updated, station, result), nil
}

// applyReport merges one complaint into an existing report entry.
func applyReport(entry catalog.StationReport, station stationRef, problem string, issue int, result probe.Report, note string, now time.Time) catalog.StationReport {
	stamp := now.UTC().Format(time.RFC3339)

	entry.URL = station.StreamURL
	if entry.FirstReportedAt == "" {
		entry.FirstReportedAt = stamp
	}
	entry.LastReportedAt = stamp
	if note != "" {
		entry.Note = note
	}

	duplicate := issue > 0 && containsInt(entry.Issues, issue)
	if issue > 0 && !duplicate {
		entry.Issues = append(entry.Issues, issue)
	}
	if !duplicate {
		entry.Reports++
	}
	if !containsString(entry.Problems, problem) {
		entry.Problems = append(entry.Problems, problem)
	}

	return applyProbe(entry, result)
}

// applyProbe records a probe result and updates the status accordingly.
func applyProbe(entry catalog.StationReport, result probe.Report) catalog.StationReport {
	entry.LastProbe = catalog.ProbeSummary{
		At:          result.CheckedAt.UTC().Format(time.RFC3339),
		HTTPStatus:  result.HTTPStatus,
		ContentType: result.ContentType,
		Result:      string(result.Result),
	}
	if result.OK() {
		// A healthy stream does not disprove a listener (silence cannot be
		// detected without decoding), so the entry stays "reported".
		entry.Status = catalog.StatusReported
		return entry
	}
	entry.Status = catalog.StatusConfirmedBroken
	return entry
}

// reprobeEntries re-checks old reports so stations that were fixed stop being
// flagged.
func reprobeEntries(reports *catalog.Reports, stations map[string]stationRef, olderThan time.Duration, prober func(string) probe.Report, now time.Time, logf func(string, ...any)) (checked, cleared int, err error) {
	if reports.Len() == 0 {
		return 0, 0, nil
	}
	cutoff := now.Add(-olderThan)

	ids := make([]string, 0, reports.Len())
	for id := range reports.Stations {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		entry, _ := reports.Lookup(id)
		if entry.Status == catalog.StatusCleared {
			continue
		}
		if entry.LastProbe.At != "" {
			if at, parseErr := time.Parse(time.RFC3339, entry.LastProbe.At); parseErr == nil && at.After(cutoff) {
				continue
			}
		}
		url := entry.URL
		if url == "" {
			if station, ok := stations[id]; ok {
				url = station.StreamURL
			}
		}
		if url == "" {
			logf("skipping %s: no stream url known", id)
			continue
		}

		result := prober(url)
		checked++
		entry = applyProbe(entry, result)
		if result.OK() {
			entry.Status = catalog.StatusCleared
			cleared++
		}
		if reports.Set(id, entry) {
			logf("reprobed %s: %s -> %s", id, result.Result, entry.Status)
		}
	}
	return checked, cleared, nil
}

// summary renders the markdown comment posted back on the issue.
func summary(entry catalog.StationReport, station stationRef, result probe.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Recorded this report for **%s** (`%s`).\n\n", station.Name, station.ID)
	fmt.Fprintf(&b, "- problem: `%s`\n", strings.Join(entry.Problems, "`, `"))
	fmt.Fprintf(&b, "- stream check: `%s`", result.Result)
	if result.HTTPStatus > 0 {
		fmt.Fprintf(&b, " (HTTP %d", result.HTTPStatus)
		if result.ContentType != "" {
			fmt.Fprintf(&b, ", %s", result.ContentType)
		}
		fmt.Fprintf(&b, ")")
	}
	if result.Detail != "" {
		fmt.Fprintf(&b, " — %s", result.Detail)
	}
	fmt.Fprintf(&b, "\n- status: `%s` (%d report(s) on file)\n\n", entry.Status, entry.Reports)
	b.WriteString("The station stays in the catalog: it will show a “Streaming problems” warning instead of being removed.\n")
	return b.String()
}

func truncate(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	return value[:max] + "…"
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func containsInt(values []int, want int) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
