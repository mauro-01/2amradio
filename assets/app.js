// 2amradio frontend. Vanilla ES module, no build step.
//
// Reads data/catalog.json (produced by cmd/indexer), works out which stations
// are near 2:00 AM local time right now, and plays the chosen stream in an
// <audio> element. Refreshes are driven by the catalog's own expires_at.
// Every piece of text on the page comes from assets/i18n.js.

import {
  LANGUAGES,
  detectLanguage,
  isSupported,
  language,
  setLanguage,
  t,
  translateDocument,
} from './i18n.js';

// The default catalog is the most-clicked slice of the pool; the full one lives
// next to it and is only fetched when the listener asks for it.
const CATALOG_URL = 'data/catalog.json';
const FULL_CATALOG_URL = 'data/catalog-full.json';
// Both catalogs are kept in the browser's Cache Storage until they expire, so a
// reload costs no data; the bucket is dropped with the rest of the saved data.
const CATALOG_CACHE = '2amradio-catalogs-v1';
// A station is listed only while its own local time is inside the 02:00–03:00
// hour: 01:46 is too early, 03:00 is already over.
const WINDOW_START_MINUTES = 2 * 60;
const WINDOW_END_MINUTES = 3 * 60;
// Every station in the hour is listed, PAGE_SIZE at a time.
const PAGE_SIZE = 40;
const TICK_MS = 30_000;
const MIN_REFRESH_MS = 60_000;
const RETRY_MS = 60_000;
// The catalog is checked at least this often even when its expires_at is
// further away. Both catalogs are renewed once a day, so the cap is a day too.
const MAX_REFRESH_MS = 24 * 60 * 60 * 1000;
// Backoff for a catalog whose expires_at has already passed (a dropped rebuild):
// retrying every minute would turn a stale catalog into a download loop.
const STALE_BACKOFF_MS = [60_000, 5 * 60_000, 15 * 60_000, 60 * 60_000];
// All of these lists live in this browser only: no account, no request, nothing
// shared.
const HIDDEN_KEY = '2amradio.hidden';
const FAILING_KEY = '2amradio.failing';
const FAVORITES_KEY = '2amradio.favorites';
// The chosen language is one small JSON object in this browser, never on a
// server.
const LANGUAGE_KEY = '2amradio.lang';
// The catalog choice is a preference too: absent means the default (limited).
const CATALOG_KEY = '2amradio.catalog';
// A station you marked as failing stays red for this long, then turns amber and
// suggests a retry. It is never forgotten on its own.
const FAILING_FRESH_MS = 48 * 60 * 60 * 1000;
// The rollover banner appears this many minutes before the next list change.
const WARN_MINUTES = 5;
// Under this many stations on air the list explains the thin hour, and offers
// the full catalog when it has at least LOW_DENSITY_GAP more at that hour.
const LOW_DENSITY = 40;
const LOW_DENSITY_GAP = 10;
// How long the "starting a fresh list" notice stays on screen.
const NOTICE_MS = 10_000;

const el = {
  player: document.getElementById('player'),
  nowTime: document.getElementById('now-time'),
  nowName: document.getElementById('now-name-text'),
  nowMeta: document.getElementById('now-meta'),
  nowFlag: document.getElementById('now-flag'),
  nowFav: document.getElementById('now-fav'),
  audio: document.getElementById('audio'),
  status: document.getElementById('status'),
  next: document.getElementById('next'),
  list: document.getElementById('stations'),
  count: document.getElementById('count'),
  hiddenToggle: document.getElementById('hidden-toggle'),
  favToggle: document.getElementById('fav-toggle'),
  boundary: document.getElementById('boundary'),
  listNote: document.getElementById('list-note'),
  notice: document.getElementById('notice'),
  empty: document.getElementById('empty'),
  catalogStatus: document.getElementById('catalog-status'),
  catalogProgress: document.getElementById('catalog-progress'),
  catalogRowLimited: document.getElementById('catalog-row-limited'),
  catalogRowFull: document.getElementById('catalog-row-full'),
  catalogToggleLimited: document.getElementById('catalog-toggle-limited'),
  catalogToggleFull: document.getElementById('catalog-toggle-full'),
  catalogCancel: document.getElementById('catalog-cancel'),
  storageCounts: document.getElementById('storage-counts'),
  clearStorage: document.getElementById('clear-storage'),
  lang: document.getElementById('lang'),
  langButton: document.getElementById('lang-button'),
  langFlag: document.getElementById('lang-flag'),
  langName: document.getElementById('lang-name'),
  langList: document.getElementById('lang-list'),
  credit: document.getElementById('credit'),
  pager: document.getElementById('pager'),
  pagePrev: document.getElementById('page-prev'),
  pageNext: document.getElementById('page-next'),
  pageStatus: document.getElementById('page-status'),
  listHead: document.querySelector('.list-head'),
};

let catalog = null; // the catalog in use: the limited slice or the full one
let limited = null; // the manifest (data/catalog.json), always loaded
let full = null; // data/catalog-full.json, once it has been downloaded
let catalogMode = storedCatalogMode(); // 'limited' (the default) or 'full'
let fullDownload = null; // AbortController while the full catalog streams
let staleChecks = 0; // refreshes that found the same expired manifest
let lastExpiresAt = '';
let onAir = []; // every station in its 02:00–03:00 hour
let visible = []; // what the current view shows: onAir, or every favorite
let pageRows = []; // the PAGE_SIZE slice of visible that is on screen
let page = 1;
let currentId = null;
let current = null; // { station, minutes }
let refreshTimer = null;
let boundaryTimer = null;
let hidden = loadHidden(); // station ids hidden in this browser only
let failing = loadFailing(); // station id -> epoch ms of the last failure mark
let favorites = loadFavorites(); // station id -> epoch ms of when it was saved
let showHidden = false;
let favoritesOnly = false;
let noticeText = '';
let noticeUntil = 0;

// One formatter per timezone; there are only a couple of hundred of them.
const formatters = new Map();

function formatterFor(timeZone) {
  let formatter = formatters.get(timeZone);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat('en-GB', {
      timeZone,
      hourCycle: 'h23',
      hour: '2-digit',
      minute: '2-digit',
    });
    formatters.set(timeZone, formatter);
  }
  return formatter;
}

