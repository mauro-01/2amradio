# 2amradio — Architecture

2amradio plays live radio streams from places where the local time is between
2:00 and 3:00 AM. A small Go indexer turns the Radio Browser API into one static
JSON catalog; a plain HTML/JS page reads that catalog and plays whatever station
is inside that local hour right now. A GitHub Actions workflow refreshes the
catalog and deploys the site to GitHub Pages.

## Components

```
cmd/indexer                    CLI: fetch → filter → resolve timezones → write catalog
cmd/preview                    local static server for development (no other tooling)
internal/radiobrowser         Radio Browser API client (mirror fallback, paging)
internal/catalog              filtering, normalization, timezone/geo resolution, output
internal/geocode              optional Nominatim lookup for unknown stations
internal/site                 guard tests for the self-hosting promise
index.html                     the page (no build step)
assets/app.js, styles.css      catalog loading, 2–3 AM selection, paging, <audio>
assets/i18n.js                 nine-language table (strict JSON) + t()/translateDocument()
assets/flags/*.svg             nine hand-written 20×14 flag icons for the language picker
assets/logo.png, favicon.png   the badge (192 px, transparent) and the 64 px favicon
data/catalog.json              generated default catalog (committed, not hand-edited)
data/catalog-full.json         generated full catalog (published, never committed)
data/location_overrides.json   persisted timezone facts (hand-edited + learned)
.github/workflows/catalog.yml  test → rebuild → commit when changed → deploy Pages
.github/dependabot.yml         weekly github-actions version bumps
```

Everything uses the Go standard library on the server side and vanilla
ES modules in the browser. `time/tzdata` is imported by the CLI so the binary
carries its own timezone database.

## Data flow

1. One command, suitable for cron:
   `go run ./cmd/indexer -limit 2000 -full-out data/catalog-full.json -timeout 20m -v`.
2. Mirrors are discovered from `https://all.api.radio-browser.info/json/servers`,
   with `de1`/`fi1` as static fallbacks. Every request sends
   `User-Agent: 2amradio/0.1`; a failing mirror is skipped for the next one, and
   the last working mirror is reused for subsequent pages.
3. Stations are requested with
   `hidebroken=true&lastcheckok=1&is_https=true&order=clickcount&reverse=true`,
   paged with `limit`/`offset`. Without `-full-out` the fetch stops at `-limit`
   (default 2000); with it the whole eligible pool is read (~110 pages).
4. `catalog.Filter` drops unusable stations and normalizes the rest, and
   `catalog.Resolve` assigns an IANA timezone, best evidence first.
5. `catalog.Build` computes offsets at `generated_at`, sorts deterministically
   and stamps `generated_at` / `expires_at` in UTC (RFC 3339, `Z`) plus the
   daily `version`.
6. The result is the full catalog. `catalog.Select` keeps `-limit` stations as
   the default catalog: the most-clicked stations of every UTC hour first (a
   whole hourly bucket when it is thin), then the rest by clicks, leaving out
   stations without a usable timezone — so the default list is never empty at
   any hour of the day. `catalog.PublishFull` records the full file's version,
   station count, unresolved count, sizes and `catalog.OffsetCounts` on it.
7. Both files are written atomically (temp file + rename): the default catalog
   indented and committed, the full one compact, published, never committed.

## Filter rules

| Rule | Result |
|---|---|
| `lastcheckok != 1` | drop |
| stream URL (`url_resolved`, else `url`) must parse, be `https` and have a host | drop |
| URL path ending in `.pls`, `.m3u`, `.m3u8`, `.asx`, `.xspf` | drop |
| `hls == 1` | drop (only Safari plays `.m3u8`) |
| codec not in `MP3, AAC, AAC+, OGG, OPUS` | drop |
| name empty after trimming tabs/newlines/extra spaces | drop |
| same stream URL twice | keep the most clicked (tie: smallest UUID) |

Normalization: names collapse whitespace; tags and language codes are trimmed,
lowercased and deduped (tags capped at 10, languages at 8); favicon and homepage
are kept only when they are absolute `https` URLs (the API uses the literal
string `"null"` for missing values); `0,0` coordinates are treated as missing.

