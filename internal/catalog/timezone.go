package catalog

import (
	"fmt"
	"strings"
	"time"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// Where a resolved timezone came from. Published as timezone_source so the
// frontend (and we) can tell hard facts from estimates.
const (
	SourceOverride    = "override"
	SourceSubdivision = "subdivision"
	SourceState       = "state"
	SourceGeo         = "geo_estimate"
	SourceCountry     = "country"
	SourceUnknown     = "unknown"
)

// Resolution is the result of resolving a station's location.
type Resolution struct {
	Timezone        string
	Source          string
	SubdivisionCode string
}

// Resolve determines the IANA timezone of a station, in order of confidence:
//
//  1. data/location_overrides.json (manual entries and earlier enrichment)
//  2. the API's ISO 3166-2 subdivision code
//  3. the English state/province name
//  4. the station's coordinates, matched against reference points
//  5. the country's dominant zone (single-zone countries only)
//
// Stations that none of these can place keep an empty timezone and the source
// "unknown"; they are still published so a later run can enrich them.
func Resolve(s radiobrowser.Station, ov *Overrides) Resolution {
	if ov != nil {
		if o, ok := ov.Lookup(s.UUID); ok && o.Timezone != "" {
			if _, err := time.LoadLocation(o.Timezone); err == nil {
				return Resolution{Timezone: o.Timezone, Source: SourceOverride}
			}
		}
	}

	code := strings.ToUpper(strings.TrimSpace(s.ISO31662))
	if sd, ok := subdivisions[code]; ok {
		return Resolution{Timezone: sd.Zone, Source: SourceSubdivision, SubdivisionCode: code}
	}

	country := strings.ToUpper(strings.TrimSpace(s.CountryCode))
	if code, ok := subdivisionByState(country, s.State); ok {
		return Resolution{
			Timezone:        subdivisions[code].Zone,
			Source:          SourceState,
			SubdivisionCode: code,
		}
	}

	if s.GeoLat != nil && s.GeoLong != nil && ValidCoords(*s.GeoLat, *s.GeoLong) {
		if m, ok := matchZoneForCountry(country, *s.GeoLat, *s.GeoLong); ok {
			return Resolution{Timezone: m.Zone, Source: SourceGeo, SubdivisionCode: m.Code}
		}
	}

	if zone, ok := countryZones[country]; ok {
		return Resolution{Timezone: zone, Source: SourceCountry}
	}

	return Resolution{Source: SourceUnknown}
}

// subdivisionByName indexes subdivision names (country + folded name) to their
// ISO 3166-2 code, so rows that only carry a state name still resolve.
var subdivisionByName map[string]string

// stateAliases lists the state spellings the API is known to use that differ
// from the subdivision's canonical name.
var stateAliases = []struct {
	Country string
	Name    string
	Code    string
}{
	{"US", "Washington DC", "US-DC"},
	{"US", "Washington, D.C.", "US-DC"},
	{"US", "Puerto Rico", "US-PR"},
	{"MX", "Mexico City", "MX-CMX"},
	{"MX", "Distrito Federal", "MX-CMX"},
	{"MX", "Estado de Mexico", "MX-MEX"},
	{"CA", "Newfoundland", "CA-NL"},
	{"CA", "Yukon Territory", "CA-YT"},
	{"AU", "ACT", "AU-ACT"},
}

func init() {
	subdivisionByName = make(map[string]string, len(subdivisions)+len(stateAliases))
	for code, sd := range subdivisions {
		if sd.Name == "" {
			continue
		}
		subdivisionByName[stateKey(countryOfCode(code), sd.Name)] = code
	}
	for _, alias := range stateAliases {
		subdivisionByName[stateKey(alias.Country, alias.Name)] = alias.Code
	}
}

// subdivisionByState looks up a subdivision code from a country code and the
// state/province name reported by the API.
func subdivisionByState(country, state string) (string, bool) {
	if country == "" || state == "" {
		return "", false
	}
	code, ok := subdivisionByName[stateKey(country, state)]
	return code, ok
}

func stateKey(country, name string) string {
	return strings.ToUpper(strings.TrimSpace(country)) + "|" + collapseSpace(stripPunctuation(foldLatin(name)))
}

// foldLatin lowercases and strips accents so "São Paulo" and "Sao Paulo" agree.
var foldLatin = func(s string) string {
	return strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e", "ē", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i", "ī", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o", "ō", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u", "ū", "u",
		"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y", "ß", "ss", "ł", "l",
	).Replace(strings.ToLower(s))
}

var stripPunctuation = func(s string) string {
	return strings.NewReplacer(".", "", ",", "", "'", "", "’", "", "`", "").Replace(s)
}

// OffsetMinutes returns the UTC offset of an IANA zone at a given instant, in
// minutes east of UTC (so America/New_York in winter is -300).
func OffsetMinutes(tz string, at time.Time) (int, bool) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return 0, false
	}
	_, offsetSeconds := at.In(loc).Zone()
	return offsetSeconds / 60, true
}

// FormatOffset renders a UTC offset in minutes as ±HH:MM.
func FormatOffset(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign = "-"
		minutes = -minutes
	}
	return fmt.Sprintf("%s%02d:%02d", sign, minutes/60, minutes%60)
}
