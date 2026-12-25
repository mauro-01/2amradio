# 2amradio — Architecture

2amradio serves live HTTPS radio streams whose local clock is currently between 02:00 and 03:00. A Go CLI builds a static JSON catalog from the Radio Browser API, a vanilla HTML/JS frontend filters and plays it in the browser, and GitHub Actions publishes both to GitHub Pages.

## Components

```text
cmd/indexer                    CLI: fetch -> filter -> resolve timezones -> write catalog
cmd/preview                    local static server for development
internal/radiobrowser         Radio Browser client (mirror discovery, fallback, paging)
internal/catalog              filtering, normalization, timezone/geo resolution, output
internal/geocode              optional Nominatim lookup for unresolved stations
internal/site                 static-site guard tests (paths, i18n keys, assets)
index.html                     entry page (no build step)
assets/app.js, styles.css      catalog loading, 2-3 AM filtering, paging, <audio>
assets/i18n.js                 strict-JSON translation table + t()/translateDocument()
assets/flags/*.svg             local 20x14 SVG flag icons
assets/logo.png, favicon.png   local PNG badge and favicon
data/catalog.json              generated catalog (gitignored; built and published by CI)
data/location_overrides.json   committed manual and learned station timezones
.github/workflows/catalog.yml  test -> rebuild -> deploy Pages
.github/dependabot.yml         weekly GitHub Actions update PRs
```

Backend code uses the Go standard library (with `time/tzdata` embedded in the CLI); frontend code uses vanilla ES modules with no bundler.

## Data flow

1. Run `go run ./cmd/indexer -timeout 20m -v`.
2. Discover mirrors from `https://all.api.radio-browser.info/json/servers` with `de1`/`fi1` fallbacks, sending `User-Agent: 2amradio/0.1`. Rotate on failure and reuse the last working mirror for subsequent pages.
3. Page through `hidebroken=true&lastcheckok=1&is_https=true&order=clickcount&reverse=true`. Fail the entire fetch if any page exhausts all mirrors so truncated data is never published.
4. Filter and normalize via `catalog.Filter`, then resolve IANA zones via `catalog.Resolve`.
5. Compute offsets at `generated_at`, drop stations without a usable timezone, sort deterministically (click bucket desc, then name and ID; raw click counts are not published), and stamp UTC `generated_at` and `expires_at`.
6. Write `data/catalog.json` atomically (temp file + rename) with one station object per line and record `gzip_bytes` (measured on the serialized artifact).

## Filter rules

| Rule | Action |
|---|---|
| `lastcheckok != 1` | drop |
| stream URL (`url_resolved`, fallback `url`) not HTTPS with valid host | drop |
| path ends in `.pls`, `.m3u`, `.m3u8`, `.asx`, `.xspf` | drop |
| `hls == 1` | drop |
| codec outside `MP3, AAC, AAC+, OGG, OPUS` | drop |
| empty name after whitespace normalization | drop |
| duplicate stream URL | keep highest click bucket (tie-break: smallest UUID) |

Normalization trims/collapses names, lowercases/dedupes tags (up to 3), keeps only `https` favicon/homepage URLs (treating `"null"` as empty), and treats `(0, 0)` coordinates as missing.

## Timezone resolution

Precedence (published as `timezone_source`):

1. `override` — `data/location_overrides.json` keyed by `stationuuid` (`manual` entries win over `nominatim`).
2. `subdivision` — ISO 3166-2 code (full coverage for `US`, `CA`, `AU`, `BR`, `MX`, plus split-region exceptions).
3. `state` — folded state/province name (including Russian federal subject aliases).
4. Split-state pocket override (`extraGeoPoints`, 100 km radius) — adjusts known exceptions (e.g., Florida panhandle, El Paso, Ciudad Juárez) and records `geo_estimate`.
5. `geo_estimate` — nearest same-country reference city/point (700 km; 900 km for sparse multi-zone sets).
6. `country` — exact single-zone country mapping.
7. `country_default` — dominant zone for multi-zone countries in `splitCountries` (`CD`, `CL`, `CN`, `EC`, `ES`, `GL`, `MN`, `NZ`, `PF`, `PG`, `PT`, `UA`).
8. `unknown` — omitted from `catalog.json`; logged on stderr under `-v` for `-enrich` or manual overrides.

Multi-zone countries without subdivision/geo evidence (`RU`, `AU`, `US`, `CA`, `BR`, `MX`, `ID`) are excluded from `countryZones` so they are never guessed at country level.

