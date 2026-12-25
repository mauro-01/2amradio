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
	// SourceCountryDefault is the country's dominant zone in a country that has
	// more than one clock (islands, overseas territories). It is a default, not
	// a fact, so the page marks it as an estimate.
	SourceCountryDefault = "country_default"
	SourceUnknown        = "unknown"
)

// splitCountries are the countryZones entries whose country really has more
// than one clock, so a country-only match can only name the dominant zone.
// Resolve publishes those as SourceCountryDefault; the others are single-zone
// countries where the country fallback is exact.
var splitCountries = map[string]bool{
	"CD": true, // Kinshasa (+1) and Katanga (+2)
	"CL": true, // Santiago and Easter Island
	"CN": true, // Shanghai (+8) and Urumqi (+6); civil time is +8 nationwide
	"EC": true, // Guayaquil and Galápagos
	"ES": true, // mainland and Canary Islands
	"GL": true, // Nuuk, Thule, Ittoqqortoormiit, Danmarkshavn
	"MN": true, // Ulaanbaatar and Hovd
	"NZ": true, // Auckland and Chatham Islands
	"PF": true, // Tahiti, Marquesas, Gambier
	"PG": true, // Port Moresby and Bougainville
	"PT": true, // mainland and Azores/Madeira
	"UA": true, // Kyiv and Crimea
}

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
//  4. a documented split-state pocket for that subdivision (extraGeoPoints
//     within exceptionKm), which corrects split states from coordinates
//  5. the station's coordinates, matched against reference points
//  6. the country's dominant zone: exact for single-zone countries
//     ("country") and a flagged default ("country_default") when the country
//     has more than one clock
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

	country := strings.ToUpper(strings.TrimSpace(s.CountryCode))
	code := strings.ToUpper(strings.TrimSpace(s.ISO31662))
	if _, ok := subdivisions[code]; ok {
		return resolveSubdivision(s, code, SourceSubdivision)
	}

	if code, ok := subdivisionByState(country, s.State); ok {
		return resolveSubdivision(s, code, SourceState)
	}

	if s.GeoLat != nil && s.GeoLong != nil && ValidCoords(*s.GeoLat, *s.GeoLong) {
		if m, ok := matchZoneForCountry(country, *s.GeoLat, *s.GeoLong); ok {
			return Resolution{Timezone: m.Zone, Source: SourceGeo, SubdivisionCode: m.Code}
		}
	}

	if zone, ok := countryZones[country]; ok {
		source := SourceCountry
		if splitCountries[country] {
			source = SourceCountryDefault
		}
		return Resolution{Timezone: zone, Source: source}
	}

	return Resolution{Source: SourceUnknown}
}

