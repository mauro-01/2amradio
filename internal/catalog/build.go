package catalog

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// SchemaVersion identifies the catalog.json layout.
const SchemaVersion = 1

// Variant names published in the catalog envelope.
const (
	// VariantFull is the whole browser-playable pool: the file the toggle warns
	// about and downloads on demand.
	VariantFull = "full"
	// VariantLimited is the default catalog: the most-clicked slice of the pool.
	VariantLimited = "limited"
)

// DefaultTTL is how long a generated catalog stays fresh: one day, matching the
// daily build version, so both catalogs are renewed once a day.
const DefaultTTL = 24 * time.Hour

// maxTags and maxLanguages keep metadata compact in the published catalog.
const (
	maxTags      = 10
	maxLanguages = 8
)

// Station is one published station.
type Station struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	StreamURL        string   `json:"stream_url"`
	Homepage         string   `json:"homepage,omitempty"`
	Favicon          string   `json:"favicon,omitempty"`
	Country          string   `json:"country,omitempty"`
	CountryCode      string   `json:"country_code,omitempty"`
	SubdivisionCode  string   `json:"subdivision_code,omitempty"`
	State            string   `json:"state,omitempty"`
	Latitude         *float64 `json:"latitude,omitempty"`
	Longitude        *float64 `json:"longitude,omitempty"`
	Timezone         string   `json:"timezone"`
	TimezoneSource   string   `json:"timezone_source"`
	UTCOffsetMinutes *int     `json:"utc_offset_minutes"`
	UTCOffset        *string  `json:"utc_offset"`
	Tags             []string `json:"tags,omitempty"`
	LanguageCodes    []string `json:"language_codes,omitempty"`
	Codec            string   `json:"codec,omitempty"`
	BitrateKbps      int      `json:"bitrate_kbps,omitempty"`
	Clicks           int      `json:"clicks"`
}

// Catalog is the document written to data/catalog.json (the limited variant)
// and to data/catalog-full.json (the full one).
type Catalog struct {
	SchemaVersion int       `json:"schema_version"`
	GeneratedAt   string    `json:"generated_at"`
	ExpiresAt     string    `json:"expires_at"`
	Source        Source    `json:"source"`
	Variant       string    `json:"variant,omitempty"`
	Version       string    `json:"version,omitempty"`
	TotalCount    int       `json:"total_count,omitempty"`
	Full          *FullInfo `json:"full,omitempty"`
	// GzipBytes is the compressed size of this file, measured by the indexer:
	// the footer quotes it so a listener on a metered connection knows what a
	// page load costs. The field's own digits move the size by a few bytes, so
	// the page rounds it.
	GzipBytes int       `json:"gzip_bytes,omitempty"`
	Count     int       `json:"count"`
	Stations  []Station `json:"stations"`
}

// Source records where the catalog came from.
type Source struct {
	API       string `json:"api"`
	UserAgent string `json:"user_agent"`
}

// FullInfo describes the published full catalog. It is recorded on the limited
// catalog so the page can tell the listener how large the download is, and
// whether the copy it already holds is still current, without fetching it.
// Bytes is the uncompressed size, which is what a progress bar can count
// against (the host sends the body compressed, so Content-Length describes a
// different quantity); GzipBytes is the size a CDN actually transfers, which is
// the number worth quoting in a data-usage warning.
// Unresolved is how many of the full catalog's stations still have no usable
// timezone: the footer shows that number in the chooser without downloading
// the file.
type FullInfo struct {
	Version    string `json:"version"`
	Count      int    `json:"count"`
	Unresolved int    `json:"unresolved"`
	Bytes      int    `json:"bytes"`
	GzipBytes  int    `json:"gzip_bytes"`
	// Offsets counts how many stations of the full catalog share each UTC
	// offset. The page sums the offsets that are at 2 AM right now to tell a
	// listener how many more the full catalog would add at a thin hour.
	Offsets []OffsetCount `json:"offsets,omitempty"`
}

