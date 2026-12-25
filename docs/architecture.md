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
assets/app.js, styles.css      catalog loading, 2–3 AM selection, paging, autoplay, <audio>
assets/i18n.js                 nine-language table (strict JSON) + t()/translateDocument()
assets/flags/*.svg             nine hand-written 20×14 flag icons for the language picker
assets/logo.png, favicon.png   the badge (192 px, transparent) and the 64 px favicon
data/catalog.json              generated, published artifact (not hand-edited)
data/location_overrides.json   persisted timezone facts (hand-edited + learned)
.github/workflows/catalog.yml  test → rebuild → commit when changed → deploy Pages
.github/dependabot.yml         weekly github-actions version bumps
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
| `-min-ratio` | `0` | refuse to overwrite a catalog smaller than this fraction of the existing one (0 = off; CI passes 0.8) |
| `-v` | `false` | verbose progress on stderr |

## Tests

`go test ./...` covers, without touching the network:

- mirror fallback, User-Agent, paging and limit handling (httptest mirrors),
- filtering/normalization rules and duplicate handling,
- subdivision, state-name, country and coordinate based resolution,
- DST-aware offset computation and offset formatting,
- that every IANA name in the tables loads from the timezone database,
- catalog envelope, ordering, determinism and HTML-safe JSON,
- overrides load/save round-trips and atomic writes,
- `internal/site`: no CDN/absolute URLs in the page, single relative `fetch`,
  committed catalog and data files usable as they are, the logo and favicon are
  local PNGs under 200 KB, every language defines exactly the keys of `en`, and
  every key the page uses exists (and no unused key is left behind).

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
  untouched. With autoplay ticked, the fresh list is followed by a new random
  station straight away; with it unticked the page stays silent.
- `scheduleBoundary()` fires `tick()` on the boundary; the 30 s tick and the
  `visibilitychange` handler are safety nets for throttled background tabs.

## Local state (browser only)

There is no shared report store and no issue tracker. Three keys hold station
marks, all shaped `{"<stationuuid>": {"at": <epoch ms>}}`, and two hold
preferences, shaped `{"code"|"enabled", "at": <epoch ms>}`:

| Key | What it does |
|---|---|
| `2amradio.favorites` | `☆`/`★` marker ("I liked this"); favorites sort first and can be filtered with `★ only` |
| `2amradio.failing` | red `Failing — …` box, then amber after 48 h (`FAILING_FRESH_MS`) with a **Dismiss** link |
| `2amradio.hidden` | removes a station from the list, with a `Show N hidden` toggle |
| `2amradio.lang` | the language picked in the header; absent means "follow `navigator.languages`" |
| `2amradio.autoplay` | the opt-in autoplay flag; absent or `enabled: false` means never autoplay |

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
- **Language and autoplay** are preferences, not marks, and each has its own
  control in the header. `Clear saved data` removes **all five** keys after a
  confirmation that says so; the page then falls back to `navigator.languages`
  and autoplay goes back to off.
- The footer explains all of this *in the page* ("Where is my data stored?",
  live counts, `Clear saved data`), because the data is per browser and per
  origin: clearing site data, another browser/device, a private window or a
  different address (`localhost` vs `127.0.0.1`) all start empty.

Why local only: a shared flag needs a writable store, and the only free ones in
a static setup are a git file plus issues (which drift, duplicate and go stale)
or a third-party service. Neither is worth it for "this stream is not working
for me": `localStorage` is immediate, private and survives reloads, and the
static host never sees it.

## Portability guarantees

Enforced by `internal/site/site_test.go`:

- the frontend references only relative paths; the only absolute links are the
  Radio Browser credit and the project's own source on GitHub (an explicit two
  entry allowlist in the test);
- `assets/app.js` and `assets/i18n.js` contain no `http://` / `https://` /
  `github.com` literal at all, so the page cannot depend on the upstream
  deployment and the repository link stays a static anchor in the HTML;
- `assets/app.js` performs exactly one `fetch()`, for `data/catalog.json`;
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
  carrying the name) with the tagline beside it, and the language picker plus
  the autoplay checkbox in a tools cluster that wraps under the tagline on
  narrow screens. The picker is a small ARIA listbox (`role="listbox"`,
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
- autoplay is opt-in: `maybeAutoplay()` runs from `tick()` and does nothing
  unless the box is ticked; when it is, a random station (skipping hidden and
  locally failing ones, and not repeating the previous pick) is played on
  arrival and again after the 03:00 rollover. A `NotAllowedError` from
  `audio.play()` means the browser wants a gesture, so the page shows the
  "blocked the sound — press start" card and that click is the gesture;

- fetches `data/catalog.json` with `cache: 'no-store'`;
- computes each station's local time from its IANA `timezone` with
  `Intl.DateTimeFormat` (one cached formatter per zone), falling back to
  `utc_offset_minutes` when the browser does not know the zone;
- keeps only the stations whose local time is inside the 02:00–03:00 hour
  (`02:00` included, `03:00` excluded — 01:46 is too early, 03:00 is over),
  favorites first, then `clicks`, then local time; **nothing is capped**: the
  header says `N radios found` and the rows are paged (`PAGE_SIZE = 40`) with
  `Previous` / `Page N of M` / `Next`, the current page clamped rather than
  reset on each tick and reset to 1 only when the view changes. With `★ only`
  the list is every resolvable favorite instead, off-air ones included as
  described in *Local state*; **Another station** and autoplay only ever pick
  live entries; nothing is shown when there is nothing to list;
- plays the selected `stream_url` in a single `<audio>` element, with
  "Connecting… / On air. / That stream could not be played" states, a
  "Another station" button and a re-render every 30 s so the list follows the
  clock;
- shows a countdown (`updates in N min`) and, in the last five minutes, the
  banner `Radio list is updating in 5 minutes`; at 03:00 local of the playing
  station the session rolls over (audio stops, player closes, fresh list) — see
  *Rollover at 03:00*;
- lets a listener star a station as a **favorite**, mark it **Failing**, retry
  it, **Hide** it, filter to `★ only`, and clear *everything* (all five keys)
  from the footer's "Where is my data stored?" block — all `localStorage`, see
  *Local state*; the footer ends with a link to the source on GitHub;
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

Published at `https://mauro-01.github.io/2amradio/` — a GitHub Pages project
page, so every asset stays relative and no custom domain is involved.

`.github/workflows/catalog.yml`, `runs-on: ubuntu-latest`:

| Trigger | What happens |
|---|---|
| `schedule` — `17 */6 * * *` | `index` job: tests, rebuild catalog, maybe commit, deploy |
| `workflow_dispatch` | same as above |
| `push` to `main` on code/frontend/override paths | `index` job: tests, rebuild catalog, deploy (never pushes) |
| `pull_request` to `main` on the same paths | `test` job only: `go vet` + `go test`; never commits, never deploys |

`index` steps: `actions/setup-go` with `go-version-file: go.mod` → `go vet` /
`go test` → `go run ./cmd/indexer -limit 2000 -min-ratio 0.8` → compare with
`HEAD` using `jq -S 'del(.generated_at, .expires_at, .source)'` and commit
`chore: refresh catalog [skip ci]` only when the station data changed (and only
from scheduled/manual runs, so a push-triggered run cannot loop) →
stage `public/` (index.html, assets, `data/catalog.json`, `.nojekyll`) →
`actions/upload-pages-artifact` + `actions/deploy-pages`.

`-min-ratio 0.8` is the "do not shrink the site" guard. `FetchStations` returns
the pages fetched so far when a later page fails, so a partial fetch is a smaller
catalog with no error attached; the indexer then refuses to write a catalog below
80 % of the one already on disk, the run goes red, and the last good catalog
stays published. It is off by default so local `-limit 100` experiments still
work.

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
be delayed or dropped under load — a 12 h `expires_at` against a 6 h cron
absorbs one missed run.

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
