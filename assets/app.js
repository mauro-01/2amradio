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

const CATALOG_URL = 'data/catalog.json';
// A station is listed only while its own local time is inside the 02:00–03:00
// hour: 01:46 is too early, 03:00 is already over.
const WINDOW_START_MINUTES = 2 * 60;
const WINDOW_END_MINUTES = 3 * 60;
const MAX_LISTED = 40;
const TICK_MS = 30_000;
const MIN_REFRESH_MS = 60_000;
const RETRY_MS = 60_000;
// All of these lists live in this browser only: no account, no request, nothing
// shared.
const HIDDEN_KEY = '2amradio.hidden';
const FAILING_KEY = '2amradio.failing';
const FAVORITES_KEY = '2amradio.favorites';
// The chosen language and the autoplay setting are the same kind of preference:
// one small JSON object in this browser, never on a server.
const LANGUAGE_KEY = '2amradio.lang';
// Opt-in only: nothing plays until the listener ticks Autoplay, and unticking
// it means no autoplay on any later visit.
const AUTOPLAY_KEY = '2amradio.autoplay';
// A station you marked as failing stays red for this long, then turns amber and
// suggests a retry. It is never forgotten on its own.
const FAILING_FRESH_MS = 48 * 60 * 60 * 1000;
// The rollover banner appears this many minutes before the next list change.
const WARN_MINUTES = 5;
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
  notice: document.getElementById('notice'),
  empty: document.getElementById('empty'),
  meta: document.getElementById('catalog-meta'),
  storageCounts: document.getElementById('storage-counts'),
  clearStorage: document.getElementById('clear-storage'),
  lang: document.getElementById('lang'),
  credit: document.getElementById('credit'),
  autoplay: document.getElementById('autoplay'),
  autoplayCta: document.getElementById('autoplay-cta'),
  autoplayStart: document.getElementById('autoplay-start'),
};

let catalog = null;
let onAir = []; // every station in its 02:00–03:00 hour
let visible = []; // onAir minus the stations hidden/filtered in this browser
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
let autoplayEnabled = loadAutoplay(); // off until the listener ticks the box
let autoplayBlocked = false; // this page load needs a click before sound is allowed
let lastAutoId = null; // do not repeat the same random pick twice in a row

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
// null when the browser cannot work it out.
function localMinutes(station, now) {
  if (station.timezone) {
    try {
      let hour = 0;
      let minute = 0;
      for (const part of formatterFor(station.timezone).formatToParts(now)) {
        if (part.type === 'hour') hour = Number(part.value);
        else if (part.type === 'minute') minute = Number(part.value);
      }
      if (Number.isFinite(hour) && Number.isFinite(minute)) return hour * 60 + minute;
    } catch (err) {
      // Unknown zone in this browser: fall back to the stored offset below.
    }
  }
  if (typeof station.utc_offset_minutes === 'number') {
    const shifted = new Date(now.getTime() + station.utc_offset_minutes * 60_000);
    return shifted.getUTCHours() * 60 + shifted.getUTCMinutes();
  }
  return null;
}

