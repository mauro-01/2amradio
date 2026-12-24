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

// DefaultTTL is how long a generated catalog stays fresh.
const DefaultTTL = 12 * time.Hour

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
	// Report is set when listeners have complained about this station. It is
	// a warning only: the station stays in the catalog.
	Report *ReportFlag `json:"report,omitempty"`
}

// Catalog is the document written to data/catalog.json.
type Catalog struct {
	SchemaVersion int    `json:"schema_version"`
	GeneratedAt   string `json:"generated_at"`
	ExpiresAt     string `json:"expires_at"`
	Source        Source `json:"source"`
	// ReportURL is the base URL for reporting a problem with a station, or ""
	// when reporting is disabled. The frontend appends the station fields as
	// query parameters.
	ReportURL string    `json:"report_url,omitempty"`
	Count     int       `json:"count"`
	Stations  []Station `json:"stations"`
}

// Source records where the catalog came from.
type Source struct {
	API       string `json:"api"`
	UserAgent string `json:"user_agent"`
}

// Stats summarizes a build. It is logged, not published.
type Stats struct {
	Fetched    int
	Kept       int
	Unresolved int
	Flagged    int
	Confirmed  int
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
	Reports   *Reports
	ReportURL string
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

		if flag, ok := opts.Reports.Flag(s.UUID, s.URLResolved); ok {
			stats.Flagged++
			if flag.Confirmed {
				stats.Confirmed++
			}
			st.Report = &flag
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
		ReportURL:     opts.ReportURL,
		Count:         len(stations),
		Stations:      stations,
	}
	return cat, stats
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