// OffsetCount is how many stations of a catalog share one UTC offset.
type OffsetCount struct {
	Offset int `json:"offset"`
	Count  int `json:"count"`
}

// Stats summarizes a build. It is logged, not published.
type Stats struct {
	Fetched    int
	Kept       int
	Unresolved int
	Dropped    map[string]int
	Sources    map[string]int
}

// BuildOptions controls Build.
type BuildOptions struct {
	Now       time.Time
	TTL       time.Duration
	API       string
	UserAgent string
	Overrides *Overrides
}

// Build filters the raw stations and assembles the catalog document.
// generated_at and expires_at are always UTC so the frontend never depends on
// when the job happened to run.
func Build(raw []radiobrowser.Station, opts BuildOptions) (Catalog, Stats) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	kept, dropped := Filter(raw)
	stats := Stats{Fetched: len(raw), Dropped: dropped, Sources: map[string]int{}}

	stations := make([]Station, 0, len(kept))
	for _, s := range kept {
		res := Resolve(s, opts.Overrides)
		stats.Sources[res.Source]++
		if res.Timezone == "" {
			stats.Unresolved++
		}

		st := Station{
			ID:              s.UUID,
			Name:            s.Name,
			StreamURL:       s.URLResolved,
			Homepage:        s.Homepage,
			Favicon:         s.Favicon,
			Country:         s.Country,
			CountryCode:     s.CountryCode,
			SubdivisionCode: res.SubdivisionCode,
			State:           s.State,
			Latitude:        s.GeoLat,
			Longitude:       s.GeoLong,
			Timezone:        res.Timezone,
			TimezoneSource:  res.Source,
			Tags:            limit(splitList(s.Tags), maxTags),
			LanguageCodes:   limit(splitList(s.LanguageCodes), maxLanguages),
			Codec:           s.Codec,
			BitrateKbps:     s.Bitrate,
			Clicks:          s.Clicks,
		}

		if st.Latitude == nil || st.Longitude == nil {
			if o, ok := opts.Overrides.Lookup(s.UUID); ok && o.Latitude != nil && o.Longitude != nil {
				st.Latitude, st.Longitude = o.Latitude, o.Longitude
			}
		}

		if res.Timezone != "" {
			if minutes, ok := OffsetMinutes(res.Timezone, now); ok {
				formatted := FormatOffset(minutes)
				st.UTCOffsetMinutes = &minutes
				st.UTCOffset = &formatted
			} else {
				// Unknown zone name (should not happen): keep the station, drop
				// the unusable claim.
				st.Timezone = ""
				st.TimezoneSource = SourceUnknown
			}
		}

		stations = append(stations, st)
	}

	// Deterministic ordering keeps the committed catalog diff small.
	sort.SliceStable(stations, func(i, j int) bool {
		a, b := stations[i], stations[j]
		if a.Clicks != b.Clicks {
			return a.Clicks > b.Clicks
		}
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if an != bn {
			return an < bn
		}
		return a.ID < b.ID
	})

	stats.Kept = len(stations)
	cat := Catalog{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   now.Format(time.RFC3339),
		ExpiresAt:     now.Add(ttl).Format(time.RFC3339),
		Source:        Source{API: opts.API, UserAgent: opts.UserAgent},
		Variant:       VariantFull,
		Version:       VersionFor(now),
		TotalCount:    len(stations),
		Count:         len(stations),
		Stations:      stations,
	}
	return cat, stats
}

// VersionFor returns the version stamp of a build at now: the UTC date. A
// rebuild on the same day keeps the stamp, so a browser that already holds the
// full catalog only downloads it again when the day actually changes.
func VersionFor(now time.Time) string {
	return now.UTC().Format("2006-01-02")
}

// sparseHour is the bucket size below which a UTC hour keeps every station it
// has in the default catalog instead of only the quota.
const sparseHour = 50

// hoursOfDay is the number of hourly buckets Select spreads its quota over.
const hoursOfDay = 24

