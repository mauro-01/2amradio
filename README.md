# 2amradio

Live radio from places where the local time is between 2:00 and 3:00 AM.

A Go indexer turns the [Radio Browser](https://www.radio-browser.info/) API into
one static JSON catalog; a plain HTML/JS page plays the stations whose own local
clock is inside that hour, and hides everything else. No frameworks, no bundler,
no server — and no toolchain beyond Go.

```
cmd/indexer              CLI that builds data/catalog.json
cmd/preview              tiny static server for local development
internal/                API client, filtering, timezone resolution, output
assets/ + index.html     the site (vanilla HTML/CSS/JS + <audio>)
data/catalog.json        generated catalog (do not edit by hand)
data/location_overrides.json  learned/manual station timezones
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

## How a station gets its timezone

`override` (persisted/manual) → `subdivision` (ISO 3166-2) → `state` name →
`geo_estimate` (coordinates vs. reference cities) → `country` (single-zone
countries) → `unknown`. Unknown stations are kept with an empty `timezone` so
`-enrich N` or a manual entry in `data/location_overrides.json` can resolve them
later without losing anything.