## Timezone resolution

Order of confidence, published as `timezone_source`:

1. `override` — `data/location_overrides.json` (manual facts and results of
   earlier enrichment runs). Keyed by `stationuuid`, so knowledge is never lost.
2. `subdivision` — the API's `iso_3166_2` code (e.g. `US-NY`).
3. `state` — English state/province name, matched after case/accent/punctuation
   folding (handles rows that only carry `state`).
4. A documented split-state **pocket** (`extraGeoPoints`, max 100 km from the
   station): a subdivision code or state name normally wins, but when the
   station's coordinates fall inside a known exception — the Florida panhandle
   (`US-FL`, Central time), El Paso (`US-TX`, Mountain), Ciudad Juárez
   (`MX-CHH`, `America/Ojinaga`), Matamoros/Reynosa, Rapid City, Santarém, … —
   the pocket's zone is used and the source becomes `geo_estimate`, because the
   coordinates decided. The radius is a judgement call: it covers the towns of
   the pocket without reaching the state's majority zone (Tallahassee and
   Indianapolis stay on their states' zones).
5. `geo_estimate` — station coordinates matched to the nearest reference city
   of the same country (max 700 km; sparse multi-zone countries such as RU, ID
   and KZ use coarser points with a 900 km radius).
6. `country` — the country's dominant zone for a single-zone country: an exact
   answer, because every zone of that country keeps the same clock.
7. `country_default` — the dominant zone of a country that really has more than
   one clock (`splitCountries` in `timezone.go`: CD, CL, CN, EC, ES, GL, MN, NZ,
   PF, PG, PT, UA). It is a default, not a fact; the page marks it as an
   estimate.
8. `unknown` — nothing matched. The station is **kept** with an empty `timezone`
   and null offsets so a later run can enrich it; `catalog.Select` leaves it out
   of the default catalog and the page never lists it, so an unresolvable
   "Russia" or "Australia" station is absent rather than shown at the wrong
   hour.

Coverage: full ISO 3166-2 subdivisions for US, CA, AU, BR and MX; the ~40
Russian federal subjects Radio Browser reports by name (their reference cities
double as geo points, and `stateAliases` maps the transliterated spellings such
as "Moskva" or "Sverdlovskaja oblast'"); the split-region exceptions `ES-CN`,
`PT-20`, `PT-30`, `NZ-CIT`, `EC-W`, `UA-43`, `UA-40`, `PG-NSB` and the western
Mongolian aimags; coarse points for RU, ID and KZ; and a country-level zone for
~200 single-zone countries and territories, including small ones such as GU,
VC, BQ, VI, AS and XK.

How confident is a clock? `country` (exact) and `subdivision` cover most
stations; `geo_estimate` and `country_default` are estimates, and the page
shows them with a `≈` prefix and a tooltip that says where the zone came from
(`tz_geo_estimate` / `tz_country_default`). A bare country name in a multi-zone
country never becomes a guess: RU, AU, US, CA, BR, MX and ID are not in
`countryZones`.

### Learned locations

`data/location_overrides.json`:

```json
{
  "version": 1,
  "stations": {
    "<stationuuid>": {
      "timezone": "Europe/Moscow",
      "source": "nominatim",
      "latitude": 55.755826,
      "longitude": 37.6173,
      "place": "Moscow, Central Federal District, Russia",
      "updated_at": "2026-12-24T20:00:00Z"
    }
  }
}
```

Entries come from two places:

- **manual** — add an entry by hand (same `stationuuid`, `source: "manual"`);
  it always wins.
- **nominatim** — `-enrich N` allows up to N geocoder lookups per run for
  unresolved stations (most clicked first) through
  `https://nominatim.openstreetmap.org`, at most one request per 1.1 s and with
  a contact-bearing User-Agent, as their usage policy requires. Per station the
  queries are tried in order of location specificity — `state, country`, then
  `name, state, country`, then `name, country` — because station names are
  brands that rarely geocode. The run stops at the first real error, the first
  hit that maps to a known zone wins, and a lookup is never repeated for the
  same station.

