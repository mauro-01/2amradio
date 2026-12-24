// Package radiobrowser talks to the Radio Browser API
// (https://api.radio-browser.info) using only the standard library.
package radiobrowser

// Station is the subset of a Radio Browser station record that the indexer
// actually uses. Keeping it small keeps the JSON decoding cheap.
type Station struct {
	UUID          string   `json:"stationuuid"`
	Name          string   `json:"name"`
	URL           string   `json:"url"`
	URLResolved   string   `json:"url_resolved"`
	Homepage      string   `json:"homepage"`
	Favicon       string   `json:"favicon"`
	Tags          string   `json:"tags"`
	Country       string   `json:"country"`
	CountryCode   string   `json:"countrycode"`
	ISO31662      string   `json:"iso_3166_2"`
	State         string   `json:"state"`
	LanguageCodes string   `json:"languagecodes"`
	Codec         string   `json:"codec"`
	Bitrate       int      `json:"bitrate"`
	HLS           int      `json:"hls"`
	LastCheckOK   int      `json:"lastcheckok"`
	GeoLat        *float64 `json:"geo_lat"`
	GeoLong       *float64 `json:"geo_long"`
	Clicks        int      `json:"clickcount"`
}

// Server is one entry of /json/servers.
type Server struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
}