// localMinutes returns the station's local time as minutes since midnight, or
// null when the browser cannot work it out. The optional cache holds one entry
// per timezone for the duration of a single tick: every station in a zone agrees
// on the time, so a full catalog costs a few hundred Intl calls per tick instead
// of one per station.
function localMinutes(station, now, cache) {
  if (station.timezone) {
    const cached = cache && cache.get(station.timezone);
    if (cached !== undefined) return cached;
    try {
      let hour = 0;
      let minute = 0;
      for (const part of formatterFor(station.timezone).formatToParts(now)) {
        if (part.type === 'hour') hour = Number(part.value);
        else if (part.type === 'minute') minute = Number(part.value);
      }
      if (Number.isFinite(hour) && Number.isFinite(minute)) {
        const value = hour * 60 + minute;
        if (cache) cache.set(station.timezone, value);
        return value;
      }
    } catch (err) {
      // Unknown zone in this browser: fall back to the stored offset below.
    }
  }
  if (typeof station.utc_offset_minutes === 'number') {
    const key = `offset:${station.utc_offset_minutes}`;
    const cached = cache && cache.get(key);
    if (cached !== undefined) return cached;
    const shifted = new Date(now.getTime() + station.utc_offset_minutes * 60_000);
    const value = shifted.getUTCHours() * 60 + shifted.getUTCMinutes();
    if (cache) cache.set(key, value);
    return value;
  }
  return null;
}

function formatClock(minutes) {
  const hour = Math.floor(minutes / 60) % 24;
  const minute = minutes % 60;
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
}

// A clock that comes from coordinates (geo_estimate) or from the majority-zone
// default of a multi-zone country (country_default) is an estimate, not a fact:
// the row prefixes the time with "≈" and the tooltip says where the zone came
// from. A bare country name in a multi-zone country never reaches the page
// because the indexer leaves those stations without a timezone.
function clockEstimated(station) {
  if (!station) return false;
  return station.timezone_source === 'geo_estimate' || station.timezone_source === 'country_default';
}

function clockText(station, minutes) {
  return `${clockEstimated(station) ? '≈' : ''}${formatClock(minutes)}`;
}

function clockTitle(station) {
  if (!station || !station.timezone) return '';
  if (station.timezone_source === 'geo_estimate') {
    return `${station.timezone} — ${t('tz_geo_estimate')}`;
  }
  if (station.timezone_source === 'country_default') {
    return `${station.timezone} — ${t('tz_country_default')}`;
  }
  return station.timezone;
}

function inWindow(minutes) {
  return minutes >= WINDOW_START_MINUTES && minutes < WINDOW_END_MINUTES;
}

function stationMeta(station) {
  const bits = [];
  const place = [station.state, station.country].filter(Boolean).join(', ');
  if (place) bits.push(place);
  if (station.codec) {
    bits.push(station.bitrate_kbps ? `${station.codec} ${station.bitrate_kbps}k` : station.codec);
  }
  if (Array.isArray(station.tags) && station.tags.length) {
    bits.push(station.tags.slice(0, 3).join(' · '));
  }
  return bits.join(' — ');
}

// The stations a listener hid, and the ones they marked as failing, are stored
// in this browser only: no account, no request, nothing shared. Clearing the
// browser data (or opening a different browser, device or origin) starts fresh.
function loadHidden() {
  try {
    const raw = localStorage.getItem(HIDDEN_KEY);
    const list = raw ? JSON.parse(raw) : [];
    return new Set(Array.isArray(list) ? list : []);
  } catch (err) {
    return new Set();
  }
}

function saveHidden() {
  try {
    localStorage.setItem(HIDDEN_KEY, JSON.stringify([...hidden]));
  } catch (err) {
    // Private mode or a full quota: hiding simply does not persist.
  }
}

function toggleHidden(id) {
  if (hidden.has(id)) hidden.delete(id);
  else hidden.add(id);
  saveHidden();
  tick();
}

// loadFailing reads {"<station-id>": {"at": <epoch ms>}}; anything malformed is
// ignored so a broken entry can never wedge the page.
function loadFailing() {
  const out = new Map();
  try {
    const raw = localStorage.getItem(FAILING_KEY);
    const data = raw ? JSON.parse(raw) : {};
    if (data && typeof data === 'object') {
      for (const [id, entry] of Object.entries(data)) {
        if (id && entry && Number.isFinite(entry.at)) out.set(id, entry.at);
      }
    }
  } catch (err) {
    // Unreadable or blocked storage: start empty for this session.
  }
  return out;
}

function saveFailing() {
  try {
    const data = {};
    for (const [id, at] of failing) {
      data[id] = { at };
    }
    localStorage.setItem(FAILING_KEY, JSON.stringify(data));
  } catch (err) {
    // Private mode or a full quota: the flag still applies until the next reload.
  }
}

function markFailing(id) {
  failing.set(id, Date.now());
  saveFailing();
  tick();
}

function clearFailing(id) {
  if (!failing.delete(id)) return;
  saveFailing();
  tick();
}

// formatAge renders a past timestamp as "just now", "5 min ago", "3 h ago" or
// "2 days ago". Hours are kept up to the 48 h mark so the red label never reads
// like it has already aged out.
function formatAge(ms, now = Date.now()) {
  const minutes = Math.max(0, Math.round((now - ms) / 60000));
  if (minutes < 1) return t('age_just_now');
  if (minutes < 60) return t('age_minutes', { n: minutes });
  const hours = Math.round(minutes / 60);
  if (hours < 48) return t('age_hours', { n: hours });
  const days = Math.floor(hours / 24);
  return t('age_days', { n: days });
}

// failingFlag describes the local flag of a station, or null when it is not
// flagged. Fresh failures are red; after FAILING_FRESH_MS the flag turns amber
// and suggests a retry instead of claiming the stream is broken right now.
function failingFlag(id, now = Date.now()) {
  const at = failing.get(id);
  if (at === undefined) return null;
  const aged = now - at >= FAILING_FRESH_MS;
  return {
    at,
    aged,
    text: aged
      ? t('failing_aged', { age: formatAge(at, now) })
      : t('failing_you_marked', { age: formatAge(at, now) }),
  };
}

// Favorites are a marker, not a separate list: a station shows its star again
// whenever it comes back into the 2 AM hour.
function loadFavorites() {
  const out = new Map();
  try {
    const raw = localStorage.getItem(FAVORITES_KEY);
    const data = raw ? JSON.parse(raw) : {};
    if (data && typeof data === 'object') {
      for (const [id, entry] of Object.entries(data)) {
        if (id && entry && Number.isFinite(entry.at)) out.set(id, entry.at);
      }
    }
  } catch (err) {
    // Unreadable or blocked storage: start empty for this session.
  }
  return out;
}