### Learned locations and enrichment

`-enrich N` caps Nominatim lookups per run (`https://nominatim.openstreetmap.org`, `<= 1 req / 1.1s`, configurable User-Agent via `-ldflags "-X main.geocodeUserAgent=..."`), querying in specificity order (`state, country` -> `name, state, country` -> `name, country`) and stopping on the first real error.

`timezone` is authoritative; `utc_offset_minutes` is a fallback computed at `generated_at`. Across a DST boundary with a stale catalog, the numeric fallback can lag the zone rule.

## Catalog format

Schema v2 envelope with `generated_at`, `expires_at`, `source`, `gzip_bytes`, `count`, and `stations` (one JSON object per line). Published station fields: `id`, `name`, `stream_url`, `country`, `state`, `tags`, `codec`, `bitrate_kbps`, `timezone`, `timezone_source`, `utc_offset_minutes`.

## CLI reference

| Flag | Default | Purpose |
|---|---|---|
| `-out` | `data/catalog.json` | output catalog path |
| `-overrides` | `data/location_overrides.json` | persisted overrides file |
| `-pagesize` | `500` | page size for API requests |
| `-ttl` | `24h` | TTL added to `generated_at` for `expires_at` |
| `-timeout` | `20m` | overall fetch/build timeout |
| `-api` | – | explicit mirror list (skips discovery) |
| `-discover` | `true` | query mirror list endpoint |
| `-enrich` | `0` | max Nominatim lookups per run |
| `-v` | `false` | verbose progress and unresolved stations on stderr |

## Rollover and frontend behavior

- **30-second tick + boundary timer:** `nextListChange(now)` finds the next 02:00 entry or 03:00 exit across active zones; `nextEventAt(now)` also accounts for the playing station's 03:00 exit.
- **03:00 rollover:** Stops `<audio>`, clears active playback, resets view state, and displays a dismissible notice for the station that left 02:00–03:00 (with a 10-second auto-close countdown once another station starts).
- **Filtering & paging:** Keeps stations in `[02:00, 03:00)` using cached `Intl.DateTimeFormat` per zone, favorites first, paged at 40 rows (`PAGE_SIZE = 40`) with page clamping across ticks. Low-density notes report `visible.length` without naming countries or regions as if they were exhaustive.
- **Playback retries:** `play()` allows up to 10 s with 2.5 s retry intervals before marking a stream failing automatically; UI strings use `textContent` (never `innerHTML`).

## Browser storage and portability

`localStorage` keys (all scoped to origin, cleared together with Cache Storage by **Clear saved data**):

- `2amradio.favorites`, `2amradio.failing`, `2amradio.hidden` (`{"<uuid>": {"at": <epoch_ms>}}`)
- `2amradio.lang` (`{"code", "at"}`)
- `2amradio.lowconf` (`"1"` when enabled; absent = confirmed clocks only)

Catalog caching uses Cache Storage (`2amradio-catalog-v2`), with one-time cleanup of legacy `2amradio-catalogs-v1` and `2amradio.catalog` on load (a storage cleanup, not a network `fetch()`). All calls are wrapped for private/insecure contexts.

`internal/site/site_test.go` enforces relative asset URLs, single-fetch catalog loading, gitignored `data/catalog.json`, no `@import`/remote `url()` in CSS, PNG size caps, SVG flag rules, `i18n.js` key parity with `en`, and dynamic GitHub Pages repo linking.

## CI/CD and sizing notes

`.github/workflows/catalog.yml` runs `go vet` + `go test` on PRs, and tests, rebuilds, optionally commits `data/location_overrides.json` (`[skip ci]`), and deploys `public/` on `main` pushes, `workflow_dispatch`, and schedule `17 0,12 * * *`. Required permissions: `contents: write`, `pages: write`, `id-token: write`, with **Settings → Pages → Source: GitHub Actions**.

Snapshot benchmarks (measured 2026-12-25; expect drift over time): 70,765 total DB entries -> 51,279 HTTPS/healthy -> 46,693 kept -> 43,130 published (~13.9 MB raw, ~3.0 MB gzipped). Scheduled workflows can pause after 60 days of inactivity; stale-catalog exponential backoff (`1m -> 5m -> 15m -> 60m`) absorbs missed runs.

## Open items

- Shared/federated failing reports were intentionally removed in favor of local browser marks to avoid issue/repo/client drift.
- Proactive stream probing in the indexer (deferred: verifying live audio/headers during indexing without inflating runtime or false-flagging geo-blocked streams).
