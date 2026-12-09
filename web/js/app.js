import { clearPendingRunKey, getPendingRunKey, readLocalState, saveRun, saveSnapshot } from "./database.js";
import { isAuthRedirectHash, routeFromHash } from "./routes.js";
import { deriveStatus } from "./status.js";
import { normalizeRecord, safeExternalURL, spotifyPlaylistURLs, weeklySelection } from "./records.js";
import { initializeTheme } from "./theme.js";

const config = globalThis.APP_CONFIG || {};
const apiBaseUrl = String(config.apiBaseUrl || "").replace(/\/+$/, "");
const snapshotBaseUrl = String(config.snapshotBaseUrl || "").replace(/\/+$/, "");
const freshnessMs = 24 * 60 * 60 * 1000;
const app = document.querySelector("#page-content");
const playlistControls = document.querySelector("#playlist-controls");
const spotifyPreview = document.querySelector("#spotify-preview");
const statusLabel = document.querySelector("#status-label");
const statusMenu = document.querySelector("#sync-menu");
const syncDetails = document.querySelector("#sync-details");
const syncButton = document.querySelector("#sync-now");

const state = {
  snapshot: null,
  meta: null,
  run: null,
  route: routeFromHash(location.hash),
  query: "",
  remoteRecords: null,
  loadingSearch: false,
  searchError: "",
  storageError: "",
  syncError: "",
  syncing: false,
  saved: false,
  authLoading: false,
  authReady: false,
  authAccount: null,
  authError: "",
  runError: "",
  creatingTarget: ""
};
let selectedRecord;
let syncInFlight;
let pollInFlight;
let pollingRunId;
let latestInFlight;
let authModule;
let authInFlight;
let searchController;

function prettyDate(value) {
  if (!value) return "unknown";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? "unknown" : parsed.toLocaleString();
}

function validPlaylistRun(run) {
  return Boolean(run && /^[0-9a-f]{32}$/.test(run.runId || "") &&
    ["test", "prod"].includes(run.target) &&
    ["queued", "running", "succeeded", "failed"].includes(run.status) &&
    Number.isFinite(Date.parse(run.queuedAt)));
}

function makeElement(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text !== undefined) element.textContent = text;
  return element;
}

function currentStatus() {
  return deriveStatus({
    online: navigator.onLine,
    hasData: Boolean(state.snapshot),
    saved: state.saved,
    verifiedAt: state.meta?.verifiedAt,
    syncing: state.syncing,
    error: Boolean(state.syncError),
    storageError: Boolean(state.storageError),
    now: Date.now(),
    freshnessMs
  });
}

function updateStatus() {
  const status = currentStatus();
  statusLabel.textContent = status.label;
  statusMenu.dataset.state = status.state;
  const sourceTime = state.snapshot?.sourceCrawledAt;
  const checkedAt = state.meta?.verifiedAt;
  const details = [];
  if (sourceTime) details.push(`Highlights published ${prettyDate(sourceTime)}.`);
  details.push(checkedAt ? `Last successful check ${prettyDate(checkedAt)}.` : "No successful shared-data check on this device yet.");
  if (!state.saved && state.snapshot) details.push("The current copy is only in memory and is not saved for offline use.");
  if (state.storageError) details.push(state.storageError);
  if (state.syncError) details.push(state.syncError);
  if (!navigator.onLine) details.push("The saved copy remains available while offline.");
  syncDetails.textContent = details.join(" ");
  syncButton.disabled = state.syncing || !navigator.onLine;
  syncButton.textContent = state.syncing ? "Syncing…" : "Sync now";
}

function createHero(title, subtitle) {
  const hero = makeElement("section", "hero");
  hero.append(makeElement("h1", "", title), makeElement("p", "subtitle", subtitle));
  return hero;
}

function createEmpty(title, description, buttonText, action) {
  const card = makeElement("section", "empty-card");
  card.append(makeElement("h2", "", title), makeElement("p", "", description));
  if (buttonText) {
    const button = makeElement("button", "button button-primary", buttonText);
    button.type = "button";
    button.addEventListener("click", action);
    card.append(button);
  }
  return card;
}

function recordLink(source, className, text) {
  const record = normalizeRecord(source);
  const link = makeElement("a", className, text);
  link.href = `#record?id=${encodeURIComponent(record.link)}`;
  link.addEventListener("click", () => { selectedRecord = source; });
  return link;
}

