package catalog

import (
	"math"
	"sort"
	"strings"
)

const (
	earthRadiusKm = 6371.0

	// maxSubdivisionKm is how far a station may sit from a subdivision's
	// reference city before the match stops being trustworthy.
	maxSubdivisionKm = 700.0
	// maxCoarseKm allows for sparse multi-zone countries (RU, ID, KZ) whose
	// reference points are hundreds of kilometres apart. Kept below 1000 km so
	// a mislocated point cannot reach across a whole neighbouring country.
	maxCoarseKm = 900.0
	// maxUnscopedKm is the radius accepted when we do not know the station's
	// country: tight enough to stay inside one region, not one continent.
	maxUnscopedKm = 250.0
	// exceptionKm is how close a station must be to a documented split-state
	// pocket (an extraGeoPoint of its own subdivision) before the pocket's zone
	// overrides the subdivision's dominant zone. The points are city-sized
	// pockets — a panhandle, a border town — so the radius reaches the towns of
	// the pocket without sweeping in the state's majority zone.
	exceptionKm = 100.0
)

// geoPoint is a reference location that maps to an IANA zone.
type geoPoint struct {
	Zone    string
	Country string
	Code    string // ISO 3166-2 code when the point belongs to a subdivision
	Lat     float64
	Lon     float64
	Coarse  bool // true for sparse multi-zone reference points
}

var (
	// geoByCountry indexes every reference point by ISO 3166-1 alpha-2 code.
	geoByCountry map[string][]geoPoint
	// geoAll holds every reference point for country-less lookups.
	geoAll []geoPoint
)

func init() {
	geoByCountry = make(map[string][]geoPoint, 64)
	for code, sd := range subdivisions {
		if sd.Lat == 0 && sd.Lon == 0 {
			continue
		}
		p := geoPoint{Zone: sd.Zone, Country: countryOfCode(code), Code: code, Lat: sd.Lat, Lon: sd.Lon}
		geoByCountry[p.Country] = append(geoByCountry[p.Country], p)
		geoAll = append(geoAll, p)
	}
	for _, p := range extraGeoPoints {
		geoByCountry[p.Country] = append(geoByCountry[p.Country], p)
		geoAll = append(geoAll, p)
	}
	for country, points := range coarseGeoPoints {
		for _, p := range points {
			p.Country = country
			p.Coarse = true
			geoByCountry[country] = append(geoByCountry[country], p)
			geoAll = append(geoAll, p)
		}
	}
	// Stable ordering keeps tie-breaking deterministic.
	sort.Slice(geoAll, func(i, j int) bool {
		if geoAll[i].Lat != geoAll[j].Lat {
			return geoAll[i].Lat < geoAll[j].Lat
		}
		if geoAll[i].Lon != geoAll[j].Lon {
			return geoAll[i].Lon < geoAll[j].Lon
		}
		return geoAll[i].Zone < geoAll[j].Zone
	})
}

// GeoMatch describes a coordinate based timezone estimate.
type GeoMatch struct {
	Zone string
	Code string
	Km   float64
}

func countryOfCode(code string) string {
	if len(code) < 2 {
		return ""
	}
	return code[:2]
}

// haversineKm returns the great-circle distance between two points in
// kilometres.
func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const deg = math.Pi / 180
	phi1, phi2 := lat1*deg, lat2*deg
	dPhi := (lat2 - lat1) * deg
	dLambda := (lon2 - lon1) * deg
	a := math.Sin(dPhi/2)*math.Sin(dPhi/2) +
		math.Cos(phi1)*math.Cos(phi2)*math.Sin(dLambda/2)*math.Sin(dLambda/2)
	if a > 1 {
		a = 1
	}
	return 2 * earthRadiusKm * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// nearestGeoPoint returns the closest candidate within limits: maxKm for
// subdivision and city points, maxCoarse for the sparse coarse points.
func nearestGeoPoint(points []geoPoint, lat, lon, maxKm, maxCoarse float64) (GeoMatch, bool) {
	best := GeoMatch{Km: math.Inf(1)}
	found := false
	for _, p := range points {
		limit := maxKm
		if p.Coarse {
			limit = maxCoarse
		}
		d := haversineKm(lat, lon, p.Lat, p.Lon)
		if d > limit {
			continue
		}
		if d < best.Km {
			best = GeoMatch{Zone: p.Zone, Code: p.Code, Km: d}
			found = true
		}
	}
	return best, found
}

// exceptionZone returns the zone of a documented split-state pocket — an
// extraGeoPoint belonging to the same subdivision — when the station sits
// within exceptionKm of it and the pocket's zone differs from the
// subdivision's dominant zone. It is what lets a Pensacola station carrying
// US-FL keep Central time and a Juárez station carrying MX-CHH keep the border
// clock. Without usable coordinates, or outside every pocket, the
// subdivision's dominant zone stands.
func exceptionZone(code, zone string, lat, lon float64) (GeoMatch, bool) {
	if code == "" {
		return GeoMatch{}, false
	}
	best := GeoMatch{Km: math.Inf(1)}
	found := false
	for _, p := range extraGeoPoints {
		if p.Code != code || p.Zone == zone {
			continue
		}
		d := haversineKm(lat, lon, p.Lat, p.Lon)
		if d > exceptionKm || d >= best.Km {
			continue
		}
		best = GeoMatch{Zone: p.Zone, Code: p.Code, Km: d}
		found = true
	}
	return best, found
}

// matchZoneForCountry estimates a station's zone from its coordinates, using
// only reference points of the station's own country so a border town cannot
// snap to the wrong neighbour.
func matchZoneForCountry(country string, lat, lon float64) (GeoMatch, bool) {
	if country == "" {
		return GeoMatch{}, false
	}
	return nearestGeoPoint(geoByCountry[country], lat, lon, maxSubdivisionKm, maxCoarseKm)
}

// ZoneForCoords resolves coordinates to a zone. When the country is known only
// that country's reference points are considered, so a border town cannot snap
// to a neighbour with a different clock. When it is unknown, a global match is
// accepted only within maxUnscopedKm.
func ZoneForCoords(country string, lat, lon float64) (GeoMatch, bool) {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country != "" {
		return matchZoneForCountry(country, lat, lon)
	}
	return nearestGeoPoint(geoAll, lat, lon, maxUnscopedKm, maxUnscopedKm)
}
