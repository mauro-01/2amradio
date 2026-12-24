package catalog

import "testing"

func TestHaversineKm(t *testing.T) {
	// New York to Los Angeles is roughly 3,940 km.
	if got := haversineKm(40.71, -74.01, 34.05, -118.24); got < 3900 || got > 4000 {
		t.Errorf("New York to Los Angeles = %.0f km, want ~3940", got)
	}
	if got := haversineKm(40.71, -74.01, 40.71, -74.01); got != 0 {
		t.Errorf("distance to itself = %v, want 0", got)
	}
	// Antipodes are half a circumference apart, roughly 20,015 km.
	if got := haversineKm(0, 0, 0, 180); got < 19900 || got > 20100 {
		t.Errorf("antipodes = %.0f km, want ~20015", got)
	}
}

func TestZoneForCoordsWithCountry(t *testing.T) {
	tests := []struct {
		name    string
		country string
		lat     float64
		lon     float64
		want    string
	}{
		{"New York City", "US", 40.71, -74.01, "America/New_York"},
		{"Los Angeles", "US", 34.05, -118.24, "America/Los_Angeles"},
		{"Denver", "US", 39.74, -104.99, "America/Denver"},
		{"Phoenix", "US", 33.45, -112.07, "America/Phoenix"},
		{"Anchorage", "US", 61.22, -149.90, "America/Anchorage"},
		{"El Paso uses Mountain time", "US", 31.76, -106.49, "America/Denver"},
		{"Rapid City uses Mountain time", "US", 44.08, -103.23, "America/Denver"},
		{"Toronto", "CA", 43.65, -79.38, "America/Toronto"},
		{"Regina", "CA", 50.45, -104.62, "America/Regina"},
		{"St. John's", "CA", 47.56, -52.71, "America/St_Johns"},
		{"Broome", "AU", -17.96, 122.23, "Australia/Perth"},
		{"Kalgoorlie", "AU", -30.75, 121.47, "Australia/Perth"},
		{"Alice Springs", "AU", -23.70, 133.88, "Australia/Darwin"},
		{"Cairns", "AU", -16.92, 145.77, "Australia/Brisbane"},
		{"Curitiba", "BR", -25.43, -49.27, "America/Sao_Paulo"},
		{"Manaus", "BR", -3.12, -60.02, "America/Manaus"},
		{"Ciudad de Mexico", "MX", 19.43, -99.13, "America/Mexico_City"},
		{"Tijuana", "MX", 32.51, -117.04, "America/Tijuana"},
		{"Cancun", "MX", 21.16, -86.85, "America/Cancun"},
		{"Vladivostok", "RU", 43.12, 131.89, "Asia/Vladivostok"},
		{"Moscow", "RU", 55.75, 37.62, "Europe/Moscow"},
		{"Jakarta", "ID", -6.21, 106.85, "Asia/Jakarta"},
		{"Denpasar", "ID", -8.65, 115.22, "Asia/Makassar"},
		{"Jayapura", "ID", -2.53, 140.72, "Asia/Jayapura"},
		{"Almaty", "KZ", 43.24, 76.89, "Asia/Almaty"},
		{"Aktobe", "KZ", 50.28, 57.17, "Asia/Aqtobe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ZoneForCoords(tt.country, tt.lat, tt.lon)
			if !ok {
				t.Fatalf("ZoneForCoords(%s, %v, %v) found no zone", tt.country, tt.lat, tt.lon)
			}
			if got.Zone != tt.want {
				t.Errorf("zone = %q, want %q (%.0f km away)", got.Zone, tt.want, got.Km)
			}
		})
	}
}

func TestZoneForCoordsRejectsDistantAndUnknownPlaces(t *testing.T) {
	tests := []struct {
		name    string
		country string
		lat     float64
		lon     float64
	}{
		{"middle of the Pacific", "", 0, -140},
		{"middle of the Atlantic", "", 30, -40},
		{"country without reference points", "JP", 35.68, 139.69},
		{"wrong country for the coordinates", "US", 55.75, 37.62},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := ZoneForCoords(tt.country, tt.lat, tt.lon); ok {
				t.Errorf("ZoneForCoords(%s, %v, %v) = %q, want no match", tt.country, tt.lat, tt.lon, got.Zone)
			}
		})
	}
}

func TestZoneForCoordsWithoutCountry(t *testing.T) {
	got, ok := ZoneForCoords("", 40.71, -74.01)
	if !ok {
		t.Fatal("ZoneForCoords without a country found no zone for New York City")
	}
	if got.Zone != "America/New_York" {
		t.Errorf("zone = %q, want America/New_York", got.Zone)
	}
	if got, ok := ZoneForCoords("", 35.68, 139.69); ok {
		t.Errorf("Tokyo matched %q within %0.f km, want no match without JP reference points", got.Zone, got.Km)
	}
}

// TestZurichIsNotInTheTables documents a deliberate limitation: countries
// without reference points rely on the country fallback only.
func TestCountryWithoutReferencePointsUsesFallback(t *testing.T) {
	s := healthyStation()
	s.CountryCode = "CH"
	s.ISO31662 = ""
	s.State = ""
	s.GeoLat, s.GeoLong = ptr(47.37), ptr(8.54)

	res := Resolve(s, nil)
	if res.Timezone != "Europe/Zurich" {
		t.Errorf("Timezone = %q, want Europe/Zurich from the country fallback", res.Timezone)
	}
	if res.Source != SourceCountry {
		t.Errorf("Source = %q, want %q", res.Source, SourceCountry)
	}
}