Offsets are computed at `generated_at`; `utc_offset_minutes` / `utc_offset` are
conveniences and `timezone` stays authoritative, so a client that can use
`Intl.DateTimeFormat` should prefer it. With a 24 h TTL, a DST transition can
only be off inside one catalog lifetime.

## catalog.json

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-24T20:00:00Z",
  "expires_at": "2026-12-25T08:00:00Z",
  "source": { "api": "https://de1.api.radio-browser.info", "user_agent": "2amradio/0.1" },
  "variant": "limited",
  "version": "2026-12-24",
  "total_count": 46210,
  "full": { "version": "2026-12-24", "count": 46210, "unresolved": 3941, "bytes": 25039636, "gzip_bytes": 5278230,
            "offsets": [ { "offset": 60, "count": 13431 }, { "offset": 330, "count": 566 } ] },
  "gzip_bytes": 297196,
  "count": 2000,
  "stations": [
    {
      "id": "d1a54d2e-623e-4970-ab11-35f7b56c5ec3",
      "name": "Classic Vinyl HD",
      "stream_url": "https://icecast.walmradio.com:8443/classic",
      "homepage": "https://walmradio.com/classic",
      "favicon": "https://icecast.walmradio.com:8443/classic.jpg",
      "country": "The United States Of America",
      "country_code": "US",
      "subdivision_code": "US-NY",
      "state": "New York",
      "latitude": 40.75166,
      "longitude": -73.97538,
      "timezone": "America/New_York",
      "timezone_source": "subdivision",
      "utc_offset_minutes": -300,
      "utc_offset": "-05:00",
      "tags": ["1930", "jazz", "lounge"],
      "language_codes": ["en"],
      "codec": "MP3",
      "bitrate_kbps": 320,
      "clicks": 4025
    }
  ]
}
```

Notes:

- Ordering is stable: `clicks` desc, then name, then id — a rerun with the same
  input produces byte-identical output, which keeps "commit only when content
  changes" meaningful.
- `generated_at` / `expires_at` are always UTC `Z`; clients should drive refresh
  from `expires_at` rather than from a fixed cron expectation.
- Counters (drops, timezone sources, unresolved stations) go to stderr and are
  never part of the artifact.
- `variant` is `"limited"` for `data/catalog.json` and `"full"` for
  `data/catalog-full.json`; `total_count` is the size of the full catalog.
  `full` is present only when the run used `-full-out` and tells the page what
  the other catalog would cost: the same daily `version`, the station count,
  how many of those stations still have no usable timezone (`unresolved`), the
  uncompressed `bytes` the progress bar counts against (the host compresses the
  body, so `Content-Length` describes a different quantity), the `gzip_bytes`
  the listener is warned about, because that is what a CDN transfers, and
  `offsets` — one `{offset, count}` entry per UTC offset, which the page sums for
  the offsets inside 02:00–03:00 right now to say how many stations the full
  catalog would add at a thin hour. A catalog built without `-full-out` has no
  `full` block, and the page offers no chooser.
- `data/catalog-full.json` is the same envelope with `variant: "full"` and every
  station, written compactly. The full pool is ~25 MB against ~1.4 MB for the
  default catalog, so it is published by CI but never committed (`.gitignore`,
  guarded by a test).
- `gzip_bytes` is the compressed size of the file itself, measured by the
  indexer — the footer quotes it, so a listener on a metered connection can see
  what a page load costs (`≈310 KB` for the default catalog). The field's own
  digits move the size by a handful of bytes, so the page rounds to 10 KB.

## CLI reference

| Flag | Default | Meaning |
|---|---|---|
| `-out` | `data/catalog.json` | catalog path |
| `-full-out` | – | also write the full catalog here (reads the whole pool) |
| `-overrides` | `data/location_overrides.json` | persisted location facts |
| `-limit` | `2000` | stations the default catalog keeps, spread over the 24 UTC hours first (with `-full-out`; otherwise the fetch cap) |
| `-pagesize` | `500` | stations per API page |
| `-ttl` | `24h` | freshness window for `expires_at` (one day, like `version`) |
| `-timeout` | `90s` | overall budget (`20m` with `-full-out`) |
| `-api` | – | explicit mirrors, skips discovery |
| `-discover` | `true` | ask the API for the current mirror list |
| `-enrich` | `0` | Nominatim lookups per run (0 = off) |
| `-min-ratio` | `0` | refuse to overwrite a catalog smaller than this fraction of the existing one (0 = off; CI passes 0.8) |
| `-v` | `false` | verbose progress on stderr |

## Tests

`go test ./...` covers, without touching the network:

- mirror fallback, User-Agent, paging and limit handling (httptest mirrors),
- the full/limited split (`Select` hourly quota, `OffsetCounts`, `PublishFull`,
  compact marshal), the shrink guard watching `total_count`, and a whole run
  against a fake mirror that must produce both files with a consistent `full`
  block,
- filtering/normalization rules and duplicate handling,
- subdivision, state-name, country and coordinate based resolution (including
  split-state pockets, split-country defaults and Russian state names),
- DST-aware offset computation and offset formatting,
- that every IANA name in the tables loads from the timezone database,
- catalog envelope, ordering, determinism and HTML-safe JSON,
- overrides load/save round-trips and atomic writes,
- `internal/site`: no CDN/absolute URLs in the page, single relative `fetch`,
  committed catalog and data files usable as they are, the default catalog has
  something on air in every UTC hour and holds no station without a timezone,
  `full.offsets` sums to the full count minus its unresolved stations, the logo
  and favicon are local PNGs under 200 KB, every language defines exactly the
  keys of `en`, and every key the page uses exists (and no unused key is left
  behind).

## Rollover at 03:00

The list is a live view of each station's own clock, recomputed every 30 s, and
the app also schedules a timer for the exact next change:

- `nextListChange(now)` walks the catalog and returns the next moment any
  station enters 02:00 or leaves 03:00 (offsets are multiples of 15 min, so
  changes land on :00/:15/:30/:45 of the viewer's clock).
- `nextEventAt(now)` is that, or the moment the *playing* station reaches 03:00 —
  whichever is sooner.
- The list header shows `updates in N min`; in the last 5 minutes a banner reads
  `Radio list is updating in 5 minutes`.
- When the playing station's own clock leaves the window, `rollover()` stops the
  audio, clears the player, resets the view state and the list starts fresh with
  a 10 s notice (`… it is 3:00 AM there — starting a fresh list`). Saved data is
  untouched and the page stays silent until the listener picks a station again.
- `scheduleBoundary()` fires `tick()` on the boundary; the 30 s tick and the
  `visibilitychange` handler are safety nets for throttled background tabs.

## Local state (browser only)

There is no shared report store and no issue tracker. Three keys hold station
marks, all shaped `{"<stationuuid>": {"at": <epoch ms>}}`, and two hold
preferences:

| Key | What it does |
|---|---|
| `2amradio.favorites` | `☆`/`★` marker ("I liked this"); favorites sort first and can be filtered with `★ only` |
| `2amradio.failing` | red `Failing — …` box, then amber after 48 h (`FAILING_FRESH_MS`) with a **Dismiss** link |
| `2amradio.hidden` | removes a station from the list, with a `Show N hidden` toggle |
| `2amradio.lang` | the language picked in the header, shaped `{"code", "at": <epoch ms>}`; absent means "follow `navigator.languages`" |
| `2amradio.catalog` | the full-catalog opt-in, shaped `{"variant": "full", "at": <epoch ms>}`; absent means the default (limited) catalog |

Rules:

- **Failing** stores `at = Date.now()`; freshness is presentation only, nothing
  is deleted on a timer, so a mark can never silently disagree with the truth.
  **Retry** plays the station: `playing` clears the mark, `error` refreshes `at`.
- **Favorites** are a marker, not a separate list: the star reappears whenever
  the station is back in its 2 AM hour. Favorites sort first in the normal view,
  and the `★ only` view lists every favorite — live ones playable, off-air ones
  dimmed with `Next 2 AM there in …` and no Play button, sorted live first and
  then by how soon they come back.
- Stations are never removed or reordered by the site because of a mark; the
  catalog knows nothing about them.
- **Language** is a preference, not a mark, and has its own control in the
  header. The **catalog choice** is the other preference: turning the full
  catalog off removes its key, so the default is the absence of a value.
  `Clear saved data` removes **all five** keys after a confirmation that says so;
  the page then falls back to `navigator.languages` and to the limited catalog.
- The footer explains all of this *in the page* ("Where is my data stored?",
  live counts, `Clear saved data`), because the data is per browser and per
  origin: clearing site data, another browser/device, a private window or a
  different address (`localhost` vs `127.0.0.1`) all start empty.

Besides those keys, the downloaded catalogs live in a Cache Storage bucket
(`2amradio-catalogs-v1`): reloading the page reuses them until they expire, so
it costs no data, and `Clear saved data` drops the bucket along with the keys.
Going back to the limited catalog deletes the cached ~25 MB full copy. Cache
Storage is missing in insecure origins and tiny in private windows; every call
is wrapped, and the page then fetches as it did before caching existed.

Why local only: a shared flag needs a writable store, and the only free ones in
a static setup are a git file plus issues (which drift, duplicate and go stale)
or a third-party service. Neither is worth it for "this stream is not working
for me": `localStorage` is immediate, private and survives reloads, and the
static host never sees it. The catalogs themselves sit in Cache Storage for the
same reason: it is the browser's own store, never a server, and it is dropped
with the rest of the saved data.

## Portability guarantees

Enforced by `internal/site/site_test.go`:

- the frontend references only relative paths; the only absolute links are the
  Radio Browser credit and the project's own source on GitHub (an explicit two
  entry allowlist in the test);
- `assets/app.js` and `assets/i18n.js` contain no `http://` / `https://` /
  `github.com` literal at all, so the page cannot depend on the upstream
  deployment and the repository link stays a static anchor in the HTML;
