package catalog

import (
	"regexp"
	"testing"
	"time"
)

func TestResolveUsesSubdivisionCode(t *testing.T) {
	s := healthyStation()
	s.ISO31662 = "US-NY"
	s.CountryCode = "US"
	s.State = ""

	res := Resolve(s, nil)
	if res.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York", res.Timezone)
	}
	if res.Source != SourceSubdivision {
		t.Errorf("Source = %q, want %q", res.Source, SourceSubdivision)
	}
	if res.SubdivisionCode != "US-NY" {
		t.Errorf("SubdivisionCode = %q, want US-NY", res.SubdivisionCode)
	}
}

func TestResolveUsesSubdivisionCodeForLowercaseInput(t *testing.T) {
	s := healthyStation()
	s.ISO31662 = "us-az"

	res := Resolve(s, nil)
	if res.Timezone != "America/Phoenix" {
		t.Errorf("Timezone = %q, want America/Phoenix", res.Timezone)
	}
}

func TestResolveUsesStateName(t *testing.T) {
	tests := []struct {
		country string
		state   string
		want    string
		code    string
	}{
		{"US", "New York", "America/New_York", "US-NY"},
		{"US", "  California ", "America/Los_Angeles", "US-CA"},
		{"US", "Washington, D.C.", "America/New_York", "US-DC"},
		{"CA", "Saskatchewan", "America/Regina", "CA-SK"},
		{"CA", "Newfoundland and Labrador", "America/St_Johns", "CA-NL"},
		{"AU", "South Australia", "Australia/Adelaide", "AU-SA"},
		{"BR", "São Paulo", "America/Sao_Paulo", "BR-SP"},
		{"BR", "Sao Paulo", "America/Sao_Paulo", "BR-SP"},
		{"MX", "Ciudad de México", "America/Mexico_City", "MX-CMX"},
		{"MX", "Mexico City", "America/Mexico_City", "MX-CMX"},
	}
	for _, tt := range tests {
		t.Run(tt.country+"/"+tt.state, func(t *testing.T) {
			s := healthyStation()
			s.CountryCode = tt.country
			s.ISO31662 = ""
			s.State = tt.state

			res := Resolve(s, nil)
			if res.Timezone != tt.want {
				t.Errorf("Timezone = %q, want %q", res.Timezone, tt.want)
			}
			if res.Source != SourceState {
				t.Errorf("Source = %q, want %q", res.Source, SourceState)
			}
			if res.SubdivisionCode != tt.code {
				t.Errorf("SubdivisionCode = %q, want %q", res.SubdivisionCode, tt.code)
			}
		})
	}
}

func TestResolveUsesCountryFallback(t *testing.T) {
	tests := []struct {
		country string
		want    string
	}{
		{"IT", "Europe/Rome"},
		{"DE", "Europe/Berlin"},
		{"JP", "Asia/Tokyo"},
		{"GB", "Europe/London"},
	}
	for _, tt := range tests {
		t.Run(tt.country, func(t *testing.T) {
			s := healthyStation()
			s.CountryCode = tt.country
			s.ISO31662 = ""
			s.State = ""

			res := Resolve(s, nil)
			if res.Timezone != tt.want {
				t.Errorf("Timezone = %q, want %q", res.Timezone, tt.want)
			}
			if res.Source != SourceCountry {
				t.Errorf("Source = %q, want %q", res.Source, SourceCountry)
			}
		})
	}
}

func TestResolveUsesCoordinatesWhenSubdivisionIsMissing(t *testing.T) {
	s := healthyStation()
	s.CountryCode = "US"
	s.ISO31662 = ""
	s.State = ""
	s.GeoLat, s.GeoLong = ptr(39.74), ptr(-104.99) // Denver

	res := Resolve(s, nil)
	if res.Timezone != "America/Denver" {
		t.Errorf("Timezone = %q, want America/Denver", res.Timezone)
	}
	if res.Source != SourceGeo {
		t.Errorf("Source = %q, want %q", res.Source, SourceGeo)
	}
	if res.SubdivisionCode != "US-CO" {
		t.Errorf("SubdivisionCode = %q, want US-CO", res.SubdivisionCode)
	}
}

func TestResolveUsesCoarsePointsForMultiZoneCountries(t *testing.T) {
	s := healthyStation()
	s.CountryCode = "RU"
	s.ISO31662 = ""
	s.State = ""
	s.GeoLat, s.GeoLong = ptr(43.12), ptr(131.89) // Vladivostok

	res := Resolve(s, nil)
	if res.Timezone != "Asia/Vladivostok" {
		t.Errorf("Timezone = %q, want Asia/Vladivostok", res.Timezone)
	}
	if res.Source != SourceGeo {
		t.Errorf("Source = %q, want %q", res.Source, SourceGeo)
	}
}

func TestResolveUsesOverrideFirst(t *testing.T) {
	s := healthyStation()
	s.ISO31662 = "US-NY" // would resolve to America/New_York

	ov := NewOverrides()
	ov.Set(s.UUID, Override{Timezone: "America/Chicago", Source: "manual"})

	res := Resolve(s, ov)
	if res.Timezone != "America/Chicago" {
		t.Errorf("Timezone = %q, want the override America/Chicago", res.Timezone)
	}
	if res.Source != SourceOverride {
		t.Errorf("Source = %q, want %q", res.Source, SourceOverride)
	}
}

func TestResolveIgnoresInvalidOverrideTimezone(t *testing.T) {
	s := healthyStation()
	s.ISO31662 = "US-NY"

	ov := NewOverrides()
	ov.Set(s.UUID, Override{Timezone: "Mars/Olympus_Mons", Source: "manual"})

	res := Resolve(s, ov)
	if res.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York from the subdivision", res.Timezone)
	}
	if res.Source != SourceSubdivision {
		t.Errorf("Source = %q, want %q", res.Source, SourceSubdivision)
	}
}

