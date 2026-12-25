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

// allowlistedHosts are the only absolute URLs the static site may reference:
// the Radio Browser credit and the project's own source repository. Everything
// else must stay relative so the page can be copied to any static host.
var allowlistedHosts = []string{
	"https://www.radio-browser.info/",
	"https://github.com/mauro-01/2amradio",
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
	// github.com is allowed only as the source-code link checked above
	// (allowlistedHosts); a github.io address would tie the page to a
	// deployment, and the rest are CDNs.
	for _, forbidden := range []string{"github.io", "cdn.", "googleapis"} {
		if strings.Contains(strings.ToLower(html), forbidden) {
			t.Errorf("index.html mentions %q: the deployed site must not be referenced from the page", forbidden)
		}
	}
}

func TestAppJSLoadsOnlyTheRelativeCatalog(t *testing.T) {
	js := readFile(t, "assets/app.js")

	for _, want := range []string{
		"const CATALOG_URL = 'data/catalog.json'",
		"const FULL_CATALOG_URL = 'data/catalog-full.json'",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js must read its catalogs from relative paths: %s is missing", want)
		}
	}
	if got := strings.Count(js, "fetch("); got != 1 {
		t.Errorf("app.js calls fetch( %d times, want exactly 1", got)
	}
	for _, forbidden := range []string{"http://", "https://", "github.com", "github.io"} {
		if strings.Contains(js, forbidden) {
			t.Errorf("app.js contains %q: the page must not reference any external URL", forbidden)
		}
	}
}

// TestFullCatalogStaysOutOfGit keeps the full catalog a build artifact: it is
// around 30 MB, it changes on every run, and the repository only ships the
// default catalog.
func TestFullCatalogStaysOutOfGit(t *testing.T) {
	ignore := readFile(t, ".gitignore")
	if !strings.Contains(ignore, "data/catalog-full.json") {
		t.Error(".gitignore must list data/catalog-full.json so the full catalog is never committed")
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

// messagesJSON pulls the strict-JSON MESSAGES table out of assets/i18n.js. The
// module is written so the table between "export const MESSAGES = " and the
// closing brace at column zero is plain JSON, which keeps this check exact.
func messagesJSON(t *testing.T) (string, map[string]map[string]json.RawMessage) {
	t.Helper()
	js := readFile(t, "assets/i18n.js")
	start := strings.Index(js, "export const MESSAGES = ")
	if start < 0 {
		t.Fatal("assets/i18n.js does not export MESSAGES")
	}
	body := js[start:]
	open := strings.Index(body, "{")
	end := strings.Index(body, "\n}\n")
	if open < 0 || end < 0 || end < open {
		t.Fatal("could not find the MESSAGES object literal in assets/i18n.js")
	}
	var messages map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body[open:end+2]), &messages); err != nil {
		t.Fatalf("MESSAGES is not strict JSON: %v", err)
	}
	return js, messages
}