- `assets/app.js` performs exactly one `fetch()`, for the two relative catalog
  paths `data/catalog.json` and `data/catalog-full.json`;
- `data/catalog-full.json` is listed in `.gitignore`, so the ~25 MB full catalog
  can never be committed by accident;
- caching is an optimisation: where Cache Storage is missing (insecure origin,
  private window) the page fetches both catalogs exactly as it did before, the
  chooser still works, and `Clear saved data` simply finds nothing cached to drop;
- `assets/styles.css` has no `@import` or remote `url(...)`;
- `assets/logo.png` and `assets/favicon.png` are local PNGs under 200 KB and the
  header references them relatively;
- every language in `LANGUAGES` has a local `assets/flags/<code>.svg` under 4 KB
  that references no remote resource, and no emoji flag is left in the picker
  data;
- `assets/i18n.js` keeps its table as strict JSON, so the tests can require every
  language to define exactly the keys of `en`, with no blank value, no key used
  by the page missing and no unused key left behind;
- `data/catalog.json` and `data/location_overrides.json` are committed and must
  parse, with a non-empty catalog and UTC `Z` timestamps, so a fresh clone works
  with no setup;
- `index.html`, `assets/`, `data/catalog.json` and `.nojekyll` must exist: those
  are the files a self-hoster copies to any static host.

