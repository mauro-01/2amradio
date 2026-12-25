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

```sh
# 1. build the catalog (the whole pool takes several minutes and ~110 API requests)
go run ./cmd/indexer -timeout 20m -v

# 2. serve the site — fetch() needs http, not file://
go run ./cmd/preview
# open http://127.0.0.1:8080/
```

`cmd/preview` is a small Go static file server (`-addr`, `-dir`) that also sends
`Cache-Control: no-store` for JSON, so a regenerated catalog shows up on the
page's next refresh.

Useful indexer flags: `-ttl`, `-enrich N`, `-api`, `-discover`, `-v`. See
[docs/architecture.md](docs/architecture.md) for the full table.

## Tests

```sh
go test ./...      # no network access required
gofmt -l .
go vet ./...
```

## One catalog, low-confidence stations on demand

The page downloads one file: `data/catalog.json`, every healthy browser-playable
HTTPS station Radio Browser reports with a known timezone (~43,100 stations,
~13.9 MB in JSON, ~3.0 MB gzipped). Streaming audio costs about 1 MB per minute,
so the catalog is a few minutes of listening, once a day — and it is kept in the
browser's Cache Storage until it expires, so reloads and an open tab cost no
data. CI builds the catalog twice a day and publishes it with the site; it is
**never committed** (`.gitignore`), so the repository holds no station list.

- **Confirmed clocks only by default.** Stations whose local time is a hard fact
  (an ISO 3166-2 subdivision code or state, an override, or a single-zone
  country) are listed. Stations whose timezone is only an *estimate* — read from
  coordinates (`geo_estimate`) or taken from the default zone of a country that
  spans several time zones (`country_default`: Spain, Portugal, Ukraine, Russia
  is not one of them, …) — stay hidden until the **Low confidence (+N)** switch
  in the list header is turned on. The switch shows live how many stations it
  would add right now; its `ⓘ` tooltip (and its accessible label) explain what
  counts as estimated.
- **Estimated clocks are shown in amber** (rows and player) with a tooltip
  saying where the zone came from: `estimated from coordinates` or `country
  default — the exact region is unknown`. Favorites are always listed, even with
  the switch off, so a saved station never disappears.
- When only estimated stations are on air and the switch is off, the empty-state
  line says so and how many are waiting.
- A station that only names a multi-zone country, with no state and no
  coordinates (e.g. “Russia” or “Australia” alone), is never given a guessed
  clock: the indexer does not publish it at all.
- When fewer than 40 stations are on air, the line under the list header says so
  (`Quiet hour: only N stations match 2:00 AM right now…`).
- The footer shows one line — `Catalog (~3.0 MB): 43,130 stations, built …` —
  and the intro sentence explains that the catalog is renewed once a day with
  stations that passed the health check and that only stations with a known
  location are listed.
- 43,130 of the 46,693 kept stations have a usable timezone; the other 3,563
  are counted in the indexer log and reported by `-v` so `-enrich` or an
  override can place them later.
- The switch is a preference in this browser (`2amradio.lowconf`); clearing the
  saved data turns it off and drops the cached catalog.

## Deploying

The site is published at <https://mauro-01.github.io/2amradio/> — a plain GitHub
Pages project page, no custom domain needed.

`.github/workflows/catalog.yml` runs twice a day (and on demand, and on pushes
that touch code or frontend files): it vets and tests, rebuilds the catalog from
the whole pool, stages the site and deploys it to GitHub Pages. The catalog is a
build artifact — it is never committed. If `-enrich` learns new timezone facts,
those are committed in `data/location_overrides.json`. Pull requests run the
checks only; they never commit or deploy.

One guard keeps a bad run away from the live site: a page that fails
mid-pagination fails the whole fetch, so a partial API read turns the run red
without publishing anything and the last good deployment stays live.

One manual step, once per repository: **Settings → Pages → Source → GitHub
Actions**. Nothing else is needed; the workflow declares the permissions it uses.