function createCover(record, eager = false) {
  const cover = makeElement("span", "cover");
  const fallback = makeElement("span", "cover-fallback", "Cover unavailable");
  cover.append(fallback);
  const url = safeExternalURL(record.image);
  if (url) {
    const image = makeElement("img");
    image.alt = `${record.band} — ${record.name} cover`;
    image.loading = eager ? "eager" : "lazy";
    image.decoding = "async";
    image.addEventListener("load", () => { fallback.hidden = true; });
    image.addEventListener("error", () => {
      image.hidden = true;
      fallback.hidden = false;
    });
    image.src = url;
    cover.append(image);
  }
  return cover;
}

function createScore(record, className = "score") {
  if (!Number.isFinite(Number(record.score)) || !record.score) return makeElement("span");
  const score = makeElement("span", className, String(record.score));
  score.append(makeElement("small", "", "/10"));
  score.setAttribute("aria-label", `Rated ${record.score} out of 10`);
  return score;
}

function createRecordCard(source) {
  const record = normalizeRecord(source);
  const card = makeElement("article", "record-card");
  const art = recordLink(source, "record-art");
  art.setAttribute("aria-label", `View ${record.band} — ${record.name}`);
  art.append(createCover(record), createScore(record));
  card.append(art);
  const info = makeElement("div", "record-info");
  info.append(makeElement("p", "record-artist", record.band));
  info.append(recordLink(source, "record-title", record.name));
  const tracks = record.tracks.filter((track) => track.highlight);
  info.append(makeElement("p", "record-meta", `${tracks.length} highlighted tracks${record.releaseDate ? ` · ${record.releaseDate}` : ""}`));
  card.append(info);
  if (tracks.length) {
    const trackList = makeElement("div", "track-list");
    for (const track of tracks) trackList.append(makeElement("span", "", track.name));
    card.append(trackList);
  }
  return card;
}

function createRecordList(records) {
  const list = makeElement("div", "record-list");
  for (const record of records) list.append(createRecordCard(record));
  return list;
}

function renderHighlights() {
  if (!state.snapshot) {
    app.append(createHero("Your weekly listening crate.", "Album reviews and standout tracks from Plattentests.de."));
    const loadHint = "Load the latest shared snapshot. It will be saved here for future offline visits.";
    app.append(createEmpty(
      "No highlights saved on this device yet",
      navigator.onLine ? (state.syncError ? `${state.syncError} Try again in a moment.` : loadHint) : "Connect to the internet once to load highlights for this device.",
      navigator.onLine ? (state.syncError ? "Try again" : "Load highlights") : "",
      syncNow
    ));
    return;
  }
  const selection = weeklySelection(state.snapshot.records);
  const record = normalizeRecord(selection.featured);
  const opening = makeElement("section", "combined-opening");
  const intro = createHero("Good records.\nNew discoveries.", "The week's reviews, the tracks that stay with you. Selected by Plattentests.de.");
  intro.classList.add("combined-intro");
  const stack = makeElement("div", "featured-stack");
  stack.append(makeElement("span", "deck-tab", selection.label));
  const deck = recordLink(selection.featured, "record-deck");
  deck.setAttribute("aria-label", `View ${selection.label.toLowerCase()}: ${record.band} — ${record.name}`);
  const platter = makeElement("span", "deck-platter");
  platter.setAttribute("aria-hidden", "true");
  platter.append(makeElement("span", "vinyl-label"));
  const sleeve = makeElement("span", "deck-cover");
  sleeve.append(createCover(record, true));
  const arm = makeElement("span", "deck-arm");
  arm.setAttribute("aria-hidden", "true");
  deck.append(platter, sleeve, createScore(record, "round-score"), arm,
    makeElement("span", "deck-name", "PLATTENTESTS · THE LISTENING CRATE"),
    makeElement("span", "deck-speed", "33⅓ RPM"));
  stack.append(deck);
  const album = makeElement("div", "combined-album");
  album.append(makeElement("h2", "", record.band), makeElement("p", "", record.name));
  const highlights = record.tracks.filter((track) => track.highlight);
  const trackline = makeElement("p", "featured-trackline");
  trackline.append(makeElement("strong", "", "Standout tracks"));
  for (const track of highlights) trackline.append(makeElement("span", "", track.name));
  album.append(trackline, recordLink(selection.featured, "text-link", "Explore the record →"));
  const action = makeElement("div", "combined-action");
  const count = selection.records.reduce((total, item) => total + normalizeRecord(item).tracks.filter((track) => track.highlight).length, 0);
  action.append(makeElement("p", "session-summary", `${selection.records.length} records · ${count} highlighted tracks`));
  const listen = makeElement("a", "button button-primary", "Listen to the playlist");
  listen.href = "#playlist";
  action.append(listen, makeElement("p", "fineprint", state.saved
    ? "Reviews saved on your device. Listening on Spotify, online."
    : "Reviews loaded, not saved on this device. Listening on Spotify, online."));
  opening.append(intro, stack, album, action);
  const collection = makeElement("section", "collection");
  const heading = makeElement("div", "section-title");
  heading.append(makeElement("h2", "", "This week's crate"), makeElement("span", "", state.snapshot.weekId));
  collection.append(heading, createRecordList(selection.records));
  app.append(opening, collection);
}

