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
internal/site                 guard tests for the static page (relative paths, i18n, assets)
index.html                     the page (no build step)
assets/app.js, styles.css      catalog loading, 2–3 AM selection, paging, <audio>
assets/i18n.js                 nine-language table (strict JSON) + t()/translateDocument()
assets/flags/*.svg             nine hand-written 20×14 flag icons for the language picker
assets/logo.png, favicon.png   the badge (192 px, transparent) and the 64 px favicon
data/catalog.json              generated catalog (ignored by git; CI builds and publishes it)
data/location_overrides.json   persisted timezone facts (hand-edited + learned)
.github/workflows/catalog.yml  test → rebuild → deploy Pages
.github/dependabot.yml         weekly github-actions version bumps
```

Everything uses the Go standard library on the server side and vanilla
ES modules in the browser. `time/tzdata` is imported by the CLI so the binary
carries its own timezone database.

## Data flow

1. One command, suitable for cron: `go run ./cmd/indexer -timeout 20m -v`.
2. Mirrors are discovered from `https://all.api.radio-browser.info/json/servers`,
   with `de1`/`fi1` as static fallbacks. Every request sends
   `User-Agent: 2amradio/0.1`; a failing mirror is skipped for the next one, and
   the last working mirror is reused for subsequent pages.
3. Stations are requested with
   `hidebroken=true&lastcheckok=1&is_https=true&order=clickcount&reverse=true`,
   paged with `limit`/`offset` through the whole eligible pool (~110 pages). A
   page that fails after every mirror was tried fails the fetch: a truncated
   catalog is never returned as if it were complete.
4. `catalog.Filter` drops unusable stations and normalizes the rest, and
   `catalog.Resolve` assigns an IANA timezone, best evidence first.
5. `catalog.Build` computes offsets at `generated_at`, keeps only stations with
   a usable timezone, sorts deterministically (click bucket desc, then name and
   id; the click counts themselves are not published) and stamps
   `generated_at` / `expires_at` in UTC (RFC 3339, `Z`).
6. The result is the single catalog. `catalog.Marshal` writes it with one
   station per line, the indexer records its own `gzip_bytes`, and the file is
   written atomically (temp file + rename). CI builds it and publishes it with
   the site; it is ignored by git.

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
lowercased and deduped (the published catalog keeps the first three tags);
favicon and homepage are kept only when they are absolute `https` URLs (the API
uses the literal string `"null"` for missing values); `0,0` coordinates are
treated as missing. Only the fields the page reads are published.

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
   PF, PG, PT, UA). It is a default, not a fact; the page keeps these stations
   behind the low-confidence switch and shows their clock in amber.
8. `unknown` — nothing matched. The station is **not published** (it could never
   be listed) but is counted in the build stats and listed by `-v` so a later
   run with `-enrich` or a manual override can place it; an unresolvable "Russia"
   or "Australia" station is absent rather than shown at the wrong hour.

Coverage: full ISO 3166-2 subdivisions for US, CA, AU, BR and MX; the ~40
Russian federal subjects Radio Browser reports by name (their reference cities
double as geo points, and `stateAliases` maps the transliterated spellings such
as "Moskva" or "Sverdlovskaja oblast'"); the split-region exceptions `ES-CN`,
`PT-20`, `PT-30`, `NZ-CIT`, `EC-W`, `UA-43`, `UA-40`, `PG-NSB` and the western
Mongolian aimags; coarse points for RU, ID and KZ; and a country-level zone for
~200 single-zone countries and territories, including small ones such as GU,
VC, BQ, VI, AS and XK.

How confident is a clock? `override`, `subdivision`, `state` and `country` are
confirmed: those stations are listed by default. `geo_estimate` and
`country_default` are estimates: the page keeps them behind the **Low
confidence (+N)** switch in the list header (favorites are exempt), shows their
clock in amber, and gives each one a tooltip saying where the zone came from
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
  a descriptive User-Agent, as their usage policy requires. The built-in one is
  `2amradio/0.1`; a contact can be added without editing the source with
  `-ldflags "-X main.geocodeUserAgent='2amradio/0.1 (+https://…)'"`. Per station the
  queries are tried in order of location specificity — `state, country`, then
  `name, state, country`, then `name, country` — because station names are
  brands that rarely geocode. The run stops at the first real error, the first
  hit that maps to a known zone wins, and a lookup is never repeated for the
  same station.

Offsets are computed at `generated_at`; `utc_offset_minutes` is a fallback and
`timezone` stays authoritative, so a client that can use `Intl.DateTimeFormat`
should prefer it. With a 24 h TTL, a DST transition can only be off inside one
catalog lifetime.

## catalog.json

```json
{
  "schema_version": 2,
  "generated_at": "2026-12-25T17:01:05Z",
  "expires_at": "2026-12-26T17:01:05Z",
  "source": { "api": "https://de1.api.radio-browser.info", "user_agent": "2amradio/0.1" },
  "gzip_bytes": 3033798,
  "count": 43213,
  "stations": [
    {"id":"bd561f63-26fa-4bd1-b986-aa5025d7870b","name":"Christmas Hits Radio NL","stream_url":"https://stream06.dotpoint.nl:8006/stream","country":"The Netherlands","state":"Noord-Holland","tags":["season","seasonal","xmas"],"codec":"MP3","bitrate_kbps":128,"timezone":"Europe/Amsterdam","timezone_source":"country","utc_offset_minutes":60}
  ]
}
```

Notes:

- One station per line: the envelope is readable, each station is a compact JSON
  object, and gzip (or a diff) handles the layout well. Ordering is stable —
  click bucket desc, then name and id — so a rerun with the same input produces
  byte-identical output, and a few extra clicks do not reshuffle the file. The
  click counts themselves are not published: the array order is the popularity
  rank the page uses (favorites first, then catalog order).
- Only the fields the page reads are published: `id`, `name`, `stream_url`,
  `country`, `state`, `tags` (first three), `codec`, `bitrate_kbps`,
  `timezone`, `timezone_source`, `utc_offset_minutes`. Favicons, homepages,
  coordinates, subdivision codes, language codes, click counts and the
  redundant `utc_offset` string stay in the indexer.
- `generated_at` / `expires_at` are always UTC `Z`; clients should drive refresh
  from `expires_at` rather than from a fixed cron expectation.
- Counters (drops, timezone sources, unresolved stations) go to stderr and are
  never part of the artifact; a run warns when a UTC hour has nothing listable.
- `gzip_bytes` is the compressed size of the file itself, measured by the
  indexer — the footer quotes it so a listener can see what a page load costs
  (`≈3.0 MB` for the whole catalog). The field's own digits move the size by a
  few bytes, so the page shows one decimal.

## CLI reference

| Flag | Default | Meaning |
|---|---|---|
| `-out` | `data/catalog.json` | catalog path |
| `-overrides` | `data/location_overrides.json` | persisted location facts |
| `-pagesize` | `500` | stations per API page |
| `-ttl` | `24h` | freshness window for `expires_at` |
| `-timeout` | `20m` | overall budget (the whole pool takes several minutes) |
| `-api` | – | explicit mirrors, skips discovery |
| `-discover` | `true` | ask the API for the current mirror list |
| `-enrich` | `0` | Nominatim lookups per run (0 = off) |
| `-v` | `false` | verbose progress and the unresolved-station listing on stderr |

## Tests

`go test ./...` covers, without touching the network:

- mirror fallback, User-Agent, paging, and a failed later page failing the
  fetch instead of returning a truncated catalog (httptest mirrors),
- a whole indexer run against a fake mirror: one catalog, schema 2, no
  limited/full fields, one station per line, `gzip_bytes` recorded, unresolved
  stations left out and listed by `-v`,
- filtering/normalization rules and duplicate handling,
- subdivision, state-name, country and coordinate based resolution (including
  split-state pockets, split-country defaults and Russian state names),
- DST-aware offset computation and offset formatting,
- that every IANA name in the tables loads from the timezone database,
- catalog envelope, trimmed fields, click-bucket ordering, determinism,
  one-station-per-line JSON and HTML-safe output, plus the `EmptyHours` helper
  the indexer logs with,
- overrides load/save round-trips and atomic writes,
- `internal/site`: no CDN/absolute URLs in the page, a single relative `fetch`,
  the generated catalog stays out of git, the logo and favicon are local PNGs
  under 200 KB, every language defines exactly the keys of `en`, and every key
  the page uses exists (and no unused key is left behind).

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
  audio, clears the player, resets the view state and the list starts fresh. A
  persistent notice reads `Was playing: {name} — it is now 3:00 there.` with
  **Add to favorites** (which turns into `★ Saved to favorites` once clicked)
  and a `×` close button; it stays until dismissed or until a new
  station is played. When another station starts, the notice counts down
  (`Closing in N s`) for `ROLLOVER_CLOSE_MS` (10 s) and closes on its own; the
  `×` still closes it at once. Saved data is untouched and the page stays silent
  until the listener picks a station again.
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
| `2amradio.lowconf` | `"1"` when the low-confidence switch is on; absent (the default) means confirmed time zones only |

Rules:

- **Failing** stores `at = Date.now()`; freshness is presentation only, nothing
  is deleted on a timer, so a mark can never silently disagree with the truth.
  **Retry** plays the station: `playing` clears the mark, `error` refreshes `at`.
  `play()` gives the stream `PLAY_TIMEOUT_MS` (10 s) to produce audio, asking it
  again every `PLAY_RETRY_MS` (2.5 s) after an error; reaching the deadline with
  no sound marks the station as failing automatically, so the list row itself
  shows the failure without the listener having to scroll to the player. The
  player also carries a **Failing** toggle that marks or clears the current
  station mid-stream.
- **Favorites** are a marker, not a separate list: the star reappears whenever
  the station is back in its 2 AM hour. Favorites sort first in the normal view
  and are exempt from the low-confidence filter, so a saved station never
  disappears; the `★ only` view lists every favorite — live ones playable,
  off-air ones dimmed with `Next 2 AM there in …` and no Play button, sorted
  live first and then by how soon they come back. The low-confidence switch is
  hidden in that view, since every favorite is listed there anyway.
- Stations are never removed or reordered by the site because of a mark; the
  catalog knows nothing about them.
- **Language** is a preference, not a mark, and has its own control in the
  header. The **low-confidence switch** is the other preference: turning it off
  removes its key, so the default is the absence of a value. `Clear saved data`
  removes **all five** keys after a confirmation that says so; the page then
  falls back to `navigator.languages` and to confirmed-time stations only.
- The footer explains all of this *in the page* ("Where is my data stored?",
  live counts, `Clear saved data`), because the data is per browser and per
  origin: clearing site data, another browser/device, a private window or a
  different address (`localhost` vs `127.0.0.1`) all start empty.

Besides those keys, the downloaded catalog lives in a Cache Storage bucket
(`2amradio-catalog-v2`): reloading the page reuses it until it expires, so it
costs no data, and `Clear saved data` drops the bucket along with the keys. The
retired `2amradio-catalogs-v1` bucket (which could hold a ~25 MB full copy) and
the old `2amradio.catalog` preference are deleted once on load. Cache Storage is
missing in insecure origins and tiny in private windows; every call is wrapped,
and the page then fetches as it did before caching existed.

Why local only: a shared flag needs a writable store, and the only free ones in
a static setup are a git file plus issues (which drift, duplicate and go stale)
or a third-party service. Neither is worth it for "this stream is not working
for me": `localStorage` is immediate, private and survives reloads, and the
static host never sees it. The catalogs themselves sit in Cache Storage for the
same reason: it is the browser's own store, never a server, and it is dropped
with the rest of the saved data.

## Portability guarantees

Enforced by `internal/site/site_test.go`:

- the frontend references only relative paths; the only absolute link in the
  markup is the Radio Browser credit (the one-entry allowlist in the test);
- `assets/app.js` and `assets/i18n.js` contain no `http://` / `https://` /
  `github.io` literal at all, so the page cannot depend on a deployment;
- the footer's source link is derived, never hardcoded: when the page is served
  from a GitHub Pages project page (`<owner>.github.io/<repo>/`), `app.js` points
  the anchor at `github.com/<owner>/<repo>`; anywhere else the line stays
  hidden. A fork therefore links to itself with no edits, and `index.html` holds
  no repository URL;
- `assets/app.js` performs exactly one `fetch()`, for the relative
  `data/catalog.json`;
- `/data/catalog.json` is listed in `.gitignore`, so the generated catalog can
  never be committed by accident, and the page does not mention the retired
  `catalog-full.json`;
- caching is an optimisation: where Cache Storage is missing (insecure origin,
  private window) the page fetches the catalog exactly as it did before and
  `Clear saved data` simply finds nothing cached to drop;
- `assets/styles.css` has no `@import` or remote `url(...)`;
- `assets/logo.png` and `assets/favicon.png` are local PNGs under 200 KB and the
  header references them relatively;
- every language in `LANGUAGES` has a local `assets/flags/<code>.svg` under 4 KB
  that references no remote resource, and no emoji flag is left in the picker
  data;
- `assets/i18n.js` keeps its table as strict JSON, so the tests can require every
  language to define exactly the keys of `en`, with no blank value, no key used
  by the page missing and no unused key left behind;
- `data/location_overrides.json` is committed and must parse;
- `index.html`, `assets/`, `data/location_overrides.json` and `.nojekyll` must
  exist; a static host also needs the generated `data/catalog.json`, which CI
  publishes next to them.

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
- keeps the downloaded catalog in this browser's Cache Storage so a reload costs
  no data: `data/catalog.json` is reused while its `expires_at` is in the future
  and fetched again once it has expired — once a day; when the network fails a
  stale cached copy is still served, marked `(catalog is N h old)`; without Cache
  Storage (insecure origin, private window) every call falls back to the
  network; the first load shows `Loading the station list…` under the list
  header;
- the footer has one catalog line (`catalog_line`): the size from the catalog's
  own `gzip_bytes` (one decimal), the station count in the page's number locale,
  the build date and, when stale, how old it is; the intro line explains that the
  catalog is renewed once a day with stations that passed the health check and
  that only stations with a known location are listed; the footer stays two
  blocks (`.footer-section`): catalog info, then — below a thin rule
  (`.footer-about`) — the Radio Browser credit, the storage details and the
  source link;
- the list header holds the **Low confidence (+N)** switch: a pill button with
  `aria-pressed`, a live count and an `ⓘ` (its tooltip and accessible label
  explain that it adds stations whose local time is estimated from coordinates
  or from a multi-zone country's default zone, shown in amber). Off (default) it
  counts how many low-confidence stations on air the switch would add right now
  (not hidden, not already shown as a favorite); on it shows how many are
  listed. Favorites are exempt from the filter; the switch is hidden in `★ only`;
- computes each station's local time from its IANA `timezone` with
  `Intl.DateTimeFormat` (one cached formatter per zone), falling back to
  `utc_offset_minutes` when the browser does not know the zone; the local time is
  computed once per timezone per tick and reused for every station in that zone,
  so the whole catalog costs a few hundred `Intl` calls per 30 s tick rather than
  one per station;
- keeps only the stations whose local time is inside the 02:00–03:00 hour
  (`02:00` included, `03:00` excluded — 01:46 is too early, 03:00 is over),
  favorites first, then catalog order (the popularity rank); **nothing is
  capped**: the header says `N radios found` and the rows are paged
  (`PAGE_SIZE = 40`) with `Previous` / `Page N of M` / `Next`, the current page
  clamped rather than reset on each tick and reset to 1 only when the view
  changes. With `★ only` the list is every favorite instead, off-air ones
  included as described in *Local state*; **Next station** cycles through the
  live entries and **Random station** picks one uniformly at random from every
  live entry of the current view (not just the visible page, popularity playing
  no part, skipping the station already playing); when only estimated stations
  are on air and the switch is off, the empty line says how many are waiting
  (`empty_estimated`); otherwise nothing is shown when there is nothing to list;
- when fewer than `LOW_DENSITY` (40) stations are in the 02:00–03:00 hour, a
  line under the list header (`#list-note`) says `Quiet hour: only N stations
  match 2:00 AM right now. Fewer stations are at 2 AM at this hour or pass your
  current filters.` N is `visible.length`, the same number the header shows, so
  hidden stations do not skew it. It deliberately names no places: the place
  list an earlier version printed came from the on-air stations, so it described
  a sample (and whole-country names were wrong for multi-zone countries);
- the local time on a row (and in the player) is computed from the station's
  IANA zone on every tick; an estimated zone (`geo_estimate` from coordinates,
  or `country_default` from a multi-zone country's dominant zone) is shown in
  amber (`is-estimated`) with a tooltip and an `aria-label` saying where the
  zone came from (`estimated from coordinates` / `country default — the exact
  region is unknown`);
- plays the selected `stream_url` in a single `<audio>` element, with
  "Connecting… / On air. / That stream could not be played" states, **Next
  station**, **Random station** and **Failing** buttons and a re-render every
  30 s so the list follows the clock; the current station is "Connecting" (and
  only a neutral accent on the row) until the `playing` event fires, and only
  then becomes "Playing" and green; after the 10 s retry window without audio it
  becomes "Failed" and is marked failing, so the row turns red with its failing
  box; rows are colour-coded by state — a favorite not playing is gold, the
  connecting row is a soft accent, a station marked failing is soft red, and the
  station playing right now is green;
- shows a countdown (`updates in N min`) and, in the last five minutes, the
  banner `Radio list is updating in 5 minutes`; at 03:00 local of the playing
  station the session rolls over (audio stops, player closes, fresh list) — see
  *Rollover at 03:00*;
- lets a listener star a station as a **favorite**, mark it **Failing**, retry
  it, **Hide** it, filter to `★ only`, and clear *everything* (the five keys and
  the cached catalogs) from the footer's "Where is my data stored?" block — all
  `localStorage` and Cache Storage, see *Local state*; the footer ends with a
  source link derived from the page's own address (see *Portability
  guarantees*);
- refreshes the catalog when `expires_at` passes (once a day, capped at 24 h),
  backs off (`1 min → 5 min → 15 min → 60 min`) when the published catalog is
  already expired instead of re-fetching every minute, and reloads on tab focus
  only when it is stale; it never assumes a cron minute.

Station names and metadata are written with `textContent`, never `innerHTML`:
the strings come from a third-party API.

There is no JavaScript test runner, by design (no build toolchain). Local
development and manual checks use `go run ./cmd/preview`, a ~40-line Go static
file server (`-addr`, `-dir`) that sends `Cache-Control: no-store` for JSON, so
the frontend stays at three files and the whole project needs nothing but Go.

## CI/CD

Published as a GitHub Pages project page (`<owner>.github.io/2amradio/`), so
every asset stays relative and no custom domain is involved. Nothing in the
workflow or the site names the repository: a fork deploys as it is, and the
footer's source link follows the fork (see *Portability guarantees*).

`.github/workflows/catalog.yml`, `runs-on: ubuntu-latest`:

| Trigger | What happens |
|---|---|
| `schedule` — `17 0,12 * * *` | `index` job: tests, rebuild the catalog, maybe commit learned overrides, deploy |
| `workflow_dispatch` | same as above |
| `push` to `main` on code/frontend/override paths | `index` job: tests, rebuild catalog, deploy (never pushes) |
| `pull_request` to `main` on the same paths | `test` job only: `go vet` + `go test`; never commits, never deploys |

`index` steps: `actions/setup-go` with `go-version-file: go.mod` → `go vet` /
`go test` → `go run ./cmd/indexer -timeout 20m -v` → commit
`data/location_overrides.json` as `chore: refresh location overrides [skip ci]`
only when `-enrich` learned something new (the catalog itself is never
committed) → stage `public/` (index.html, assets, `data/catalog.json`,
`.nojekyll`) → `actions/upload-pages-artifact` + `actions/deploy-pages`.

The "do not shrink the site" guard is structural: `FetchStations` fails the
whole fetch when a page fails after every mirror was tried, so a partial read
turns the run red and the last good deployment stays published — nothing is
written or deployed from a truncated fetch. (The old `-min-ratio` flag is gone
with the committed catalog it compared against.)

### Where the numbers come from

`/json/stats` reports the size of Radio Browser's database (70,765 when this was
measured — the "70,000 stations" on their site). The indexer's query keeps the
stations that passed the last health check, are not flagged broken and stream
over HTTPS: 51,279 at the same moment. Almost all of the gap from 70,765 to
51,279 is plain-HTTP stations: `is_https=true` alone returns about 51,500–52,500,
while `lastcheckok=1` alone still returns rows past offset 65,000.
`catalog.Filter` then drops 4,586 of those (HLS 4,363, duplicate 149, codec 40,
playlist 34), leaving 46,693 stations — 3,563 of them (7.6 %) without a
resolvable timezone, which are not published and stay for `-enrich` or an
override. The published catalog therefore holds 43,130 stations: 37,260 with a
confirmed clock and 5,870 low-confidence ones behind the switch. The numbers
drift a little every run as the pool changes.

### Sizes and limits

Measured on a full run (51,279 eligible, 46,693 kept, 43,130 published): the
catalog is 13.9 MB raw and 3.0 MB gzipped, about 320 B per station. GitHub Pages
caps a published site at 1 GB and has a 100 GB/month soft bandwidth limit —
about 32,000 catalog downloads a month. The file is kept in the browser's Cache
Storage until `expires_at`, so a reload costs no data and a tab left open
re-downloads at most once a day; the first load of the day is the only one that
pays for it, and at ~1 MB per minute of audio it is about three minutes of
streaming — which is why the single catalog replaced the old limited/full pair.

The cron runs twice a day; the catalog expires 24 h after it was built, so the
noon run is the retry window for a dropped midnight run.

`.github/dependabot.yml` opens a weekly PR when an action's major moves; the
`pull_request` job is what validates those PRs.

Required repository settings: **Settings → Pages → Source: GitHub Actions**. The
workflow needs the default `GITHUB_TOKEN` with `contents: write` (to commit
learned overrides) and `pages: write` / `id-token: write` (to deploy); all three
are declared in the workflow file.

Nothing needs doing after that: the catalog refreshes itself, and the browser
recomputes the 2 AM list from it, so the site keeps working even on a stale
catalog. Two GitHub behaviours to keep in mind: scheduled workflows are disabled
after 60 days without repository activity (code pushes and learned-override
commits keep that timer fresh; re-enabling is one click in the Actions tab), and
scheduled runs can be delayed or dropped under load — the page backs off when
the catalog is stale, so a dropped run costs freshness, not a broken page, and
the next run repairs it.

## Not done yet

The actionable checklist lives in `.nextsteps` (deploy stage, polish, ideas); the
notes here are the design-level leftovers.

- Shared/federated failing flags. A GitHub issue form plus a workflow that
  committed `data/station_reports.json` was implemented and then removed: the
  issue tracker, the repo file and the browser copy drifted, issues duplicated,
  and a stale issue could outlive the fix. Flags are local-only on purpose.
- Proactive stream probing in the indexer, so dead streams are reported before
  a listener hits them.
- Subdivision tables for multi-zone countries beyond US/CA/AU/BR/MX/RU/ID/KZ
  (DRC provinces, Greenland, French Polynesia), and a workflow step that runs
  `-enrich` with a budget.
- Keeping the station list out of git means a fresh clone has no catalog until
  the indexer runs (or a built catalog is copied in).
