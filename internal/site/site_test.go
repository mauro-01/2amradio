// Package site holds tests that guard the "you can always host your own
// instance" promise: the site must stay a handful of static files that work
// from any static host, with no runtime dependency on the upstream deployment.
package site

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// repoRoot is the repository root, relative to this package.
const repoRoot = "../.."

// allowlistedHosts are the only absolute URLs the static site may reference.
// Radio Browser is a credit link; everything else must be relative.
var allowlistedHosts = []string{
	"https://www.radio-browser.info/",
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func TestIndexHTMLHasNoAbsoluteDependencies(t *testing.T) {
	html := readFile(t, "index.html")

	for _, want := range []string{`href="assets/styles.css"`, `src="assets/app.js"`} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html is missing %s", want)
		}
	}

	attr := regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	for _, match := range attr.FindAllStringSubmatch(html, -1) {
		value := match[1]
		if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			continue // relative: fine, that is the point
		}
		if !allowed(value) {
			t.Errorf("index.html references %q; the site must stay self-hostable", value)
		}
	}
	for _, forbidden := range []string{"github.com", "github.io", "cdn.", "googleapis"} {
		if strings.Contains(strings.ToLower(html), forbidden) {
			t.Errorf("index.html mentions %q: the deployed site must not be referenced from the page", forbidden)
		}
	}
}

func TestAppJSLoadsOnlyTheRelativeCatalog(t *testing.T) {
	js := readFile(t, "assets/app.js")

	if !strings.Contains(js, "const CATALOG_URL = 'data/catalog.json'") {
		t.Error("app.js must read the catalog from the relative path data/catalog.json")
	}
	if got := strings.Count(js, "fetch("); got != 1 {
		t.Errorf("app.js calls fetch( %d times, want exactly 1", got)
	}
	for _, forbidden := range []string{"http://", "https://", "github.com", "github.io"} {
		if strings.Contains(js, forbidden) {
			t.Errorf("app.js contains %q: external URLs belong in the catalog (report_url) or nowhere", forbidden)
		}
	}
}

func TestStylesheetHasNoExternalResources(t *testing.T) {
	css := readFile(t, "assets/styles.css")
	for _, forbidden := range []string{"@import", "url(http", "url(//"} {
		if strings.Contains(css, forbidden) {
			t.Errorf("styles.css contains %q; fonts and images must stay local or absent", forbidden)
		}
	}
}

// TestStaticHostLayout checks the files a self-hoster copies are all present.
func TestStaticHostLayout(t *testing.T) {
	for _, name := range []string{
		"index.html",
		"assets/app.js",
		"assets/styles.css",
		"data/catalog.json",
		".nojekyll",
	} {
		if _, err := os.Stat(filepath.Join(repoRoot, name)); err != nil {
			t.Errorf("%s is missing: the site cannot be copied to a plain static host without it", name)
		}
	}
}

func TestCommittedCatalogIsUsableAsIs(t *testing.T) {
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		GeneratedAt   string `json:"generated_at"`
		ExpiresAt     string `json:"expires_at"`
		ReportURL     string `json:"report_url"`
		Count         int    `json:"count"`
		Stations      []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			StreamURL string `json:"stream_url"`
		} `json:"stations"`
	}
	if err := json.Unmarshal([]byte(readFile(t, "data/catalog.json")), &doc); err != nil {
		t.Fatalf("data/catalog.json is not valid JSON: %v", err)
	}
	if doc.SchemaVersion != 1 {
		t.Errorf("schema_version = %d, want 1", doc.SchemaVersion)
	}
	if doc.Count == 0 || doc.Count != len(doc.Stations) {
		t.Fatalf("count = %d, len(stations) = %d: a fresh clone must ship a usable catalog", doc.Count, len(doc.Stations))
	}

	generated, err := time.Parse(time.RFC3339, doc.GeneratedAt)
	if err != nil {
		t.Errorf("generated_at %q is not RFC 3339: %v", doc.GeneratedAt, err)
	}
	expires, err := time.Parse(time.RFC3339, doc.ExpiresAt)
	if err != nil {
		t.Errorf("expires_at %q is not RFC 3339: %v", doc.ExpiresAt, err)
	}
	if !strings.HasSuffix(doc.GeneratedAt, "Z") || !strings.HasSuffix(doc.ExpiresAt, "Z") {
		t.Errorf("timestamps must be UTC: %q / %q", doc.GeneratedAt, doc.ExpiresAt)
	}
	if !expires.After(generated) {
		t.Errorf("expires_at %v is not after generated_at %v", expires, generated)
	}

	for i, station := range doc.Stations {
		if station.ID == "" || station.Name == "" {
			t.Errorf("station %d has no id or name", i)
		}
		if !strings.HasPrefix(station.StreamURL, "https://") {
			t.Errorf("station %s has a non-https stream: %q", station.ID, station.StreamURL)
		}
		if i > 3 {
			break // a sample is enough to catch a broken format
		}
	}

	if doc.ReportURL != "" && !strings.HasPrefix(doc.ReportURL, "https://") {
		t.Errorf("report_url = %q, want an https URL or empty", doc.ReportURL)
	}
}

func TestCommittedDataFilesParse(t *testing.T) {
	for _, file := range []string{"data/location_overrides.json", "data/station_reports.json"} {
		t.Run(file, func(t *testing.T) {
			var doc struct {
				Version  int                        `json:"version"`
				Stations map[string]json.RawMessage `json:"stations"`
			}
			if err := json.Unmarshal([]byte(readFile(t, file)), &doc); err != nil {
				t.Fatalf("%s is not valid JSON: %v", file, err)
			}
			if doc.Version != 1 {
				t.Errorf("version = %d, want 1", doc.Version)
			}
			if doc.Stations == nil {
				t.Errorf("%s has no stations object", file)
			}
		})
	}
}

func TestCommittedReportsPointAtRealStations(t *testing.T) {
	var reports struct {
		Stations map[string]struct {
			URL string `json:"url"`
		} `json:"stations"`
	}
	if err := json.Unmarshal([]byte(readFile(t, "data/station_reports.json")), &reports); err != nil {
		t.Fatalf("station_reports.json: %v", err)
	}
	var catalog struct {
		Stations []struct {
			ID        string `json:"id"`
			StreamURL string `json:"stream_url"`
		} `json:"stations"`
	}
	if err := json.Unmarshal([]byte(readFile(t, "data/catalog.json")), &catalog); err != nil {
		t.Fatalf("catalog.json: %v", err)
	}

	urls := make(map[string]string, len(catalog.Stations))
	for _, station := range catalog.Stations {
		urls[station.ID] = station.StreamURL
	}

	for id, entry := range reports.Stations {
		streamURL, ok := urls[id]
		if !ok {
			t.Errorf("report for %s: station is not in the committed catalog", id)
			continue
		}
		if entry.URL != "" && entry.URL != streamURL {
			t.Errorf("report for %s: url %q no longer matches the catalog (%q)", id, entry.URL, streamURL)
		}
	}
}

func allowed(value string) bool {
	for _, prefix := range allowlistedHosts {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