// resolveSubdivision returns a subdivision match, letting a documented split
// pocket win when the station's coordinates fall inside it: a Pensacola station
// carries US-FL but keeps Central time, a Juárez station carries MX-CHH but
// follows the border clock. The pocket's zone comes from the coordinates, so
// the source says geo_estimate while the subdivision code is kept.
func resolveSubdivision(s radiobrowser.Station, code, source string) Resolution {
	sd := subdivisions[code]
	if s.GeoLat != nil && s.GeoLong != nil && ValidCoords(*s.GeoLat, *s.GeoLong) {
		if m, ok := exceptionZone(code, sd.Zone, *s.GeoLat, *s.GeoLong); ok {
			return Resolution{Timezone: m.Zone, Source: SourceGeo, SubdivisionCode: code}
		}
	}
	return Resolution{Timezone: sd.Zone, Source: source, SubdivisionCode: code}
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

	// Russian federal subjects: English spellings and variants of the
	// transliterated names Radio Browser reports (the canonical spellings in
	// subdivisions.go are the ones the API uses most).
	{"RU", "Moscow", "RU-MOW"},
	{"RU", "Saint Petersburg", "RU-SPE"},
	{"RU", "St. Petersburg", "RU-SPE"},
	{"RU", "Moscow Oblast", "RU-MOS"},
	{"RU", "Moskovskaya oblast'", "RU-MOS"},
	{"RU", "Leningrad Oblast", "RU-LEN"},
	{"RU", "Leningradskaya oblast'", "RU-LEN"},
	{"RU", "Sverdlovsk Oblast", "RU-SVE"},
	{"RU", "Sverdlovskaya oblast'", "RU-SVE"},
	{"RU", "Chelyabinsk Oblast", "RU-CHE"},
	{"RU", "Chelyabinskaja oblast'", "RU-CHE"},
	{"RU", "Krasnodar Krai", "RU-KDA"},
	{"RU", "Krasnodarskiy kray", "RU-KDA"},
	{"RU", "Dagestan", "RU-DA"},
	{"RU", "Republic of Dagestan", "RU-DA"},
	{"RU", "Altai Krai", "RU-ALT"},
	{"RU", "Altayskiy kray", "RU-ALT"},
	{"RU", "Krasnoyarsk Krai", "RU-KYA"},
	{"RU", "Krasnoyarskiy kray", "RU-KYA"},
	{"RU", "Perm Krai", "RU-PER"},
	{"RU", "Permskiy kray", "RU-PER"},
	{"RU", "Bashkortostan", "RU-BA"},
	{"RU", "Republic of Bashkortostan", "RU-BA"},
	{"RU", "Tatarstan", "RU-TA"},
	{"RU", "Republic of Tatarstan", "RU-TA"},
	{"RU", "Kamchatka Krai", "RU-KAM"},
	{"RU", "Kamchatsky Krai", "RU-KAM"},
	{"RU", "Novosibirsk Oblast", "RU-NVS"},
	{"RU", "Novosibirskaya oblast'", "RU-NVS"},
	{"RU", "Voronezh Oblast", "RU-VOR"},
	{"RU", "Voronezhskaja oblast'", "RU-VOR"},
	{"RU", "Samara Oblast", "RU-SAM"},
	{"RU", "Samarskaya oblast'", "RU-SAM"},
	{"RU", "Arkhangelsk Oblast", "RU-ARK"},
	{"RU", "Arkhangelskaya oblast'", "RU-ARK"},
	{"RU", "Arhangelskaya oblast'", "RU-ARK"},
	{"RU", "Bryansk Oblast", "RU-BRY"},
	{"RU", "Bryanskaya oblast'", "RU-BRY"},
	{"RU", "Rostov Oblast", "RU-ROS"},
	{"RU", "Rostovskaya oblast'", "RU-ROS"},
	{"RU", "Magadan Oblast", "RU-MAG"},
	{"RU", "Magadanskaya oblast'", "RU-MAG"},
	{"RU", "Omsk Oblast", "RU-OMS"},
	{"RU", "Omskaya oblast'", "RU-OMS"},
	{"RU", "Penza Oblast", "RU-PNZ"},
	{"RU", "Penzenskaya oblast'", "RU-PNZ"},
	{"RU", "Nizhny Novgorod Oblast", "RU-NIZ"},
	{"RU", "Nizhegorodskaja oblast'", "RU-NIZ"},
	{"RU", "Ulyanovsk Oblast", "RU-ULY"},
	{"RU", "Ulyanovskaya oblast'", "RU-ULY"},
	{"RU", "Ryazan Oblast", "RU-RYA"},
	{"RU", "Ryazanskaya oblast'", "RU-RYA"},
	{"RU", "Kirov Oblast", "RU-KIR"},
	{"RU", "Kirovskaya oblast'", "RU-KIR"},
	{"RU", "Tyumen Oblast", "RU-TYU"},
	{"RU", "Tyumenskaya oblast'", "RU-TYU"},
	{"RU", "Kemerovo Oblast", "RU-KEM"},
	{"RU", "Kemerovskaya oblast'", "RU-KEM"},
	{"RU", "Chukotka", "RU-CHU"},
	{"RU", "Chukotka Autonomous Okrug", "RU-CHU"},
	{"RU", "Chuvashia", "RU-CU"},
	{"RU", "Chuvash Republic", "RU-CU"},
	{"RU", "Kaliningrad Oblast", "RU-KGD"},
	{"RU", "Kaliningradskaya oblast'", "RU-KGD"},
	{"RU", "Primorsky Krai", "RU-PRI"},
	{"RU", "Primorskiy kray", "RU-PRI"},
	{"RU", "Stavropol Krai", "RU-STA"},
	{"RU", "Stavropolskiy kray", "RU-STA"},
	{"RU", "Karelia", "RU-KR"},
	{"RU", "Republic of Karelia", "RU-KR"},
	{"RU", "Pskov Oblast", "RU-PSK"},
	{"RU", "Pskovskaya oblast'", "RU-PSK"},
	{"RU", "Yamalo-Nenets Autonomous Okrug", "RU-YAN"},
	{"RU", "Yamal", "RU-YAN"},
	{"RU", "Tula Oblast", "RU-TUL"},
	{"RU", "Tulskaya oblast'", "RU-TUL"},
	{"RU", "Buryatia", "RU-BU"},
	{"RU", "Republic of Buryatia", "RU-BU"},
	{"RU", "Sakha", "RU-SA"},
	{"RU", "Yakutia", "RU-SA"},
	{"RU", "Republic of Sakha", "RU-SA"},

	// Split regions the API spells in more than one way.
	{"EC", "Galapagos Islands", "EC-W"},
	{"EC", "Islas Galápagos", "EC-W"},
	{"UA", "Avtonomna Respublika Krym", "UA-43"},
	{"UA", "Autonomous Republic of Crimea", "UA-43"},
	{"UA", "Krym", "UA-43"},
	{"UA", "Sevastopol'", "UA-40"},
	{"PG", "Autonomous Region of Bougainville", "PG-NSB"},
	{"PG", "North Solomons", "PG-NSB"},
	{"MN", "Khovd", "MN-043"},
	{"MN", "Hovd Aimag", "MN-043"},
	{"MN", "Bayan-Olgiy", "MN-071"},
	{"MN", "Bayan-Ölgii", "MN-071"},
	{"MN", "Uvs Aimag", "MN-046"},
	{"MN", "Zavkhan", "MN-057"},
	{"MN", "Gobi-Altai", "MN-065"},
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