function saveFavorites() {
  try {
    const data = {};
    for (const [id, at] of favorites) {
      data[id] = { at };
    }
    localStorage.setItem(FAVORITES_KEY, JSON.stringify(data));
  } catch (err) {
    // Private mode or a full quota: the star still shows until the next reload.
  }
}

function toggleFavorite(id) {
  if (favorites.has(id)) favorites.delete(id);
  else favorites.set(id, Date.now());
  saveFavorites();
  tick();
}

// minutesUntilNext returns how many minutes until the local clock reaches
// target, in 1..1440 ("right now" counts as a full day away).
function minutesUntilNext(minutes, target) {
  const delta = (target - minutes + 1440) % 1440;
  return delta === 0 ? 1440 : delta;
}

// msToNextMinute is how long until the local clock rolls to a new minute.
function msToNextMinute(now) {
  return 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds());
}

// nextListChange returns when any station will next enter 02:00 or leave 03:00.
function nextListChange(now, cache) {
  if (!catalog) return null;
  let best = null;
  for (const station of catalog.stations) {
    const minutes = localMinutes(station, now, cache);
    if (minutes === null) continue;
    const delta = Math.min(
      minutesUntilNext(minutes, WINDOW_START_MINUTES),
      minutesUntilNext(minutes, WINDOW_END_MINUTES),
    );
    if (best === null || delta < best) best = delta;
  }
  if (best === null) return null;
  return now.getTime() + msToNextMinute(now) + (best - 1) * 60_000;
}

// nextEventAt is the next list change, or the moment the station being played
// leaves its 2 AM hour — whichever comes first.
function nextEventAt(now, cache) {
  const listAt = nextListChange(now, cache);
  let rolloverAt = null;
  if (current) {
    const minutes = localMinutes(current.station, now, cache);
    if (minutes !== null) {
      const delta = minutesUntilNext(minutes, WINDOW_END_MINUTES);
      rolloverAt = now.getTime() + msToNextMinute(now) + (delta - 1) * 60_000;
    }
  }
  if (rolloverAt !== null && (listAt === null || rolloverAt < listAt)) return rolloverAt;
  return listAt;
}

// rollover ends the listening session exactly when the station's local clock
// reaches 03:00: audio stops, the player closes and the list starts fresh.
// Saved data (favorites, hidden, failing marks) is left alone.
function rollover() {
  const name = current ? current.station.name : '';
  if (current) {
    el.audio.pause();
    el.audio.removeAttribute('src');
    el.audio.load();
  }
  currentId = null;
  current = null;
  showHidden = false;
  setStatus('');
  if (name) {
    noticeText = t('rollover_notice', { name });
    noticeUntil = Date.now() + NOTICE_MS;
  }
}

function computeOnAir(now, cache) {
  const candidates = [];
  for (const station of catalog.stations) {
    const minutes = localMinutes(station, now, cache);
    if (minutes === null) continue; // station without a usable timezone
    if (!inWindow(minutes)) continue; // only the 02:00–03:00 local hour
    candidates.push({ station, minutes, live: true });
  }
  candidates.sort((a, b) => {
    // Favorites first, so a low-click favorite is never lost in the list.
    const favA = favorites.has(a.station.id) ? 1 : 0;
    const favB = favorites.has(b.station.id) ? 1 : 0;
    if (favA !== favB) return favB - favA;
    const clicks = (b.station.clicks || 0) - (a.station.clicks || 0);
    if (clicks !== 0) return clicks;
    if (a.minutes !== b.minutes) return a.minutes - b.minutes;
    return a.station.name.localeCompare(b.station.name);
  });
  return candidates;
}

// favoritesList is what the ★ only view shows: every favorite the catalog still
// knows, live ones first and then the ones closest to their next 2 AM, so the
// view is never empty just because nothing is on air right now. `wait` is the
// number of minutes until that station's local clock reaches 02:00 again.
function favoritesList(now, cache) {
  const entries = [];
  for (const station of catalog.stations) {
    if (!favorites.has(station.id)) continue;
    const minutes = localMinutes(station, now, cache);
    if (minutes === null) continue; // unknown zone: it can never be listed
    const live = inWindow(minutes);
    entries.push({
      station,
      minutes,
      live,
      wait: live ? 0 : minutesUntilNext(minutes, WINDOW_START_MINUTES),
    });
  }
  entries.sort((a, b) => {
    if (a.live !== b.live) return a.live ? -1 : 1;
    if (!a.live && a.wait !== b.wait) return a.wait - b.wait;
    const clicks = (b.station.clicks || 0) - (a.station.clicks || 0);
    if (clicks !== 0) return clicks;
    return a.station.name.localeCompare(b.station.name);
  });
  return entries;
}

function setStatus(message, tone) {
  el.status.textContent = message;
  if (tone) el.status.dataset.tone = tone;
  else delete el.status.dataset.tone;
}

function renderPlayer() {
  if (!current) {
    el.player.hidden = true;
    return;
  }
  el.player.hidden = false;
  el.nowTime.textContent = clockText(current.station, current.minutes);
  el.nowTime.title = clockTitle(current.station);
  el.nowName.textContent = current.station.name;
  el.nowMeta.textContent = stationMeta(current.station);

  const saved = favorites.has(current.station.id);
  el.nowFav.textContent = saved ? '★' : '☆';
  el.nowFav.setAttribute('aria-pressed', saved ? 'true' : 'false');
  el.nowFav.title = saved ? t('title_fav_saved') : t('title_fav_save');

  const flag = failingFlag(current.station.id);
  el.nowFlag.hidden = flag === null;
  if (flag) {
    el.nowFlag.textContent = flag.text;
    el.nowFlag.classList.toggle('is-aged', flag.aged);
  }
}

// formatDuration renders a number of minutes as "5 h 12 min" / "12 min" in the
// active language, for the "next 2 AM" hint on a favorite that is off air.
function formatDuration(minutes) {
  const total = Math.max(0, Math.round(minutes));
  const hours = Math.floor(total / 60);
  const mins = total % 60;
  if (hours === 0) return t('duration_m', { m: mins });
  if (mins === 0) return t('duration_h', { h: hours });
  return t('duration_hm', { h: hours, m: mins });
}

// renderPager drives the Previous / Page N of M / Next row under the list.
function renderPager() {
  const pages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  el.pager.hidden = pages <= 1;
  el.pageStatus.textContent = t('page_of', { page, pages });
  el.pagePrev.disabled = page <= 1;
  el.pageNext.disabled = page >= pages;
}