## Frontend

`index.html`, `assets/styles.css`, `assets/app.js` and `assets/i18n.js` — plain
HTML/CSS/JS, no build step, no dependencies:

- the header is the badge (`assets/logo.png`, 192 px, transparent, `alt`
  carrying the name) with the tagline beside it, and the language picker in a
  tools cluster that wraps under the tagline on narrow screens. The picker is a
  small ARIA listbox (`role="listbox"`,
  `aria-expanded`, arrow/Home/End/Enter/Escape handling, click-outside close)
  because a native `<select>` cannot show an icon per option; each option is a
  20×14 SVG from `assets/flags/`;
- every string comes from `assets/i18n.js`: `data-i18n` attributes on static
  markup, `t(key, params)` for everything the script writes, `Intl.PluralRules`
  for the few plural forms (Russian needs `one`/`few`/`many`/`other`), and the
  Radio Browser credit reassembled around the anchor that stays in `index.html`
  so no URL literal lives in the script; the language defaults to
  `navigator.languages`, an explicit choice is stored and wins, and
  `<html lang>` is updated so screen readers follow it;
- keeps the downloaded catalogs in this browser's Cache Storage so a reload
  costs no data: `data/catalog.json` (the manifest) is reused while its
  `expires_at` is in the future and fetched again once it has expired — once a
  day — and the full catalog is reused while the manifest's `full.version`
  matches the cached copy; when the network fails a stale cached copy is still
  served, marked `(catalog is N h old)`; without Cache Storage (insecure origin,
  private window) every call falls back to the network;