### Nothing to do afterwards

The catalog refreshes itself and the 2 AM list is computed in each visitor's
browser from the catalog's timezones, so the page keeps working even when the
data is old — the footer's `built …` date is the quickest way to tell.

Two GitHub behaviours are worth knowing, neither of which needs anything from
you:

- scheduled workflows are disabled automatically after 60 days without
  repository activity. Code pushes (and learned-override commits) keep that
  timer fresh; if the repository has been quiet for two months and the Actions
  tab shows the workflow disabled, **Enable workflow** is the whole fix;
- scheduled runs can be delayed or dropped at busy times. The page keeps using
  its cached catalog and re-checks it once a day (backing off when it is stale),
  so a missed run costs freshness, not a broken page; the next run repairs it.

`.github/dependabot.yml` opens a weekly PR when an action's pinned major version
moves; the `pull_request` job checks it, and nothing is deployed until it is
merged.

## Self-hosting & permanence

The GitHub Pages deployment is a convenience, never a dependency. Three ways to
run 2amradio, in increasing order of effort:

| Want | Copy / run | Needs |
|---|---|---|
| **Look at it, statically** | `index.html`, `assets/` and a generated `data/catalog.json` → any static host (nginx, Caddy, Netlify, S3, a USB stick) | the generated catalog file |
| **Look at it locally** | `go run ./cmd/indexer` once, then `go run ./cmd/preview` | Go + network for the build |
| **Refresh the data** | `go run ./cmd/indexer` | Go + network (Radio Browser API; `-api` picks mirrors) |

Guaranteed by `internal/site/site_test.go`, which fails `go test ./...` if any of
these break:

- no CDN, fonts, analytics, cookies or third-party scripts — the page is one
  HTML file, one CSS file, two JS modules and a handful of local icons;
- the only network calls at runtime are `data/catalog.json` (relative) and the
  audio stream itself; the frontend never mentions `github.io` or any other
  external address — the only absolute links are the Radio Browser credit and
  the link to the project's own source on GitHub;
- the generated catalog stays out of git (`.gitignore`), so a clone carries no
  station list and the repository stays small;
- `data/location_overrides.json` ships with the repo, so what we learned about
  station locations travels with it.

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
日本語, Русский — picked from the flag menu in the header. Each flag is a small
SVG in `assets/flags/` (a few hundred bytes each), so the picker looks the same
everywhere instead of depending on the platform's emoji set; the menu is a small
ARIA listbox because a native `<select>` cannot show an image per option. The
page starts in the browser's own language (`navigator.languages`, matched on the
primary subtag, English if nothing fits) and remembers an explicit choice in
this browser.

All the text lives in `assets/i18n.js` as one strict-JSON table plus a tiny
`t()` helper; station names, countries and tags come from the API and stay as
they are. `<html lang>` follows the choice, so screen readers get the right one.
Because the table is plain JSON, `go test ./...` checks that every language
defines exactly the keys of `en`, that nothing is blank, that every key used by
the page exists and that no unused key is left behind.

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

What this means in practice: none of it syncs between devices or browsers, a
private window starts empty, and "Clear site data" wipes it. When self-hosting,
keep one origin: `http://localhost:8080` and `http://127.0.0.1:8080` (or another
`-addr` port) are different origins and do not share saved data. The last line
of the footer links the source repository on GitHub.

## How a station gets its timezone

`override` (persisted/manual) → `subdivision` (ISO 3166-2; a documented
split-state pocket can correct it from coordinates) → `state` name →
`geo_estimate` (coordinates vs. reference cities) → `country` (single-zone
countries, exact) → `country_default` (a multi-zone country's dominant zone, an
estimate) → `unknown`. `geo_estimate` and `country_default` are the
low-confidence stations the switch reveals; `unknown` stations are not published
at all and are reported so `-enrich N` or a manual entry in
`data/location_overrides.json` can resolve them later.