function renderStations() {
  el.list.replaceChildren();

  el.count.textContent = visible.length ? t('radios_found', { n: visible.length }) : '';
  el.hiddenToggle.hidden = hidden.size === 0;
  el.hiddenToggle.textContent = showHidden
    ? t('hide_hidden', { n: hidden.size })
    : t('show_hidden', { n: hidden.size });
  el.favToggle.hidden = favorites.size === 0;
  el.favToggle.textContent = favoritesOnly
    ? t('show_all')
    : t('favorites_only', { n: favorites.size });

  if (visible.length === 0 && favoritesOnly && favorites.size > 0) {
    el.empty.textContent = t('empty_favorites');
  } else if (visible.length === 0 && onAir.length > 0) {
    el.empty.textContent = t('empty_hidden');
  } else {
    el.empty.textContent = t('empty_list');
  }
  el.empty.hidden = visible.length > 0;
  renderPager();

  for (const entry of pageRows) {
    const item = document.createElement('li');
    item.className = 'station';
    const isCurrent = entry.station.id === currentId;
    const isFavorite = favorites.has(entry.station.id);
    if (isCurrent) item.classList.add('is-current');
    if (isFavorite) item.classList.add('is-favorite');

    const time = document.createElement('span');
    time.className = 'station-time';
    time.textContent = clockText(entry.station, entry.minutes);
    if (entry.station.timezone) time.title = clockTitle(entry.station);

    const body = document.createElement('div');
    body.className = 'station-body';
    const name = document.createElement('p');
    name.className = 'station-name';
    if (isFavorite) {
      const star = document.createElement('span');
      star.className = 'station-star';
      star.textContent = '★ ';
      star.title = t('title_star_saved');
      name.append(star);
    }
    name.append(entry.station.name);
    const meta = document.createElement('p');
    meta.className = 'station-meta';
    meta.textContent = stationMeta(entry.station);
    body.append(name, meta);

    const live = entry.live !== false;
    // A station you marked as failing is flagged, never removed or reordered.
    const flag = live ? failingFlag(entry.station.id) : null;
    if (flag) {
      item.classList.add('is-flagged');
      const box = document.createElement('p');
      box.className = flag.aged ? 'failing-mark is-aged' : 'failing-mark';
      box.textContent = flag.text;
      if (flag.aged) {
        const dismiss = document.createElement('button');
        dismiss.type = 'button';
        dismiss.className = 'flag-dismiss';
        dismiss.textContent = t('btn_dismiss');
        dismiss.title = t('title_dismiss');
        dismiss.addEventListener('click', () => clearFailing(entry.station.id));
        box.append(' ', dismiss);
      }
      body.append(box);
    }
    if (!live) {
      // A favorite that is not at 2 AM yet: say when it will be back instead of
      // offering a Play button that could not work.
      item.classList.add('is-offline');
      const later = document.createElement('p');
      later.className = 'station-later';
      later.textContent = t('live_in', { time: formatDuration(entry.wait) });
      body.append(later);
    }

    const actions = document.createElement('div');
    actions.className = 'station-actions';

    const favButton = document.createElement('button');
    favButton.type = 'button';
    favButton.className = 'station-fav';
    favButton.textContent = isFavorite ? '★' : '☆';
    favButton.setAttribute('aria-pressed', isFavorite ? 'true' : 'false');
    favButton.title = isFavorite ? t('title_fav_remove') : t('title_fav_save');
    favButton.addEventListener('click', () => toggleFavorite(entry.station.id));
    actions.append(favButton);

    if (live) {
      const playButton = document.createElement('button');
      playButton.type = 'button';
      playButton.className = 'station-play';
      playButton.textContent = isCurrent ? t('btn_playing') : t('btn_play');
      playButton.addEventListener('click', () => play(entry.station));
      actions.append(playButton);

      // "Failing" marks the station in this browser; once marked the button turns
      // into "Retry", which clears the mark when the stream actually starts.
      const markButton = document.createElement('button');
      markButton.type = 'button';
      markButton.className = 'station-failing';
      if (flag) {
        markButton.textContent = t('btn_retry');
        markButton.title = t('title_failing_retry');
        markButton.addEventListener('click', () => play(entry.station));
      } else {
        markButton.textContent = t('btn_failing');
        markButton.title = t('title_failing_mark');
        markButton.addEventListener('click', () => markFailing(entry.station.id));
      }
      actions.append(markButton);
    }

    const hideButton = document.createElement('button');
    hideButton.type = 'button';
    hideButton.className = 'station-hide';
    hideButton.textContent = hidden.has(entry.station.id) ? t('btn_unhide') : t('btn_hide');
    hideButton.title = t('title_hide');
    hideButton.addEventListener('click', () => toggleHidden(entry.station.id));
    actions.append(hideButton);

    item.append(time, body, actions);
    el.list.append(item);
  }

  renderListNote();
}

// fullInWindow counts the stations the full catalog would have on air at now:
// the manifest carries how many stations share each UTC offset, so summing the
// offsets that are inside their 02:00–03:00 hour right now is exact.
function fullInWindow(info, now) {
  if (!info || !Array.isArray(info.offsets)) return 0;
  const minutes = now.getUTCHours() * 60 + now.getUTCMinutes();
  let total = 0;
  for (const entry of info.offsets) {
    const local = (((minutes + entry.offset) % 1440) + 1440) % 1440;
    if (inWindow(local)) total += entry.count;
  }
  return total;
}

// renderListNote explains a thin hour: how many stations match the local
// 2:00–3:00 hour right now, why the list is short, and — in limited mode — how
// many more the full catalog has at this hour. It deliberately does not name
// places: the on-air stations are only a slice of the catalog, so any list of
// countries would describe the sample rather than the world.
function renderListNote() {
  if (!catalog || favoritesOnly || visible.length === 0 || visible.length >= LOW_DENSITY) {
    el.listNote.hidden = true;
    return;
  }
  let text = t('low_hour', { n: visible.length });
  const fullHere = fullInWindow(limited && limited.full, new Date());
  if (catalog.variant !== 'full' && fullHere >= onAir.length + LOW_DENSITY_GAP) {
    text += ` ${t('low_hour_more', { n: fullHere - onAir.length })}`;
  }
  el.listNote.textContent = text;
  el.listNote.hidden = false;
}