func TestResolveUnknownKeepsStationWithoutTimezone(t *testing.T) {
	s := healthyStation()
	s.CountryCode = "US" // multi-zone country: no fallback zone
	s.ISO31662 = ""
	s.State = ""
	s.GeoLat, s.GeoLong = nil, nil

	res := Resolve(s, nil)
	if res.Timezone != "" {
		t.Errorf("Timezone = %q, want empty", res.Timezone)
	}
	if res.Source != SourceUnknown {
		t.Errorf("Source = %q, want %q", res.Source, SourceUnknown)
	}
}

func TestOffsetMinutes(t *testing.T) {
	winter := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2026, time.July, 15, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		zone string
		at   time.Time
		want int
	}{
		{"New York in January", "America/New_York", winter, -300},
		{"New York in July", "America/New_York", summer, -240},
		{"Phoenix never shifts", "America/Phoenix", summer, -420},
		{"Kolkata half hour offset", "Asia/Kolkata", winter, 330},
		{"Adelaide daylight saving in January", "Australia/Adelaide", winter, 630},
		{"Adelaide standard in July", "Australia/Adelaide", summer, 570},
		{"UTC", "UTC", winter, 0},
		{"Kathmandu quarter hour offset", "Asia/Kathmandu", winter, 345},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := OffsetMinutes(tt.zone, tt.at)
			if !ok {
				t.Fatalf("OffsetMinutes(%q) reported an unknown zone", tt.zone)
			}
			if got != tt.want {
				t.Errorf("offset = %d, want %d", got, tt.want)
			}
		})
	}

	if _, ok := OffsetMinutes("Not/AZone", winter); ok {
		t.Error("OffsetMinutes accepted an invalid zone name")
	}
}

func TestFormatOffset(t *testing.T) {
	tests := []struct {
		minutes int
		want    string
	}{
		{0, "+00:00"},
		{-300, "-05:00"},
		{-240, "-04:00"},
		{330, "+05:30"},
		{630, "+10:30"},
		{345, "+05:45"},
		{-30, "-00:30"},
	}
	for _, tt := range tests {
		if got := FormatOffset(tt.minutes); got != tt.want {
			t.Errorf("FormatOffset(%d) = %q, want %q", tt.minutes, got, tt.want)
		}
	}
}

// TestEveryZoneNameLoads guards the tables against typos: every IANA name we
// ship must be known to the timezone database.
func TestEveryZoneNameLoads(t *testing.T) {
	for code, sd := range subdivisions {
		if _, err := time.LoadLocation(sd.Zone); err != nil {
			t.Errorf("subdivision %s: bad zone %q: %v", code, sd.Zone, err)
		}
	}
	for country, zone := range countryZones {
		if _, err := time.LoadLocation(zone); err != nil {
			t.Errorf("country %s: bad zone %q: %v", country, zone, err)
		}
	}
	for _, p := range extraGeoPoints {
		if _, err := time.LoadLocation(p.Zone); err != nil {
			t.Errorf("extra geo point %s: bad zone %q: %v", p.Code, p.Zone, err)
		}
	}
	for country, points := range coarseGeoPoints {
		for _, p := range points {
			if _, err := time.LoadLocation(p.Zone); err != nil {
				t.Errorf("coarse point %s: bad zone %q: %v", country, p.Zone, err)
			}
		}
	}
}

// TestTableShapes keeps the lookup keys well formed.
func TestTableShapes(t *testing.T) {
	subdivisionCode := regexp.MustCompile(`^[A-Z]{2}-[A-Z0-9]{1,3}$`)
	countryCode := regexp.MustCompile(`^[A-Z]{2}$`)

	for code, sd := range subdivisions {
		if !subdivisionCode.MatchString(code) {
			t.Errorf("subdivision key %q is not an ISO 3166-2 code", code)
		}
		if sd.Name == "" {
			t.Errorf("subdivision %s has no state name", code)
		}
		if !ValidCoords(sd.Lat, sd.Lon) {
			t.Errorf("subdivision %s has unusable coordinates (%v, %v)", code, sd.Lat, sd.Lon)
		}
	}
	for country := range countryZones {
		if !countryCode.MatchString(country) {
			t.Errorf("country key %q is not an ISO 3166-1 alpha-2 code", country)
		}
	}
	for _, p := range extraGeoPoints {
		if !subdivisionCode.MatchString(p.Code) {
			t.Errorf("extra geo point code %q is not an ISO 3166-2 code", p.Code)
		}
		if !countryCode.MatchString(p.Country) {
			t.Errorf("extra geo point country %q is not an ISO 3166-1 alpha-2 code", p.Country)
		}
		if countryOfCode(p.Code) != p.Country {
			t.Errorf("extra geo point %s does not belong to %s", p.Code, p.Country)
		}
		if !ValidCoords(p.Lat, p.Lon) {
			t.Errorf("extra geo point %s has unusable coordinates", p.Code)
		}
	}
	for country, points := range coarseGeoPoints {
		if !countryCode.MatchString(country) {
			t.Errorf("coarse country key %q is not an ISO 3166-1 alpha-2 code", country)
		}
		if _, ok := countryZones[country]; ok {
			t.Errorf("country %s has both coarse points and a country fallback", country)
		}
		for _, p := range points {
			if !ValidCoords(p.Lat, p.Lon) {
				t.Errorf("coarse point in %s has unusable coordinates", country)
			}
		}
	}
}
