package catalog

// extraGeoPoints refines the zone of places that are either far from their
// subdivision's reference city or that sit in a different zone than the rest of
// their subdivision (border and split states).
var extraGeoPoints = []geoPoint{
	// United States: counties that follow the neighbouring zone.
	{Zone: "America/Denver", Country: "US", Code: "US-TX", Lat: 31.76, Lon: -106.49},    // El Paso
	{Zone: "America/Chicago", Country: "US", Code: "US-FL", Lat: 30.42, Lon: -87.22},    // Pensacola
	{Zone: "America/Chicago", Country: "US", Code: "US-IN", Lat: 37.97, Lon: -87.57},    // Evansville
	{Zone: "America/Chicago", Country: "US", Code: "US-KY", Lat: 37.08, Lon: -88.60},    // Paducah
	{Zone: "America/Denver", Country: "US", Code: "US-ND", Lat: 46.88, Lon: -102.79},    // Dickinson
	{Zone: "America/Denver", Country: "US", Code: "US-SD", Lat: 44.08, Lon: -103.23},    // Rapid City
	{Zone: "America/Denver", Country: "US", Code: "US-NE", Lat: 41.87, Lon: -103.66},    // Scottsbluff
	{Zone: "America/Denver", Country: "US", Code: "US-KS", Lat: 39.35, Lon: -101.71},    // Goodland
	{Zone: "America/Boise", Country: "US", Code: "US-ID", Lat: 43.49, Lon: -112.03},     // Idaho Falls
	{Zone: "America/Anchorage", Country: "US", Code: "US-AK", Lat: 64.84, Lon: -147.72}, // Fairbanks
	// Canada.
	{Zone: "America/Goose_Bay", Country: "CA", Code: "CA-NL", Lat: 52.95, Lon: -66.91}, // Labrador City
	{Zone: "America/Winnipeg", Country: "CA", Code: "CA-MB", Lat: 55.74, Lon: -97.86},  // Thompson
	{Zone: "America/Winnipeg", Country: "CA", Code: "CA-ON", Lat: 49.77, Lon: -94.49},  // Kenora
	{Zone: "America/Toronto", Country: "CA", Code: "CA-ON", Lat: 48.38, Lon: -89.25},   // Thunder Bay
	// Australia.
	{Zone: "Australia/Perth", Country: "AU", Code: "AU-WA", Lat: -17.96, Lon: 122.23},     // Broome
	{Zone: "Australia/Perth", Country: "AU", Code: "AU-WA", Lat: -30.75, Lon: 121.47},     // Kalgoorlie
	{Zone: "Australia/Brisbane", Country: "AU", Code: "AU-QLD", Lat: -16.92, Lon: 145.77}, // Cairns
	{Zone: "Australia/Darwin", Country: "AU", Code: "AU-NT", Lat: -23.70, Lon: 133.88},    // Alice Springs
	// Brazil.
	{Zone: "America/Santarem", Country: "BR", Code: "BR-PA", Lat: -2.44, Lon: -54.71}, // Santarém
	// Mexico: border cities keep US daylight saving rules.
	{Zone: "America/Ojinaga", Country: "MX", Code: "MX-CHH", Lat: 31.69, Lon: -106.42},    // Ciudad Juárez
	{Zone: "America/Matamoros", Country: "MX", Code: "MX-TAM", Lat: 25.87, Lon: -97.50},   // Matamoros
	{Zone: "America/Matamoros", Country: "MX", Code: "MX-TAM", Lat: 26.05, Lon: -98.28},   // Reynosa
	{Zone: "America/Tijuana", Country: "MX", Code: "MX-BCN", Lat: 32.62, Lon: -115.45},    // Mexicali
	{Zone: "America/Hermosillo", Country: "MX", Code: "MX-SON", Lat: 31.31, Lon: -110.94}, // Nogales
	{Zone: "America/Mazatlan", Country: "MX", Code: "MX-BCS", Lat: 22.89, Lon: -109.92},   // Los Cabos
	{Zone: "America/Cancun", Country: "MX", Code: "MX-ROO", Lat: 18.50, Lon: -88.30},      // Chetumal
}

