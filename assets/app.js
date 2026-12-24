// 2amradio frontend. Vanilla ES module, no build step.
//
// Reads data/catalog.json (produced by cmd/indexer), works out which stations
// are near 2:00 AM local time right now, and plays the chosen stream in an
// <audio> element. Refreshes are driven by the catalog's own expires_at.

const CATALOG_URL = 'data/catalog.json';
// A station is listed only while its own local time is inside the 02:00–03:00
// hour: 01:46 is too early, 03:00 is already over.
const WINDOW_START_MINUTES = 2 * 60;
const WINDOW_END_MINUTES = 3 * 60;
const MAX_LISTED = 40;
const TICK_MS = 30_000;
const MIN_REFRESH_MS = 60_000;
const RETRY_MS = 60_000;
// Both lists live in this browser only: no account, no request, nothing shared.
const HIDDEN_KEY = '2amradio.hidden';
const FAILING_KEY = '2amradio.failing';
// A station you marked as failing stays red for this long, then turns amber and
// suggests a retry. It is never forgotten on its own.
const FAILING_FRESH_MS = 48 * 60 * 60 * 1000;

const el = {
  player: document.getElementById('player'),
  nowTime: document.getElementById('now-time'),
  nowName: document.getElementById('now-name'),
  nowMeta: document.getElementById('now-meta'),
  nowFlag: document.getElementById('now-flag'),
  audio: document.getElementById('audio'),
  status: document.getElementById('status'),
  next: document.getElementById('next'),
  list: document.getElementById('stations'),
  count: document.getElementById('count'),
  hiddenToggle: document.getElementById('hidden-toggle'),
  empty: document.getElementById('empty'),
  meta: document.getElementById('catalog-meta'),
};

let catalog = null;
let onAir = []; // every station in its 02:00–03:00 hour
let visible = []; // onAir minus the stations hidden in this browser
let currentId = null;
let current = null; // { station, minutes }
let refreshTimer = null;
let hidden = loadHidden(); // station ids hidden in this browser only
let failing = loadFailing(); // station id -> epoch ms of the last failure mark
let showHidden = false;
const emptyText = el.empty.textContent;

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
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 48) return `${hours} h ago`;
  const days = Math.floor(hours / 24);
  return `${days} days ago`;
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
      ? `Failed ${formatAge(at, now)} — you can retry when you like.`
      : `Failing — you marked this ${formatAge(at, now)}.`,
  };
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

  const flag = failingFlag(current.station.id);
  el.nowFlag.hidden = flag === null;
  if (flag) {
    el.nowFlag.textContent = flag.text;
    el.nowFlag.classList.toggle('is-aged', flag.aged);
  }
}

function renderStations() {
  el.list.replaceChildren();

  el.count.textContent = visible.length ? `${visible.length} at 2 AM` : '';
  el.hiddenToggle.hidden = hidden.size === 0;
  el.hiddenToggle.textContent = showHidden ? `Hide ${hidden.size} hidden` : `Show ${hidden.size} hidden`;

  if (visible.length === 0 && onAir.length > 0) {
    el.empty.textContent = 'Every station in this hour is hidden — use the button above to show them.';
  } else {
    el.empty.textContent = emptyText;
  }
  el.empty.hidden = visible.length > 0;

  for (const entry of visible) {
    const item = document.createElement('li');
    item.className = 'station';
    const isCurrent = entry.station.id === currentId;
    if (isCurrent) item.classList.add('is-current');

    const time = document.createElement('span');
    time.className = 'station-time';
    time.textContent = formatClock(entry.minutes);
    if (entry.station.timezone) time.title = entry.station.timezone;

    const body = document.createElement('div');
    body.className = 'station-body';
    const name = document.createElement('p');
    name.className = 'station-name';
    name.textContent = entry.station.name;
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
        dismiss.textContent = 'Dismiss';
        dismiss.title = 'Remove this mark';
        dismiss.addEventListener('click', () => clearFailing(entry.station.id));
        box.append(' ', dismiss);
      }
      body.append(box);
    }

    const actions = document.createElement('div');
    actions.className = 'station-actions';

    const playButton = document.createElement('button');
    playButton.type = 'button';
    playButton.className = 'station-play';
    playButton.textContent = isCurrent ? 'Playing' : 'Play';
    playButton.addEventListener('click', () => play(entry.station));
    actions.append(playButton);

    // "Failing" marks the station in this browser; once marked the button turns
    // into "Retry", which clears the mark when the stream actually starts.
    const markButton = document.createElement('button');
    markButton.type = 'button';
    markButton.className = 'station-failing';
    if (flag) {
      markButton.textContent = 'Retry';
      markButton.title = 'Try this station again — a successful start clears the mark';
      markButton.addEventListener('click', () => play(entry.station));
    } else {
      markButton.textContent = 'Failing';
      markButton.title = 'Mark this station as failing (kept in this browser only)';
      markButton.addEventListener('click', () => markFailing(entry.station.id));
    }
    actions.append(markButton);

    const hideButton = document.createElement('button');
    hideButton.type = 'button';
    hideButton.className = 'station-hide';
    hideButton.textContent = hidden.has(entry.station.id) ? 'Unhide' : 'Hide';
    hideButton.title = 'Hide in this browser only';
    hideButton.addEventListener('click', () => toggleHidden(entry.station.id));
    actions.append(hideButton);

    item.append(time, body, actions);
    el.list.append(item);
  }
}

function play(station) {
  if (!station) return;
  currentId = station.id;
  current = { station, minutes: localMinutes(station, new Date()) ?? 0 };
  renderPlayer();
  renderStations();

  el.audio.src = station.stream_url;
  setStatus('Connecting…');
  const attempt = el.audio.play();
  if (attempt && typeof attempt.then === 'function') {
    attempt.catch(() => {
      setStatus('Playback was blocked — press play in the player above.', 'error');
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
  const generated = catalog.generated_at ? new Date(catalog.generated_at).toLocaleString() : 'unknown';
  const skipped = catalog.stations.length - withZone;
  el.meta.textContent =
    `${catalog.stations.length} stations in the catalog` +
    (skipped ? ` (${skipped} without a usable timezone)` : '') +
    `, built ${generated}.`;
}

function tick() {
  if (!catalog) return;
  const now = new Date();
  onAir = computeOnAir(now);
  visible = showHidden || hidden.size === 0 ? onAir : onAir.filter((entry) => !hidden.has(entry.station.id));
  if (current) {
    const minutes = localMinutes(current.station, now);
    if (minutes !== null) current.minutes = minutes;
  }
  renderPlayer();
  renderStations();
  updateMeta();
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
    el.meta.textContent = `Could not load the catalog (${err.message}). Retrying shortly…`;
    clearTimeout(refreshTimer);
    refreshTimer = setTimeout(loadCatalog, RETRY_MS);
  }
}

el.next.addEventListener('click', playNext);

el.hiddenToggle.addEventListener('click', () => {
  showHidden = !showHidden;
  tick();
});

el.audio.addEventListener('playing', () => {
  setStatus('On air.', 'ok');
  // A stream that starts playing clears a local failing mark: the retry worked.
  if (current && failing.has(current.station.id)) {
    clearFailing(current.station.id);
  }
});
el.audio.addEventListener('waiting', () => setStatus('Buffering…'));
el.audio.addEventListener('stalled', () => setStatus('The stream stalled — try another station.', 'error'));
el.audio.addEventListener('error', () => {
  setStatus('That stream could not be played. Try another station.', 'error');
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

loadCatalog();