function play(station) {
  if (!station) return;
  currentId = station.id;
  current = { station, minutes: localMinutes(station, new Date()) ?? 0 };
  el.audio.src = station.stream_url;
  setStatus(t('status_connecting'));
  tick(); // player, list and the rollover countdown all follow the new station
  const attempt = el.audio.play();
  if (attempt && typeof attempt.then === 'function') {
    attempt.catch((err) => {
      if (err && err.name === 'AbortError') return; // superseded by a newer play()
      setStatus(t('status_error'), 'error');
    });
  }
}

function playNext() {
  const live = visible.filter((entry) => entry.live !== false);
  if (!live.length) return;
  const index = live.findIndex((entry) => entry.station.id === currentId);
  const nextEntry = live[(index + 1) % live.length];
  play(nextEntry.station);
}

function updateMeta() {
  if (!catalog) return;
  el.storageCounts.textContent = t('stored_counts', {
    favorites: t('count_favorites', { n: favorites.size }),
    failing: t('count_failing', { n: failing.size }),
    hidden: t('count_hidden', { n: hidden.size }),
  });

  renderCatalogScope();
}

// renderBoundary drives the countdown and the rollover banner.
function renderBoundary(now, cache) {
  const at = nextEventAt(now, cache);
  const minutes = at === null ? null : Math.max(0, Math.ceil((at - now.getTime()) / 60_000));

  el.boundary.hidden = minutes === null;
  if (minutes !== null) {
    el.boundary.textContent =
      minutes <= 0 ? t('updates_now') : t('updates_in', { n: minutes });
    el.boundary.classList.toggle('is-soon', minutes <= WARN_MINUTES);
  }

  if (now.getTime() < noticeUntil) {
    el.notice.textContent = noticeText;
    el.notice.hidden = false;
    return;
  }
  if (minutes !== null && minutes <= WARN_MINUTES) {
    el.notice.textContent =
      minutes <= 0 ? t('notify_updating_now') : t('notify_updating_in', { n: minutes });
    el.notice.hidden = false;
    return;
  }
  el.notice.hidden = true;
}

// scheduleBoundary fires tick() exactly when the next change lands, so the
// rollover does not have to wait for the 30 s tick.
function scheduleBoundary(now = new Date(), cache) {
  clearTimeout(boundaryTimer);
  const at = nextEventAt(now, cache);
  if (at === null) return;
  const delay = Math.max(250, at - Date.now() + 150);
  boundaryTimer = setTimeout(() => tick(), delay);
}

function tick() {
  if (!catalog) return;
  const now = new Date();
  const cache = new Map(); // one Intl call per timezone, shared by this tick
  onAir = computeOnAir(now, cache);

  let list = onAir;
  if (favoritesOnly && favorites.size === 0) favoritesOnly = false;
  if (favoritesOnly) list = favoritesList(now, cache);
  if (!showHidden && hidden.size > 0) list = list.filter((entry) => !hidden.has(entry.station.id));
  visible = list;

  // Clamp the page instead of resetting it: the list shifts under the reader
  // every 30 s, and jumping back to page 1 would be maddening.
  const pages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  if (page > pages) page = pages;
  pageRows = visible.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);

  if (current) {
    const minutes = localMinutes(current.station, now, cache);
    if (minutes === null || !inWindow(minutes)) {
      // The station's own clock left the 02:00–03:00 hour: stop and start fresh.
      rollover();
    } else {
      current.minutes = minutes;
    }
  }

  renderPlayer();
  renderStations();
  updateMeta();
  renderBoundary(now, cache);
  scheduleBoundary(now, cache);
}

// catalogExpired reports whether a catalog is past its expires_at.
function catalogExpired(cat, now = Date.now()) {
  const expires = cat && cat.expires_at ? Date.parse(cat.expires_at) : NaN;
  return !Number.isFinite(expires) || now >= expires;
}

// scheduleRefresh drives the next manifest check. A stored catalog is reused
// until its expires_at, so an open tab checks once a day, and the check backs
// off when the manifest is already expired: a missed rebuild must not turn an
// open tab into a download loop.
function scheduleRefresh() {
  clearTimeout(refreshTimer);
  const now = Date.now();
  const expires = limited && limited.expires_at ? Date.parse(limited.expires_at) : NaN;
  let due;
  if (!Number.isFinite(expires)) {
    due = RETRY_MS;
  } else if (expires > now) {
    due = Math.min(expires - now, MAX_REFRESH_MS);
  } else {
    due = STALE_BACKOFF_MS[Math.min(staleChecks, STALE_BACKOFF_MS.length - 1)];
  }
  refreshTimer = setTimeout(loadCatalog, Math.max(due, MIN_REFRESH_MS));
}

// useCatalog makes the given catalog the active one and points the playing
// station at its fresh record.
function useCatalog(next) {
  if (!next) return;
  catalog = next;
  if (current) {
    const updated = catalog.stations.find((station) => station.id === current.station.id);
    if (updated) current.station = updated;
  }
}

// --- stored catalogs ------------------------------------------------------

// openCatalogCache returns the Cache Storage bucket holding the catalogs, or
// null when the browser has none (insecure origin, private window, an old
// browser): every caller then falls back to the network. Failures are swallowed
// on purpose: caching is an optimisation, never a reason for the page to break.
async function openCatalogCache() {
  try {
    if (typeof caches === 'undefined') return null;
    return await caches.open(CATALOG_CACHE);
  } catch (err) {
    return null;
  }
}

// storedCatalog returns the catalog cached in this browser for url, or null.
async function storedCatalog(url) {
  const cache = await openCatalogCache();
  if (!cache) return null;
  try {
    const hit = await cache.match(url);
    if (!hit) return null;
    const data = await hit.json();
    return data && Array.isArray(data.stations) ? data : null;
  } catch (err) {
    return null;
  }
}

// storeCatalog keeps a downloaded catalog in this browser so the next page load
// does not download it again.
async function storeCatalog(url, body) {
  const cache = await openCatalogCache();
  if (!cache) return;
  try {
    await cache.put(url, new Response(body, { headers: { 'content-type': 'application/json' } }));
  } catch (err) {
    // Quota exceeded or storage blocked: the catalog still works for this page.
  }
}

// dropStoredCatalog removes one cached catalog, so going back to the limited
// one frees the ~25 MB full copy in the browser.
async function dropStoredCatalog(url) {
  const cache = await openCatalogCache();
  if (!cache) return;
  try {
    await cache.delete(url);
  } catch (err) {
    // Nothing to reclaim.
  }
}