// emptyMessage reports whether a message value is blank, either as "" or as an
// object of plural forms with an empty entry.
func emptyMessage(raw json.RawMessage) bool {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s) == ""
	}
	var forms map[string]string
	if err := json.Unmarshal(raw, &forms); err != nil {
		return true
	}
	if len(forms) == 0 {
		return true
	}
	for _, value := range forms {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

// TestEveryLanguageDefinesTheSameKeys is what keeps nine translations in step:
// a key added to English must be added everywhere, and nothing may be blank.
func TestEveryLanguageDefinesTheSameKeys(t *testing.T) {
	js, messages := messagesJSON(t)

	// The picker list and the tables have to agree.
	for _, match := range regexp.MustCompile(`code: '([a-z]{2})'`).FindAllStringSubmatch(js, -1) {
		if _, ok := messages[match[1]]; !ok {
			t.Errorf("language %q is listed in LANGUAGES but has no messages", match[1])
		}
	}
	if len(messages) != 9 {
		t.Errorf("MESSAGES has %d languages, want 9", len(messages))
	}

	reference := messages["en"]
	if len(reference) == 0 {
		t.Fatal("the en table is empty")
	}
	for code, table := range messages {
		for key := range reference {
			raw, ok := table[key]
			if !ok {
				t.Errorf("%s is missing the key %q", code, key)
				continue
			}
			if emptyMessage(raw) {
				t.Errorf("%s.%s is empty", code, key)
			}
		}
		for key := range table {
			if _, ok := reference[key]; !ok {
				t.Errorf("%s defines %q, which en does not have", code, key)
			}
		}
	}
}

// TestEveryMessageKeyIsUsedAndEveryUsedKeyExists keeps the tables and the page
// from drifting apart in either direction.
func TestEveryMessageKeyIsUsedAndEveryUsedKeyExists(t *testing.T) {
	js, messages := messagesJSON(t)

	defined := make(map[string]bool, len(messages["en"]))
	for key := range messages["en"] {
		defined[key] = true
	}

	used := map[string]bool{}
	attr := regexp.MustCompile(`data-i18n(?:-[a-z-]+)?="([a-z_]+)"`)
	for _, match := range attr.FindAllStringSubmatch(readFile(t, "index.html"), -1) {
		used[match[1]] = true
	}
	call := regexp.MustCompile(`\bt\('([a-z_]+)'`)
	for _, file := range []string{"assets/app.js", "assets/i18n.js"} {
		for _, match := range call.FindAllStringSubmatch(readFile(t, file), -1) {
			used[match[1]] = true
		}
	}

	for key := range used {
		if !defined[key] {
			t.Errorf("%q is used by the page but missing from the en messages", key)
		}
	}
	for key := range defined {
		if !used[key] {
			t.Errorf("%q is defined in en but never used", key)
		}
	}

	for _, forbidden := range []string{"http://", "https://"} {
		if strings.Contains(js, forbidden) {
			t.Errorf("assets/i18n.js contains %q: translations must not reference external URLs", forbidden)
		}
	}
}

// TestEveryLanguageHasAFlagSVG pins the picker icons: one tiny, local SVG per
// language, with no emoji flags left in the language list.
func TestEveryLanguageHasAFlagSVG(t *testing.T) {
	js := readFile(t, "assets/i18n.js")
	codes := regexp.MustCompile(`code: '([a-z]{2})'`).FindAllStringSubmatch(js, -1)
	if len(codes) == 0 {
		t.Fatal("no languages found in assets/i18n.js")
	}
	for _, match := range codes {
		name := filepath.Join("assets", "flags", match[1]+".svg")
		data, err := os.ReadFile(filepath.Join(repoRoot, name))
		if err != nil {
			t.Errorf("%s is missing for language %q", name, match[1])
			continue
		}
		svg := strings.TrimSpace(string(data))
		if !strings.HasPrefix(svg, "<svg") {
			t.Errorf("%s is not an SVG file", name)
		}
		if len(data) > 4<<10 {
			t.Errorf("%s is %d bytes; keep flag icons under 4 KB", name, len(data))
		}
		if strings.Contains(svg, `href="http`) || strings.Contains(svg, "url(http") {
			t.Errorf("%s points at a remote resource", name)
		}
	}
	if strings.Contains(js, "🇬🇧") {
		t.Error("assets/i18n.js still carries an emoji flag; the picker uses assets/flags/*.svg")
	}
}

// TestStaticHostLayout checks the files a self-hoster copies are all present.
func TestStaticHostLayout(t *testing.T) {
	for _, name := range []string{
		"index.html",
		"assets/app.js",
		"assets/i18n.js",
		"assets/styles.css",
		"assets/logo.png",
		"assets/favicon.png",
		"data/catalog.json",
		".nojekyll",
	} {
		if _, err := os.Stat(filepath.Join(repoRoot, name)); err != nil {
			t.Errorf("%s is missing: the site cannot be copied to a plain static host without it", name)
		}
	}
}

// TestLogoAssetsStaySmallAndLocal keeps the header image in the page's own
// directory and light enough that a self-hoster does not ship a megabyte PNG.
func TestLogoAssetsStaySmallAndLocal(t *testing.T) {
	html := readFile(t, "index.html")
	for _, want := range []string{`src="assets/logo.png"`, `href="assets/favicon.png"`} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html is missing %s", want)
		}
	}

	pngSignature := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	for _, name := range []string{"assets/logo.png", "assets/favicon.png"} {
		path := filepath.Join(repoRoot, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !strings.HasPrefix(string(data), string(pngSignature)) {
			t.Errorf("%s is not a PNG file", name)
		}
		if len(data) > 200<<10 {
			t.Errorf("%s is %d bytes; keep the committed logo under 200 KB", name, len(data))
		}
	}
}

