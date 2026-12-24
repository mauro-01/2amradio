# 2amradio

Live radio from places where the local time is between 2:00 and 3:00 AM.

A Go indexer turns the [Radio Browser](https://www.radio-browser.info/) API into
one static JSON catalog; a plain HTML/JS page plays the stations whose own local
clock is inside that hour, and hides everything else. No frameworks, no bundler,
no server — and no toolchain beyond Go.

```
cmd/indexer              CLI that builds data/catalog.json
cmd/preview              tiny static server for local development
cmd/reports              records station-problem reports (used by a workflow)
internal/                API client, filtering, timezone resolution, probe, output
assets/ + index.html     the site (vanilla HTML/CSS/JS + <audio>)
data/catalog.json        generated catalog (do not edit by hand)
data/location_overrides.json  learned/manual station timezones
data/station_reports.json     listener reports -> "Streaming problems" flags
docs/architecture.md     design, catalog schema, filter rules, CLI reference
```

## Run it locally

```sh
# 1. build the catalog (hits the Radio Browser API)
go run ./cmd/indexer -limit 2000 -v

# 2. serve the site — fetch() needs http, not file://
go run ./cmd/preview
# open http://127.0.0.1:8080/
```

`cmd/preview` is a small Go static file server (`-addr`, `-dir`) that also sends
`Cache-Control: no-store` for JSON, so a regenerated catalog shows up on the
page's next refresh.

Useful indexer flags: `-limit`, `-ttl`, `-enrich N`, `-api`, `-discover`, `-v`.
See [docs/architecture.md](docs/architecture.md) for the full table.

## Tests

```sh
go test ./...      # no network access required
gofmt -l .
go vet ./...
```

## Deploying

`.github/workflows/catalog.yml` runs every 6 hours (and on demand, and on pushes
that touch code or frontend files): it vets and tests, rebuilds the catalog,
commits it only when the station data actually changed, and deploys the site to
GitHub Pages.

One manual step, once per repository: **Settings → Pages → Source → GitHub
Actions**. Nothing else is needed; the workflow declares the permissions it uses.

## Self-hosting & permanence

The GitHub Pages deployment is a convenience, never a dependency. Three ways to
run 2amradio, in increasing order of effort:

| Want | Copy / run | Needs |
|---|---|---|
| **Look at it, statically** | `index.html`, `assets/`, `data/catalog.json` → any static host (nginx, Caddy, Netlify, S3, a USB stick) | nothing, no build |
| **Look at it locally** | `go run ./cmd/preview` in the repo | Go |
| **Refresh the data** | `go run ./cmd/indexer` | Go + network (Radio Browser API; `-api` picks mirrors) |

Guaranteed by `internal/site/site_test.go`, which fails `go test ./...` if any of
these break:

- no CDN, fonts, analytics, cookies or third-party scripts — the page is one
  HTML file, one CSS file, one JS module;
- the only network calls at runtime are `data/catalog.json` (relative) and the
  audio stream itself;
- no reference to `github.com` / `github.io` in the frontend: the report link
  comes from the catalog's `report_url`, so a fork points at itself (or runs
  `-report-url ""` to switch reporting off);
- a committed `data/catalog.json` with stations, so a fresh clone works before
  you ever run the indexer;
- `data/location_overrides.json` and `data/station_reports.json` ship with the
  repo, so what we learned about stations travels with it.

## Reporting a broken station

Stations are **never removed** because of a report; they get a red
"Streaming problems" flag instead.

- **Hide** (per browser, `localStorage`) removes a station from *your* list
  immediately — no account, no request.
- **Report** opens a pre-filled GitHub issue (`.github/ISSUE_TEMPLATE/station-report.yml`).
  `.github/workflows/station-report.yml` probes the stream, records the result in
  `data/station_reports.json`, comments on the issue and closes it. Location
  reports stay open for a manual `data/location_overrides.json` entry.
- Fix a station upstream and the flag goes away: entries are cleared by
  `go run ./cmd/reports -reprobe -older-than 168h`, or automatically when the
  station's `stream_url` changes.

No GitHub? Reports are plain JSON — edit `data/station_reports.json` by hand and
the next catalog build picks it up.

## How a station gets its timezone

`override` (persisted/manual) → `subdivision` (ISO 3166-2) → `state` name →
`geo_estimate` (coordinates vs. reference cities) → `country` (single-zone
countries) → `unknown`. Unknown stations are kept with an empty `timezone` so
`-enrich N` or a manual entry in `data/location_overrides.json` can resolve them
later without losing anything.
