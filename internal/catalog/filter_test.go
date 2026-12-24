package catalog

import (
	"testing"

	"github.com/mauro-01/2amradio/internal/radiobrowser"
)

// healthyStation returns a station that passes every filter rule.
func healthyStation() radiobrowser.Station {
	return radiobrowser.Station{
		UUID:          "uuid-1",
		Name:          "Night Owl Radio",
		URL:           "https://example.test/stream",
		URLResolved:   "https://example.test/stream",
		Homepage:      "https://example.test/",
		Favicon:       "https://example.test/favicon.ico",
		Tags:          "Jazz, Lounge, jazz",
		Country:       "Germany",
		CountryCode:   "DE",
		ISO31662:      "DE-BY",
		State:         "Bayern",
		LanguageCodes: "de,en,DE",
		Codec:         "MP3",
		Bitrate:       128,
		LastCheckOK:   1,
		Clicks:        10,
	}
}

func TestNormalizeAcceptsBrowserPlayableStation(t *testing.T) {
	got, reason := Normalize(healthyStation())
	if reason != "" {
		t.Fatalf("reason = %q, want no drop", reason)
	}
	if got.Name != "Night Owl Radio" {
		t.Errorf("Name = %q", got.Name)
	}
	if got.Tags != "jazz,lounge" {
		t.Errorf("Tags = %q, want jazz,lounge", got.Tags)
	}
	if got.LanguageCodes != "de,en" {
		t.Errorf("LanguageCodes = %q, want de,en", got.LanguageCodes)
	}
	if got.Favicon != "https://example.test/favicon.ico" {
		t.Errorf("Favicon = %q", got.Favicon)
	}
}

func TestNormalizeDrops(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*radiobrowser.Station)
		want   string
	}{
		{
			name:   "failed health check",
			mutate: func(s *radiobrowser.Station) { s.LastCheckOK = 0 },
			want:   DropLastCheckOK,
		},
		{
			name: "plain http stream",
			mutate: func(s *radiobrowser.Station) {
				s.URL = "http://example.test/stream"
				s.URLResolved = "http://example.test/stream"
			},
			want: DropStreamURL,
		},
		{
			name: "empty stream url",
			mutate: func(s *radiobrowser.Station) {
				s.URL = ""
				s.URLResolved = ""
			},
			want: DropStreamURL,
		},
		{
			name:   "stream url without host",
			mutate: func(s *radiobrowser.Station) { s.URLResolved = "https:///stream" },
			want:   DropStreamURL,
		},
		{
			name:   "playlist file",
			mutate: func(s *radiobrowser.Station) { s.URLResolved = "https://example.test/listen.pls" },
			want:   DropPlaylist,
		},
		{
			name:   "hls stream",
			mutate: func(s *radiobrowser.Station) { s.HLS = 1 },
			want:   DropHLS,
		},
		{
			name:   "unknown codec",
			mutate: func(s *radiobrowser.Station) { s.Codec = "UNKNOWN" },
			want:   DropCodec,
		},
		{
			name:   "windows media codec",
			mutate: func(s *radiobrowser.Station) { s.Codec = "WMA" },
			want:   DropCodec,
		},
		{
			name:   "blank name",
			mutate: func(s *radiobrowser.Station) { s.Name = " \t\r\n " },
			want:   DropName,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := healthyStation()
			tt.mutate(&s)
			if _, reason := Normalize(s); reason != tt.want {
				t.Errorf("reason = %q, want %q", reason, tt.want)
			}
		})
	}
}

func TestNormalizeFallsBackToURLWhenResolvedIsEmpty(t *testing.T) {
	s := healthyStation()
	s.URLResolved = ""
	got, reason := Normalize(s)
	if reason != "" {
		t.Fatalf("reason = %q, want no drop", reason)
	}
	if got.URLResolved != "https://example.test/stream" {
		t.Errorf("URLResolved = %q", got.URLResolved)
	}
}