// coarseGeoPoints covers multi-zone countries for which we do not model
// subdivisions yet. Each point stands for the zone around that city; matches
// are only accepted within maxCoarseKm.
var coarseGeoPoints = map[string][]geoPoint{
	"RU": {
		{Zone: "Europe/Kaliningrad", Lat: 54.71, Lon: 20.51},
		{Zone: "Europe/Moscow", Lat: 55.75, Lon: 37.62},
		{Zone: "Europe/Moscow", Lat: 59.94, Lon: 30.31},
		{Zone: "Europe/Moscow", Lat: 56.33, Lon: 44.00},
		{Zone: "Europe/Moscow", Lat: 51.73, Lon: 36.19},
		{Zone: "Europe/Moscow", Lat: 59.22, Lon: 39.89},
		{Zone: "Europe/Samara", Lat: 53.20, Lon: 50.15},
		{Zone: "Europe/Saratov", Lat: 51.53, Lon: 46.03},
		{Zone: "Europe/Volgograd", Lat: 48.71, Lon: 44.51},
		{Zone: "Europe/Astrakhan", Lat: 46.35, Lon: 48.04},
		{Zone: "Asia/Yekaterinburg", Lat: 56.84, Lon: 60.61},
		{Zone: "Asia/Yekaterinburg", Lat: 55.16, Lon: 61.40},
		{Zone: "Asia/Yekaterinburg", Lat: 58.01, Lon: 56.25},
		{Zone: "Asia/Yekaterinburg", Lat: 54.74, Lon: 55.97},
		{Zone: "Asia/Yekaterinburg", Lat: 57.15, Lon: 65.53},
		{Zone: "Asia/Yekaterinburg", Lat: 66.53, Lon: 66.61},
		{Zone: "Asia/Omsk", Lat: 54.99, Lon: 73.37},
		{Zone: "Asia/Novosibirsk", Lat: 55.01, Lon: 82.93},
		{Zone: "Asia/Barnaul", Lat: 53.35, Lon: 83.78},
		{Zone: "Asia/Tomsk", Lat: 56.48, Lon: 84.95},
		{Zone: "Asia/Novokuznetsk", Lat: 55.35, Lon: 86.09},
		{Zone: "Asia/Krasnoyarsk", Lat: 56.01, Lon: 92.87},
		{Zone: "Asia/Irkutsk", Lat: 52.29, Lon: 104.28},
		{Zone: "Asia/Chita", Lat: 52.03, Lon: 113.50},
		{Zone: "Asia/Yakutsk", Lat: 62.03, Lon: 129.73},
		{Zone: "Asia/Vladivostok", Lat: 48.48, Lon: 135.07},
		{Zone: "Asia/Vladivostok", Lat: 43.12, Lon: 131.89},
		{Zone: "Asia/Magadan", Lat: 59.56, Lon: 150.80},
		{Zone: "Asia/Sakhalin", Lat: 46.96, Lon: 142.74},
		{Zone: "Asia/Kamchatka", Lat: 53.02, Lon: 158.65},
	},
	"ID": {
		{Zone: "Asia/Jakarta", Lat: -6.21, Lon: 106.85},
		{Zone: "Asia/Jakarta", Lat: -7.25, Lon: 112.75},
		{Zone: "Asia/Jakarta", Lat: -5.14, Lon: 105.27},
		{Zone: "Asia/Pontianak", Lat: -0.03, Lon: 109.33},
		{Zone: "Asia/Makassar", Lat: -5.14, Lon: 119.43},
		{Zone: "Asia/Makassar", Lat: -8.65, Lon: 115.22},
		{Zone: "Asia/Jayapura", Lat: -2.53, Lon: 140.72},
		{Zone: "Asia/Jayapura", Lat: -3.70, Lon: 128.18},
	},
	"KZ": {
		{Zone: "Asia/Almaty", Lat: 43.24, Lon: 76.89},
		{Zone: "Asia/Almaty", Lat: 51.16, Lon: 71.43},
		{Zone: "Asia/Aqtobe", Lat: 50.28, Lon: 57.17},
		{Zone: "Asia/Oral", Lat: 51.23, Lon: 51.37},
		{Zone: "Asia/Atyrau", Lat: 47.09, Lon: 51.92},
		{Zone: "Asia/Qostanay", Lat: 53.21, Lon: 63.62},
	},
}