function renderRecord() {
  const id = new URLSearchParams(location.hash.split("?")[1] || "").get("id");
  const source = state.snapshot?.records.find((record) => normalizeRecord(record).link === id) ||
    (selectedRecord && normalizeRecord(selectedRecord).link === id ? selectedRecord : null);
  const back = makeElement("a", "text-link", "← Back to highlights");
  back.href = "#highlights";
  app.append(back);
  if (!source) {
    app.append(createEmpty("This record is not saved", "Open a record from your weekly highlights or search the archive while online.", "", null));
    return;
  }
  const record = normalizeRecord(source);
  const detail = makeElement("article", "record-detail");
  detail.append(createCover(record, true));
  const info = makeElement("div");
  info.append(makeElement("p", "record-artist", record.band), makeElement("h1", "", record.name));
  info.append(makeElement("p", "record-meta", [record.releaseDate, record.score ? `${record.score}/10` : ""].filter(Boolean).join(" · ")));
  if (record.headline) info.append(makeElement("h2", "", record.headline));
  const review = safeExternalURL(record.link);
  if (review) {
    const link = makeElement("a", "text-link", "Read the review on Plattentests.de ↗");
    link.href = review;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    info.append(link);
  }
  info.append(makeElement("h2", "", "On the record"));
  const tracks = makeElement("ol", "record-tracks");
  for (const track of record.tracks) {
    const row = makeElement("li", track.highlight ? "highlight-track" : "", track.name);
    if (track.highlight) row.append(makeElement("span", "", "Highlight"));
    tracks.append(row);
  }
  info.append(tracks);
  detail.append(info);
  app.append(detail);
}

function updateSpotifyPreview() {
  const visible = state.route === "highlights" || state.route === "playlist";
  spotifyPreview.hidden = !visible;
  const urls = spotifyPlaylistURLs(config.spotifyPlaylistId);
  const mode = !visible ? "hidden" : !urls ? "unconfigured" : navigator.onLine ? "online" : "offline";
  if (spotifyPreview.dataset.mode === mode) return;
  spotifyPreview.dataset.mode = mode;
  spotifyPreview.replaceChildren();
  if (!visible) return;
  const copy = makeElement("div", "spotify-copy");
  copy.append(makeElement("h2", "", "From the crate.\nInto your ears."));
  copy.append(makeElement("p", "", "The weekly highlights, together on Spotify. Press play for a preview or open the full playlist."));
  if (urls) {
    const link = makeElement("a", "text-link", "Open playlist on Spotify ↗");
    link.href = urls.link;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    copy.append(link);
  }
  copy.append(makeElement("p", "fineprint", "Spotify loads directly from Spotify, not from your saved snapshot. The playlist can update separately from the reviews."));
  spotifyPreview.append(copy);
  if (mode === "online") {
    const frame = makeElement("iframe", "spotify-player");
    frame.src = urls.embed;
    frame.title = "Plattentests weekly highlights on Spotify";
    frame.width = "100%";
    frame.height = "352";
    frame.loading = "lazy";
    frame.allow = "autoplay; encrypted-media; fullscreen; picture-in-picture";
    frame.referrerPolicy = "strict-origin-when-cross-origin";
    spotifyPreview.append(frame);
  } else {
    const placeholder = makeElement("div", "spotify-offline");
    placeholder.append(makeElement("strong", "", urls ? "Listening needs a connection." : "Spotify preview is not configured."));
    placeholder.append(makeElement("p", "", urls ? "Your saved records and tracks are still here. Reconnect to load Spotify, or use the playlist link if the player is unavailable." : "Set a valid public PWA_SPOTIFY_PLAYLIST_ID when building this deployment."));
    spotifyPreview.append(placeholder);
  }
}

function renderSearch() {
  app.append(createHero("Search records", "Search saved highlights offline, or search the full archive when online."));
  const form = makeElement("form", "search-form");
  const input = makeElement("input", "search-input");
  input.id = "record-search";
  input.type = "search";
  input.placeholder = "Artist, album, or track";
  input.autocomplete = "off";
  input.value = state.query;
  input.setAttribute("aria-label", "Search saved highlights");
  input.addEventListener("input", () => {
    searchController?.abort();
    searchController = undefined;
    state.loadingSearch = false;
    state.query = input.value;
    state.remoteRecords = null;
    state.searchError = "";
    renderSearchResults();
  });
  const submit = makeElement("button", "button button-primary", "Search archive");
  submit.type = "submit";
  submit.disabled = !navigator.onLine || state.loadingSearch;
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void searchArchive();
  });
  form.append(input, submit);
  app.append(form);
  const hint = makeElement("p", "online-only", navigator.onLine ? "Full archive search needs an internet connection." : "Full archive search is online-only; saved highlights are still searchable.");
  app.append(hint);
  app.append(makeElement("div", "", ""));
  app.lastElementChild.id = "search-results";
  renderSearchResults();
}

function renderSearchResults() {
  const results = document.querySelector("#search-results");
  if (!results) return;
  results.replaceChildren();
  if (state.loadingSearch) {
    results.append(makeElement("section", "loading-card", "Searching the archive…"));
    return;
  }
  if (state.searchError) {
    results.append(makeElement("p", "notice-card", state.searchError));
    return;
  }
  if (state.remoteRecords) {
    results.append(makeElement("h2", "", `${state.remoteRecords.length} archive results`));
    if (state.remoteRecords.length) results.append(createRecordList(state.remoteRecords));
    else results.append(makeElement("p", "subtitle", "No archive matches found."));
    return;
  }
  const query = state.query.trim().toLocaleLowerCase();
  if (!query) {
    if (state.snapshot) results.append(makeElement("p", "subtitle", "Type to search the saved highlights."));
    else results.append(makeElement("p", "subtitle", "No saved highlights to search yet."));
    return;
  }
  const matches = (state.snapshot?.records || []).filter((item) => {
    const record = normalizeRecord(item);
    return `${record.band} ${record.name} ${record.tracks.map((track) => track.name).join(" ")}`.toLocaleLowerCase().includes(query);
  });
  results.append(makeElement("h2", "", `${matches.length} saved highlights`));
  if (matches.length) results.append(createRecordList(matches));
}

async function searchArchive() {
  const query = state.query.trim();
  if (!query || !navigator.onLine || state.loadingSearch) return;
  state.loadingSearch = true;
  state.remoteRecords = null;
  state.searchError = "";
  renderSearchResults();
  const controller = new AbortController();
  searchController = controller;
  let timedOut = false;
  const timeout = setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, 12000);
  try {
    const response = await fetch(`${apiBaseUrl}/api/search?q=${encodeURIComponent(query)}`, {
      headers: { Accept: "application/json" },
      signal: controller.signal
    });
    if (!response.ok) throw new Error(`Archive search failed (${response.status}).`);
    const contentType = response.headers.get("content-type") || "";
    if (!contentType.includes("application/json")) throw new Error("Archive search returned an unexpected response.");
    const records = await response.json();
    if (!Array.isArray(records)) throw new Error("Archive search returned invalid results.");
    state.remoteRecords = records;
  } catch (error) {
    if (controller.signal.aborted) {
      state.searchError = timedOut ? "Archive search timed out. Saved highlights remain available." : "";
    } else {
      state.searchError = error.message || "Archive search is unavailable.";
    }
  } finally {
    clearTimeout(timeout);
    if (searchController === controller) {
      searchController = undefined;
      state.loadingSearch = false;
      render();
    }
  }
}

function renderPlaylist() {
  app.append(createHero("Playlist", "The Spotify playlist is an online service; the last run summary is saved on this device."));
  if (state.run) {
    const card = makeElement("section", "notice-card");
    card.append(makeElement("h2", "", `Last run · ${state.run.target || "playlist"}`));
    card.append(makeElement("p", "", `Status: ${state.run.status || "unknown"}`));
    if (state.run.friendlyError) card.append(makeElement("p", "", state.run.friendlyError));
    const summary = state.run.summary || {};
    if (summary.totalTracks !== undefined) card.append(makeElement("p", "", `${summary.foundTracks || 0} of ${summary.totalTracks} highlighted tracks found.`));
    if (Array.isArray(summary.notFound) && summary.notFound.length) {
      card.append(makeElement("p", "record-meta", `Not found: ${summary.notFound.join(", ")}`));
    }
    const playlistURL = safeExternalURL(state.run.playlistUrl || "");
    if (playlistURL) {
      const link = makeElement("a", "external-link", "Open playlist on Spotify");
      link.href = playlistURL;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      card.append(link);
    }
    card.append(makeElement("p", "online-only", "Opening or playing the Spotify playlist requires an internet connection."));
    playlistControls.append(card);
  } else {
    playlistControls.append(createEmpty("No playlist run saved yet", "Run results will appear here after you create a playlist while signed in.", "", null));
  }

  const actions = makeElement("section", "notice-card");
  actions.append(makeElement("h2", "", "Create a playlist"));
  if (!navigator.onLine) {
    actions.append(makeElement("p", "", "Playlist creation needs an internet connection and cannot be queued offline."));
  } else if (!config.msal?.clientId || !config.msal?.authority || !config.msal?.apiScope) {
    actions.append(makeElement("p", "", "Sign-in is not configured for this deployment."));
  } else if (state.authLoading) {
    actions.append(makeElement("p", "", "Checking sign-in…"));
  } else if (state.authError) {
    actions.append(makeElement("p", "", state.authError));
    const retry = makeElement("button", "button button-secondary", "Retry sign-in setup");
    retry.type = "button";
    retry.addEventListener("click", () => void initializeAuth());
    actions.append(retry);
  } else if (!state.authAccount) {
    actions.append(makeElement("p", "", "Sign in with the account allowed to replace the configured playlists."));
    const signInButton = makeElement("button", "button button-primary", "Sign in");
    signInButton.type = "button";
    signInButton.addEventListener("click", () => void signIn());
    actions.append(signInButton);
  } else {
    actions.append(makeElement("p", "record-meta", `Signed in as ${state.authAccount.username || "your account"}.`));
    const testButton = makeElement("button", "button button-secondary", state.creatingTarget === "test" ? "Starting…" : "Create test playlist");
    testButton.type = "button";
    testButton.disabled = Boolean(state.creatingTarget);
    testButton.addEventListener("click", () => void createPlaylistRun("test"));
    const prodButton = makeElement("button", "button button-primary", state.creatingTarget === "prod" ? "Starting…" : "Replace production playlist");
    prodButton.type = "button";
    prodButton.disabled = Boolean(state.creatingTarget);
    prodButton.addEventListener("click", () => void createPlaylistRun("prod"));
    const signOutButton = makeElement("button", "button button-secondary", "Sign out");
    signOutButton.type = "button";
    signOutButton.addEventListener("click", () => void signOut());
    actions.append(testButton, prodButton, signOutButton);
    if (state.runError) actions.append(makeElement("p", "", state.runError));
  }
  playlistControls.append(actions);
}

function preserveView(renderPage) {
  const focused = document.activeElement?.id || "";
  const scrollY = window.scrollY;
  app.replaceChildren();
  playlistControls.replaceChildren();
  renderPage();
  if (focused) document.getElementById(focused)?.focus({ preventScroll: true });
  window.scrollTo(0, scrollY);
}

function render() {
  updateStatus();
  for (const link of document.querySelectorAll(".bottom-nav a")) {
    if (link.dataset.route === (state.route === "record" ? "highlights" : state.route)) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  const pages = { highlights: renderHighlights, search: renderSearch, playlist: renderPlaylist, record: renderRecord };
  preserveView(pages[state.route] || renderHighlights);
  updateSpotifyPreview();
}

// Keep network and auth side effects out of render(): they render again when
// they settle, so triggering them from render() can loop without yielding.
function enterPlaylist() {
  if (state.route !== "playlist" || !navigator.onLine) return;
  if (config.msal?.clientId && !state.authReady && !state.authError) void initializeAuth();
  void refreshLatestRun();
  void pollPlaylistRun(state.run?.runId);
}

function apiOrBlobURL(path) {
  if (snapshotBaseUrl) return `${snapshotBaseUrl}/${path}`;
  if (apiBaseUrl) return `${apiBaseUrl}/api/${path.replace(/^snapshots\//, "snapshots/")}`;
  return `/api/${path}`;
}

async function fetchJSON(url, { signal, etag } = {}) {
  const headers = { Accept: "application/json" };
  if (etag) headers["If-None-Match"] = etag;
  const response = await fetch(url, { headers, signal, cache: "no-store" });
  if (response.status === 304) return { notModified: true, etag: response.headers.get("etag") || etag };
  if (!response.ok) throw new Error(`Shared data check failed (${response.status}).`);
  if (response.redirected) throw new Error("Shared data endpoint redirected unexpectedly.");
  if (!(response.headers.get("content-type") || "").includes("application/json")) {
    throw new Error("Shared data endpoint returned an unexpected response.");
  }
  return { value: await response.json(), etag: response.headers.get("etag") || "" };
}

function validatePointer(pointer) {
  return Boolean(pointer && pointer.schemaVersion === 1 && Number.isSafeInteger(pointer.revision) && pointer.revision > 0 &&
    typeof pointer.weekId === "string" && pointer.weekId &&
    typeof pointer.dataPath === "string" && pointer.dataPath.startsWith("snapshots/weeks/") && !pointer.dataPath.includes("..") &&
    Number.isInteger(pointer.recordCount) && pointer.recordCount > 0 && typeof pointer.etagOfData === "string" && pointer.etagOfData);
}

function validateSnapshot(snapshot, pointer) {
  return Boolean(snapshot && snapshot.schemaVersion === 1 && snapshot.revision === pointer.revision &&
    snapshot.weekId === pointer.weekId && Array.isArray(snapshot.records) && snapshot.records.length === pointer.recordCount &&
    snapshot.records.length > 0 && snapshot.records.every((record) =>
      record && typeof record.id === "string" && typeof record.band === "string" && record.band.trim() &&
      typeof record.recordName === "string" && record.recordName.trim() && typeof record.link === "string" &&
      Array.isArray(record.tracks) && record.tracks.every((track) => track && typeof track.name === "string" && track.name.trim())));
}

async function syncNow() {
  if (syncInFlight) return syncInFlight;
  if (!navigator.onLine) {
    state.syncError = "Connect to the internet to check shared highlights.";
    render();
    return;
  }
  syncInFlight = (async () => {
    state.syncing = true;
    state.syncError = "";
    render();
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 12000);
    try {
      const savedMeta = state.meta;
      const currentURL = apiOrBlobURL(snapshotBaseUrl ? "snapshots/current.json" : "snapshots/current");
      const current = await fetchJSON(currentURL, { signal: controller.signal, etag: savedMeta?.etag });
      const verifiedAt = new Date().toISOString();
      if (current.notModified) {
        state.meta = { ...savedMeta, verifiedAt };
        try {
          await saveSnapshot(state.snapshot, state.meta);
          state.saved = true;
        } catch (error) {
          state.saved = false;
          state.storageError = error.name === "QuotaExceededError" ? "Device storage is full; current data is not saved offline." : "Could not save this check on the device.";
        }
        return;
      }
      const pointer = current.value;
      if (!validatePointer(pointer)) throw new Error("Shared snapshot pointer is invalid.");
      if (state.snapshot && pointer.revision < state.snapshot.revision) throw new Error("Shared snapshot revision moved backwards; keeping the saved copy.");
      let nextSnapshot = state.snapshot;
      if (!nextSnapshot || pointer.revision > nextSnapshot.revision) {
        const dataURL = snapshotBaseUrl ? `${snapshotBaseUrl}/${pointer.dataPath}` : `${apiBaseUrl}/api/snapshots/data?path=${encodeURIComponent(pointer.dataPath)}`;
        const downloaded = await fetchJSON(dataURL, { signal: controller.signal });
        if (!validateSnapshot(downloaded.value, pointer)) throw new Error("Shared snapshot data did not match its pointer.");
        nextSnapshot = downloaded.value;
      }
      const nextMeta = { etag: current.etag, verifiedAt, revision: pointer.revision };
      state.snapshot = nextSnapshot;
      state.meta = nextMeta;
      state.storageError = "";
      try {
        await saveSnapshot(nextSnapshot, nextMeta);
        state.saved = true;
      } catch (error) {
        state.saved = false;
        state.storageError = error.name === "QuotaExceededError" ? "Device storage is full; current data is not saved offline." : "Could not save this snapshot on the device.";
      }
    } catch (error) {
      state.syncError = error.name === "AbortError" ? "The data check timed out; keeping the saved copy." : (error.message || "Could not check shared data.");
    } finally {
      clearTimeout(timeout);
      state.syncing = false;
      syncInFlight = undefined;
      render();
    }
  })();
  return syncInFlight;
}

async function initializeAuth() {
  if (authInFlight) return authInFlight;
  state.authLoading = true;
  state.authError = "";
  render();
  authInFlight = (async () => {
    try {
      authModule ||= await import("./auth.bundle.js");
      state.authAccount = await authModule.initialize(config.msal);
      state.authReady = true;
    } catch (error) {
      state.authError = error.message || "Sign-in is unavailable.";
    } finally {
      state.authLoading = false;
      authInFlight = undefined;
      render();
    }
  })();
  return authInFlight;
}

async function signIn() {
  try {
    authModule ||= await import("./auth.bundle.js");
    await authModule.login(config.msal);
  } catch (error) {
    state.authError = error.message || "Could not start sign-in.";
    render();
  }
}

async function signOut() {
  try {
    authModule ||= await import("./auth.bundle.js");
    await authModule.logout(config.msal);
  } catch (error) {
    state.authError = error.message || "Could not sign out.";
    render();
  }
}

async function createPlaylistRun(target) {
  if (!navigator.onLine || !state.authAccount || state.creatingTarget) return;
  if (target === "prod" && !window.confirm("This replaces the production Spotify playlist. Continue?")) return;
  state.creatingTarget = target;
  state.runError = "";
  render();
  let requestTimeout;
  try {
    const key = await getPendingRunKey(target);
    const accessToken = await authModule.acquireToken(config.msal);
    if (!accessToken) return;
    const controller = new AbortController();
    requestTimeout = setTimeout(() => controller.abort(), 60000);
    const response = await fetch(`${apiBaseUrl}/api/playlist-runs`, {
      method: "POST",
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${accessToken}`,
        "Content-Type": "application/json",
        "Idempotency-Key": key
      },
      signal: controller.signal,
      body: JSON.stringify({ target })
    });
    clearTimeout(requestTimeout);
    requestTimeout = undefined;
    if (response.redirected || !(response.headers.get("content-type") || "").includes("application/json")) {
      throw new Error("The playlist API did not return JSON. Check sign-in and API authentication settings.");
    }
    const body = await response.json();
    if (!response.ok) throw new Error(body.error || `Playlist request failed (${response.status}).`);
    if (typeof body.runId !== "string" || !body.runId) throw new Error("Playlist service returned an invalid run id.");
    state.run = { runId: body.runId, target, status: "queued", queuedAt: new Date().toISOString() };
    try {
      await saveRun(state.run);
      await clearPendingRunKey(target);
    } catch {
      state.runError = "The request was accepted, but this run could not be saved on the device.";
    }
    void pollPlaylistRun(body.runId);
  } catch (error) {
    state.runError = error.name === "AbortError"
      ? "The playlist service did not respond in time. Retry safely to resume the same request."
      : (error.message || "Playlist request failed. Retry to safely resume the same request.");
  } finally {
    if (requestTimeout) clearTimeout(requestTimeout);
    state.creatingTarget = "";
    render();
  }
}

async function pollPlaylistRun(runId) {
  if (!runId) return;
  if (pollInFlight) {
    return pollingRunId === runId ? pollInFlight : pollInFlight.then(() => pollPlaylistRun(runId));
  }
  pollingRunId = runId;
  pollInFlight = (async () => {
    for (let attempt = 0; attempt < 30; attempt++) {
      if (!navigator.onLine || document.hidden) return;
      try {
        const response = await fetch(`${apiBaseUrl}/api/playlist-runs/${encodeURIComponent(runId)}`, {
          headers: { Accept: "application/json" },
          cache: "no-store"
        });
        if (!response.ok) {
          state.runError = `Playlist status check failed (${response.status}); the last saved status is still available.`;
          render();
          return;
        }
        const run = await response.json();
        if (run.runId !== runId || !validPlaylistRun(run)) {
          state.runError = "Playlist service returned an invalid run status.";
          render();
          return;
        }
        state.run = run;
        state.runError = "";
        try {
          await saveRun(run);
        } catch {
          state.runError = "Run status is available online but could not be saved on this device.";
        }
        render();
        if (run.status === "succeeded" || run.status === "failed") return;
      } catch {
        state.runError = "Could not check playlist status; the last saved status is still available.";
        render();
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 4000));
    }
    if (state.run?.runId === runId && ["queued", "running"].includes(state.run.status)) {
      state.runError = "Playlist work is taking longer; status will refresh when you return to this page.";
      render();
    }
  })().finally(() => {
    pollInFlight = undefined;
    pollingRunId = undefined;
  });
  return pollInFlight;
}

async function refreshLatestRun() {
  if (!navigator.onLine || latestInFlight) return latestInFlight;
  latestInFlight = (async () => {
    try {
      const responses = await Promise.all(["test", "prod"].map(async (target) => {
        const response = await fetch(`${apiBaseUrl}/api/playlist-runs/latest?target=${target}`, {
          headers: { Accept: "application/json" },
          cache: "no-store"
        });
        if (response.status === 404) return null;
        if (!response.ok) throw new Error(`Latest playlist check failed (${response.status}).`);
        const run = await response.json();
        if (!validPlaylistRun(run) || run.target !== target) throw new Error("Playlist service returned invalid run data.");
        return run;
      }));
      const candidates = responses.filter(Boolean);
      const latest = candidates.sort((a, b) => Date.parse(b.finishedAt || b.queuedAt) - Date.parse(a.finishedAt || a.queuedAt))[0];
      if (!latest || (latest.runId === state.run?.runId && latest.status === state.run.status)) return;
      const latestTime = Date.parse(latest.queuedAt) || 0;
      const localTime = Date.parse(state.run?.queuedAt || "") || 0;
      if (latest.runId !== state.run?.runId && latestTime < localTime) return;
      state.run = latest;
      state.runError = "";
      try {
        await saveRun(latest);
      } catch {
        state.runError = "Latest run is available online but could not be saved on this device.";
      }
      render();
      if (latest.status === "queued" || latest.status === "running") void pollPlaylistRun(latest.runId);
    } catch (error) {
      state.runError = error.message || "Could not check the latest playlist run.";
      render();
    }
  })().finally(() => {
    latestInFlight = undefined;
  });
  return latestInFlight;
}

window.addEventListener("hashchange", () => {
  searchController?.abort();
  searchController = undefined;
  state.loadingSearch = false;
  state.route = routeFromHash(location.hash);
  state.remoteRecords = null;
  state.searchError = "";
  render();
  window.scrollTo(0, 0);
  document.querySelector("#app").focus({ preventScroll: true });
  enterPlaylist();
});
window.addEventListener("online", () => {
  state.syncError = "";
  void syncNow();
  enterPlaylist();
});
window.addEventListener("offline", render);
window.addEventListener("focus", () => {
  if (!document.hidden) void syncNow();
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) {
    void syncNow();
    void pollPlaylistRun(state.run?.runId);
  }
});
syncButton.addEventListener("click", () => void syncNow());

async function start() {
  const authRedirect = isAuthRedirectHash(location.hash);
  if (authRedirect) state.route = "playlist";
  render();
  try {
    const local = await readLocalState();
    state.snapshot = local.snapshot;
    state.meta = local.meta;
    state.run = local.run;
    state.saved = Boolean(local.snapshot);
  } catch (error) {
    state.storageError = error.message || "Local storage is unavailable.";
  }
  render();
  void syncNow();
  if (state.run?.runId) void pollPlaylistRun(state.run.runId);
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js").catch((error) => {
      state.syncError = "Offline shell update could not be registered.";
      console.error("service worker registration failed", error);
      updateStatus();
    });
  }
  if (authRedirect) {
    // MSAL reads the response from the fragment and clears it; then return to
    // the playlist route unless the user already navigated elsewhere.
    await initializeAuth();
    if (!location.hash || isAuthRedirectHash(location.hash)) location.replace("#playlist");
  }
  enterPlaylist();
}

initializeTheme();
void start();
