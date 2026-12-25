package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// SchemaVersion identifies the catalog.json layout: the single catalog whose
// stations carry only the fields the page reads.
const SchemaVersion = 2

// DefaultTTL is how long a generated catalog stays fresh: one day, so the
// catalog is renewed once a day.
const DefaultTTL = 24 * time.Hour

// maxTags keeps metadata compact in the published catalog: the page shows the
// first three tags of a row.
const maxTags = 3

// Station is one published station: only what the page reads.
type Station struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	StreamURL        string   `json:"stream_url"`
	Country          string   `json:"country,omitempty"`
	State            string   `json:"state,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	Codec            string   `json:"codec,omitempty"`
	BitrateKbps      int      `json:"bitrate_kbps,omitempty"`
	Timezone         string   `json:"timezone"`
	TimezoneSource   string   `json:"timezone_source"`
	UTCOffsetMinutes int      `json:"utc_offset_minutes"`

	// Never published: Clicks orders the stations by popularity and CountryCode
	// lets the verbose unresolved listing name a place.
	Clicks      int    `json:"-"`
	CountryCode string `json:"-"`
}

// Catalog is the document written to data/catalog.json.
type Catalog struct {
	SchemaVersion int    `json:"schema_version"`
	GeneratedAt   string `json:"generated_at"`
	ExpiresAt     string `json:"expires_at"`
	Source        Source `json:"source"`
	// GzipBytes is the compressed size of this file, measured by the indexer:
	// the footer quotes it so a listener knows what a page load costs. The
	// field's own digits move the size by a few bytes, so the page rounds it.
	GzipBytes int       `json:"gzip_bytes,omitempty"`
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
	Fetched            int
	Kept               int
	Unresolved         int
	UnresolvedStations []Station
	Dropped            map[string]int
	Sources            map[string]int
}

// BuildOptions controls Build.
type BuildOptions struct {
	Now       time.Time
	TTL       time.Duration
	API       string
	UserAgent string
	Overrides *Overrides
}

// Build filters the raw stations, resolves their timezones and assembles the
// catalog document. Stations without a usable timezone can never be listed, so
// they stay out of the published file (they are counted in Stats and listed in
// Stats.UnresolvedStations so a run can report them). generated_at and
// expires_at are always UTC so the frontend never depends on when the job ran.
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

		st := Station{
			ID:             s.UUID,
			Name:           s.Name,
			StreamURL:      s.URLResolved,
			Country:        s.Country,
			State:          s.State,
			Timezone:       res.Timezone,
			TimezoneSource: res.Source,
			Tags:           limit(splitList(s.Tags), maxTags),
			Codec:          s.Codec,
			BitrateKbps:    s.Bitrate,
			Clicks:         s.Clicks,
			CountryCode:    s.CountryCode,
		}

		if res.Timezone == "" {
			stats.Unresolved++
			stats.UnresolvedStations = append(stats.UnresolvedStations, st)
			continue
		}
		minutes, ok := OffsetMinutes(res.Timezone, now)
		if !ok {
			// Unknown zone name (should not happen): the station cannot be
			// placed, so publish nothing about its clock.
			stats.Sources[res.Source]--
			stats.Sources[SourceUnknown]++
			stats.Unresolved++
			st.Timezone = ""
			st.TimezoneSource = SourceUnknown
			stats.UnresolvedStations = append(stats.UnresolvedStations, st)
			continue
		}
		st.UTCOffsetMinutes = minutes
		stations = append(stations, st)
	}

	// Deterministic ordering, and the page's popularity rank: most-clicked
	// bucket first, then name and id. Bucketing keeps the order stable from run
	// to run, which keeps the published file (and any diff of it) small; the
	// click counts themselves are not published.
	sort.SliceStable(stations, func(i, j int) bool {
		a, b := stations[i], stations[j]
		if ba, bb := clickBucket(a.Clicks), clickBucket(b.Clicks); ba != bb {
			return ba > bb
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
		Count:         len(stations),
		Stations:      stations,
	}
	return cat, stats
}

// clickBucket maps a click count to a coarse popularity rank, so a handful of
// extra clicks does not reshuffle the published order.
func clickBucket(clicks int) int {
	switch {
	case clicks <= 0:
		return 0
	case clicks < 5:
		return 1
	case clicks < 25:
		return 2
	case clicks < 100:
		return 3
	case clicks < 500:
		return 4
	case clicks < 2000:
		return 5
	case clicks < 10000:
		return 6
	default:
		return 7
	}
}

// EmptyHours returns the UTC hours of the day in which no station's local clock
// reaches 02:00, so the page would show an empty list then. The indexer logs it
// as a coverage hint.
func EmptyHours(stations []Station) []int {
	covered := make([]bool, 24)
	for _, s := range stations {
		for h := 0; h < 24; h++ {
			local := ((h*60+s.UTCOffsetMinutes)%1440 + 1440) % 1440
			if local >= 120 && local < 180 {
				covered[h] = true
			}
		}
	}
	var empty []int
	for h, ok := range covered {
		if !ok {
			empty = append(empty, h)
		}
	}
	return empty
}

// Marshal renders the catalog with one station per line: the envelope stays
// readable, each station is a compact JSON object on its own line, and gzip
// (and any diff of the file) handles the layout well. HTML escaping is disabled
// so stream URLs and station names stay readable.
func Marshal(c Catalog) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	fmt.Fprintf(&buf, "  \"schema_version\": %d,\n", c.SchemaVersion)
	generated, err := marshalCompact(c.GeneratedAt)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&buf, "  \"generated_at\": %s,\n", generated)
	expires, err := marshalCompact(c.ExpiresAt)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&buf, "  \"expires_at\": %s,\n", expires)
	source, err := marshalCompact(c.Source)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&buf, "  \"source\": %s,\n", source)
	if c.GzipBytes > 0 {
		fmt.Fprintf(&buf, "  \"gzip_bytes\": %d,\n", c.GzipBytes)
	}
	fmt.Fprintf(&buf, "  \"count\": %d,\n", c.Count)
	buf.WriteString("  \"stations\": [\n")
	for i, s := range c.Stations {
		line, err := marshalCompact(s)
		if err != nil {
			return nil, err
		}
		buf.WriteString("    ")
		buf.Write(line)
		if i < len(c.Stations)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("  ]\n}\n")
	return buf.Bytes(), nil
}

// marshalCompact renders one value as single-line JSON without HTML escaping.
func marshalCompact(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func limit(values []string, n int) []string {
	if len(values) <= n {
		return values
	}
	return values[:n]
}
