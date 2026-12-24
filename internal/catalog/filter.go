// Package catalog turns raw Radio Browser stations into the catalog published
// for the frontend: filtering, normalization, timezone resolution and the
// generated_at/expires_at envelope.
package catalog

import (
	"net/url"
	"strings"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// Drop reasons reported in Stats.Dropped.
const (
	DropLastCheckOK = "lastcheckok"
	DropStreamURL   = "stream_url"
	DropPlaylist    = "playlist"
	DropHLS         = "hls"
	DropCodec       = "codec"
	DropName        = "name"
	DropDuplicate   = "duplicate"
)

// allowedCodecs lists the codecs browsers can play with <audio> without extra
// tooling. HLS (.m3u8) is handled separately: only Safari plays it natively.
var allowedCodecs = map[string]bool{
	"MP3":  true,
	"AAC":  true,
	"AAC+": true,
	"OGG":  true,
	"OPUS": true,
}

// playlistSuffixes are URL path endings that point at a playlist file instead
// of an audio stream.
var playlistSuffixes = []string{".pls", ".m3u", ".m3u8", ".asx", ".xspf"}

// Normalize cleans a single station and reports why it must be dropped ("" when
// the station is usable). The returned station carries the playable stream URL
// in both URL and URLResolved, a collapsed display name, and cleaned-up
// favicon, homepage, tags and language codes.
func Normalize(s radiobrowser.Station) (radiobrowser.Station, string) {
	if s.LastCheckOK != 1 {
		return s, DropLastCheckOK
	}

	streamURL := strings.TrimSpace(s.URLResolved)
	if streamURL == "" {
		streamURL = strings.TrimSpace(s.URL)
	}
	parsed, err := url.Parse(streamURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return s, DropStreamURL
	}
	// HLS first: most .m3u8 URLs the API returns also carry the flag, and the
	// clearer reason in the stats is the flag.
	if s.HLS != 0 {
		return s, DropHLS
	}
	lowerPath := strings.ToLower(parsed.Path)
	for _, suffix := range playlistSuffixes {
		if strings.HasSuffix(lowerPath, suffix) {
			return s, DropPlaylist
		}
	}

	codec := strings.ToUpper(strings.TrimSpace(s.Codec))
	if !allowedCodecs[codec] {
		return s, DropCodec
	}

	name := collapseSpace(s.Name)
	if name == "" {
		return s, DropName
	}

	s.URLResolved = streamURL
	s.URL = streamURL
	s.Name = name
	s.Codec = codec
	s.CountryCode = strings.ToUpper(strings.TrimSpace(s.CountryCode))
	s.ISO31662 = strings.ToUpper(strings.TrimSpace(s.ISO31662))
	s.State = collapseSpace(s.State)
	s.Country = collapseSpace(s.Country)
	s.Homepage = safeHTTPSURL(s.Homepage)
	s.Favicon = safeHTTPSURL(s.Favicon)
	s.Tags = strings.Join(splitList(s.Tags), ",")
	s.LanguageCodes = strings.Join(splitList(s.LanguageCodes), ",")
	if s.GeoLat == nil || s.GeoLong == nil || invalidCoords(*s.GeoLat, *s.GeoLong) {
		s.GeoLat, s.GeoLong = nil, nil
	}
	return s, ""
}

// Filter normalizes raw stations, drops the unusable ones and removes
// duplicates by stream URL (keeping the most clicked station). Drop reasons are
// counted in the returned map.
func Filter(raw []radiobrowser.Station) ([]radiobrowser.Station, map[string]int) {
	dropped := make(map[string]int)
	kept := make([]radiobrowser.Station, 0, len(raw))
	indexByURL := make(map[string]int, len(raw))

	for _, s := range raw {
		clean, reason := Normalize(s)
		if reason != "" {
			dropped[reason]++
			continue
		}
		if i, ok := indexByURL[clean.URLResolved]; ok {
			dropped[DropDuplicate]++
			if moreRelevant(clean, kept[i]) {
				kept[i] = clean
			}
			continue
		}
		indexByURL[clean.URLResolved] = len(kept)
		kept = append(kept, clean)
	}
	return kept, dropped
}

// moreRelevant orders duplicate candidates: most clicked first, then the
// lexicographically smallest UUID so the choice is deterministic.
func moreRelevant(a, b radiobrowser.Station) bool {
	if a.Clicks != b.Clicks {
		return a.Clicks > b.Clicks
	}
	return a.UUID < b.UUID
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// splitList normalizes comma separated metadata: trimmed, lowercased, deduped
// and in original order.
func splitList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		v := strings.ToLower(collapseSpace(part))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// safeHTTPSURL returns raw when it is an absolute HTTPS URL and "" otherwise.
// The API uses the literal string "null" for missing values.
func safeHTTPSURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "null") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return ""
	}
	return raw
}

// invalidCoords reports whether a coordinate pair is unusable, including the
// common "0,0 is missing" convention.
func invalidCoords(lat, lon float64) bool {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return true
	}
	return lat == 0 && lon == 0
}

// ValidCoords reports whether a coordinate pair can be used for geo lookups.
func ValidCoords(lat, lon float64) bool {
	return !invalidCoords(lat, lon)
}
