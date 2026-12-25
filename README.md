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
data/catalog.json        generated catalog (do not edit by hand)
data/location_overrides.json  learned/manual station timezones
docs/architecture.md     design, catalog schema, filter rules, CLI reference
.nextsteps               what is planned next (deploy checklist, polish, ideas)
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

The site is published at <https://mauro-01.github.io/2amradio/> — a plain GitHub
Pages project page, no custom domain needed.

`.github/workflows/catalog.yml` runs every 6 hours (and on demand, and on pushes
that touch code or frontend files): it vets and tests, rebuilds the catalog,
commits it only when the station data actually changed, and deploys the site to
GitHub Pages. Pull requests run the checks only; they never commit or deploy.

Two guards keep a bad run away from the live site:

- the indexer runs with `-min-ratio 0.8`, so a partial API fetch (a page that
  fails mid-pagination) cannot quietly publish a catalog with a fifth fewer
  stations than the one already committed — the run goes red and the last good
  catalog stays live;
- only scheduled and manual runs may push, so a push-triggered run can never
  loop on its own catalog commit.

One manual step, once per repository: **Settings → Pages → Source → GitHub
Actions**. Nothing else is needed; the workflow declares the permissions it uses.

### Nothing to do afterwards

The catalog refreshes itself and the 2 AM list is computed in each visitor's
browser from the catalog's timezones, so the page keeps working even when the
data is old — the footer's `built …` date is the quickest way to tell.

Two GitHub behaviours are worth knowing, neither of which needs anything from
you:

- scheduled workflows are disabled automatically after 60 days without
  repository activity; the catalog commits normally keep that timer fresh, and
  if the Actions tab shows the workflow disabled, **Enable workflow** is the
  whole fix;
- scheduled runs can be delayed or dropped at busy times. A 12 h `expires_at`
  against a 6 h cron absorbs one missed run.

`.github/dependabot.yml` opens a weekly PR when an action's pinned major version
moves; the `pull_request` job checks it, and nothing is deployed until it is
merged.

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
  HTML file, one CSS file, two JS modules and a handful of local icons;
- the only network calls at runtime are `data/catalog.json` (relative) and the
  audio stream itself; the frontend never mentions `github.io` or any other
  external address — the only absolute links are the Radio Browser credit and
  the link to the project's own source on GitHub;
- a committed `data/catalog.json` with stations, so a fresh clone works before
  you ever run the indexer;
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

## Autoplay (opt-in, off by default)

Nothing plays until you tick **Autoplay** in the header. Once ticked, the page
picks a random station from the list when you arrive and again when the list
rolls over at 03:00; untick it and it never plays on its own again. The choice
is remembered in this browser.

Browsers refuse to make sound without a user gesture, so a fresh page load can
be blocked even when autoplay is on: the page then shows a card — *"Your browser
blocked the sound — press start to listen."* — and that button is the gesture
that starts it. Ticking the box itself counts as a gesture, so the first pick
plays immediately.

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
- **Failing** marks a station as failing right now. The row gets a red
  `Failing — you marked this 2 h ago.` box and the button becomes **Retry**.
- After 48 h the box turns amber: `Failed 2 days ago — you can retry when you
  like.` with a **Dismiss** link. The mark is never dropped automatically.
- **Retry** (or **Play**) clears a failing mark as soon as the stream actually
  starts; if it fails again the timestamp is refreshed and it goes back to red.
- **Hide** removes a station from *your* list entirely, with a `Show N hidden`
  toggle.
- Stations are never removed or reordered by the site because of a mark.

Your **language** and **autoplay** setting live the same way (`2amradio.lang`,
`2amradio.autoplay`). The footer's **Clear saved data** button wipes *all five*
keys — favorites, failing marks, hidden stations, language and autoplay — after
asking first; the page then falls back to the browser's language and autoplay
switches off.

What this means in practice: none of it syncs between devices or browsers, a
private window starts empty, and "Clear site data" wipes it. When self-hosting,
keep one origin: `http://localhost:8080` and `http://127.0.0.1:8080` (or another
`-addr` port) are different origins and do not share saved data. The last line
of the footer links the source repository on GitHub.

## How a station gets its timezone

`override` (persisted/manual) → `subdivision` (ISO 3166-2) → `state` name →
`geo_estimate` (coordinates vs. reference cities) → `country` (single-zone
countries) → `unknown`. Unknown stations are kept with an empty `timezone` so
`-enrich N` or a manual entry in `data/location_overrides.json` can resolve them
later without losing anything.
