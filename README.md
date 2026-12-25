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
index.html + assets/     the site: page, styles, app.js, i18n.js, badge logo, favicon
assets/flags/            nine tiny SVG flag icons for the language picker
data/catalog.json        generated catalog (ignored by git; CI builds it)
data/location_overrides.json  learned/manual station timezones
docs/architecture.md     design, catalog schema, filter rules, CLI reference
.nextsteps               what is planned next (deploy checklist, polish, ideas)
```

## Run it locally

Go is the only requirement. From the repository root:

```sh
go run ./cmd/preview/
# open http://127.0.0.1:8080/
```

The catalog is a build artifact and is not committed, so the first run has
nothing to play: the page says so and `preview` prints a note. Build it once
(several minutes, ~110 API requests):

```sh
go run ./cmd/indexer -timeout 20m -v
```

`cmd/preview` serves the repository root (`-addr`, `-dir`) and sends
`Cache-Control: no-store` for JSON, so a rebuilt catalog shows up on the page's
next refresh. Indexer flags (`-ttl`, `-enrich N`, `-api`, `-discover`, `-v`) are
documented in [docs/architecture.md](docs/architecture.md).

## Tests

```sh
go test ./...      # no network access required
gofmt -l .
go vet ./...
```

## One catalog, low-confidence stations on demand

The page downloads one file, `data/catalog.json`: every healthy browser-playable
HTTPS station Radio Browser reports with a known timezone (~43,100 stations,
~3.0 MB gzipped). CI rebuilds it twice a day and publishes it with the site; it
is never committed, and the browser keeps it in Cache Storage until it expires,
so reloads and an open tab cost no data.

- **Confirmed clocks only by default.** Stations with a hard timezone fact (an
  ISO 3166-2 subdivision code, a state, an override or a single-zone country)
  are listed. Stations whose timezone is only an *estimate* — read from
  coordinates (`geo_estimate`) or taken from the default zone of a country that
  spans several time zones (`country_default`) — stay hidden until the **Low
  confidence (+N)** switch in the list header is turned on. The switch shows
  live how many stations it would add, and its `ⓘ` tooltip explains what counts
  as estimated.
- **Estimated clocks are shown in amber** (rows and player) with a tooltip
  naming the source. Favorites are always listed, even with the switch off.
- A station that only names a multi-zone country, with no state and no
  coordinates, is never given a guessed clock: the indexer does not publish it.
- The footer shows one line — `Catalog (~3.0 MB): 43,130 stations, built …` —
  and the intro sentence says the catalog is renewed once a day with stations
  that passed the health check.
- When only estimated stations are on air and the switch is off, the empty-state
  line says how many are waiting; when fewer than 40 stations are on air, the
  line under the list header says so.

## Deploying

GitHub Pages, as a project page with no custom domain.
`.github/workflows/catalog.yml` vets and tests, rebuilds the catalog, stages the
site and deploys it twice a day and on pushes that touch code or frontend files;
pull requests run the checks only. One manual step per repository: **Settings →
Pages → Source → GitHub Actions**. Schedule caveats, sizes and limits are in
[docs/architecture.md](docs/architecture.md).

## The 2 AM hour rolls over

Each station is listed only while its *own* clock is between 02:00 and 03:00.
The list header shows `updates in N min`, and in the last five minutes a banner
says `Radio list is updating in 5 minutes`. When the station you are listening
to reaches 03:00 there, playback stops and the page starts fresh with the new
2 AM list (saved data is untouched). Stations that pass 03:00 while you are
listening to something else simply drop off the list.

The list is not capped: the header says how many radios were found and the rows
are paged, 40 at a time, with `Previous` / `Page N of M` / `Next` underneath.
The page you are on survives the 30 s refresh (it is clamped, never reset) and
only goes back to page 1 when you change the view.

## Languages

Nine of them — English, Español, Português, Français, Deutsch, Italiano, 한국어,
日本語, Русский — picked from a flag menu in the header (one tiny local SVG per
language in `assets/flags/`, so the picker does not depend on the platform's
emoji set). The page starts in the browser's own language and remembers an
explicit choice in this browser; `<html lang>` follows it. All text lives in
`assets/i18n.js` as one strict-JSON table plus a tiny `t()` helper, and
`go test ./...` checks that every language defines exactly the keys of `en`.

## Favorites, failing marks, hidden stations (stored in your browser)

There is no server and no issue tracker involved: everything below lives in
`localStorage`, per **browser and origin** (scheme + host + port). Nothing is
sent anywhere, and the static host never sees it. The footer's *"Where is my
data stored?"* block says the same in the page, and offers a "Clear saved data"
button.

- **★ favorite** marks a station as "I liked this" — `☆`/`★` on each row and in
  the player. Favorites are listed first and can be filtered with `★ only`.
  That view lists **every** favorite, not just the ones on air right now: the
  live ones are playable as usual, and an off-air favorite is dimmed with a
  `Next 2 AM there in 5 h 12 min` countdown and no Play button, so the view is
  never empty just because nothing is between 2 and 3 AM at the moment.
- **Failing** marks a station as failing right now. The row turns soft red and
  gets a red `Failing — you marked this 2 h ago.` box; the button becomes
  **Retry**.
- After 48 h the box turns amber: `Failed 2 days ago — you can retry when you
  like.` with a **Dismiss** link. The mark is never dropped automatically.
- **Retry** (or **Play**) clears a failing mark as soon as the stream actually
  starts; if it fails again the timestamp is refreshed and it goes back to red.
- **Hide** removes a station from *your* list entirely, with a `Show N hidden`
  toggle.
- Stations are never removed or reordered by the site because of a mark.
- In the list, rows are colour-coded: favorites are gold, a station marked
  failing is soft red, and the station playing right now is green.

Your **language** lives the same way (`2amradio.lang`), and so does the
**low-confidence switch** (`2amradio.lowconf`). The downloaded catalog is kept
in the browser's Cache Storage until it expires, so reloading costs no data. The
footer's **Clear saved data** button wipes *all five* keys — favorites, failing
marks, hidden stations, language and the low-confidence switch — plus the
cached catalog, after asking first; the page then falls back to the browser's
language and to confirmed-time stations only.

None of it syncs between devices or browsers, a private window starts empty, and
"Clear site data" wipes it. Running it locally, keep one origin:
`http://localhost:8080` and `http://127.0.0.1:8080` (or another `-addr` port)
are different origins and do not share saved data. On a GitHub Pages project
page the footer links to the repository the page is served from; anywhere else
that line stays hidden.

## How a station gets its timezone

`override` (persisted/manual) → `subdivision` (ISO 3166-2; a documented
split-state pocket can correct it from coordinates) → `state` name →
`geo_estimate` (coordinates vs. reference cities) → `country` (single-zone
countries, exact) → `country_default` (a multi-zone country's dominant zone, an
estimate) → `unknown`. `geo_estimate` and `country_default` are the
low-confidence stations the switch reveals; `unknown` stations are not published
at all and are reported so `-enrich N` or a manual entry in
`data/location_overrides.json` can resolve them later.