function formatClock(minutes) {
  const hour = Math.floor(minutes / 60) % 24;
  const minute = minutes % 60;
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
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
function nextListChange(now) {
  if (!catalog) return null;
  let best = null;
  for (const station of catalog.stations) {
    const minutes = localMinutes(station, now);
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
function nextEventAt(now) {
  const listAt = nextListChange(now);
  let rolloverAt = null;
  if (current) {
    const minutes = localMinutes(current.station, now);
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

function computeOnAir(now) {
  const candidates = [];
  for (const station of catalog.stations) {
    const minutes = localMinutes(station, now);
    if (minutes === null) continue; // station without a usable timezone
    if (!inWindow(minutes)) continue; // only the 02:00–03:00 local hour
    candidates.push({ station, minutes });
  }
  candidates.sort((a, b) => {
    // Favorites first, so a low-click favorite is never cut by MAX_LISTED.
    const favA = favorites.has(a.station.id) ? 1 : 0;
    const favB = favorites.has(b.station.id) ? 1 : 0;
    if (favA !== favB) return favB - favA;
    const clicks = (b.station.clicks || 0) - (a.station.clicks || 0);
    if (clicks !== 0) return clicks;
    if (a.minutes !== b.minutes) return a.minutes - b.minutes;
    return a.station.name.localeCompare(b.station.name);
  });
  return candidates.slice(0, MAX_LISTED);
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
  el.nowTime.textContent = formatClock(current.minutes);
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

function renderStations() {
  el.list.replaceChildren();

  el.count.textContent = visible.length ? t('at_two_am', { n: visible.length }) : '';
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

  for (const entry of visible) {
    const item = document.createElement('li');
    item.className = 'station';
    const isCurrent = entry.station.id === currentId;
    const isFavorite = favorites.has(entry.station.id);
    if (isCurrent) item.classList.add('is-current');
    if (isFavorite) item.classList.add('is-favorite');

    const time = document.createElement('span');
    time.className = 'station-time';
    time.textContent = formatClock(entry.minutes);
    if (entry.station.timezone) time.title = entry.station.timezone;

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

    // A station you marked as failing is flagged, never removed or reordered.
    const flag = failingFlag(entry.station.id);
    if (flag) {
      item.classList.add('is-flagged');
      const box = document.createElement('p');
      box.className = flag.aged ? 'flag is-aged' : 'flag';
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
}

// loadAutoplay reads the opt-in flag; anything unreadable means "off".
function loadAutoplay() {
  try {
    const raw = localStorage.getItem(AUTOPLAY_KEY);
    const data = raw ? JSON.parse(raw) : null;
    return Boolean(data && data.enabled);
  } catch (err) {
    return false;
  }
}

function saveAutoplay() {
  try {
    localStorage.setItem(
      AUTOPLAY_KEY,
      JSON.stringify({ enabled: autoplayEnabled, at: Date.now() }),
    );
  } catch (err) {
    // Private mode or a full quota: the setting simply does not persist.
  }
}

// pickRandomStation chooses from what is on screen right now, skipping stations
// the listener marked as failing (unless that is all there is) and avoiding an
// immediate repeat of the previous pick.
function pickRandomStation() {
  const fresh = visible.filter((entry) => !failing.has(entry.station.id));
  const pool = fresh.length ? fresh : visible;
  const notLast = pool.filter((entry) => entry.station.id !== lastAutoId);
  const choices = notLast.length ? notLast : pool;
  if (!choices.length) return null;
  return choices[Math.floor(Math.random() * choices.length)].station;
}

function setAutoplayBlocked(blocked) {
  autoplayBlocked = blocked;
  el.autoplayCta.hidden = !blocked;
}

// maybeAutoplay is the whole autoplay rule: only when the listener opted in,
// and only while nothing is playing. Browsers refuse sound without a gesture,
// so the attempt may end in the "press start" card instead of audio.
function maybeAutoplay() {
  if (!autoplayEnabled || current || autoplayBlocked || !visible.length) return;
  const station = pickRandomStation();
  if (!station) return;
  lastAutoId = station.id;
  play(station);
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
      if (err && err.name === 'NotAllowedError') {
        // The browser wants a gesture first: offer the card with Start.
        setStatus('');
        setAutoplayBlocked(true);
        return;
      }
      setStatus(t('status_error'), 'error');
    });
  }
}

function playNext() {
  if (!visible.length) return;
  const index = visible.findIndex((entry) => entry.station.id === currentId);
  const nextEntry = visible[(index + 1) % visible.length];
  play(nextEntry.station);
}

function updateMeta() {
  if (!catalog) return;
  let withZone = 0;
  for (const station of catalog.stations) {
    if (station.timezone || typeof station.utc_offset_minutes === 'number') withZone++;
  }
  const built = catalog.generated_at
    ? t('catalog_meta_built', {
        date: new Date(catalog.generated_at).toLocaleString(language()),
      })
    : '';
  const skipped = catalog.stations.length - withZone;
  el.meta.textContent =
    t('catalog_meta', { n: catalog.stations.length }) +
    (skipped ? t('catalog_meta_skipped', { n: skipped }) : '') +
    built;

  el.storageCounts.textContent = t('stored_counts', {
    favorites: t('count_favorites', { n: favorites.size }),
    failing: t('count_failing', { n: failing.size }),
    hidden: t('count_hidden', { n: hidden.size }),
  });
}

// renderBoundary drives the countdown and the rollover banner.
function renderBoundary(now) {
  const at = nextEventAt(now);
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
function scheduleBoundary(now = new Date()) {
  clearTimeout(boundaryTimer);
  const at = nextEventAt(now);
  if (at === null) return;
  const delay = Math.max(250, at - Date.now() + 150);
  boundaryTimer = setTimeout(() => tick(), delay);
}

function tick() {
  if (!catalog) return;
  const now = new Date();
  onAir = computeOnAir(now);

  let list = onAir;
  if (favoritesOnly && favorites.size === 0) favoritesOnly = false;
  if (favoritesOnly) list = list.filter((entry) => favorites.has(entry.station.id));
  if (!showHidden && hidden.size > 0) list = list.filter((entry) => !hidden.has(entry.station.id));
  visible = list;

  if (current) {
    const minutes = localMinutes(current.station, now);
    if (minutes === null || !inWindow(minutes)) {
      // The station's own clock left the 02:00–03:00 hour: stop and start fresh.
      rollover();
    } else {
      current.minutes = minutes;
    }
  }

  // Opted-in listeners get a random station on arrival and again whenever the
  // list rolls over; with the box unticked this does nothing at all.
  maybeAutoplay();

  renderPlayer();
  renderStations();
  updateMeta();
  renderBoundary(now);
  scheduleBoundary(now);
}

// scheduleRefresh follows the catalog's expires_at instead of assuming when
// the indexer runs.
function scheduleRefresh() {
  clearTimeout(refreshTimer);
  const expires = catalog && catalog.expires_at ? Date.parse(catalog.expires_at) : NaN;
  const due = Number.isFinite(expires) ? Math.max(expires - Date.now(), MIN_REFRESH_MS) : RETRY_MS;
  refreshTimer = setTimeout(loadCatalog, due);
}

async function loadCatalog() {
  try {
    const response = await fetch(CATALOG_URL, { cache: 'no-store' });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const data = await response.json();
    if (!data || !Array.isArray(data.stations)) throw new Error('unexpected catalog shape');

    catalog = data;
    if (current) {
      const updated = catalog.stations.find((station) => station.id === current.station.id);
      if (updated) current.station = updated;
    }
    tick();
    scheduleRefresh();
  } catch (err) {
    el.meta.textContent = t('catalog_error', { error: err.message });
    clearTimeout(refreshTimer);
    refreshTimer = setTimeout(loadCatalog, RETRY_MS);
  }
}

// --- language -------------------------------------------------------------

// loadLanguage prefers an explicit choice stored in this browser and otherwise
// asks the browser's own preference list.
function loadLanguage() {
  try {
    const raw = localStorage.getItem(LANGUAGE_KEY);
    const data = raw ? JSON.parse(raw) : null;
    if (data && isSupported(data.code)) return data.code;
  } catch (err) {
    // Unreadable or blocked storage: fall through to the browser language.
  }
  return detectLanguage(navigator.languages ?? [navigator.language]);
}

function saveLanguage(code) {
  try {
    localStorage.setItem(LANGUAGE_KEY, JSON.stringify({ code, at: Date.now() }));
  } catch (err) {
    // Private mode or a full quota: the choice simply does not persist.
  }
}

function buildLanguageSelect() {
  el.lang.replaceChildren();
  for (const entry of LANGUAGES) {
    const option = document.createElement('option');
    option.value = entry.code;
    option.textContent = `${entry.flag} ${entry.name}`;
    el.lang.append(option);
  }
  el.lang.value = language();
}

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
  if (el.lang.value !== language()) el.lang.value = language();
}

el.lang.addEventListener('change', () => {
  setLanguage(el.lang.value);
  saveLanguage(language());
  applyLanguage();
  tick();
});

// --- autoplay -------------------------------------------------------------

el.autoplay.addEventListener('change', () => {
  autoplayEnabled = el.autoplay.checked;
  saveAutoplay();
  setAutoplayBlocked(false);
  if (!autoplayEnabled) return; // unticked: never autoplay, here or later
  // Ticking the box is itself a gesture, so this pick starts straight away.
  maybeAutoplay();
});

el.autoplayStart.addEventListener('click', () => {
  if (current) {
    play(current.station); // retry the station that was blocked
    return;
  }
  const station = pickRandomStation();
  if (station) {
    lastAutoId = station.id;
    play(station);
  }
});

el.next.addEventListener('click', playNext);

el.hiddenToggle.addEventListener('click', () => {
  showHidden = !showHidden;
  tick();
});

el.favToggle.addEventListener('click', () => {
  favoritesOnly = !favoritesOnly;
  tick();
});

el.nowFav.addEventListener('click', () => {
  if (current) toggleFavorite(current.station.id);
});

el.clearStorage.addEventListener('click', () => {
  const total = favorites.size + failing.size + hidden.size;
  if (total === 0) return;
  if (!window.confirm(t('confirm_clear', { n: total }))) return;
  favorites = new Map();
  failing = new Map();
  hidden = new Set();
  saveFavorites();
  saveFailing();
  saveHidden();
  showHidden = false;
  favoritesOnly = false;
  tick();
});

el.audio.addEventListener('playing', () => {
  setStatus(t('status_on_air'), 'ok');
  setAutoplayBlocked(false); // sound is flowing, the start card can go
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
  const expires = Date.parse(catalog.expires_at || '');
  if (!Number.isFinite(expires) || Date.now() >= expires) loadCatalog();
  else tick();
});

setLanguage(loadLanguage());
buildLanguageSelect();
applyLanguage();
el.autoplay.checked = autoplayEnabled;

loadCatalog();