func TestCommittedCatalogIsUsableAsIs(t *testing.T) {
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		GeneratedAt   string `json:"generated_at"`
		ExpiresAt     string `json:"expires_at"`
		Variant       string `json:"variant"`
		Version       string `json:"version"`
		TotalCount    int    `json:"total_count"`
		GzipBytes     int    `json:"gzip_bytes"`
		Full          *struct {
			Version    string `json:"version"`
			Count      int    `json:"count"`
			Unresolved int    `json:"unresolved"`
			Bytes      int    `json:"bytes"`
			GzipBytes  int    `json:"gzip_bytes"`
			Offsets    []struct {
				Offset int `json:"offset"`
				Count  int `json:"count"`
			} `json:"offsets"`
		} `json:"full"`
		Count    int `json:"count"`
		Stations []struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			StreamURL        string `json:"stream_url"`
			UTCOffsetMinutes *int   `json:"utc_offset_minutes"`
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

	if doc.Variant != "" && doc.Variant != "limited" {
		t.Errorf("variant = %q, want limited: the committed catalog is the default one", doc.Variant)
	}
	if doc.TotalCount != 0 && doc.TotalCount < doc.Count {
		t.Errorf("total_count = %d is smaller than count = %d", doc.TotalCount, doc.Count)
	}
	if doc.GzipBytes == 0 {
		t.Error("gzip_bytes is missing: the footer needs it to quote the download size")
	}
	if doc.Full != nil {
		if doc.Full.Count == 0 || doc.Full.Bytes == 0 || doc.Full.GzipBytes == 0 || doc.Full.Version == "" {
			t.Errorf("full block is incomplete: %+v", *doc.Full)
		}
		if doc.TotalCount != 0 && doc.Full.Count != doc.TotalCount {
			t.Errorf("full.count = %d, total_count = %d: both describe the full catalog", doc.Full.Count, doc.TotalCount)
		}
		if doc.Full.Unresolved > doc.Full.Count {
			t.Errorf("full.unresolved = %d is larger than full.count = %d", doc.Full.Unresolved, doc.Full.Count)
		}
		if len(doc.Full.Offsets) == 0 {
			t.Error("full.offsets is empty: the footer needs the per-offset counts at a thin hour")
		}
		withOffset := 0
		for _, entry := range doc.Full.Offsets {
			if entry.Count < 1 {
				t.Errorf("full.offsets has a %d-station entry at offset %d", entry.Count, entry.Offset)
			}
			withOffset += entry.Count
		}
		if want := doc.Full.Count - doc.Full.Unresolved; withOffset != want {
			t.Errorf("full.offsets sums to %d, want %d (count minus unresolved)", withOffset, want)
		}
	}

	// The default catalog is what most listeners see, so it must have something
	// on air at every hour of the day and no station the page can never list.
	sawHour := make([]bool, 24)
	withoutZone := 0
	for _, station := range doc.Stations {
		if station.UTCOffsetMinutes == nil {
			withoutZone++
			continue
		}
		offset := *station.UTCOffsetMinutes
		for h := 0; h < 24; h++ {
			local := ((h*60+offset)%1440 + 1440) % 1440
			if local >= 120 && local < 180 {
				sawHour[h] = true
			}
		}
	}
	for h, ok := range sawHour {
		if !ok {
			t.Errorf("the default catalog has nothing on air at %02d:00 UTC: the list would be empty then", h)
		}
	}
	if withoutZone > 0 {
		t.Errorf("the default catalog holds %d station(s) without a usable timezone; Select is meant to leave them out", withoutZone)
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
}

func TestCommittedDataFilesParse(t *testing.T) {
	for _, file := range []string{"data/location_overrides.json"} {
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

func allowed(value string) bool {
	for _, prefix := range allowlistedHosts {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
