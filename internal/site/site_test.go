// Package site holds guard tests for the static page: it must stay a handful
// of relative files with no runtime dependency on a CDN or on the upstream
// deployment, so the same directory works from any static host once the
// generated catalog is placed next to it.
package site

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot is the repository root, relative to this package.
const repoRoot = "../.."

// allowlistedHosts are the only absolute URLs the static site may reference:
// the Radio Browser credit. Everything else must stay relative (the footer's
// source link is derived in app.js from the page's own address, so no
// repository URL is ever hardcoded).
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
			t.Errorf("index.html references %q; the site must stay portable", value)
		}
	}
	// A github.io address would tie the page to a deployment, and the rest are
	// CDNs; a github.com link in the markup would tie the page to one fork.
	for _, forbidden := range []string{"github.io", "github.com", "cdn.", "googleapis"} {
		if strings.Contains(strings.ToLower(html), forbidden) {
			t.Errorf("index.html mentions %q: the deployed site must not be referenced from the page", forbidden)
		}
	}
}

func TestAppJSLoadsOnlyTheRelativeCatalog(t *testing.T) {
	js := readFile(t, "assets/app.js")

	if !strings.Contains(js, "const CATALOG_URL = 'data/catalog.json'") {
		t.Error("app.js must read the catalog from a relative path")
	}
	if strings.Contains(js, "catalog-full") {
		t.Error("app.js still mentions the retired full catalog")
	}
	if got := strings.Count(js, "fetch("); got != 1 {
		t.Errorf("app.js calls fetch( %d times, want exactly 1", got)
	}
	for _, forbidden := range []string{"http://", "https://", "github.io"} {
		if strings.Contains(js, forbidden) {
			t.Errorf("app.js contains %q: the page must not reference any external URL", forbidden)
		}
	}
}

// TestSourceLinkIsDerivedFromThePageAddress keeps the footer's source link
// working for a fork: the repository URL comes from the address the page is
// served from, never from a hardcoded constant.
func TestSourceLinkIsDerivedFromThePageAddress(t *testing.T) {
	js := readFile(t, "assets/app.js")
	if got := strings.Count(js, "github.com"); got != 1 {
		t.Errorf("app.js mentions github.com %d times, want 1 (the host of the derived source link)", got)
	}

	html := readFile(t, "index.html")
	if strings.Contains(html, "github.com") {
		t.Error("index.html hardcodes a repository URL; app.js derives it from the page address")
	}
	if !strings.Contains(html, `id="source-repo"`) {
		t.Error(`index.html is missing the id="source-repo" anchor`)
	}
}

// TestCatalogStaysOutOfGit keeps the catalog a build artifact: CI generates it
// and publishes it with the site, so the repository never stores the station
// list.
func TestCatalogStaysOutOfGit(t *testing.T) {
	ignore := readFile(t, ".gitignore")
	if !strings.Contains(ignore, "/data/catalog.json") {
		t.Error(".gitignore must list /data/catalog.json so the generated catalog is never committed")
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

// TestStaticHostLayout checks the files the site needs are all present.
func TestStaticHostLayout(t *testing.T) {
	for _, name := range []string{
		"index.html",
		"assets/app.js",
		"assets/i18n.js",
		"assets/styles.css",
		"assets/logo.png",
		"assets/favicon.png",
		"data/location_overrides.json",
		".nojekyll",
	} {
		if _, err := os.Stat(filepath.Join(repoRoot, name)); err != nil {
			t.Errorf("%s is missing: the site cannot be copied to a plain static host without it", name)
		}
	}
}

// TestLogoAssetsStaySmallAndLocal keeps the header image in the page's own
// directory and light enough that the repository stays small.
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