- the footer is a chooser of two rows: the limited one (`catalog_limited`, size
  from its own `gzip_bytes` rounded to 10 KB) and the full one (`catalog_full`,
  size from `full.gzip_bytes` rounded up to whole MB), each with its build
  date; the row in use is tinted green (`is-active`, `aria-current="true"`) and
  its button reads `Using limited catalog` / `Using full catalog` (disabled),
  while the other offers `Load limited catalog` / `Load full catalog` — station
  counts use the page's own number locale; the intro line (`catalog_intro`)
  states the rule both catalogs follow: daily renewal with stations that passed
  the health check, and the list shows the ones whose location is known (the
  full file still carries the unresolved ones; `full.unresolved` says how many);
  the footer is two blocks (`.footer-section`): the catalog chooser, then — below
  a thin rule (`.footer-about`) — the Radio Browser credit, the storage details
  and the source link;
- `Load full catalog` needs no confirmation when that version is already in
  memory or in the cache, otherwise it asks (`full_load_confirm`) and streams
  `data/catalog-full.json` with a `<progress>` bar — counting decompressed bytes
  against `full.bytes`, because the host sends the body compressed — plus a
  `Cancel` button that aborts the request; the buttons give way to the bar while
  it streams; a host without the full file answers 404, shows "not published on
  this host" and stays limited;
- going back to the limited catalog is instant and offline (the full copy stays
  in memory for the tab), drops the cached full copy to give the space back, and
  forgets the `2amradio.catalog` opt-in;
- computes each station's local time from its IANA `timezone` with
  `Intl.DateTimeFormat` (one cached formatter per zone), falling back to
  `utc_offset_minutes` when the browser does not know the zone; the local time is
  computed once per timezone per tick and reused for every station in that zone,
  so the full catalog costs a few hundred `Intl` calls per 30 s tick rather than
  one per station;
- keeps only the stations whose local time is inside the 02:00–03:00 hour
  (`02:00` included, `03:00` excluded — 01:46 is too early, 03:00 is over),
  favorites first, then `clicks`, then local time; **nothing is capped**: the
  header says `N radios found` and the rows are paged (`PAGE_SIZE = 40`) with
  `Previous` / `Page N of M` / `Next`, the current page clamped rather than
  reset on each tick and reset to 1 only when the view changes. With `★ only`
  the list is every resolvable favorite instead, off-air ones included as
  described in *Local state*; **Another station** only ever picks live entries;
  nothing is shown when there is nothing to list;
- when fewer than `LOW_DENSITY` (40) stations are in the 02:00–03:00 hour, a
  line under the list header (`#list-note`) explains the quiet slice without
  naming places: `Quiet hour in this slice: only N stations match 2:00 AM right
  now. Fewer stations are listed in this time zone or pass your current catalog
  filters.` N is `visible.length`, the same number the header shows, so hidden
  stations do not skew it. In limited mode the line adds `The full catalog has N
  more at this hour.` when `fullInWindow()` — summing the manifest's per-offset
  counts for the offsets that are inside 02:00–03:00 right now — is at least
  `LOW_DENSITY_GAP` (10) higher. The place list this line used to print came
  from the on-air stations of the loaded catalog (a click-ranked sample in
  limited mode), so it described the slice, not the world, and whole-country
  names were wrong for multi-zone countries; it was removed;