func TestNormalizeCleansMetadata(t *testing.T) {
	s := healthyStation()
	s.Name = "\tNight  Owl\r\nRadio "
	s.Favicon = "null"
	s.Homepage = "http://example.test/"
	s.Tags = "Jazz, ,Lounge,jazz,"
	s.LanguageCodes = ""
	s.CountryCode = " de "
	s.ISO31662 = " de-by "
	s.State = "  Bayern  "
	s.GeoLat, s.GeoLong = ptr(0.0), ptr(0.0)

	got, reason := Normalize(s)
	if reason != "" {
		t.Fatalf("reason = %q, want no drop", reason)
	}
	if got.Name != "Night Owl Radio" {
		t.Errorf("Name = %q, want Night Owl Radio", got.Name)
	}
	if got.Favicon != "" {
		t.Errorf("Favicon = %q, want empty for the literal null", got.Favicon)
	}
	if got.Homepage != "" {
		t.Errorf("Homepage = %q, want empty for non-https", got.Homepage)
	}
	if got.Tags != "jazz,lounge" {
		t.Errorf("Tags = %q, want jazz,lounge", got.Tags)
	}
	if got.LanguageCodes != "" {
		t.Errorf("LanguageCodes = %q, want empty", got.LanguageCodes)
	}
	if got.CountryCode != "DE" {
		t.Errorf("CountryCode = %q, want DE", got.CountryCode)
	}
	if got.ISO31662 != "DE-BY" {
		t.Errorf("ISO31662 = %q, want DE-BY", got.ISO31662)
	}
	if got.State != "Bayern" {
		t.Errorf("State = %q, want Bayern", got.State)
	}
	if got.GeoLat != nil || got.GeoLong != nil {
		t.Errorf("coordinates = (%v, %v), want both nil for 0,0", got.GeoLat, got.GeoLong)
	}
}

func TestFilterCountsDropsAndDeduplicatesByStreamURL(t *testing.T) {
	popular := healthyStation()
	popular.UUID = "uuid-popular"
	popular.Clicks = 500

	duplicate := healthyStation()
	duplicate.UUID = "uuid-duplicate"
	duplicate.Clicks = 5

	unhealthy := healthyStation()
	unhealthy.UUID = "uuid-unhealthy"
	unhealthy.LastCheckOK = 0
	unhealthy.URLResolved = "https://example.test/other"

	kept, dropped := Filter([]radiobrowser.Station{popular, duplicate, unhealthy})

	if len(kept) != 1 {
		t.Fatalf("kept = %d stations, want 1", len(kept))
	}
	if kept[0].UUID != "uuid-popular" {
		t.Errorf("kept UUID = %q, want uuid-popular (most clicked wins)", kept[0].UUID)
	}
	if dropped[DropDuplicate] != 1 {
		t.Errorf("dropped[%s] = %d, want 1", DropDuplicate, dropped[DropDuplicate])
	}
	if dropped[DropLastCheckOK] != 1 {
		t.Errorf("dropped[%s] = %d, want 1", DropLastCheckOK, dropped[DropLastCheckOK])
	}
}

func TestFilterKeepsDistinctStations(t *testing.T) {
	first := healthyStation()
	second := healthyStation()
	second.UUID = "uuid-2"
	second.URL = "https://example.test/second"
	second.URLResolved = "https://example.test/second"

	kept, dropped := Filter([]radiobrowser.Station{first, second})
	if len(kept) != 2 {
		t.Fatalf("kept = %d stations, want 2", len(kept))
	}
	if len(dropped) != 0 {
		t.Errorf("dropped = %v, want nothing", dropped)
	}
}

func TestValidCoords(t *testing.T) {
	tests := []struct {
		lat, lon float64
		want     bool
	}{
		{40.71, -74.01, true},
		{0, 0, false},
		{91, 0, false},
		{0, 181, false},
		{-90, 180, true},
	}
	for _, tt := range tests {
		if got := ValidCoords(tt.lat, tt.lon); got != tt.want {
			t.Errorf("ValidCoords(%v, %v) = %v, want %v", tt.lat, tt.lon, got, tt.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }
