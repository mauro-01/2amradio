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

const el = {
  player: document.getElementById('player'),
  nowTime: document.getElementById('now-time'),
  nowName: document.getElementById('now-name'),
  nowMeta: document.getElementById('now-meta'),
  audio: document.getElementById('audio'),
  status: document.getElementById('status'),
  next: document.getElementById('next'),
  list: document.getElementById('stations'),
  count: document.getElementById('count'),
  empty: document.getElementById('empty'),
  meta: document.getElementById('catalog-meta'),
};

let catalog = null;
let onAir = [];
let currentId = null;
let current = null; // { station, minutes }
let refreshTimer = null;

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
}

function renderStations() {
  el.list.replaceChildren();
  el.count.textContent = onAir.length ? `${onAir.length} at 2 AM` : '';
  el.empty.hidden = onAir.length > 0;

  for (const entry of onAir) {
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

    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'station-play';
    button.textContent = isCurrent ? 'Playing' : 'Play';
    button.addEventListener('click', () => play(entry.station));

    item.append(time, body, button);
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
  if (!onAir.length) return;
  const index = onAir.findIndex((entry) => entry.station.id === currentId);
  const nextEntry = onAir[(index + 1) % onAir.length];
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

el.audio.addEventListener('playing', () => setStatus('On air.', 'ok'));
el.audio.addEventListener('waiting', () => setStatus('Buffering…'));
el.audio.addEventListener('stalled', () => setStatus('The stream stalled — try another station.', 'error'));
el.audio.addEventListener('error', () => {
  setStatus('That stream could not be played. Try another station.', 'error');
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