// hasStoredCatalogs reports whether this browser holds cached catalogs, so
// "Clear saved data" still has something to do when only the cache is filled.
async function hasStoredCatalogs() {
  try {
    return typeof caches !== 'undefined' && (await caches.has(CATALOG_CACHE));
  } catch (err) {
    return false;
  }
}

// clearStoredCatalogs drops the whole bucket; "Clear saved data" calls it.
async function clearStoredCatalogs() {
  try {
    if (typeof caches !== 'undefined') await caches.delete(CATALOG_CACHE);
  } catch (err) {
    // Nothing was cached then.
  }
}

// fetchCatalog downloads one catalog file and returns the parsed data plus the
// body text, which is what goes into the browser cache. With onProgress it
// streams the body and reports the decompressed byte count, which is what the
// manifest's byte size describes: the host compresses the response, so
// Content-Length could not be used for an honest progress bar.
async function fetchCatalog(url, options = {}) {
  const { onProgress, totalBytes = 0, signal } = options;
  const response = await fetch(url, { cache: 'no-store', signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);

  let body;
  if (onProgress && response.body && totalBytes > 0) {
    const reader = response.body.getReader();
    const chunks = [];
    let read = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      chunks.push(value);
      read += value.length;
      onProgress(read, totalBytes);
    }
    const buffer = new Uint8Array(read);
    let offset = 0;
    for (const chunk of chunks) {
      buffer.set(chunk, offset);
      offset += chunk.length;
    }
    body = new TextDecoder('utf-8').decode(buffer);
  } else {
    body = await response.text();
  }
  const data = JSON.parse(body);
  if (!data || !Array.isArray(data.stations)) throw new Error('unexpected catalog shape');
  return { data, body };
}

// loadCatalog refreshes the manifest (data/catalog.json). A copy cached in this
// browser is reused until it expires, so reloading the page costs no data; once
// expired — or with nothing cached — it is fetched and stored. When the fetch
// fails, a stale cached copy is still served (marked as old) rather than
// leaving the page empty.
async function loadCatalog() {
  const stored = await storedCatalog(CATALOG_URL);
  let data = stored;
  if (!stored || catalogExpired(stored)) {
    try {
      const fresh = await fetchCatalog(CATALOG_URL);
      data = fresh.data;
      storeCatalog(CATALOG_URL, fresh.body);
    } catch (err) {
      if (!stored) {
        setCatalogStatus(t('catalog_error', { error: err.message }));
        clearTimeout(refreshTimer);
        refreshTimer = setTimeout(loadCatalog, RETRY_MS);
        return;
      }
    }
  }
  limited = data;
  if (limited.expires_at === lastExpiresAt && catalogExpired(limited)) staleChecks += 1;
  else staleChecks = 0;
  lastExpiresAt = limited.expires_at || '';
  if (!fullDownload) setCatalogStatus('');

  const wantsFull = catalogMode === 'full' && Boolean(limited.full);
  const needsFull = wantsFull && (!full || full.version !== limited.full.version);
  useCatalog(wantsFull && !needsFull ? full : limited);
  tick();
  scheduleRefresh();
  if (needsFull) await loadFullCatalog();
}

// storedCatalogMode returns 'full' only when the listener opted in; anything
// else (no key, another value, blocked storage) means the default catalog.
function storedCatalogMode() {
  try {
    const raw = localStorage.getItem(CATALOG_KEY);
    const data = raw ? JSON.parse(raw) : null;
    if (data && data.variant === 'full') return 'full';
  } catch (err) {
    // Unreadable or blocked storage: stay on the default catalog.
  }
  return 'limited';
}

// saveCatalogMode stores the opt-in. The default is the absence of the key, so
// turning the full catalog off leaves nothing behind.
function saveCatalogMode(mode) {
  try {
    if (mode === 'full') {
      localStorage.setItem(CATALOG_KEY, JSON.stringify({ variant: 'full', at: Date.now() }));
    } else {
      localStorage.removeItem(CATALOG_KEY);
    }
  } catch (err) {
    // Private mode or a full quota: the choice still applies to this page.
  }
}

// setCatalogStatus shows one line of status text, or clears it.
function setCatalogStatus(text) {
  el.catalogStatus.textContent = text;
  el.catalogStatus.hidden = !text;
}

// renderProgress drives the bar and the "x of y MB" line while the full catalog
// is streaming.
function renderProgress(read, total) {
  const mb = (bytes) => (bytes / 1_000_000).toFixed(1);
  el.catalogProgress.max = total;
  el.catalogProgress.value = Math.min(read, total);
  setCatalogStatus(`${t('full_loading')} ${t('full_progress', { read: mb(read), total: mb(total) })}`);
}

// fullSizeMB is the size quoted to the listener: the compressed size (what a CDN
// actually transfers) when the manifest has it, else the uncompressed one,
// rounded up to whole megabytes. 0 means unknown.
function fullSizeMB(info) {
  const bytes = (info && (info.gzip_bytes || info.bytes)) || 0;
  return bytes > 0 ? Math.ceil(bytes / 1_000_000) : 0;
}

// catalogKB is the compressed size of the default catalog rounded to 10 KB: the
// manifest records its own gzip_bytes. 0 means unknown.
function catalogKB(cat) {
  const bytes = (cat && cat.gzip_bytes) || 0;
  return bytes > 0 ? Math.max(1, Math.round(bytes / 10_000)) * 10 : 0;
}

// builtSuffix renders ", built <date>." for a catalog.
function builtSuffix(iso) {
  return iso ? t('catalog_meta_built', { date: new Date(iso).toLocaleString(language()) }) : '';
}

// oldSuffix notes how stale a catalog past its expires_at is.
function oldSuffix(cat) {
  if (!cat || !cat.generated_at || !catalogExpired(cat)) return '';
  const hours = Math.round((Date.now() - Date.parse(cat.generated_at)) / 3_600_000);
  return hours > 0 ? t('catalog_old', { n: hours }) : '';
}

// limitedLine is the default catalog's row in the footer chooser: size, counts
// and build date, all read from the manifest. The intro line explains that the
// list keeps only stations whose location is known.
function limitedLine(man, active) {
  const num = (value) => value.toLocaleString(language());
  const total = man.total_count || man.stations.length;
  const kb = catalogKB(man);
  return (
    t('catalog_limited', {
      size: kb ? t('catalog_size_kb', { kb }) : '',
      n: num(man.stations.length),
      total: num(total),
    }) +
    builtSuffix(man.generated_at) +
    (active ? oldSuffix(man) : '')
  );
}

