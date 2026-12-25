// Command indexer builds data/catalog.json from the Radio Browser API.
//
// It fetches healthy, browser-playable HTTPS stations, assigns each one an IANA
// timezone (falling back to coordinates and, optionally, a geocoder), and
// writes a catalog with UTC generated_at/expires_at metadata.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // bundle the timezone database for minimal runners

	"github.com/mauro-01/2amradio/internal/catalog"
	"github.com/mauro-01/2amradio/internal/geocode"
	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// geocodeUserAgent carries contact details, as Nominatim's usage policy asks.
const geocodeUserAgent = "2amradio/0.1 (+https://github.com/mauro-01/2amradio)"

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "indexer:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("indexer", flag.ContinueOnError)
	fs.SetOutput(stderr)

	out := fs.String("out", "data/catalog.json", "path of the catalog to write")
	fullOut := fs.String("full-out", "", "path of the full catalog to also write (fetches the whole pool)")
	overridesPath := fs.String("overrides", "data/location_overrides.json", "path of the persisted location overrides")
	limit := fs.Int("limit", 2000, "maximum number of stations the default catalog keeps")
	pageSize := fs.Int("pagesize", 500, "stations requested per API page")
	ttl := fs.Duration("ttl", catalog.DefaultTTL, "how long the catalog stays fresh")
	timeout := fs.Duration("timeout", 90*time.Second, "overall time budget")
	api := fs.String("api", "", "comma-separated Radio Browser mirrors (skips discovery)")
	discover := fs.Bool("discover", true, "ask the API for the current mirror list")
	enrichMax := fs.Int("enrich", 0, "geocoder lookup budget per run for unresolved stations (0 disables)")
	minRatio := fs.Float64("min-ratio", 0, "refuse to write a catalog smaller than this fraction of the existing one (0 disables)")
	verbose := fs.Bool("v", false, "log progress to stderr")

	if err := fs.Parse(args); err != nil {
		return err
	}

	logf := func(format string, args ...any) {
		if *verbose {
			fmt.Fprintf(stderr, format+"\n", args...)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	overrides, err := catalog.LoadOverrides(*overridesPath)
	if err != nil {
		return fmt.Errorf("load overrides: %w", err)
	}
	logf("loaded %d location overrides from %s", overrides.Len(), *overridesPath)

	// -limit caps how much of the API we read. With -full-out the whole pool has
	// to be fetched: the full catalog is the pool, and the default catalog is
	// just its first -limit stations.
	fetchLimit := *limit
	if *fullOut != "" {
		fetchLimit = 0
	}

	bases := mirrorList(ctx, *api, *discover, logf)
	client := radiobrowser.New(radiobrowser.Options{
		BaseURLs:  bases,
		UserAgent: radiobrowser.DefaultUserAgent,
		PageSize:  *pageSize,
		Limit:     fetchLimit,
		Logf:      logf,
	})

	raw, usedBase, err := client.FetchStations(ctx)
	if err != nil {
		return fmt.Errorf("fetch stations: %w", err)
	}
	logf("fetched %d stations from %s", len(raw), usedBase)

	now := time.Now().UTC()

	if *enrichMax > 0 {
		kept, _ := catalog.Filter(raw)
		added := enrichStations(ctx, kept, overrides, geocode.New(geocodeUserAgent), *enrichMax, now, logf)
		logf("enriched %d stations via Nominatim", added)
		if overrides.Dirty() {
			if err := overrides.Save(*overridesPath); err != nil {
				return fmt.Errorf("save overrides: %w", err)
			}
			logf("saved %d location overrides to %s", overrides.Len(), *overridesPath)
		}
	}

	full, stats := catalog.Build(raw, catalog.BuildOptions{
		Now:       now,
		TTL:       *ttl,
		API:       usedBase,
		UserAgent: radiobrowser.DefaultUserAgent,
		Overrides: overrides,
	})

	// The default catalog is a slice of the full one that always has something on
	// air: the most-clicked stations of every UTC hour first, then the rest by
	// clicks. When no full catalog is published the file simply has no "full"
	// block, and the page shows no chooser.
	cat := catalog.Select(full, *limit)
	if *fullOut != "" {
		fullData, err := catalog.MarshalCompact(full)
		if err != nil {
			return fmt.Errorf("marshal full catalog: %w", err)
		}
		if err := catalog.WriteFileAtomic(*fullOut, fullData); err != nil {
			return fmt.Errorf("write full catalog: %w", err)
		}
		gzBytes, err := gzipSize(fullData)
		if err != nil {
			return fmt.Errorf("measure full catalog: %w", err)
		}
		catalog.PublishFull(&cat, full, len(fullData), gzBytes, stats.Unresolved, catalog.OffsetCounts(full.Stations))
		logf("full catalog: %d stations, %d bytes (%d gzipped) -> %s", full.Count, len(fullData), gzBytes, *fullOut)
	}

	data, err := catalog.Marshal(cat)
	if err != nil {
		return fmt.Errorf("marshal catalog: %w", err)
	}
	// The manifest quotes its own download size, so it records it: measured once
	// without the field, then written with it (a handful of bytes apart, which
	// the page rounds away).
	size, err := gzipSize(data)
	if err != nil {
		return fmt.Errorf("measure catalog: %w", err)
	}
	cat.GzipBytes = size
	if data, err = catalog.Marshal(cat); err != nil {
		return fmt.Errorf("marshal catalog: %w", err)
	}
	if *minRatio > 0 {
		if err := checkShrink(*out, cat.Count, cat.TotalCount, *minRatio); err != nil {
			return err
		}
	}
	if err := catalog.WriteFileAtomic(*out, data); err != nil {
		return fmt.Errorf("write catalog: %w", err)
	}

	printSummary(stderr, *out, cat, stats)
	if *fullOut != "" {
		fmt.Fprintf(stderr, "full catalog: %d stations -> %s\n", full.Count, *fullOut)
	}
	if *verbose {
		printUnresolved(stderr, cat, 25)
	}
	return nil
}

// checkShrink refuses to overwrite a catalog with one that is much smaller.
// FetchStations returns the pages fetched so far when a later page fails, so a
// partial fetch is a smaller catalog with no error attached; publishing that
// would shrink the live site until the next run and leave a misleading commit
// behind. minRatio is the smallest acceptable fraction of the previous count
// (0.8 = a drop of more than 20% is refused). A missing or unreadable catalog
// has no baseline to compare against and is always allowed.
//
// The guard compares total_count when both files carry one: with a full fetch
// the default catalog is a perfect top-N even when the fetch was partial, so
// the default count alone would always look healthy while the full catalog was
// silently truncated.
func checkShrink(path string, count, total int, minRatio float64) error {
	prev, ok := previousCounts(path)
	if !ok {
		return nil
	}
	prevValue := prev.TotalCount
	if prevValue == 0 {
		prevValue = prev.Count
	}
	curValue := total
	if curValue == 0 {
		curValue = count
	}
	if prevValue == 0 {
		return nil
	}
	if float64(curValue) >= float64(prevValue)*minRatio {
		return nil
	}
	return fmt.Errorf("%s has %d stations, below %.0f%% of the previous %d: refusing to write it (the fetch was probably partial; re-run, or lower -min-ratio if the drop is real)", path, curValue, minRatio*100, prevValue)
}

// gzipSize reports how large data is after gzip, which is roughly what a CDN
// sends and therefore the number the listener is warned about.
func gzipSize(data []byte) (int, error) {
	var counter byteCounter
	zw := gzip.NewWriter(&counter)
	if _, err := zw.Write(data); err != nil {
		return 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	return int(counter), nil
}

// byteCounter counts the bytes written through it.
type byteCounter int

func (b *byteCounter) Write(p []byte) (int, error) {
	*b += byteCounter(len(p))
	return len(p), nil
}

// catalogCounts is the part of a published catalog the shrink guard reads.
type catalogCounts struct {
	Count      int `json:"count"`
	TotalCount int `json:"total_count"`
}

// previousCounts reads the station counts of the catalog already at path. It
// reports false when there is no readable catalog to compare against.
func previousCounts(path string) (catalogCounts, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return catalogCounts{}, false
	}
	var doc catalogCounts
	if err := json.Unmarshal(data, &doc); err != nil {
		return catalogCounts{}, false
	}
	return doc, true
}

// mirrorList returns the mirrors to try: explicit -api values, otherwise the
// discovered list followed by the static fallbacks.
func mirrorList(ctx context.Context, api string, discover bool, logf func(string, ...any)) []string {
	if api != "" {
		out := make([]string, 0, 4)
		for _, part := range strings.Split(api, ",") {
			if v := strings.TrimRight(strings.TrimSpace(part), "/"); v != "" {
				out = append(out, v)
			}
		}
		if len(out) > 0 {
			return out
		}
	}

	var out []string
	if discover {
		discovered, err := radiobrowser.Discover(ctx, nil, radiobrowser.DefaultUserAgent)
		if err != nil {
			logf("mirror discovery failed, using defaults: %v", err)
		} else {
			out = append(out, discovered...)
		}
	}
	for _, base := range radiobrowser.DefaultBaseURLs {
		if !containsString(out, base) {
			out = append(out, base)
		}
	}
	return out
}

// placeSearcher is the geocoder capability enrichStations needs.
type placeSearcher interface {
	Search(ctx context.Context, query string) (geocode.Place, error)
}

// enrichStations asks the geocoder about stations whose timezone is still
// unknown and stores the answers in the overrides file, so the same lookup is
// never repeated. It returns the number of newly stored overrides.
func enrichStations(ctx context.Context, stations []radiobrowser.Station, ov *catalog.Overrides, searcher placeSearcher, max int, now time.Time, logf func(string, ...any)) int {
	pending := make([]radiobrowser.Station, 0, len(stations))
	for _, s := range stations {
		if res := catalog.Resolve(s, ov); res.Timezone == "" {
			pending = append(pending, s)
		}
	}
	if len(pending) == 0 {
		return 0
	}
	// Most clicked stations first: if the budget is small, it goes where it matters.
	sort.SliceStable(pending, func(i, j int) bool {
		if pending[i].Clicks != pending[j].Clicks {
			return pending[i].Clicks > pending[j].Clicks
		}
		return pending[i].UUID < pending[j].UUID
	})
	if max > 0 && len(pending) > max {
		pending = pending[:max]
	}

	added := 0
	lookups := 0
loop:
	for _, s := range pending {
		if ctx.Err() != nil {
			logf("enrich: stopping early: %v", ctx.Err())
			break
		}
		for _, query := range searchQueries(s) {
			if max > 0 && lookups >= max {
				logf("enrich: lookup budget (%d) reached", max)
				break loop
			}
			lookups++
			place, err := searcher.Search(ctx, query)
			if err != nil {
				if !errors.Is(err, geocode.ErrNotFound) {
					logf("enrich: %q: %v", query, err)
					break loop
				}
				logf("enrich: no match for %q", query)
				continue
			}
			match, ok := catalog.ZoneForCoords(s.CountryCode, place.Latitude, place.Longitude)
			if !ok {
				logf("enrich: %q -> %s has no known zone (%.0f km away)", query, place.DisplayName, match.Km)
				continue
			}
			lat, lon := place.Latitude, place.Longitude
			saved := ov.Set(s.UUID, catalog.Override{
				Timezone:  match.Zone,
				Source:    "nominatim",
				Latitude:  &lat,
				Longitude: &lon,
				Place:     place.DisplayName,
				UpdatedAt: now.UTC().Format(time.RFC3339),
			})
			if saved {
				added++
				logf("enrich: %s -> %s via %s", s.Name, match.Zone, place.DisplayName)
			}
			break // the station is placed; no further queries needed
		}
	}
	return added
}

// searchQueries lists the geocoder queries to try for a station, most specific
// location hint first. Station names are brands ("Anon.FM"), so the
// state/province the API reports is usually the better query. A query that
// would only repeat the country we already know is skipped.
func searchQueries(s radiobrowser.Station) []string {
	name := strings.TrimSpace(s.Name)
	state := strings.TrimSpace(s.State)
	country := strings.TrimSpace(s.Country)

	queries := make([]string, 0, 3)
	add := func(parts ...string) {
		clean := make([]string, 0, len(parts))
		for _, p := range parts {
			if p != "" {
				clean = append(clean, p)
			}
		}
		if len(clean) == 0 {
			return
		}
		if len(clean) == 1 && clean[0] == country {
			return // says nothing beyond what we already know
		}
		q := strings.Join(clean, ", ")
		for _, existing := range queries {
			if existing == q {
				return
			}
		}
		queries = append(queries, q)
	}

	add(state, country)
	add(name, state, country)
	add(name, country)
	return queries
}

func printSummary(w io.Writer, out string, cat catalog.Catalog, stats catalog.Stats) {
	dropped := 0
	for _, n := range stats.Dropped {
		dropped += n
	}
	fmt.Fprintf(w, "catalog: %d stations -> %s\n", cat.Count, out)
	if cat.TotalCount > cat.Count {
		fmt.Fprintf(w, "  limited slice of %d stations in the full catalog\n", cat.TotalCount)
	}
	fmt.Fprintf(w, "  generated_at %s, expires_at %s\n", cat.GeneratedAt, cat.ExpiresAt)
	fmt.Fprintf(w, "  fetched %d, kept %d, dropped %d (%s)\n", stats.Fetched, stats.Kept, dropped, formatCounts(stats.Dropped))
	fmt.Fprintf(w, "  timezone sources: %s\n", formatCounts(stats.Sources))
	fmt.Fprintf(w, "  unresolved: %d station(s) have no timezone yet\n", stats.Unresolved)
}

func printUnresolved(w io.Writer, cat catalog.Catalog, max int) {
	shown := 0
	for _, s := range cat.Stations {
		if s.TimezoneSource != catalog.SourceUnknown {
			continue
		}
		if shown == 0 {
			fmt.Fprintln(w, "  unresolved stations:")
		}
		if shown >= max {
			fmt.Fprintf(w, "  ... and more\n")
			return
		}
		place := s.CountryCode
		if s.State != "" {
			place = s.State + ", " + place
		}
		if place == "" {
			place = "unknown location"
		}
		fmt.Fprintf(w, "  - %s (%s) [%s]\n", s.Name, place, s.ID)
		shown++
	}
}

func formatCounts(counts map[string]int) string {
	if len(counts) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}
	return strings.Join(parts, " ")
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
