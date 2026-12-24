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
index.html                     the page (no build step)
assets/app.js, styles.css      catalog loading, 2–3 AM selection, <audio> playback
data/catalog.json              generated, published artifact (not hand-edited)
data/location_overrides.json   persisted timezone facts (hand-edited + learned)
.github/workflows/catalog.yml  test → rebuild → commit when changed → deploy Pages
```

Everything uses the Go standard library on the server side and vanilla
ES modules in the browser. `time/tzdata` is imported by the CLI so the binary
carries its own timezone database.

## Data flow

1. One command, suitable for cron: `go run ./cmd/indexer -limit 2000 -v`.
2. Mirrors are discovered from `https://all.api.radio-browser.info/json/servers`,
   with `de1`/`fi1` as static fallbacks. Every request sends
   `User-Agent: 2amradio/0.1`; a failing mirror is skipped for the next one, and
   the last working mirror is reused for subsequent pages.
3. Stations are requested with
   `hidebroken=true&lastcheckok=1&is_https=true&order=clickcount&reverse=true`,
   paged with `limit`/`offset` up to `-limit` (default 2000).
4. `catalog.Filter` drops unusable stations and normalizes the rest.
5. `catalog.Resolve` assigns an IANA timezone, best evidence first.
6. `catalog.Build` computes offsets at `generated_at`, sorts deterministically
   and stamps `generated_at` / `expires_at` in UTC (RFC 3339, `Z`).
7. The catalog is written atomically (temp file + rename).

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
4. `geo_estimate` — station coordinates matched to the nearest reference city
   of the same country (max 700 km; sparse multi-zone countries such as RU, ID
   and KZ use coarser points with a 900 km radius).
5. `country` — the country's dominant zone, only for countries where one zone
   covers essentially everybody.
6. `unknown` — nothing matched. The station is **kept** with an empty `timezone`
   and null offsets so a later run can enrich it.

Coverage: full ISO 3166-2 subdivisions for US, CA, AU, BR and MX, plus the
notable exceptions `ES-CN`, `PT-20`, `PT-30`, `NZ-CIT`; coarse points for RU,
ID and KZ; a country-level zone for ~180 single-zone countries.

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
`Intl.DateTimeFormat` should prefer it. With a 12 h TTL, a DST transition can
only be off inside one catalog lifetime.

## catalog.json

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-24T20:00:00Z",
  "expires_at": "2026-12-25T08:00:00Z",
  "source": { "api": "https://de1.api.radio-browser.info", "user_agent": "2amradio/0.1" },
  "count": 812,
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

## CLI reference

| Flag | Default | Meaning |
|---|---|---|
| `-out` | `data/catalog.json` | catalog path |
| `-overrides` | `data/location_overrides.json` | persisted location facts |
| `-limit` | `2000` | stations to fetch |
| `-pagesize` | `500` | stations per API page |
| `-ttl` | `12h` | freshness window for `expires_at` |
| `-timeout` | `90s` | overall budget |
| `-api` | – | explicit mirrors, skips discovery |
| `-discover` | `true` | ask the API for the current mirror list |
| `-enrich` | `0` | Nominatim lookups per run (0 = off) |
| `-v` | `false` | verbose progress on stderr |

## Tests

`go test ./...` covers, without touching the network:

- mirror fallback, User-Agent, paging and limit handling (httptest mirrors),
- filtering/normalization rules and duplicate handling,
- subdivision, state-name, country and coordinate based resolution,
- DST-aware offset computation and offset formatting,
- that every IANA name in the tables loads from the timezone database,
- catalog envelope, ordering, determinism and HTML-safe JSON,
- overrides load/save round-trip and atomic writes,
- Nominatim client parsing, error handling and throttling.

## Frontend

`index.html`, `assets/styles.css` and `assets/app.js` — plain HTML/CSS/JS, no
build step, no dependencies:

- fetches `data/catalog.json` with `cache: 'no-store'`;
- computes each station's local time from its IANA `timezone` with
  `Intl.DateTimeFormat` (one cached formatter per zone), falling back to
  `utc_offset_minutes` when the browser does not know the zone;
- keeps only the stations whose local time is inside the 02:00–03:00 hour
  (`02:00` included, `03:00` excluded — 01:46 is too early, 03:00 is over),
  sorted by `clicks` then by local time, and lists up to 40 of them; nothing is
  shown when no station is in that hour;
- plays the selected `stream_url` in a single `<audio>` element, with
  "Connecting… / On air. / That stream could not be played" states, a
  "Another station" button and a re-render every 30 s so the list follows the
  clock;
- refreshes the catalog when `expires_at` passes (and on tab focus if stale),
  never on a fixed assumption about the cron minute;
- skips stations that carry neither `timezone` nor `utc_offset_minutes` and
  says how many were skipped in the footer.

Station names and metadata are written with `textContent`, never `innerHTML`:
the strings come from a third-party API.

There is no JavaScript test runner, by design (no build toolchain). Local
development and manual checks use `go run ./cmd/preview`, a ~40-line Go static
file server (`-addr`, `-dir`) that sends `Cache-Control: no-store` for JSON, so
the frontend stays at three files and the whole project needs nothing but Go.

## CI/CD

`.github/workflows/catalog.yml` (single job, `runs-on: ubuntu-latest`):

| Trigger | What happens |
|---|---|
| `schedule` — `17 */6 * * *` | tests, rebuild catalog, maybe commit, deploy |
| `workflow_dispatch` | same as above |
| `push` to `main` on code/frontend/override paths | tests, rebuild catalog, deploy (never pushes) |

Steps: `actions/setup-go` with `go-version-file: go.mod` → `go vet` /
`go test` → `go run ./cmd/indexer -limit 2000` → compare with `HEAD` using
`jq -S 'del(.generated_at, .expires_at, .source)'` and commit
`chore: refresh catalog [skip ci]` only when the station data changed (and only
from scheduled/manual runs, so a push-triggered run cannot loop) →
stage `public/` (index.html, assets, `data/catalog.json`, `.nojekyll`) →
`actions/upload-pages-artifact` + `actions/deploy-pages`.

Required repository settings: **Settings → Pages → Source: GitHub Actions**. The
workflow needs the default `GITHUB_TOKEN` with `contents: write` (to commit the
catalog) and `pages: write` / `id-token: write` (to deploy); all three are
declared in the workflow file.

## Not done yet

- Audio probing / per-station health re-checks beyond Radio Browser's
  `lastcheckok`.
- Subdivision tables for multi-zone countries beyond US/CA/AU/BR/MX/RU/ID/KZ,
  and a workflow step that runs `-enrich` with a budget.
- Committing `data/location_overrides.json` changes from any run other than a
  manual `-enrich` invocation (the workflow stages it if it changes, but stays
  at `-enrich 0`).