// fullLine is the full catalog's row: the manifest carries everything it needs
// (size, station count), so nothing has to be downloaded to show it.
function fullLine(man, active) {
  const info = man.full;
  const num = (value) => value.toLocaleString(language());
  const mb = fullSizeMB(info);
  return (
    t('catalog_full', { size: mb ? t('catalog_size_mb', { mb }) : '', n: num(info.count) }) +
    builtSuffix(man.generated_at) +
    (active ? oldSuffix(full) : '')
  );
}

// renderCatalogScope drives the footer chooser: the row of the catalog in use is
// highlighted and its button reads "Using …", the other one offers to load it.
// While the full catalog streams, the buttons give way to the progress bar and
// the Cancel button.
function renderCatalogScope() {
  const info = limited && limited.full;
  const inFull = Boolean(catalog && catalog.variant === 'full');
  const busy = Boolean(fullDownload);

  el.catalogRowLimited.hidden = !limited;
  el.catalogRowFull.hidden = !info;
  el.catalogProgress.hidden = !busy;
  el.catalogCancel.hidden = !busy;
  el.catalogCancel.textContent = t('full_cancel');

  if (limited) {
    el.catalogRowLimited.textContent = limitedLine(limited, !inFull);
    el.catalogRowLimited.classList.toggle('is-active', !inFull);
    el.catalogRowLimited.setAttribute('aria-current', !inFull ? 'true' : 'false');
  }
  if (info) {
    el.catalogRowFull.textContent = fullLine(limited, inFull);
    el.catalogRowFull.classList.toggle('is-active', inFull);
    el.catalogRowFull.setAttribute('aria-current', inFull ? 'true' : 'false');
  }

  const showActions = Boolean(info) && !busy;
  el.catalogToggleLimited.hidden = !showActions;
  el.catalogToggleFull.hidden = !showActions;
  if (!showActions) return;

  el.catalogToggleLimited.disabled = !inFull;
  el.catalogToggleLimited.classList.toggle('is-active', !inFull);
  el.catalogToggleLimited.textContent = inFull ? t('limited_load') : t('limited_using');

  el.catalogToggleFull.disabled = inFull;
  el.catalogToggleFull.classList.toggle('is-active', inFull);
  el.catalogToggleFull.textContent = inFull ? t('full_using') : t('full_load');
}

// activateFull makes a loaded full catalog the active one and remembers the
// choice.
function activateFull(data) {
  full = data;
  catalogMode = 'full';
  saveCatalogMode('full');
  setCatalogStatus('');
  useCatalog(full);
  tick();
  scheduleRefresh();
  renderCatalogScope();
}

// loadFullCatalog switches to the full catalog without downloading anything when
// an unexpired copy is already in memory or in this browser's cache, and
// otherwise streams it with a progress bar. With confirm it asks first, which is
// what the button does: a copy already held needs no warning.
async function loadFullCatalog(options = {}) {
  if (fullDownload) return;
  const info = limited && limited.full;
  if (!info) {
    setCatalogStatus(t('full_unavailable'));
    return;
  }

  if (full && full.version === info.version) {
    activateFull(full);
    return;
  }
  const stored = await storedCatalog(FULL_CATALOG_URL);
  if (stored && stored.version === info.version) {
    activateFull(stored);
    return;
  }

  if (options.confirm && !window.confirm(t('full_load_confirm', { mb: fullSizeMB(info) }))) {
    return;
  }

  const controller = new AbortController();
  fullDownload = controller;
  el.catalogProgress.max = info.bytes || 1;
  el.catalogProgress.value = 0;
  renderCatalogScope();
  setCatalogStatus(t('full_loading'));
  try {
    const fresh = await fetchCatalog(FULL_CATALOG_URL, {
      signal: controller.signal,
      totalBytes: info.bytes || 0,
      onProgress: renderProgress,
    });
    storeCatalog(FULL_CATALOG_URL, fresh.body);
    activateFull(fresh.data);
  } catch (err) {
    if (err && err.name === 'AbortError') {
      setCatalogStatus('');
    } else if (err && /HTTP 404/.test(err.message)) {
      setCatalogStatus(t('full_unavailable'));
    } else {
      setCatalogStatus(t('full_error', { error: err.message }));
    }
  } finally {
    fullDownload = null;
    renderCatalogScope();
  }
}

// useLimitedCatalog is the way back: instant, no network, the opt-in is
// forgotten and the cached full copy is dropped so the browser gets the space
// back.
function useLimitedCatalog() {
  catalogMode = 'limited';
  saveCatalogMode('limited');
  setCatalogStatus('');
  useCatalog(limited);
  tick();
  scheduleRefresh();
  dropStoredCatalog(FULL_CATALOG_URL);
}

// --- language -------------------------------------------------------------

// storedLanguage reads the explicit choice, or null when none was stored.
function storedLanguage() {
  try {
    const raw = localStorage.getItem(LANGUAGE_KEY);
    const data = raw ? JSON.parse(raw) : null;
    if (data && isSupported(data.code)) return data.code;
  } catch (err) {
    // Unreadable or blocked storage: treat it as "no choice stored".
  }
  return null;
}

// loadLanguage prefers an explicit choice stored in this browser and otherwise
// asks the browser's own preference list.
function loadLanguage() {
  return storedLanguage() ?? detectLanguage(navigator.languages ?? [navigator.language]);
}

function saveLanguage(code) {
  try {
    localStorage.setItem(LANGUAGE_KEY, JSON.stringify({ code, at: Date.now() }));
  } catch (err) {
    // Private mode or a full quota: the choice simply does not persist.
  }
}

// flagPath points at the tiny SVG for a language; the files live next to the
// script so the page needs nothing from a CDN.
function flagPath(code) {
  return `assets/flags/${code}.svg`;
}

// buildLanguageList fills the listbox once. A native <select> cannot show a
// flag per option, so this is a small ARIA listbox instead.
function buildLanguageList() {
  el.langList.replaceChildren();
  for (const entry of LANGUAGES) {
    const item = document.createElement('li');
    item.className = 'lang-option';
    item.id = `lang-option-${entry.code}`;
    item.setAttribute('role', 'option');
    item.setAttribute('aria-selected', 'false');
    item.tabIndex = -1;
    item.dataset.code = entry.code;

    const flag = document.createElement('img');
    flag.className = 'flag';
    flag.src = flagPath(entry.code);
    flag.alt = '';
    flag.width = 20;
    flag.height = 14;

    const label = document.createElement('span');
    label.textContent = entry.name;

    item.append(flag, label);
    item.addEventListener('click', () => chooseLanguage(entry.code));
    el.langList.append(item);
  }
}