- the local time on a row (and in the player) is computed from the station's
  IANA zone on every tick; an estimated zone (`geo_estimate` from coordinates,
  or `country_default` from a multi-zone country's dominant zone) is prefixed
  with `≈` and the tooltip appends `estimated from coordinates` / `country
  default — the exact region is unknown`;
- plays the selected `stream_url` in a single `<audio>` element, with
  "Connecting… / On air. / That stream could not be played" states, a
  "Another station" button and a re-render every 30 s so the list follows the
  clock; rows are colour-coded by state — a favorite not playing is gold, a
  station marked failing is soft red, and the station playing right now is
  green;
- shows a countdown (`updates in N min`) and, in the last five minutes, the
  banner `Radio list is updating in 5 minutes`; at 03:00 local of the playing
  station the session rolls over (audio stops, player closes, fresh list) — see
  *Rollover at 03:00*;
- lets a listener star a station as a **favorite**, mark it **Failing**, retry
  it, **Hide** it, filter to `★ only`, and clear *everything* (the five keys and
  the cached catalogs) from the footer's "Where is my data stored?" block — all
  `localStorage` and Cache Storage, see *Local state*; the footer ends with a link
  to the source on GitHub;
- refreshes the manifest when `expires_at` passes (once a day, capped at 24 h),
  backs off (`1 min → 5 min → 15 min → 60 min`) when the published catalog is
  already expired instead of re-fetching every minute, and reloads on tab focus
  only when it is stale; it never assumes a cron minute;
- skips stations that carry neither `timezone` nor `utc_offset_minutes` and
  says how many were skipped in the footer.

Station names and metadata are written with `textContent`, never `innerHTML`:
the strings come from a third-party API.

There is no JavaScript test runner, by design (no build toolchain). Local
development and manual checks use `go run ./cmd/preview`, a ~40-line Go static
file server (`-addr`, `-dir`) that sends `Cache-Control: no-store` for JSON, so
the frontend stays at three files and the whole project needs nothing but Go.

## CI/CD

Published at `https://mauro-01.github.io/2amradio/` — a GitHub Pages project
page, so every asset stays relative and no custom domain is involved.

`.github/workflows/catalog.yml`, `runs-on: ubuntu-latest`:

| Trigger | What happens |
|---|---|
| `schedule` — `17 0,12 * * *` | `index` job: tests, rebuild both catalogs, maybe commit, deploy |
| `workflow_dispatch` | same as above |
| `push` to `main` on code/frontend/override paths | `index` job: tests, rebuild catalog, deploy (never pushes) |
| `pull_request` to `main` on the same paths | `test` job only: `go vet` + `go test`; never commits, never deploys |

`index` steps: `actions/setup-go` with `go-version-file: go.mod` → `go vet` /
`go test` → `go run ./cmd/indexer -limit 2000 -full-out data/catalog-full.json
-min-ratio 0.8 -timeout 20m` → compare with `HEAD` using
`jq -S 'del(.generated_at, .expires_at, .source, .version, .full.bytes, .full.mb, .full.version)'`
and commit `chore: refresh catalog [skip ci]` only when the station data changed
(and only from scheduled/manual runs, so a push-triggered run cannot loop) →
stage `public/` (index.html, assets, `data/catalog.json`,
`data/catalog-full.json`, `.nojekyll`) → `actions/upload-pages-artifact` +
`actions/deploy-pages`.

`-min-ratio 0.8` is the "do not shrink the site" guard. `FetchStations` returns
the pages fetched so far when a later page fails, so a partial fetch is a smaller
catalog with no error attached; the indexer then refuses to write a catalog below
80 % of the one already on disk, the run goes red, and the last good catalog
stays published. With `-full-out` the guard compares `total_count`, because a
partial fetch still produces a perfect top-2000: checking the default count alone
would let a truncated full catalog through. It is off by default so local
`-limit 100` experiments still work.

### Where the numbers come from

`/json/stats` reports the size of Radio Browser's database (70,765 when this was
measured — the "70,000 stations" on their site). The indexer's query keeps the
stations that passed the last health check, are not flagged broken and stream
over HTTPS: 51,379 at the same moment. Almost all of the gap from 70,765 to
51,379 is plain-HTTP stations: `is_https=true` alone returns about 51,500–52,500,
while `lastcheckok=1` alone still returns rows past offset 65,000.
`catalog.Filter` then drops 4,595 of those (HLS 4,372, duplicate 149, codec 40,
playlist 34), leaving the 46,784 stations of the full catalog — 3,571 of them
(7.6 %) without a resolvable timezone, which the page skips until `-enrich` or an
override places them. The committed default catalog holds 2,000 of those (see
`catalog.Select`), never a station without a timezone, and covers every UTC
hour of the day. The numbers drift a little every run as the pool changes.