// Select returns a copy of c holding at most n stations, marked as the limited
// variant. Stations without a usable timezone are left out: the page could never
// list them. Every UTC hour first gets the most-clicked stations whose local
// clock reaches 02:00 in it — a whole hourly bucket when it is thin — so the
// default catalog has something on air at any hour of the day; the remaining
// slots go to the most-clicked stations overall. The (clicks, name, id) order is
// kept and total_count still describes the full catalog.
func Select(c Catalog, n int) Catalog {
	if n <= 0 || n > len(c.Stations) {
		n = len(c.Stations)
	}
	quota := n / (4 * hoursOfDay)
	if quota < 1 {
		quota = 1
	}

	sizes := make(map[int]int, hoursOfDay)
	for _, s := range c.Stations {
		if h := bucketHour(s); h >= 0 {
			sizes[h]++
		}
	}

	selected := make([]bool, len(c.Stations))
	picked := 0
	taken := make(map[int]int, hoursOfDay)
	for i, s := range c.Stations {
		if picked >= n {
			break
		}
		h := bucketHour(s)
		if h < 0 {
			continue
		}
		limit := quota
		if sizes[h] < sparseHour {
			limit = sizes[h] // a thin hour keeps every station it has
		}
		if taken[h] >= limit {
			continue
		}
		taken[h]++
		selected[i] = true
		picked++
	}
	for i, s := range c.Stations {
		if picked >= n {
			break
		}
		if selected[i] || bucketHour(s) < 0 {
			continue
		}
		selected[i] = true
		picked++
	}

	out := c
	out.Stations = make([]Station, 0, picked)
	for i, s := range c.Stations {
		if selected[i] {
			out.Stations = append(out.Stations, s)
		}
	}
	out.Variant = VariantLimited
	if out.TotalCount == 0 {
		out.TotalCount = len(c.Stations)
	}
	out.Count = len(out.Stations)
	return out
}

// bucketHour is the UTC hour in which a station's local clock reaches 02:00, or
// -1 when the station has no usable timezone.
func bucketHour(s Station) int {
	if s.UTCOffsetMinutes == nil {
		return -1
	}
	minutes := ((120-*s.UTCOffsetMinutes)%1440 + 1440) % 1440
	return minutes / 60
}

// OffsetCounts groups stations by UTC offset, sorted by offset. Stations
// without a usable timezone are left out: the page can never list them.
func OffsetCounts(stations []Station) []OffsetCount {
	counts := make(map[int]int, 32)
	for _, s := range stations {
		if s.UTCOffsetMinutes == nil {
			continue
		}
		counts[*s.UTCOffsetMinutes]++
	}
	offsets := make([]int, 0, len(counts))
	for o := range counts {
		offsets = append(offsets, o)
	}
	sort.Ints(offsets)
	out := make([]OffsetCount, 0, len(offsets))
	for _, o := range offsets {
		out = append(out, OffsetCount{Offset: o, Count: counts[o]})
	}
	return out
}

// PublishFull records the published full catalog on a limited catalog: its
// version (to decide whether a download is needed), its station count, how many
// of those still lack a timezone, the uncompressed size the progress bar counts
// against, the compressed size the listener is warned about and how many
// stations it has per UTC offset.
func PublishFull(limited *Catalog, full Catalog, bytes, gzipBytes, unresolved int, offsets []OffsetCount) {
	limited.Full = &FullInfo{
		Version:    full.Version,
		Count:      full.Count,
		Unresolved: unresolved,
		Bytes:      bytes,
		GzipBytes:  gzipBytes,
		Offsets:    offsets,
	}
}

// MarshalCompact renders the catalog as a single line with a trailing newline.
// The full catalog is downloaded by the browser and never read by a human, so
// indentation would only cost bytes and parse time.
func MarshalCompact(c Catalog) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Marshal renders the catalog as indented JSON with a trailing newline. HTML
// escaping is disabled so stream URLs and station names stay readable.
func Marshal(c Catalog) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func limit(values []string, n int) []string {
	if len(values) <= n {
		return values
	}
	return values[:n]
}