// updateLanguageControls mirrors the active language into the button and the
// option list.
function updateLanguageControls() {
  const active = language();
  const entry = LANGUAGES.find((item) => item.code === active) || LANGUAGES[0];
  el.langFlag.src = flagPath(entry.code);
  el.langName.textContent = entry.name;
  for (const option of el.langList.querySelectorAll('[role="option"]')) {
    option.setAttribute('aria-selected', option.dataset.code === active ? 'true' : 'false');
  }
}

function setLanguageMenu(open) {
  el.langList.hidden = !open;
  el.langButton.setAttribute('aria-expanded', open ? 'true' : 'false');
  if (!open) return;
  const selected = el.langList.querySelector('[aria-selected="true"]') || el.langList.firstElementChild;
  if (selected) selected.focus();
}

function chooseLanguage(code) {
  setLanguage(code);
  saveLanguage(language());
  setLanguageMenu(false);
  updateLanguageControls();
  applyLanguage();
  tick();
  el.langButton.focus();
}

el.langButton.addEventListener('click', () => {
  setLanguageMenu(el.langList.hidden);
});

el.langButton.addEventListener('keydown', (event) => {
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault();
    setLanguageMenu(true);
  }
});

el.langList.addEventListener('keydown', (event) => {
  const options = [...el.langList.querySelectorAll('[role="option"]')];
  const index = options.indexOf(document.activeElement);
  const move = (next) => {
    event.preventDefault();
    options[(next + options.length) % options.length].focus();
  };
  if (event.key === 'ArrowDown') move(index + 1);
  else if (event.key === 'ArrowUp') move(index - 1);
  else if (event.key === 'Home') move(0);
  else if (event.key === 'End') move(options.length - 1);
  else if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    if (index >= 0) chooseLanguage(options[index].dataset.code);
  } else if (event.key === 'Escape' || event.key === 'Tab') {
    setLanguageMenu(false);
    el.langButton.focus();
  }
});

document.addEventListener('click', (event) => {
  if (el.langList.hidden) return;
  if (el.lang.contains(event.target)) return;
  setLanguageMenu(false);
});

// renderCredit wraps the translated sentence around the existing Radio Browser
// link, which stays in index.html: no URL literal ends up in this script.
function renderCredit() {
  const link = document.getElementById('credit-link');
  if (!link) return;
  const fragment = document.createDocumentFragment();
  t('credit')
    .split('{site}')
    .forEach((part, index) => {
      if (index > 0) fragment.append(link);
      if (part) fragment.append(document.createTextNode(part));
    });
  el.credit.replaceChildren(fragment);
}

function applyLanguage() {
  translateDocument();
  renderCredit();
  updateLanguageControls();
}

el.next.addEventListener('click', playNext);

el.hiddenToggle.addEventListener('click', () => {
  showHidden = !showHidden;
  tick();
});

el.favToggle.addEventListener('click', () => {
  favoritesOnly = !favoritesOnly;
  page = 1; // a different list deserves its first page
  tick();
});

el.catalogToggleLimited.addEventListener('click', () => {
  if (fullDownload) return;
  if (catalog && catalog.variant === 'full') useLimitedCatalog();
});

el.catalogToggleFull.addEventListener('click', () => {
  if (fullDownload) return;
  if (catalog && catalog.variant === 'full') return; // already using it
  loadFullCatalog({ confirm: true });
});

el.catalogCancel.addEventListener('click', () => {
  if (fullDownload) fullDownload.abort();
});

el.pagePrev.addEventListener('click', () => {
  if (page <= 1) return;
  page -= 1;
  tick();
  if (el.listHead) el.listHead.scrollIntoView({ block: 'start', behavior: 'smooth' });
});

el.pageNext.addEventListener('click', () => {
  const pages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  if (page >= pages) return;
  page += 1;
  tick();
  if (el.listHead) el.listHead.scrollIntoView({ block: 'start', behavior: 'smooth' });
});

el.nowFav.addEventListener('click', () => {
  if (current) toggleFavorite(current.station.id);
});

// clearEverything removes everything this page keeps in the browser: the three
// station lists, the language preference, the catalog choice and the catalogs
// held in Cache Storage for offline/slow reloads.
function clearEverything() {
  favorites = new Map();
  failing = new Map();
  hidden = new Set();
  showHidden = false;
  favoritesOnly = false;
  catalogMode = 'limited';
  full = null;
  try {
    for (const key of [HIDDEN_KEY, FAILING_KEY, FAVORITES_KEY, LANGUAGE_KEY, CATALOG_KEY]) {
      localStorage.removeItem(key);
    }
  } catch (err) {
    // Blocked storage: the in-memory state above is still cleared for this page.
  }
  clearStoredCatalogs();
  setLanguage(detectLanguage(navigator.languages ?? [navigator.language]));
  applyLanguage();
  useCatalog(limited);
  setCatalogStatus('');
  page = 1;
  tick();
  scheduleRefresh();
}

el.clearStorage.addEventListener('click', async () => {
  const nothingLocal =
    favorites.size === 0 &&
    failing.size === 0 &&
    hidden.size === 0 &&
    storedLanguage() === null &&
    catalogMode !== 'full';
  if (nothingLocal && !(await hasStoredCatalogs())) return;
  if (!window.confirm(t('confirm_clear'))) return;
  clearEverything();
});

el.audio.addEventListener('playing', () => {
  setStatus(t('status_on_air'), 'ok');
  // A stream that starts playing clears a local failing mark: the retry worked.
  if (current && failing.has(current.station.id)) {
    clearFailing(current.station.id);
  }
});
el.audio.addEventListener('waiting', () => setStatus(t('status_buffering')));
el.audio.addEventListener('stalled', () => setStatus(t('status_stalled'), 'error'));
el.audio.addEventListener('error', () => {
  setStatus(t('status_error'), 'error');
  // A failed retry counts as a fresh failure: back to red, timestamp updated.
  if (current && failing.has(current.station.id)) {
    markFailing(current.station.id);
  }
});

setInterval(() => {
  if (catalog) tick();
}, TICK_MS);

document.addEventListener('visibilitychange', () => {
  if (document.visibilityState !== 'visible' || !catalog) return;
  if (catalogExpired(limited || catalog) && !fullDownload) loadCatalog();
  else tick();
});

setLanguage(loadLanguage());
buildLanguageList();
applyLanguage();

loadCatalog();