### The full catalog, sizes and limits

Measured on a full run (51,379 eligible, 46,784 kept): the full catalog is 24.9 MB
compact and 5.4 MB gzipped, about 530 B per station. The committed default
catalog — 2,000 stations — is 1.4 MB indented and about 310 KB gzipped (its own
`gzip_bytes`). GitHub Pages caps a published site at 1 GB and has a 100 GB/month
soft bandwidth limit — about 18,500 full downloads a month, against ~320,000 for
the default catalog. Both catalogs are kept in the browser's Cache Storage: the
manifest is fetched once a day and the full file, after a confirmation, only when
the published daily `version` is not the one held, so a reload costs no data and
a tab left open re-downloads at most once a day; on a metered connection the
default catalog stays ~310 KB as before.

The cron runs twice a day and both catalogs carry the UTC date as `version`: the
midnight run publishes the new day, the noon run is the retry window and keeps
the same version, so nobody re-downloads the full catalog because of it.

`.github/dependabot.yml` opens a weekly PR when an action's major moves; the
`pull_request` job is what validates those PRs.

Required repository settings: **Settings → Pages → Source: GitHub Actions**. The
workflow needs the default `GITHUB_TOKEN` with `contents: write` (to commit the
catalog) and `pages: write` / `id-token: write` (to deploy); all three are
declared in the workflow file.

Nothing needs doing after that: the catalog refreshes itself, and the browser
recomputes the 2 AM list from it, so the site keeps working even on a stale
catalog. Two GitHub behaviours to keep in mind: scheduled workflows are disabled
after 60 days without repository activity (the catalog commits normally keep that
timer fresh; re-enabling is one click in the Actions tab), and scheduled runs can
be delayed or dropped under load — the page backs off when the catalog is stale,
so a dropped run costs freshness, not a broken page, and the next run repairs it.

## Not done yet

The actionable checklist lives in `.nextsteps` (deploy stage, polish, ideas); the
notes here are the design-level leftovers.

- Shared/federated failing flags. A GitHub issue form plus a workflow that
  committed `data/station_reports.json` was implemented and then removed: the
  issue tracker, the repo file and the browser copy drifted, issues duplicated,
  and a stale issue could outlive the fix. Flags are local-only on purpose.
- Proactive stream probing in the indexer, so dead streams are reported before
  a listener hits them.
- Subdivision tables for multi-zone countries beyond US/CA/AU/BR/MX/RU/ID/KZ,
  and a workflow step that runs `-enrich` with a budget.
- Committing `data/location_overrides.json` changes from any run other than a
  manual `-enrich` invocation (the workflow stages it if it changes, but stays
  at `-enrich 0`).
- Keeping the full catalog across runs instead of rebuilding it every time: the
  daily `version` already stops browsers from re-downloading it, and reusing the
  published file would mean fetching the site from its own deploy.
- Caching the full catalog in the browser (Cache Storage or IndexedDB) so a
  reload or a second tab does not download it again. It would put ~7 MB outside
  `localStorage`, which the storage explanation promises is the only store.
