// mediabridge front end. No framework, no build step: this is served straight from
// the embedded assets in the Go binary.
//
// API paths are relative on purpose. Combined with <base href="./"> in
// index.html that lets the same build work at "/" and behind a reverse-proxy
// prefix like "/_trans/" without any server-side rewriting.

const $ = (id) => document.getElementById(id);

const el = {
  loginView: $("login-view"),
  dashView: $("dash-view"),
  loginForm: $("login-form"),
  loginHeading: $("login-heading"),
  loginNote: $("login-note"),
  authSwitch: $("auth-switch"),
  authInk: $("auth-ink"),
  username: $("username"),
  password: $("password"),
  loginError: $("login-error"),
  loginButton: $("login-button"),
  logout: $("logout"),
  togglePassword: $("toggle-password"),
  loginButtonLabel: $("login-button-label"),
  remember: $("remember"),
  toolbar: $("toolbar"),
  filters: $("filters"),
  search: $("search"),
  tableHead: $("table-head"),
  tableBody: $("table-body"),
  cards: $("cards"),
  viewToggle: $("view-toggle"),
  cardSort: $("card-sort"),
  cardSortKey: $("card-sort-key"),
  cardSortDir: $("card-sort-dir"),
  groupSeriesBtn: $("group-series-btn"),
  copyList: $("copy-list"),
  copyListCount: $("copy-list-count"),
  resizer: $("resizer"),
  arrRefresh: $("arr-refresh"),
  arrRegrab: $("arr-regrab"),
  movieOverlay: $("movie-overlay"),
  movieBody: $("movie-body"),
  movieCard: $("movie-card"),
  flipCard: $("flip-card"),
  caseHint: $("case-hint"),
  cardsEmpty: null,
  filterInk: $("filter-ink"),
  searchClear: $("search-clear"),
  addOpen: $("add-open"),
  addModal: $("add-modal"),
  addClose: $("add-close"),
  addCancel: $("add-cancel"),
  addForm: $("add-form"),
  addFile: $("add-file"),
  addUrl: $("add-url"),
  addPaste: $("add-paste"),
  addStart: $("add-start"),
  addSubmit: $("add-submit"),
  addError: $("add-error"),
  addDrop: $("add-drop"),
  addDropHint: $("add-drop-hint"),
  empty: $("empty"),
  banner: $("banner"),
  clipboardPrompt: $("clipboard-prompt"),
  clipboardEnable: $("clipboard-enable"),
  clipboardDismiss: $("clipboard-dismiss"),
  remoteOpen: $("remote-open"),
  findrrOpen: $("findrr-open"),
  findrrModal: $("findrr-modal"),
  findrrClose: $("findrr-close"),
  findrrForm: $("findrr-form"),
  findrrQuery: $("findrr-query"),
  findrrMsg: $("findrr-msg"),
  findrrResults: $("findrr-results"),
  findrrSubmit: $("findrr-submit"),
  findrrCount: $("findrr-count"),
  findrrSort: $("findrr-sort"),
  findrrFilters: $("findrr-filters"),
  findrrTypes: $("findrr-types"),
  findrrClear: $("findrr-clear"),
  askModal: $("ask-modal"),
  askTitle: $("ask-title"),
  askMessage: $("ask-message"),
  askInput: $("ask-input"),
  askOk: $("ask-ok"),
  askCancel: $("ask-cancel"),
  askClose: $("ask-close"),
  remoteModal: $("remote-modal"),
  remoteClose: $("remote-close"),
  remoteCancel: $("remote-cancel"),
  remoteAccount: $("remote-account"),
  remoteAddToggle: $("remote-add-toggle"),
  remoteLogout: $("remote-logout"),
  remoteAddForm: $("remote-add-form"),
  remoteLabel: $("remote-label"),
  remoteUrl: $("remote-url"),
  remoteUser: $("remote-user"),
  remotePass: $("remote-pass"),
  remoteAddCancel: $("remote-add-cancel"),
  remoteBrowse: $("remote-browse"),
  remoteJobs: $("remote-jobs"),
  remoteMsg: $("remote-msg"),
  remoteSearch: $("remote-search"),
  details: $("details"),
  detailTabs: $("detail-tabs"),
  detailBody: $("detail-body"),
  statusbar: $("statusbar"),
  sbLeft: $("sb-left"),
  sbRates: $("sb-rates"),
  menu: $("menu"),
  settingsModal: $("settings-modal"),
  settingsTabs: $("settings-tabs"),
  settingsBody: $("settings-body"),
  settingsMsg: $("settings-msg"),
  settingsOpen: $("settings-open"),
  settingsClose: $("settings-close"),
  settingsCancel: $("settings-cancel"),
  settingsApply: $("settings-apply"),
  sortModal: $("sort-modal"),
  sortBody: $("sort-body"),
  sortMsg: $("sort-msg"),
  sortClose: $("sort-close"),
  sortCancel: $("sort-cancel"),
  sortApply: $("sort-apply"),
  browseModal: $("browse-modal"),
  browsePath: $("browse-path"),
  browseGo: $("browse-go"),
  browseRoots: $("browse-roots"),
  browseDirs: $("browse-dirs"),
  browsePick: $("browse-pick"),
  browseCancel: $("browse-cancel"),
  browseClose: $("browse-close"),
  identifyModal: $("identify-modal"),
  identifyForm: $("identify-form"),
  identifyQuery: $("identify-query"),
  identifyYear: $("identify-year"),
  identifyType: $("identify-type"),
  identifyResults: $("identify-results"),
  identifyMsg: $("identify-msg"),
  identifyClose: $("identify-close"),
  identifyCancel: $("identify-cancel"),
  identifyClear: $("identify-clear"),
};

let timer = null;
let lastData = null; // last /api/torrents payload; filters render from this
let firstLoad = true;
let isAdmin = false; // set from /api/session or the login response
let filterTimer = null;

// Column widths persist across visits so a resized table stays resized.
let colWidths = {};
try {
  colWidths = JSON.parse(localStorage.getItem("mediabridge-cols") || "{}") || {};
} catch {
  colWidths = {};
}

// ---- icons ----------------------------------------------------------------
// Font Awesome Free (solid), self-hosted in fa-solid-900.woff2 so there is
// no CDN dependency. icon(name) returns an <i> element string; colors live
// in style.css next to the font-face block.
const FA = {
  play: "fa-play",
  pause: "fa-pause",
  stop: "fa-stop",
  check: "fa-check",
  refresh: "fa-rotate-right",
  chevUp: "fa-chevron-up",
  chevDown: "fa-chevron-down",
  chevsUp: "fa-angles-up",
  chevsDown: "fa-angles-down",
  x: "fa-xmark",
  trash: "fa-trash-can",
  folder: "fa-folder",
  edit: "fa-pen",
  link: "fa-link",
  copy: "fa-copy",
  info: "fa-circle-info",
  list: "fa-list",
  activity: "fa-chart-line",
  alert: "fa-triangle-exclamation",
  clock: "fa-clock",
  arrowDown: "fa-arrow-down",
  arrowUp: "fa-arrow-up",
  grid: "fa-grip",
  table: "fa-table-list",
  gear: "fa-gear",
  search: "fa-magnifying-glass",
};

// Some glyphs are missing from the bundled font subset and fall back to an
// unrelated shape, so structural icons are drawn as SVG instead. Drawn rather
// than guessed: a fallback here is indistinguishable from a working icon.
const SVG_ICONS = {
  // A slashed circle: this download is no longer tracked by anything.
  untracked:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">' +
    '<circle cx="12" cy="12" r="9"></circle><path d="m5.6 5.6 12.8 12.8"></path></svg>',
  // A folder with an arrow going into it: file this where it belongs.
  sort:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' +
    '<path d="M3 7a2 2 0 0 1 2-2h3.4a2 2 0 0 1 1.5.7L11.2 7H19a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"></path>' +
    '<path d="M12 10.6v4.6M9.7 13l2.3 2.2L14.3 13"></path></svg>',
  search:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">' +
    '<circle cx="11" cy="11" r="7"></circle><path d="m20 20-3.6-3.6"></path></svg>',
};

function icon(name) {
  if (SVG_ICONS[name]) return `<span class="ico">${SVG_ICONS[name]}</span>`;
  return `<i class="fa ${FA[name] || "fa-circle-info"}" aria-hidden="true"></i>`;
}

// hydrateIcons fills static [data-icon] placeholders (toolbar buttons).
function hydrateIcons(root) {
  for (const s of (root || document).querySelectorAll("[data-icon]")) {
    s.innerHTML = icon(s.dataset.icon);
  }
}

// ---- preferences ----------------------------------------------------------
// Filter tab, sort field and sort direction are remembered across reloads, so
// the dashboard comes back arranged the way it was left. Storage failures are
// never fatal: every read falls back to the default and every write is
// best-effort, which keeps private mode working.

function prefGet(name) {
  try {
    return localStorage.getItem("mediabridge." + name);
  } catch {
    return null;
  }
}

function prefSet(name, value) {
  try {
    localStorage.setItem("mediabridge." + name, String(value));
  } catch {
    // Non-fatal: the preference just will not stick.
  }
}

// Default ordering is progress, descending: the most useful thing to see at
// a glance is what is closest to finishing. Overridden by a stored choice.
let sortKey = prefGet("sort") || "done";
let sortDir = prefGet("sortdir") === "1" ? 1 : -1;
let filterMode = prefGet("filter") || "all";

function saveSortPrefs() {
  prefSet("sort", sortKey || "");
  prefSet("sortdir", sortDir > 0 ? 1 : -1);
}

// normalizePrefs guards against hand-edited or stale storage. Called once at
// startup, after COLUMNS and FILTERS exist so the stored keys can be checked.
function normalizePrefs() {
  if (!COLUMNS.some((c) => c.key === sortKey)) sortKey = "done";
  if (sortDir !== 1 && sortDir !== -1) sortDir = -1;
  if (!FILTERS.some((f) => f.mode === filterMode)) filterMode = "all";
}
let selected = new Set(); // torrent ids
let remoteSelected = new Set(); // remote batch ids
let remoteAnchor = null;
let remoteBatchById = new Map();
let anchorId = null; // shift-click range anchor
let focusId = null; // torrent shown in the details panel
let detailTab = "general";
let lastDetail = null; // {id, data} cache for the details panel
let lastVisible = []; // visible rows in display order, for shift-select
// Cards are the default: the poster grid shows the library at a glance,
// which is what this dashboard is mostly used for. An explicit choice from
// the view toggle still wins, in either direction. The key is versioned so
// the changed default reaches anyone who stored a preference under the old
// one rather than silently keeping the old view.
const VIEW_KEY = "mediabridge-view2";
let view = "cards"; // or "list"
try {
  const saved = localStorage.getItem(VIEW_KEY);
  if (saved === "list" || saved === "cards") view = saved;
} catch {
  // Private mode or blocked storage: default view it is.
}

// ---- embed detection ------------------------------------------------------
// When this page runs inside Jellyfin (custom-tab iframe with class
// .requestIframe under div[id^="customTab"]), the parent theme should show
// through instead of our own page background. That only works when the
// iframe document itself paints nothing, so flag it with classes and let
// CSS drop the opaque background and fade the content in.
//
// Detection is best-effort: reading window.top throws when the iframe is
// cross-origin, in which case generic framing alone still triggers the
// transparent treatment. ?embed=1 forces it (handy for testing and for
// iframe src URLs that want it unconditionally).
(function detectEmbed() {
  let mode = null;

  try {
    if (new URLSearchParams(location.search).has("embed")) mode = "embed";
  } catch {
    // URLSearchParams is universal; this is just paranoia.
  }

  try {
    if (window.self !== window.top) {
      mode = mode || "embed";
      const topDoc = window.top.document;
      if (topDoc.querySelector("iframe.requestIframe, div[id^='customTab']")) {
        mode = "jellyfin-tab";
      }
    }
  } catch {
    // Cross-origin parent: framed, but opaque to us. Generic mode stands.
    if (window.self !== window.top) mode = mode || "embed";
  }

  if (mode) {
    document.body.classList.add("is-embedded");
    document.body.classList.add("is-" + mode);
  }
})();

// ---- formatting -----------------------------------------------------------

function bytes(n) {
  if (n == null || n < 0) return "–";
  if (n === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v < 10 && i > 0 ? v.toFixed(1) : Math.round(v)} ${units[i]}`;
}

function rate(n) {
  return n > 0 ? `${bytes(n)}/s` : "–";
}

function dateFmt(unix) {
  if (!unix || unix <= 0) return "–";
  return new Date(unix * 1000).toLocaleString();
}

function countOrDash(n) {
  return typeof n === "number" && n >= 0 ? String(n) : "–";
}

function ratioFmt(r) {
  if (typeof r !== "number" || r < 0) return "–";
  return r.toFixed(2);
}

function limitFmt(limited, value) {
  if (!limited) return "Unlimited";
  return rate(value);
}

function hostOf(url) {
  if (!url) return "–";
  try {
    return new URL(url).host || url;
  } catch {
    return url.length > 48 ? url.slice(0, 47) + "…" : url;
  }
}

function eta(seconds) {
  // Transmission uses -1 for unknown and -2 for not applicable.
  if (seconds < 0) return "";
  if (seconds > 86400 * 99) return "";
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = Math.floor(seconds % 60);
  if (d > 0) return `${d}d ${h}h left`;
  if (h > 0) return `${h}h ${m}m left`;
  if (m > 0) return `${m}m ${s}s left`;
  return `${s}s left`;
}

// statusLabel maps a torrent to its display state. Completeness comes from
// percentDone alone: eta === -2 (no estimate) also occurs on metadata-less
// magnets and stalled transfers, which must read as Downloading, never
// Seeding.
function statusLabel(t) {
  if (t.error) return "Error";
  const complete = (t.percentDone || 0) >= 1;
  switch (t.status) {
    case 2: return "Checking";
    case 4: return complete ? "Seeding" : "Downloading";
    case 6: return complete ? "Seeding" : "Downloading";
    case 0: return "Paused";
    case 1:
    case 3:
    case 5: return "Queued";
    default: return "";
  }
}

// directionGlyph shows traffic direction at a glance: blue down while
// downloading, green up while seeding/uploading, dimmed when idle.
function directionGlyph(t) {
  if ((t.rateDownload || 0) > 0) return ["arrowDown", "dir-down"];
  if ((t.rateUpload || 0) > 0) return ["arrowUp", "dir-up"];
  return ["arrowDown", "dir-idle"];
}

// ---- filters --------------------------------------------------------------

const FILTERS = [
  { mode: "all", label: "All downloads", icon: "list" },
  { mode: "downloading", label: "Downloading", icon: "arrowDown" },
  { mode: "completed", label: "Completed", icon: "check" },
  { mode: "active", label: "Active", icon: "activity" },
  { mode: "paused", label: "Paused", icon: "pause" },
  { mode: "error", label: "Error", icon: "alert" },
  { mode: "queued", label: "Queued", icon: "clock" },
  // Only offered when Radarr/Sonarr are configured; it matches downloads the
  // arrs have finished with but never imported. Its own icon rather than
  // Error's, which would make two different problems look identical.
  { mode: "stuck", label: "Not imported", icon: "untracked", arrOnly: true },
];

// arrProblem reports whether an arr flagged this download as needing action.
// Only completed downloads qualify: a transfer still pulling in has simply
// not been imported yet, and calling that a problem flagged nearly every
// active download on the dashboard.
function arrProblem(t) {
  if (!t.arr) return false;
  if (t.arr.state !== "stuck" && t.arr.state !== "unimported") return false;
  const done = (t.percentDone || 0) >= 1 || t.isFinished;
  return !!done;
}

function arrProblemText(t) {
  if (!t.arr) return "";
  const who = t.arr.source === "sonarr" ? "Sonarr" : "Radarr";
  if (t.arr.state === "stuck") {
    return `${who} still has this in its queue and knows it finished, but will not `
      + `import it (${t.arr.detail || "blocked"}). The files are sitting in the staging `
      + `folder. Re-scan asks ${who} to retry; if it stays blocked, ${who}'s `
      + `notifications usually say why.`;
  }
  return `${who} requested this download and never took delivery of it, so the files `
    + `were never moved into the library. Re-scan asks ${who} to look again.`;
}

function matchMode(t, mode) {
  switch (mode) {
    case "all": return true;
    case "downloading": return t.status === 4 && (t.percentDone || 0) < 1;
    case "completed": return t.isFinished || (t.percentDone || 0) >= 1;
    case "active": return (t.rateDownload || 0) > 0 || (t.rateUpload || 0) > 0;
    case "paused": return t.status === 0;
    case "error": return !!t.error;
    case "queued": return t.status === 1 || t.status === 3 || t.status === 5;
    case "stuck": return arrProblem(t);
    default: return true;
  }
}

// moveFilterInk slides the indicator under the active filter tab and
// re-triggers the label animation, mirroring the details tabs.
function moveFilterInk() {
  const ink = el.filterInk;
  if (!ink || !el.filters) return;
  const btn = el.filters.querySelector("button.on");
  if (!btn || btn.offsetParent === null) {
    ink.classList.add("tab-idle");
    return;
  }
  ink.classList.remove("tab-idle");
  // Each list item is positioned, so it is the button's offset parent and
  // btn.offsetLeft is relative to the li rather than the list. Summing both
  // levels puts the indicator in the list's own coordinate space; reading one
  // level alone put it at zero for every tab.
  const li = btn.parentElement;
  ink.style.left = li.offsetLeft + btn.offsetLeft + "px";
  ink.style.top = li.offsetTop + btn.offsetTop + "px";
  ink.style.width = btn.offsetWidth + "px";
  ink.style.height = btn.offsetHeight + "px";
}

// Filter buttons are pooled for the same reason rows and cards are: a rebuilt
// button loses the sliding indicator's target and restarts its label
// animation, because the node the ink was tracking no longer exists.
const filterPool = new Map();
// Last mode the indicator and label animation were positioned for. Both are
// skipped when unchanged, so a poll does not restart them.
let lastFilterMode = null;
let lastFilterBox = "";

function buildFilterButton(f) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "filter";
  b.dataset.mode = f.mode;

  const badge = document.createElement("span");
  badge.className = "filter-icon";
  badge.innerHTML = icon(f.icon);
  b.appendChild(badge);

  const label = document.createElement("span");
  label.className = "filter-label";
  label.textContent = f.label;
  b.appendChild(label);

  const count = document.createElement("span");
  count.className = "filter-count";
  b.appendChild(count);

  b.addEventListener("click", () => {
    filterMode = f.mode;
    prefSet("filter", filterMode);
    renderCached();
  });
  b.__count = count;
  b.__label = label;
  return b;
}

function renderFilters(torrents, batches) {
  // The "Not imported" tab only means something when an arr is configured.
  const list = lastData && lastData.arrs && lastData.arrs.enabled
    ? FILTERS
    : FILTERS.filter((f) => !f.arrOnly);
  const remoteCount = (batches || []).length;

  const seen = new Set();
  let activeBtn = null;
  const ordered = [];

  for (const f of list) {
    seen.add(f.mode);
    let n = torrents.filter((t) => matchMode(t, f.mode)).length;
    if (f.mode === "all") n += remoteCount;
    let li = filterPool.get(f.mode);
    if (!li) {
      li = document.createElement("li");
      li.appendChild(buildFilterButton(f));
      filterPool.set(f.mode, li);
    }
    const b = li.firstElementChild;
    const on = filterMode === f.mode;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
    // Unselected tabs render as a bare icon, so the accessible name and the
    // hover tooltip have to carry the label and count. Written only when
    // changed: this runs on every poll, and assigning identical text still
    // mutates the node.
    const label = `${f.label} (${n})`;
    if (b.title !== label) {
      b.title = label;
      b.setAttribute("aria-label", label);
    }
    const countText = `(${n})`;
    if (b.__count.textContent !== countText) b.__count.textContent = countText;
    if (on) {
      activeBtn = b;
      // Only animate on a real change. Re-triggering every poll made the
      // label restart its animation three times a second, which reads as a
      // flicker rather than a transition.
      if (lastFilterMode !== f.mode) {
        lastFilterMode = f.mode;
        if (b._swapCleanup) b._swapCleanup();
        b.classList.remove("tab-swap");
        void b.offsetWidth;
        b.classList.add("tab-swap");
        // Disarm once the animation finishes, so the class cannot be left
        // on and replayed by a later repaint of the same tab.
        const onEnd = () => {
          b.classList.remove("tab-swap");
          b.removeEventListener("animationend", onEnd);
          b._swapCleanup = null;
        };
        b._swapCleanup = () => b.removeEventListener("animationend", onEnd);
        b.addEventListener("animationend", onEnd);
      }
    }
    ordered.push(li);
  }

  for (const [mode, li] of filterPool) {
    if (seen.has(mode)) continue;
    li.remove();
    filterPool.delete(mode);
  }

  // Same reasoning as the grids: re-appending tabs that are already in place
  // moves them and repaints the bar several times a second.
  const inkNode = el.filterInk;
  const tabs = ordered.filter((li) => li !== inkNode);
  if (orderChanged(el.filters, tabs)) {
    for (const li of tabs) el.filters.appendChild(li);
  }

  if (activeBtn) {
    // Skip the reposition when the target has not moved. Re-applying identical
    // values is cheap but re-targets the transition, which can leave the
    // indicator visibly lagging behind the tab it is meant to be under.
    const box = activeBtn.dataset.mode + "|" + activeBtn.parentElement.offsetLeft + activeBtn.offsetLeft + "|" + activeBtn.offsetWidth;
    if (box !== lastFilterBox) {
      lastFilterBox = box;
      moveFilterInk();
      // Re-measure once the newly selected tab's label has laid out, since
      // icon-only tabs are much narrower than the labelled one.
      requestAnimationFrame(() => moveFilterInk());
    }
  }
}

// ---- table ----------------------------------------------------------------

const COLUMNS = [
  { key: "name", label: "Name" },
  { key: "size", label: "Size", num: true },
  { key: "done", label: "Done", num: true },
  { key: "status", label: "Status" },
  { key: "seeds", label: "Seeds", num: true },
  { key: "peers", label: "Peers", num: true },
  { key: "down", label: "Down speed", num: true },
  { key: "up", label: "Up speed", num: true },
];

function buildHead() {
  el.tableHead.replaceChildren();

  const thCheck = document.createElement("th");
  thCheck.className = "col-check";
  const all = document.createElement("input");
  all.type = "checkbox";
  all.id = "select-all";
  all.setAttribute("aria-label", "Select all visible");
  all.addEventListener("change", () => {
    if (all.checked) {
      for (const t of lastVisible) selected.add(t.id);
      focusId = lastVisible.length ? lastVisible[0].id : null;
      anchorId = focusId;
    } else {
      selected.clear();
      focusId = null;
      anchorId = null;
    }
    renderCached();
  });
  thCheck.appendChild(all);
  el.tableHead.appendChild(thCheck);

  for (const c of COLUMNS) {
    const th = document.createElement("th");
    th.dataset.key = c.key;
    th.classList.add("col-" + c.key);
    if (c.num) th.classList.add("num");
    th.textContent = c.label;
    th.title = "Sort";
    th.addEventListener("click", () => {
      if (sortKey === c.key) {
        sortDir = -sortDir;
      } else {
        sortKey = c.key;
        sortDir = 1;
      }
      syncCardSort();
      saveSortPrefs();
      renderCached();
    });
    el.tableHead.appendChild(th);
  }
}

function updateHead() {
  for (const th of el.tableHead.querySelectorAll("th[data-key]")) {
    th.classList.remove("sorted-asc", "sorted-desc");
    const arrow = th.querySelector(".sort-arrow");
    if (arrow) arrow.remove();
    if (th.dataset.key === sortKey) {
      th.classList.add(sortDir > 0 ? "sorted-asc" : "sorted-desc");
      const s = document.createElement("span");
      s.className = "sort-arrow";
      s.textContent = sortDir > 0 ? " ▲" : " ▼";
      th.appendChild(s);
    }
  }
  const all = $("select-all");
  if (all) {
    const visibleIds = lastVisible.map((t) => t.id);
    const n = visibleIds.filter((id) => selected.has(id)).length;
    all.checked = visibleIds.length > 0 && n === visibleIds.length;
    all.indeterminate = n > 0 && n < visibleIds.length;
  }
}

function sortVal(t, key) {
  switch (key) {
    case "name": return (t.name || "").toLowerCase();
    case "size": return t.totalSize || 0;
    case "done": return t.percentDone || 0;
    case "status": return t.status || 0;
    case "seeds": return typeof t.seeders === "number" && t.seeders >= 0 ? t.seeders : -1;
    case "peers": return t.peersConnected || 0;
    case "down": return t.rateDownload || 0;
    case "up": return t.rateUpload || 0;
    default: return 0;
  }
}

function visibleTorrents(data) {
  const search = el.search.value.trim().toLowerCase();
  const rows = (data.torrents || []).filter((t) => {
    if (!matchMode(t, filterMode)) return false;
    if (!search) return true;
    return (
      (t.name || "").toLowerCase().includes(search) ||
      (t.downloadDir || "").toLowerCase().includes(search)
    );
  });
  if (sortKey) {
    const dir = sortDir;
    rows.sort((a, b) => {
      const va = sortVal(a, sortKey);
      const vb = sortVal(b, sortKey);
      if (va < vb) return -dir;
      if (va > vb) return dir;
      return (a.name || "").toLowerCase() < (b.name || "").toLowerCase() ? -1 : 1;
    });
  }
  return rows;
}

function cell(text, cls) {
  const td = document.createElement("td");
  if (cls) td.className = cls;
  td.textContent = text;
  return td;
}

// Compact icon badges rather than text. At card width a word like
// "IMPORT BLOCKED" is wide enough to run left into the type badge, and it
// buried the thing that matters: the state colour.
const ARR_BADGE_ICONS = {
  // A slashed circle: the arr is holding this and refusing to import it.
  stuck:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">' +
    '<circle cx="12" cy="12" r="8.6"></circle><path d="m5.9 5.9 12.2 12.2"></path></svg>',
  // An arrow dropping into a tray: the files are staged and waiting.
  unimported:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">' +
    '<path d="M12 3.5v11"></path><path d="m8 10.5 4 4 4-4"></path>' +
    '<path d="M4.5 15.5v2a3 3 0 0 0 3 3h9a3 3 0 0 0 3-3v-2"></path></svg>',
};

function arrBadgeKind(t) {
  return t.arr.state === "stuck" ? "stuck" : "unimported";
}

// arrBadge marks a download an arr has finished with but not imported.
function arrBadge(t) {
  const kind = arrBadgeKind(t);
  const b = document.createElement("span");
  b.className = "arr-badge " + kind;
  b.innerHTML = ARR_BADGE_ICONS[kind];
  b.title = arrProblemText(t);
  b.setAttribute("role", "img");
  b.setAttribute("aria-label", kind === "stuck" ? "Import blocked" : "Not imported");
  return b;
}

// Rows are built once per torrent and then updated in place. The dashboard
// re-renders every few seconds; recreating the elements each time restarted
// the progress sheen from zero, which read as a stutter, and threw away
// scroll position for no reason. Moving an existing node with appendChild
// keeps it, and with it any running animation.
const rowPool = new Map();

function buildRow(t) {
  const tr = document.createElement("tr");
  tr.dataset.id = String(t.id);

  const tdCheck = document.createElement("td");
  tdCheck.className = "col-check";
  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.setAttribute("aria-label", `Select ${t.name}`);
  cb.addEventListener("click", (ev) => ev.stopPropagation());
  cb.addEventListener("change", () => toggleSelect(t.id, false, false));
  tdCheck.appendChild(cb);
  tr.appendChild(tdCheck);

  const tdName = document.createElement("td");
  tdName.className = "col-name";
  const g = document.createElement("span");
  g.className = "glyph";
  tdName.appendChild(g);
  const nm = document.createElement("span");
  nm.className = "tname";
  tdName.appendChild(nm);
  const badgeHost = document.createElement("span");
  badgeHost.className = "badge-host";
  tdName.appendChild(badgeHost);
  tr.appendChild(tdName);

  const tdSize = cell("", "num col-size");
  const tdDone = document.createElement("td");
  tdDone.className = "col-done num";
  const wrap = document.createElement("div");
  wrap.className = "cellbar";
  const fill = document.createElement("div");
  fill.className = "cellbar-fill";
  wrap.appendChild(fill);
  const label = document.createElement("span");
  label.className = "cellbar-label";
  wrap.appendChild(label);
  tdDone.appendChild(wrap);

  const tdStatus = cell("", "col-status");
  const tdSeeds = cell("", "num col-seeds");
  const tdPeers = cell("", "num col-peers");
  const tdDown = cell("", "num col-down spd-d");
  const tdUp = cell("", "num col-up spd-u");
  tr.append(tdSize, tdDone, tdStatus, tdSeeds, tdPeers, tdDown, tdUp);

  tr.addEventListener("click", (ev) => {
    toggleSelect(t.id, ev.ctrlKey || ev.metaKey, ev.shiftKey);
  });
  tr.addEventListener("dblclick", (ev) => {
    ev.preventDefault();
    openMovie(t.id, tr.querySelector(".tname") || tr);
  });
  tr.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    if (remoteSelected.size) {
      remoteSelected.clear();
      remoteAnchor = null;
    }
    if (!selected.has(t.id)) {
      selected.clear();
      selected.add(t.id);
      anchorId = t.id;
      focusId = t.id;
      renderCached();
    }
    openMenu(ev.clientX, ev.clientY);
  });

  tr.__refs = { cb, g, nm, badgeHost, tdSize, fill, label, tdStatus, tdSeeds, tdPeers, tdDown, tdUp };
  return tr;
}

// setText writes only when the value differs. Every one of these cells is
  // refreshed on each poll, and assigning identical text still mutates the
  // node, which repaints and reads as a flicker.
function setText(node, value) {
    if (node && node.textContent !== value) node.textContent = value;
  }

  // setClass is the attribute equivalent. classList.remove followed by add
  // writes on every call even when the class is already correct, which churns
  // attributes several times a second across the whole grid.
  function setClass(el, name, on) {
    if (!el) return;
    if (el.classList.contains(name) !== !!on) el.classList.toggle(name, !!on);
  }

  const STATUS_CLASSES = ["st-error", "st-checking", "st-seeding", "st-downloading", "st-paused", "st-queued"];

  function setStatusClasses(el, st) {
    if (!el) return;
    if (el.dataset.stCls === st) return;
    el.classList.remove(...STATUS_CLASSES);
    el.classList.add("st-" + st);
    el.dataset.stCls = st;
  }

  function updateRow(tr, t) {
  const r = tr.__refs;
  const pct = Math.floor((t.percentDone || 0) * 100);
  const st = statusClass(t);

  setStatusClasses(tr, st);
  setClass(tr, "is-active", transferring(t));
  setClass(tr, "selected", selected.has(t.id));

  r.cb.checked = selected.has(t.id);
  r.cb.setAttribute("aria-label", `Select ${t.name}`);

  const [glyph, gcls] = directionGlyph(t);
  r.g.className = "glyph " + gcls;
  // Only touch innerHTML when the icon actually changes: rewriting it
  // restarts nothing here, but it is needless DOM work every poll.
  if (r.g.dataset.icon !== glyph) {
    r.g.dataset.icon = glyph;
    r.g.innerHTML = icon(glyph);
  }

  r.nm.textContent = t.name;
  r.nm.title = t.downloadDir ? `${t.name}\n${t.downloadDir}` : t.name;

  const wanted = arrProblem(t);
  const have = r.badgeHost.firstElementChild;
  const haveKind = have ? arrBadgeKind({ arr: { state: have.classList.contains("stuck") ? "stuck" : "unimported" } }) : null;
  // The icon differs per state, so a state change swaps the badge rather than
  // patching its contents.
  if (wanted && haveKind !== arrBadgeKind(t)) r.badgeHost.replaceChildren(arrBadge(t));
  else if (!wanted && have) r.badgeHost.replaceChildren();
  else if (wanted && have) have.title = arrProblemText(t);

  setText(r.tdSize, bytes(t.totalSize));
  if (r.fill.style.width !== `${Math.max(0, Math.min(100, pct))}%`) {
    r.fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
  }
  setText(r.label, `${pct}%`);
  setText(r.tdStatus, statusLabel(t));
  r.tdStatus.classList.remove("st-error", "st-checking", "st-seeding", "st-downloading", "st-paused", "st-queued");
  r.tdStatus.classList.add("st-" + st);
  setText(r.tdSeeds, countOrDash(t.seeders));
  setText(r.tdPeers, String(t.peersConnected || 0));
  setText(r.tdDown, rate(t.rateDownload));
  setText(r.tdUp, rate(t.rateUpload));
}

// setEmptyState renders the "nothing here" message. Card view has no .empty
// element of its own -- the existing one lives inside .table-wrap, which is
// hidden in card mode -- so the message is built per view.
//
// An empty grid with no explanation is indistinguishable from a broken app,
// and a remembered filter can strand you on a tab with nothing in it, so the
// message names the filter and offers a way back.
function buildEmptyBox() {
  const filtered = filterMode && filterMode !== "all";
  const search = el.search.value.trim();
  const label = (FILTERS.find((f) => f.mode === filterMode) || {}).label || "this filter";

  const box = document.createElement("div");
  box.className = "empty";
  box.innerHTML =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<path d="M3 7.5 12 3l9 4.5v9L12 21l-9-4.5z"></path><path d="M3 7.5 12 12l9-4.5M12 12v9"></path></svg>';
  const p = document.createElement("p");
  // Name every active constraint. Blaming only the search when a filter is
  // also active sends people hunting for a torrent that is simply in another
  // state -- a finished torrent will never appear under Downloading.
  if (search && filtered) p.textContent = `Nothing matches "${search}" in ${label}.`;
  else if (search) p.textContent = `Nothing matches "${search}".`;
  else if (filtered) p.textContent = `Nothing in ${label}.`;
  else p.textContent = "Nothing to show.";
  box.appendChild(p);

  if (filtered || search) {
    const hint = document.createElement("span");
    if (filtered && search) {
      hint.textContent = "Searching and filtering combine: a torrent must match both.";
    } else if (filtered) {
      hint.textContent = "Finished, paused and queued torrents are not in this tab.";
    } else {
      hint.textContent = "Torrents are searched by name and download folder.";
    }
    box.appendChild(hint);
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "ghost-btn empty-reset";
    btn.textContent = "Show all torrents";
    btn.addEventListener("click", () => {
      filterMode = "all";
      el.search.value = "";
      prefSet("filter", filterMode);
      renderCached();
    });
    box.appendChild(btn);
  }
  return box;
}

let emptyKey = null;

function setEmptyState(visible) {
  const key = visible
    ? `${view}|${filterMode}|${el.search.value.trim()}`
    : "";
  // Rebuilding the box every poll churns the DOM for a message that is
  // usually not even on screen.
  if (key === emptyKey) return;
  emptyKey = key;

  if (!visible) {
    el.empty.hidden = true;
    el.empty.replaceChildren();
    if (el.cardsEmpty) {
      el.cardsEmpty.remove();
      el.cardsEmpty = null;
    }
    return;
  }
  // One box per view: only the active one is in the document, so the hidden
  // view never keeps a stale copy around.
  el.empty.replaceChildren();
  if (el.cardsEmpty) {
    el.cardsEmpty.remove();
    el.cardsEmpty = null;
  }
  if (view === "cards" && el.cards) {
    el.cardsEmpty = buildEmptyBox();
    el.cardsEmpty.style.gridColumn = "1 / -1";
    el.cards.appendChild(el.cardsEmpty);
  } else {
    el.empty.appendChild(buildEmptyBox());
    el.empty.hidden = false;
  }
}

// showLoading is the counterpart to setEmptyState for the first poll, before
// any rows exist. It renders into whichever view is active so card mode is
// not blank while loading either.
function showLoading() {
  el.empty.replaceChildren();
  if (el.cardsEmpty) {
    el.cardsEmpty.remove();
    el.cardsEmpty = null;
  }
  const p = document.createElement("p");
  p.textContent = "Loading…";
  if (view === "cards" && el.cards) {
    const box = document.createElement("div");
    box.className = "empty";
    box.style.gridColumn = "1 / -1";
    box.appendChild(p);
    el.cardsEmpty = box;
    el.cards.appendChild(box);
  } else {
    el.empty.appendChild(p);
    el.empty.hidden = false;
  }
}

// orderChanged reports whether the children already sit in the desired order.
// Re-appending a node that is already in the right place still moves it in the
// DOM, which repaints and restarts any animation running on it -- done every
// poll that is a visible flicker.
function orderChanged(parent, nodes) {
  const current = parent.children;
  if (current.length !== nodes.length) return true;
  for (let i = 0; i < nodes.length; i++) {
    if (current[i] !== nodes[i]) return true;
  }
  return false;
}

function renderTable(rows) {
  const body = el.tableBody;
  const seen = new Set();
  const ordered = [];

  for (const t of rows) {
    seen.add(t.id);
    let tr = rowPool.get(t.id);
    if (!tr) {
      tr = buildRow(t);
      rowPool.set(t.id, tr);
    }
    updateRow(tr, t);
    ordered.push(tr);
  }

  for (const [id, tr] of rowPool) {
    if (seen.has(id)) continue;
    tr.remove();
    rowPool.delete(id);
  }

  if (orderChanged(body, ordered)) {
    for (const tr of ordered) body.appendChild(tr);
  }
}

function statusClass(t) {
  if (t.error) return "error";
  switch (t.status) {
    case 2: return "checking";
    case 4: return (t.percentDone || 0) >= 1 ? "seeding" : "downloading";
    case 6: return "seeding";
    case 0: return "paused";
    default: return "queued";
  }
}

// transferring reports whether bytes are actually arriving. Transmission keeps
// a stalled download at status 4 ("downloading") with an unknown ETA, and the
// bar's shimmer is an infinite animation, so running it for those meant dozens
// of perpetual animations depicting motion that was not happening -- real CPU
// spent on progress that never changed. The bar animates only on a live
// transfer; anything else keeps the texture and holds still.
function transferring(t) {
  return (t.rateDownload || 0) > 0;
}

function doneCell(t) {
  const pct = Math.floor((t.percentDone || 0) * 100);
  const td = document.createElement("td");
  td.className = "col-done num";
  const wrap = document.createElement("div");
  wrap.className = "cellbar";
  const fill = document.createElement("div");
  fill.className = "cellbar-fill";
  fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
  wrap.appendChild(fill);
  const label = document.createElement("span");
  label.className = "cellbar-label";
  label.textContent = `${pct}%`;
  wrap.appendChild(label);
  td.appendChild(wrap);
  return td;
}

// ---- selection ------------------------------------------------------------

function toggleSelect(id, additive, ranged) {
  if (remoteSelected.size) {
    remoteSelected.clear();
    remoteAnchor = null;
  }
  if (ranged && anchorId != null && lastVisible.length) {
    const order = lastVisible.map((t) => t.id);
    const a = order.indexOf(anchorId);
    const b = order.indexOf(id);
    if (a >= 0 && b >= 0) {
      const [lo, hi] = a < b ? [a, b] : [b, a];
      for (let i = lo; i <= hi; i++) selected.add(order[i]);
      focusId = id;
      renderCached();
      return;
    }
  }
  if (additive) {
    if (selected.has(id)) {
      selected.delete(id);
      if (focusId === id) focusId = selected.size ? [...selected][0] : null;
    } else {
      selected.add(id);
      focusId = id;
    }
    anchorId = id;
  } else {
    selected.clear();
    selected.add(id);
    anchorId = id;
    focusId = id;
  }
  renderCached();
}

function remoteSelection() {
  return [...remoteSelected].map((id) => remoteBatchById.get(id)).filter(Boolean);
}

// Same selection model as a torrent: plain click selects one, Ctrl/Cmd
// toggles, Shift takes a range, and the two selections are mutually exclusive.
function toggleRemoteSelect(id, additive, ranged) {
  if (selected.size || focusId != null) {
    selected.clear();
    anchorId = null;
    focusId = null;
  }
  const order = [...remoteBatchById.keys()];
  if (ranged && remoteAnchor != null) {
    const a = order.indexOf(remoteAnchor);
    const b = order.indexOf(id);
    if (a >= 0 && b >= 0) {
      const [lo, hi] = a < b ? [a, b] : [b, a];
      for (let i = lo; i <= hi; i++) remoteSelected.add(order[i]);
      renderCached();
      return;
    }
  }
  if (additive) {
    if (remoteSelected.has(id)) remoteSelected.delete(id);
    else remoteSelected.add(id);
    remoteAnchor = id;
  } else {
    remoteSelected.clear();
    remoteSelected.add(id);
    remoteAnchor = id;
  }
  renderCached();
}

function selectionIds() {
  return [...selected];
}

// The rows the copy actions work on: the selection, in the order it appears on
// screen. A row the current filter hides still counts, because the filter is a
// view of the list and the selection was made explicitly.
function selectedRows() {
  const byId = new Map(((lastData && lastData.torrents) || []).map((t) => [t.id, t]));
  const chosen = new Map();
  for (const t of lastVisible) {
    if (selected.has(t.id)) chosen.set(t.id, t);
  }
  for (const id of selected) {
    if (!chosen.has(id) && byId.has(id)) chosen.set(id, byId.get(id));
  }
  return [...chosen.values()];
}

// ---- render ---------------------------------------------------------------

function show(view) {
  el.loginView.hidden = view !== "login";
  el.dashView.hidden = view === "login";
  el.dashView.classList.toggle("library-mode", view === "rr");
  const rr = document.getElementById("rr-view");
  if (rr) rr.hidden = view !== "rr";
  const libToggle = document.getElementById("rr-open");
  if (libToggle) libToggle.classList.toggle("on", view === "rr");
  const viewToggle = document.getElementById("view-toggle");
  if (viewToggle) viewToggle.title = view === "rr" ? "Back to transfers" : "Toggle card view";
  if (view === "dash" || view === "rr") {
    try {
      localStorage.setItem("mediabridge.view", view);
      if (view === "rr") localStorage.setItem("mediabridge.tab", mbLib.tab);
    } catch {}
  }
  if (view === "dash") void initClipboardPrompt();
}

function showBanner(message, info) {
  el.banner.textContent = message || "";
  el.banner.hidden = !message;
  el.banner.classList.toggle("info", !!info && !!message);
}

function render(data) {
  lastData = data;

  // Drop selections for torrents that no longer exist.
  const alive = new Set((data.torrents || []).map((t) => t.id));
  for (const id of [...selected]) {
    if (!alive.has(id)) selected.delete(id);
  }
  const remoteAlive = new Set((data.remoteBatches || []).map((b) => b.id));
  for (const id of [...remoteSelected]) {
    if (!remoteAlive.has(id)) remoteSelected.delete(id);
  }
  if (remoteAnchor != null && !remoteAlive.has(remoteAnchor)) remoteAnchor = null;
  if (focusId != null && !selected.has(focusId)) {
    focusId = selected.size ? [...selected][0] : null;
  }
  renderFilters(data.torrents || [], data.remoteBatches || []);

  // The Re-scan button is useless without an arr and is admin-only server
  // side, so it only appears when both are true. Admin status comes from the
  // global set at sign-in: the payload's "session" is Transmission's own
  // session info (rates, free space), which has no user in it.
  if (el.arrRefresh) {
    const arrs = data.arrs;
    const can = !data.localSort && !!(arrs && arrs.enabled) && isAdmin;
    el.arrRefresh.hidden = !can;
    if (el.arrRegrab) el.arrRegrab.hidden = !can;
    // Adding a download starts a transfer, so it is admin-only too.
    if (el.addOpen) el.addOpen.hidden = !isAdmin;
  if (el.remoteOpen) el.remoteOpen.hidden = !isAdmin;
    if (el.arrRegrab) {
      const missing = arrs
        ? (arrs.radarr?.unimported || 0) + (arrs.sonarr?.unimported || 0)
        : 0;
      el.arrRegrab.dataset.count = String(missing);
      el.arrRegrab.title = missing
        ? `${missing} download${missing === 1 ? "" : "s"} have no file in the library. Ask the arrs to search again.`
        : "Nothing is missing a file right now.";
    }
  }

  const rows = visibleTorrents(data);
  lastVisible = rows;

  // Always keep something selected so the details panel is never empty, unless
  // the selection is on a remote batch, which has no torrent to show.
  if (focusId == null && rows.length > 0 && remoteSelected.size === 0) {
    selected.add(rows[0].id);
    anchorId = rows[0].id;
    focusId = rows[0].id;
  }

  renderTable(rows);
  updateHead();
  updateToolbar();
  const remoteBatches = data.remoteBatches || [];
  renderCards(rows, remoteBatches);
  // After both renderers: renderCards empties #cards, so an empty-state box
  // placed before it would be discarded.
  setEmptyState(rows.length === 0 && remoteBatches.length === 0);

  renderStatusbar(data, rows.length);
  refreshDetails();
  // The overlay is opened from this list and sits on top of it, so it is fed
  // from the same poll rather than keeping a clock of its own.
  refreshMovieOverlay();
}

// Filters re-render from the cached payload — no network round trip.
function renderCached() {
  if (lastData) render(lastData);
}

function renderStatusbar(data, shown) {
  const total = data.count || 0;
  const active = data.activeCount || 0;
  const sel = selected.size;
  const s = data.session || {};
  const left = ["Transfers"];
  if (s.version) left.push(String(s.version).split(" ")[0]);
  left.push(`${shown}/${total} torrents`);
  left.push(sel === 1 ? "1 selected" : `${sel} selected`);
  left.push(`${active} active`);
  el.sbLeft.textContent = left.join(" · ");

  const right = [];
  right.push(`↓ ${rate(s.downloadSpeed)}`);
  right.push(`↑ ${rate(s.uploadSpeed)}`);
  if (typeof s.freeSpace === "number" && s.freeSpace >= 0) {
    right.push(`Free ${bytes(s.freeSpace)}`);
  }
  el.sbRates.textContent = right.join(" · ");
}

// ---- toolbar --------------------------------------------------------------

function updateToolbar() {
  el.toolbar.hidden = !isAdmin;
  // The copy count follows the selection, and this is the function that runs
  // whenever the selection changes.
  updateCopyList();
  if (!isAdmin) return;
  const has = selected.size > 0;
  for (const b of el.toolbar.querySelectorAll("button[data-action]")) {
    const a = b.dataset.action;
    // The arr buttons manage their own enabled state: Re-scan covers every
    // missing download rather than the selection, and Re-grab is enabled from
    // the count of missing downloads. Letting this loop disable them on an
    // empty selection overrode that.
    if (a.startsWith("arr-")) continue;
    // stop-seeding sweeps the whole session and needs no selection.
    b.disabled = a === "stop-seeding" ? false : !has;
  }
}

let askResolve = null;

function openAsk(opts) {
  if (askResolve) {
    const previous = askResolve;
    askResolve = null;
    previous(null);
  }
  return new Promise((resolve) => {
    askResolve = resolve;
    el.askTitle.textContent = opts.title || "Confirm";
    el.askMessage.textContent = opts.message || "";
    el.askMessage.hidden = !opts.message;
    el.askOk.textContent = opts.confirm || "OK";
    el.askOk.classList.toggle("danger", !!opts.danger);
    el.askCancel.textContent = opts.cancel || "Cancel";
    el.askInput.hidden = !opts.input;
    el.askInput.value = opts.input ? opts.value || "" : "";
    el.askInput.placeholder = opts.placeholder || "";
    el.askModal.hidden = false;
    if (opts.input) {
      el.askInput.focus();
      el.askInput.select();
    } else {
      el.askOk.focus();
    }
  });
}

function finishAsk(value) {
  const resolve = askResolve;
  askResolve = null;
  el.askModal.hidden = true;
  if (resolve) resolve(value);
}

function askConfirm(message, opts) {
  return openAsk({ ...(opts || {}), message }).then((value) => !!value);
}

function askText(title, value, message) {
  return openAsk({ title, message, input: true, value, confirm: "Save" });
}

if (el.askModal) {
  el.askOk.addEventListener("click", () => finishAsk(el.askInput.hidden ? true : el.askInput.value));
  el.askCancel.addEventListener("click", () => finishAsk(null));
  el.askClose.addEventListener("click", () => finishAsk(null));
  el.askModal.addEventListener("click", (ev) => {
    if (ev.target === el.askModal) finishAsk(null);
  });
  el.askInput.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter") {
      ev.preventDefault();
      finishAsk(el.askInput.value);
    }
    if (ev.key === "Escape") finishAsk(null);
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.askModal.hidden) finishAsk(null);
  });
}

async function toolbarAction(action) {
  const ids = selectionIds();
  if (action === "stop-seeding") {
    const ok = await askConfirm("Stop all seeding now and enforce a ratio limit of 0?\n\nNewly completed torrents will stop automatically from now on.", {
      title: "Stop seeding",
      confirm: "Stop seeding",
      danger: true,
    });
    if (!ok) return;
    doAction("stop-seeding", []);
    return;
  }
  if (action === "remove") {
    const n = ids.length;
    if (!n) return;
    const ok = await askConfirm(`Remove ${n} torrent${n === 1 ? "" : "s"}?\n\nDownloaded data is kept on disk.`, {
      title: "Remove downloads",
      confirm: "Remove",
      danger: true,
    });
    if (!ok) return;
  }
  doAction(action, ids);
}

// doAction posts one control action and re-renders from the fresh list the
// server returns, so there is no second round trip.
async function doAction(action, ids, extra) {
  suppressClipboard();
  try {
    const data = await api("api/torrents/action", {
      method: "POST",
      body: JSON.stringify({ action, ids, ...(extra || {}) }),
    });
    if (action === "stop-seeding" && typeof data.stoppedSeeding === "number") {
      showBanner(`Stopped ${data.stoppedSeeding} seeding torrent${data.stoppedSeeding === 1 ? "" : "s"}. Ratio limit 0 is now enforced.`, true);
    } else {
      showBanner("");
    }
    render(data);
  } catch (err) {
    showBanner(err.message);
  }
}

// ---- context menu ---------------------------------------------------------

const MENU_ITEMS = [
  { action: "resume", icon: "play", label: "Start" },
  { action: "force-start", icon: "play", label: "Force start" },
  { action: "pause", icon: "pause", label: "Pause" },
  { action: "verify", icon: "check", label: "Verify local data" },
  { action: "reannounce", icon: "refresh", label: "Update trackers" },
  { sep: true },
  { action: "move", icon: "folder", label: "Move data…" },
  { action: "rename", icon: "edit", label: "Rename…" },
  { sep: true },
  { action: "sort", icon: "sort", label: "Sort into library…" },
  { action: "identify", icon: "search", label: "Identify…" },
  { sep: true },
  { action: "copy-magnet", icon: "link", label: "Copy magnet link" },
  { action: "copy-path", icon: "copy", label: "Copy torrent path" },
  { action: "properties", icon: "info", label: "Properties" },
  { sep: true },
  { action: "remove", icon: "x", label: "Remove…" },
  { action: "remove-data", icon: "trash", label: "Remove and delete data…" },
];

function torrentById(id) {
  return (lastData && lastData.torrents || []).find((t) => t.id === id) || null;
}

function openMenu(x, y) {
  closeMenu();
  if (!isAdmin || selected.size === 0) return;

  for (const item of MENU_ITEMS) {
    if (item.sep) {
      const sep = document.createElement("div");
      sep.className = "menu-sep";
      el.menu.appendChild(sep);
      continue;
    }
    const b = document.createElement("button");
    b.type = "button";
    b.className = "menu-item" + (item.action === "remove-data" ? " danger" : "");
    const g = document.createElement("span");
    g.className = "menu-glyph";
    g.innerHTML = icon(item.icon);
    b.appendChild(g);
    const l = document.createElement("span");
    l.textContent = item.action === "sort" && selected.size > 1
      ? `Import ${selected.size} downloads…`
      : item.label;
    b.appendChild(l);
    b.addEventListener("click", () => {
      closeMenu();
      menuAction(item.action);
    });
    el.menu.appendChild(b);
  }

  el.menu.hidden = false;
  const pad = 8;
  const rect = el.menu.getBoundingClientRect();
  el.menu.style.left = Math.min(x, window.innerWidth - rect.width - pad) + "px";
  el.menu.style.top = Math.min(y, window.innerHeight - rect.height - pad) + "px";
}

function closeMenu() {
  el.menu.hidden = true;
  el.menu.replaceChildren();
}

async function menuAction(action) {
  suppressClipboard();
  const ids = selectionIds();
  const first = ids.length ? torrentById(ids[0]) : null;

  switch (action) {
    case "copy-magnet":
      if (first) fetchMagnet(first);
      return;
    case "copy-path":
      if (first) copyText(`${first.downloadDir || ""}/${first.name || ""}`.replace(/\/+/g, "/"), "torrent path");
      return;
    case "sort": {
      if (!first) return;
      if (ids.length > 1) {
        openBulkSort(ids);
        return;
      }
      openSort(first.id);
      return;
    }
    case "identify": {
      if (!first) return;
      if (ids.length !== 1) {
        showBanner("Identify works on one download at a time.");
        return;
      }
      openIdentify(first.id);
      return;
    }
    case "properties":
      detailTab = "general";
      syncTabs();
      el.details.scrollIntoView({ block: "nearest" });
      return;
    case "move": {
      if (!first) return;
      const loc = await askText("Move data", first.downloadDir || "", "Move data to folder:");
      if (loc == null) return;
      if (!loc.trim()) {
        showBanner("Move cancelled: empty folder.");
        return;
      }
      doAction("move", ids, { location: loc.trim() });
      return;
    }
    case "rename": {
      if (ids.length !== 1 || !first) {
        showBanner("Rename targets exactly one torrent.");
        return;
      }
      const name = await askText("Rename", first.name || "", "New name:");
      if (name == null) return;
      if (!name.trim()) {
        showBanner("Rename cancelled: empty name.");
        return;
      }
      doAction("rename", ids, { name: name.trim() });
      return;
    }
    case "remove-data": {
      const n = ids.length;
      if (!n) return;
      const ok = await askConfirm(`DELETE downloaded data for ${n} torrent${n === 1 ? "" : "s"}?\n\nThis cannot be undone.`, {
        title: "Delete downloaded data",
        confirm: "Delete",
        danger: true,
      });
      if (!ok) {
        return;
      }
      doAction("remove-data", ids);
      return;
    }
    default:
      doAction(action, ids);
  }
}

async function fetchMagnet(t) {
  try {
    const d = await api(`api/torrent?id=${encodeURIComponent(t.id)}`);
    if (d.magnetLink) {
      copyText(d.magnetLink, "magnet link");
    } else {
      showBanner("No magnet link for this torrent.");
    }
  } catch (err) {
    showBanner(err.message);
  }
}

async function copyText(text, what) {
  try {
    await navigator.clipboard.writeText(text);
    showBanner(`Copied ${what}.`, true);
  } catch {
    // Clipboard API needs a secure context; fall back to a textarea.
    try {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
      showBanner(`Copied ${what}.`, true);
    } catch {
      showBanner("Copy failed: clipboard unavailable.");
    }
  }
}

// ---- daemon settings ------------------------------------------------------
// Schema-driven modal over session-get/session-set. Fields the daemon does
// not report are disabled, never sent. Day bitmask assumes Sunday=1 through
// Saturday=64 (matches the client's own day order); the daemon keeps
// whatever it has when untouched.

const SETTING_SCHEMA = [
  { tab: "download", label: "Download", fields: [
    { key: "download-dir", label: "Default download directory", type: "text" },
    { key: "incomplete-dir-enabled", label: "Use incomplete directory", type: "check" },
    { key: "incomplete-dir", label: "Incomplete directory", type: "text" },
    { key: "rename-partial-files", label: "Add .part extension to incomplete files", type: "check" },
    { key: "cache-size-mb", label: "Disk cache (MiB)", type: "number", min: 1, max: 4096 },
    { key: "seedRatioLimited", label: "Stop at seed ratio", type: "check" },
    { key: "seedRatioLimit", label: "Seed ratio", type: "decimal", min: 0, max: 10000, step: "0.05" },
    { key: "idle-seeding-limit-enabled", label: "Stop seeding when idle", type: "check" },
    { key: "idle-seeding-limit", label: "Idle limit (minutes)", type: "number", min: 1, max: 10080 },
    { key: "start-added-torrents", label: "Start newly added torrents", type: "check" },
  ]},
  { tab: "network", label: "Network", fields: [
    { key: "peer-port", label: "Incoming port", type: "number", min: 1, max: 65535 },
    { key: "peer-port-random-on-start", label: "Random port on startup", type: "check" },
    { key: "port-forwarding-enabled", label: "Enable port forwarding", type: "check" },
    { key: "peer-limit-global", label: "Global peer limit", type: "number", min: 1, max: 10000 },
    { key: "peer-limit-per-torrent", label: "Peers per torrent", type: "number", min: 1, max: 10000 },
    { key: "pex-enabled", label: "Peer exchange", type: "check" },
    { key: "dht-enabled", label: "Distributed hash table (DHT)", type: "check" },
    { key: "lpd-enabled", label: "Local peer discovery", type: "check" },
    { key: "utp-enabled", label: "µTP transport", type: "check" },
    { key: "encryption", label: "Encryption", type: "select", options: ["required", "preferred", "tolerated"] },
    { key: "blocklist-enabled", label: "Enable blocklist", type: "check" },
    { key: "blocklist-url", label: "Blocklist URL", type: "text" },
    { special: "port-test" },
  ]},
  { tab: "bandwidth", label: "Bandwidth", fields: [
    { key: "speed-limit-down-enabled", label: "Limit download speed", type: "check" },
    { key: "speed-limit-down", label: "Download limit (kB/s)", type: "number", min: 0, max: 10000000 },
    { key: "speed-limit-up-enabled", label: "Limit upload speed", type: "check" },
    { key: "speed-limit-up", label: "Upload limit (kB/s)", type: "number", min: 0, max: 10000000 },
    { key: "alt-speed-enabled", label: "Use alternative speed limits", type: "check" },
    { key: "alt-speed-down", label: "Alternative download (kB/s)", type: "number", min: 0, max: 10000000 },
    { key: "alt-speed-up", label: "Alternative upload (kB/s)", type: "number", min: 0, max: 10000000 },
    { key: "alt-speed-time-enabled", label: "Schedule alternative limits", type: "check" },
    { key: "alt-speed-time-begin", label: "Start time", type: "time" },
    { key: "alt-speed-time-end", label: "End time", type: "time" },
    { key: "alt-speed-time-day", label: "Schedule days", type: "days" },
  ]},
  { tab: "queue", label: "Queue", fields: [
    { key: "download-queue-enabled", label: "Enable download queue", type: "check" },
    { key: "download-queue-size", label: "Download queue size", type: "number", min: 0, max: 10000 },
    { key: "seed-queue-enabled", label: "Enable seeding queue", type: "check" },
    { key: "seed-queue-size", label: "Seeding queue size", type: "number", min: 0, max: 10000 },
    { key: "queue-stalled-enabled", label: "Ignore stalled torrents in queue limits", type: "check" },
    { key: "queue-stalled-minutes", label: "Stalled after (minutes)", type: "number", min: 1, max: 10080 },
  ]},
];

const DAY_NAMES = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
let settingsTab = "download";
let settingsData = null;

function minutesToTime(mins) {
  const m = Math.max(0, Math.min(1439, Math.round(mins || 0)));
  const h = String(Math.floor(m / 60)).padStart(2, "0");
  const mm = String(m % 60).padStart(2, "0");
  return `${h}:${mm}`;
}

function timeToMinutes(str) {
  const m = /^(\d{1,2}):(\d{2})/.exec(str || "");
  if (!m) return null;
  const mins = Number(m[1]) * 60 + Number(m[2]);
  if (mins < 0 || mins > 1439) return null;
  return mins;
}

function openSettings() {
  if (!isAdmin) return;
  el.settingsModal.hidden = false;
  el.settingsMsg.textContent = "";
  el.settingsMsg.className = "";
  settingsTab = "download";
  loadSettings();
}

function closeSettings() {
  el.settingsModal.hidden = true;
}

async function loadSettings() {
  el.settingsBody.innerHTML = '<p class="settings-loading">Loading…</p>';
  try {
    settingsData = await api("api/session-settings");
  } catch (err) {
    el.settingsBody.innerHTML = "";
    settingsMsg(err.message, false);
    return;
  }
  renderSettingsTabs();
  renderSettingsBody();
}

function renderSettingsTabs() {
  for (const b of el.settingsTabs.querySelectorAll("button[data-stab]")) {
    const on = b.dataset.stab === settingsTab;
    b.setAttribute("aria-selected", String(on));
    b.classList.toggle("on", on);
  }
  const ink = $("settings-ink");
  const btn = el.settingsTabs.querySelector("button.on");
  if (ink && btn && btn.offsetParent !== null) {
    ink.style.left = btn.offsetLeft + "px";
    ink.style.width = btn.offsetWidth + "px";
  }
}

function settingsVal(key) {
  return settingsData ? settingsData[key] : undefined;
}

function renderSettingsBody() {
  const tab = SETTING_SCHEMA.find((t) => t.tab === settingsTab);
  el.settingsBody.replaceChildren();
  if (!tab) return;

  for (const f of tab.fields) {
    if (f.special === "port-test") {
      const row = document.createElement("div");
      row.className = "setting-row";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "secondary-btn";
      btn.textContent = "Test port";
      const out = document.createElement("span");
      out.className = "port-result";
      btn.addEventListener("click", async () => {
        out.textContent = "Testing…";
        out.classList.remove("bad");
        try {
          const r = await api("api/port-test", { method: "POST" });
          const port = settingsVal("peer-port");
          out.textContent = r.open ? `Port ${port} is open.` : `Port ${port} is closed.`;
          out.classList.toggle("bad", !r.open);
        } catch (err) {
          out.textContent = err.message;
          out.classList.add("bad");
        }
      });
      row.appendChild(btn);
      row.appendChild(out);
      el.settingsBody.appendChild(row);
      continue;
    }

    const known = settingsData && Object.prototype.hasOwnProperty.call(settingsData, f.key);
    const wrap = document.createElement("div");
    wrap.className = "setting-row" + (f.type === "check" ? " setting-check" : "");

    if (f.type === "check") {
      const label = document.createElement("label");
      const input = document.createElement("input");
      input.type = "checkbox";
      input.dataset.key = f.key;
      input.checked = settingsVal(f.key) === true;
      input.disabled = !known;
      label.appendChild(input);
      const span = document.createElement("span");
      span.textContent = f.label;
      label.appendChild(span);
      wrap.appendChild(label);
    } else if (f.type === "select") {
      const label = document.createElement("label");
      label.textContent = f.label;
      label.htmlFor = "set-" + f.key;
      const sel = document.createElement("select");
      sel.id = "set-" + f.key;
      sel.dataset.key = f.key;
      sel.disabled = !known;
      for (const o of f.options) {
        const opt = document.createElement("option");
        opt.value = o;
        opt.textContent = o[0].toUpperCase() + o.slice(1);
        sel.appendChild(opt);
      }
      sel.value = settingsVal(f.key) || f.options[0];
      wrap.appendChild(label);
      wrap.appendChild(sel);
    } else if (f.type === "time") {
      const label = document.createElement("label");
      label.textContent = f.label;
      label.htmlFor = "set-" + f.key;
      const input = document.createElement("input");
      input.type = "time";
      input.id = "set-" + f.key;
      input.dataset.key = f.key;
      input.dataset.kind = "time";
      input.disabled = !known;
      const v = settingsVal(f.key);
      input.value = typeof v === "number" ? minutesToTime(v) : "09:00";
      wrap.appendChild(label);
      wrap.appendChild(input);
    } else if (f.type === "days") {
      const label = document.createElement("label");
      label.textContent = f.label;
      wrap.appendChild(label);
      const days = document.createElement("div");
      days.className = "days";
      days.dataset.key = f.key;
      days.dataset.kind = "days";
      const v = typeof settingsVal(f.key) === "number" ? settingsVal(f.key) : 127;
      DAY_NAMES.forEach((name, i) => {
        const l = document.createElement("label");
        l.className = "day";
        const cb = document.createElement("input");
        cb.type = "checkbox";
        cb.value = String(1 << i);
        cb.checked = (v & (1 << i)) !== 0;
        cb.disabled = !known;
        l.appendChild(cb);
        l.appendChild(document.createTextNode(" " + name));
        days.appendChild(l);
      });
      wrap.appendChild(days);
    } else {
      const label = document.createElement("label");
      label.textContent = f.label;
      label.htmlFor = "set-" + f.key;
      const input = document.createElement("input");
      input.dataset.key = f.key;
      if (f.type === "number" || f.type === "decimal") {
        input.type = "number";
        if (f.min != null) input.min = String(f.min);
        if (f.max != null) input.max = String(f.max);
        if (f.step) input.step = f.step;
        const v = settingsVal(f.key);
        input.value = typeof v === "number" ? String(v) : "";
        input.dataset.kind = f.type;
      } else {
        input.type = "text";
        input.value = settingsVal(f.key) ?? "";
      }
      input.disabled = !known;
      if (!known) input.title = "Not reported by this daemon";
      wrap.appendChild(label);
      wrap.appendChild(input);
    }
    el.settingsBody.appendChild(wrap);
  }
}

function settingsMsg(text, ok) {
  el.settingsMsg.textContent = text;
  el.settingsMsg.className = ok ? "ok" : "bad";
}

async function applySettings() {
  const payload = {};
  for (const input of el.settingsBody.querySelectorAll("[data-key]")) {
    if (input.disabled) continue;
    const key = input.dataset.key;
    const kind = input.dataset.kind;
    if (input.type === "checkbox" && !kind) {
      payload[key] = input.checked;
    } else if (kind === "time") {
      const mins = timeToMinutes(input.value);
      if (mins == null) {
        settingsMsg(`Bad time for ${key}.`, false);
        return;
      }
      payload[key] = mins;
    } else if (kind === "days") {
      let mask = 0;
      for (const cb of input.querySelectorAll('input[type="checkbox"]')) {
        if (cb.checked) mask |= Number(cb.value);
      }
      payload[key] = mask;
    } else if (kind === "number" || kind === "decimal") {
      if (input.value === "") continue;
      const n = Number(input.value);
      if (!Number.isFinite(n)) {
        settingsMsg(`Bad number for ${key}.`, false);
        return;
      }
      payload[key] = n;
    } else if (input.tagName === "SELECT" || input.type === "text") {
      payload[key] = input.value;
    }
  }
  try {
    await api("api/session-settings", { method: "POST", body: JSON.stringify(payload) });
    settingsMsg("Saved.", true);
    loadSettings();
  } catch (err) {
    settingsMsg(err.message, false);
  }
}

// ---- backdrop rotation ----------------------------------------------------
// Behind both login and dashboard, the pool backdrop swaps on an interval
// with a crossfade, then commits. Skipped in embeds (transparent there)
// and when rotation is off.
let backdropTimer = null;

function startBackdropRotation(info) {
  stopBackdropRotation();
  if (!info || !info.rotate || !(info.intervalMs > 0)) return;
  if (document.body.classList.contains("is-embedded")) return;
  if (!document.body.classList.contains("has-login-bg")) return;
  backdropTimer = setInterval(rotateBackdrop, info.intervalMs);
}

function stopBackdropRotation() {
  if (backdropTimer) {
    clearInterval(backdropTimer);
    backdropTimer = null;
  }
}

function rotateBackdrop() {
  if (document.hidden) return;
  if (!document.body.classList.contains("has-login-bg")) return;
  const img = new Image();
  img.onload = () => {
    let fade = document.getElementById("bg-fade");
    if (!fade) {
      fade = document.createElement("div");
      fade.id = "bg-fade";
      document.body.appendChild(fade);
    }
    fade.style.backgroundImage = `url("login-bg?r=${Date.now()}")`;
    fade.classList.add("on");
    setTimeout(() => {
      document.body.style.setProperty("--login-bg", `url('login-bg?r=${Date.now()}')`);
      fade.classList.remove("on");
    }, 1600);
  };
  img.src = `login-bg?r=${Date.now()}`;
}

// ---- details --------------------------------------------------------------

async function fetchDetails(id) {
  try {
    const d = await api(`api/torrent?id=${encodeURIComponent(id)}`);
    // A stamp of the data itself, so the renderer can tell a genuinely new
    // payload from the same one arriving again on a poll.
    lastDetail = { id, data: d, stamp: d && (d.downloadedEver + ":" + (d.rateDownload || 0)) };
    if (focusId === id) renderDetail();
  } catch (err) {
    if (focusId === id) {
      el.details.hidden = true;
    }
  }
}

function refreshDetails() {
  if (focusId == null || el.dashView.hidden || view === "cards") {
    el.details.hidden = true;
    syncResizerVisibility();
    return;
  }
  el.details.hidden = false;
  syncResizerVisibility();
  fetchDetails(focusId);
}

// syncTabs moves the selection and the sliding indicator together. The label
// animates in on every change, including re-picking the same tab, so the
// transition reads the same way each time.
let lastDetailTabAnimated = null;

function syncTabs() {
  for (const b of el.detailTabs.querySelectorAll("button[data-tab]")) {
    const on = b.dataset.tab === detailTab;
    b.setAttribute("aria-selected", String(on));
    b.classList.toggle("on", on);
    if (!on) continue;
    // Animate only when the tab actually changed. Re-triggering on every
    // render restarted the animation each poll, which reads as a flicker.
    if (lastDetailTabAnimated !== detailTab) {
      lastDetailTabAnimated = detailTab;
      if (b._swapCleanup) b._swapCleanup();
      b.classList.remove("tab-swap");
      void b.offsetWidth;
      b.classList.add("tab-swap");
      const onEnd = () => {
        b.classList.remove("tab-swap");
        b.removeEventListener("animationend", onEnd);
        b._swapCleanup = null;
      };
      b._swapCleanup = () => b.removeEventListener("animationend", onEnd);
      b.addEventListener("animationend", onEnd);
    }
  }
  moveInk();
}

// moveInk slides the tab indicator under the active tab. Positions are read
// from layout each time so it survives resizes and font loads.
function moveInk() {
  const ink = $("tab-ink");
  if (!ink) return;
  const btn = el.detailTabs.querySelector("button.on");
  if (!btn || btn.offsetParent === null) {
    // Nothing selected yet: hide rather than leave a stale bar parked at 0.
    ink.classList.add("tab-idle");
    return;
  }
  ink.classList.remove("tab-idle");
  ink.style.left = btn.offsetLeft + "px";
  ink.style.width = btn.offsetWidth + "px";
}

window.addEventListener("resize", () => {
  if (!el.details.hidden) moveInk();
  // The split is a proportion, so it has to be re-clamped whenever the
  // viewport changes or a pane would be squeezed past its floor.
  if (typeof applySplit === "function") applySplit();
  // Card shape is width-derived, so re-report on every resize: this is the
  // readout that catches a layout collapsing at a particular window size.
  if (typeof cardDiag === "function") cardDiag();
});

// ---- card view ------------------------------------------------------------
// Seerr-style poster grid. Artwork resolves lazily per torrent through
// /api/artwork (TMDB, server-side key) and is cached client-side; anything
// without a match keeps a title placeholder. The server decides the type: a
// label is the arr's own verdict and wins, and only an unlabelled download
// falls back to the release name. The label loop here covers a payload from an
// older server.

const artCache = new Map(); // id -> art object or null (no match)
const artAsked = new Map(); // id -> { name, at, tries }
const ART_RETRY_MS = 60 * 1000;
const ART_RETRY_MAX = 3;
const artPending = new Set();

function cardType(t) {
  if (t.mediaType === "tv" || t.mediaType === "movie" || t.mediaType === "game" || t.mediaType === "software") {
    return t.mediaType;
  }
  const labels = t.labels || [];
  for (const l of labels) {
    const low = String(l).toLowerCase();
    if (low.includes("sonarr") || low === "tv" || low.includes("tv-")) return "tv";
    if (low.includes("game")) return "game";
    if (low.includes("software")) return "software";
  }
  return "movie";
}

function typeLabel(type) {
  if (type === "tv") return "SERIES";
  if (type === "game") return "GAME";
  if (type === "software") return "APP";
  return "MOVIE";
}

function setView(next) {
  view = next === "cards" ? "cards" : "list";
  try {
    localStorage.setItem(VIEW_KEY, view);
  } catch {
    // Private mode: view just won't stick.
  }
  applyView();
  renderCached();
}

function applyView() {
  const cards = view === "cards";
  document.getElementById("dash-view").classList.toggle("cards-mode", cards);
  el.cards.hidden = !cards;
  // The filter tabs and search stay visible in both modes; the table and
  // details belong to list mode only.
  document.querySelector(".table-wrap").hidden = cards;
  if (cards) {
    el.details.hidden = true;
  }
  syncResizerVisibility();
  const toggle = el.viewToggle;
  if (toggle) {
    toggle.querySelector("[data-icon]").innerHTML = icon(cards ? "table" : "grid");
    toggle.title = cards ? "Switch to list view" : "Switch to card view";
  }
  // Card mode has no table headers, so it carries its own sort control.
  if (el.cardSort) el.cardSort.hidden = !cards;
  syncCardSort();
}

// syncCardSort keeps the card-mode control showing whatever sort is live,
// including sorts set by clicking a table header in list mode.
function syncCardSort() {
  if (!el.cardSortKey) return;
  el.cardSortKey.value = sortKey || "";
  if (el.cardSortDir) {
    el.cardSortDir.classList.toggle("desc", sortDir < 0);
    el.cardSortDir.disabled = !sortKey;
    el.cardSortDir.title = sortKey
      ? (sortDir > 0 ? "Ascending — click for descending" : "Descending — click for ascending")
      : "Pick a sort field first";
  }
}

// ---- copy the list --------------------------------------------------------
// The common case is a download that quietly stopped seeding: the film is still
// wanted, the release on disk is not, so it has to be found again somewhere
// else. The clipboard is the handoff to whatever search comes next.
//
// This copies the selection and nothing else. Select the releases worth
// replacing — shift and ctrl work as they do everywhere else in the table —
// and take exactly those. One title per line, no decoration, so the result
// pastes straight into a tracker search.
//
// Two flavours, because both are wanted at different moments. The clean title
// ("Popeye (1980)") is for finding a release of the film; the raw release name
// is for finding that exact release again, tracker tags and all.

let copyFlash = null;
let copyTip = null;
let copyTipTimer = null;

function copyListText(rows, raw) {
  return (rows || [])
    .map((t) => ((raw ? t.name : t.clean || t.name) || "").trim())
    .filter((name) => name)
    .join("\n");
}

// Confirmation anchored to the button. The page banner lives at the top of a
// scrolling column and is regularly out of sight, which made the copy look like
// it had done nothing.
function showCopyTip(text, anchor) {
  if (!copyTip) {
    copyTip = document.createElement("div");
    copyTip.className = "copy-tip";
    copyTip.setAttribute("role", "status");
    document.body.appendChild(copyTip);
  }
  copyTip.textContent = text;
  const r = anchor.getBoundingClientRect();
  copyTip.style.left = `${Math.round(r.left + r.width / 2)}px`;
  copyTip.style.top = `${Math.round(r.top - 9)}px`;
  copyTip.classList.add("on");
  clearTimeout(copyTipTimer);
  copyTipTimer = setTimeout(() => copyTip.classList.remove("on"), 2400);
}

// Keeps the button honest about what a click would copy, including when the
// answer is "nothing".
function updateCopyList() {
  if (!el.copyList) return;
  const rows = selectedRows();
  const n = rows.filter((t) => (t.name || "").trim()).length;
  el.copyList.disabled = n === 0;
  const count = n ? `(${n})` : "";
  if (el.copyListCount && el.copyListCount.textContent !== count) {
    el.copyListCount.textContent = count;
  }
  const title = n
    ? `${n} selected — click to copy the titles, right-click for the raw release names`
    : "Nothing selected";
  if (el.copyList.title !== title) {
    el.copyList.title = title;
    el.copyList.setAttribute("aria-label", title);
  }
}

function runCopyList(raw) {
  const rows = selectedRows();
  const text = copyListText(rows, raw);
  if (!text) {
    showBanner("Nothing selected to copy.");
    return;
  }
  const n = text.split("\n").length;
  const what = `${n} ${raw ? `raw release name${n === 1 ? "" : "s"}` : `title${n === 1 ? "" : "s"}`}`;
  copyText(text, what);
  el.copyList.classList.add("done");
  clearTimeout(copyFlash);
  copyFlash = setTimeout(() => el.copyList.classList.remove("done"), 1200);
  // The right-click mode is the one that needs saying: it is not the default,
  // and nothing else on the page reports which flavour just went to the
  // clipboard.
  if (raw) showCopyTip(`Copied ${what}, tracker tags and all`, el.copyList);
}

// ---- resizable list/details split -----------------------------------------
// The split is stored as a percentage of the space the two panes share, so it
// survives window resizes instead of pinning to a pixel height.

const SPLIT_KEY = "mediabridge.split";
const SPLIT_DEFAULT = 38;
// Floor for each pane. Below these the pane stops being usable, so the drag
// clamps rather than letting either side collapse to nothing.
const SPLIT_MIN_TABLE = 120;
const SPLIT_MIN_DETAILS = 150;

let splitPct = loadSplit();
let splitDrag = null;

function loadSplit() {
  try {
    const v = parseFloat(localStorage.getItem(SPLIT_KEY));
    if (Number.isFinite(v) && v >= 10 && v <= 85) return v;
  } catch {
    // Private mode or blocked storage: fall through to the default.
  }
  return SPLIT_DEFAULT;
}

function saveSplit() {
  try {
    localStorage.setItem(SPLIT_KEY, String(Math.round(splitPct * 10) / 10));
  } catch {
    // Non-fatal: the split just will not persist.
  }
}

// applySplit writes the height and clamps against the space actually
// available, which shrinks on short viewports.
function applySplit() {
  const dash = document.getElementById("dash-view");
  if (!dash) return;
  const total = dash.clientHeight;
  // Only the panes share this space; toolbar, filter bar and status bar do not.
  const paneSpace = Math.max(0, total - fixedChromeHeight());
  let h = (splitPct / 100) * paneSpace;
  const maxDetails = Math.max(0, paneSpace - SPLIT_MIN_TABLE);
  const minDetails = Math.min(SPLIT_MIN_DETAILS, maxDetails);
  h = Math.min(Math.max(h, minDetails), maxDetails);
  dash.style.setProperty("--details-h", Math.round(h) + "px");
}

// fixedChromeHeight is the vertical space the split does not get: the dash
// container's own padding, the toolbar, filter bar, status bar and the
// resizer strip. Getting this exact matters because it defines both the
// percentage basis and the floor clamp on the list.
function fixedChromeHeight() {
  const dash = document.getElementById("dash-view");
  let pad = 0;
  if (dash) {
    const cs = getComputedStyle(dash);
    pad = parseFloat(cs.paddingTop || 0) + parseFloat(cs.paddingBottom || 0);
  }
  const pick = (sel) => {
    const n = document.querySelector(sel);
    if (!n || n.hidden) return 0;
    const cs = getComputedStyle(n);
    return n.offsetHeight + parseFloat(cs.marginTop || 0) + parseFloat(cs.marginBottom || 0);
  };
  return pad + pick("#toolbar") + pick(".filterbar") + pick(".statusbar") +
    (el.resizer && !el.resizer.hidden
      ? el.resizer.offsetHeight +
        parseFloat(getComputedStyle(el.resizer).marginTop || 0) +
        parseFloat(getComputedStyle(el.resizer).marginBottom || 0)
      : 0);
}

// beginSplit records the grab point so dragging tracks the pointer delta.
// The divider is the details pane's top edge, so dragging up (decreasing
// clientY) must make the pane taller: height grows by how far the pointer
// moved above where it started.
function beginSplit(clientY) {
  const details = el.details;
  if (!details) return false;
  splitDrag = {
    startY: clientY,
    startH: details.getBoundingClientRect().height,
    space: Math.max(1, document.getElementById("dash-view").clientHeight - fixedChromeHeight()),
  };
  return true;
}

function updateSplit(clientY) {
  if (!splitDrag) return;
  const h = splitDrag.startH + (splitDrag.startY - clientY);
  let pct = (h / splitDrag.space) * 100;
  pct = Math.min(Math.max(pct, 10), 85);
  splitPct = pct;
  applySplit();
}

function initResizer() {
  if (!el.resizer) return;

  el.resizer.addEventListener("pointerdown", (ev) => {
    ev.preventDefault();
    if (!beginSplit(ev.clientY)) return;
    el.resizer.setPointerCapture(ev.pointerId);
    el.resizer.classList.add("dragging");
    document.body.style.userSelect = "none";
    document.body.style.cursor = "row-resize";
  });

  el.resizer.addEventListener("pointermove", (ev) => {
    if (!el.resizer.classList.contains("dragging")) return;
    updateSplit(ev.clientY);
  });

  const endDrag = (ev) => {
    if (!el.resizer.classList.contains("dragging")) return;
    el.resizer.classList.remove("dragging");
    splitDrag = null;
    document.body.style.userSelect = "";
    document.body.style.cursor = "";
    if (ev && ev.pointerId !== undefined && el.resizer.hasPointerCapture(ev.pointerId)) {
      el.resizer.releasePointerCapture(ev.pointerId);
    }
    saveSplit();
  };
  el.resizer.addEventListener("pointerup", endDrag);
  el.resizer.addEventListener("pointercancel", endDrag);

  el.resizer.addEventListener("dblclick", () => {
    splitPct = SPLIT_DEFAULT;
    applySplit();
    saveSplit();
  });

  // Keyboard equivalent: arrows nudge, Home/End jump to the extremes.
  el.resizer.addEventListener("keydown", (ev) => {
    const step = ev.shiftKey ? 10 : 2;
    let next = splitPct;
    if (ev.key === "ArrowUp") next = splitPct - step;
    else if (ev.key === "ArrowDown") next = splitPct + step;
    else if (ev.key === "Home") next = 10;
    else if (ev.key === "End") next = 85;
    else return;
    ev.preventDefault();
    splitPct = Math.min(Math.max(next, 10), 85);
    applySplit();
    saveSplit();
  });
}

// syncResizerVisibility shows the split handle only when the details pane is
// actually on screen; card mode has no details pane to divide.
function syncResizerVisibility() {
  if (!el.resizer) return;
  const show = view !== "cards" && el.details && !el.details.hidden;
  el.resizer.hidden = !show;
  applySplit();
}

// Cards are pooled and updated in place, like table rows. Rebuilding them on
// every render broke double-click: the first click re-rendered and replaced
// the element, so the browser never saw two clicks on one target and never
// fired dblclick. Reusing the node fixes that and also stops the progress
// sheen restarting every few seconds.
const cardPool = new Map();

// Remote batches live in the torrent grid itself: one card per season, in
// the same flow and at the same size as a torrent.
const remoteCardPool = new Map();

function remoteBatchCard(b) {
  const card = document.createElement("div");
  card.className = "card remote-batch-card";
  const poster = document.createElement("div");
  poster.className = "card-poster";
  card.appendChild(poster);
  card.appendChild(sortNode("span", "card-type remote", "REMOTE"));
  const season = sortNode("span", "card-season");
  season.hidden = true;
  card.appendChild(season);
  const shade = sortNode("div", "card-shade");
  const name = sortNode("div", "card-name");
  const meta = sortNode("div", "card-meta");
  const bar = sortNode("div", "card-bar");
  const fill = sortNode("div", "card-bar-fill");
  bar.appendChild(fill);
  shade.appendChild(name);
  shade.appendChild(meta);
  shade.appendChild(bar);
  card.appendChild(shade);
  card.__poster = poster;
  card.__season = season;
  card.__name = name;
  card.__meta = meta;
  card.__fill = fill;
  card.__imageItem = "";
  card.__batch = b;
  // Same interaction as a torrent card: click selects, Ctrl/Cmd toggles,
  // Shift takes a range, double-click opens, right-click selects and opens
  // the menu.
  card.addEventListener("click", (ev) => {
    toggleRemoteSelect(card.__batch.id, ev.ctrlKey || ev.metaKey, ev.shiftKey);
  });
  card.addEventListener("dblclick", (ev) => {
    ev.preventDefault();
    openRemoteBatch(card.__batch, poster);
  });
  card.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    if (!remoteSelected.has(card.__batch.id)) {
      selected.clear();
      anchorId = null;
      focusId = null;
      remoteSelected.clear();
      remoteSelected.add(card.__batch.id);
      remoteAnchor = card.__batch.id;
      renderCached();
    }
    openRemoteBatchMenu(ev.clientX, ev.clientY, card.__batch);
  });
  return card;
}

function updateRemoteBatchCard(card, b) {
  card.__batch = b;
  card.className = "card remote-batch-card " + (b.status || "");
  card.classList.toggle("selected", remoteSelected.has(b.id));
  card.__name.textContent = b.title || "Remote download";
  const pct = b.total > 0 ? Math.round((b.done / b.total) * 100) : (b.jobs ? Math.round((b.doneJobs / b.jobs) * 100) : 0);
  const unit = b.jobs === 1 ? "file" : "episodes";
  let sub = `Remote - ${b.doneJobs || 0}/${b.jobs || 0} ${unit} - ${pct}%`;
  if (b.status === "done") sub = `Done - ${b.jobs} ${unit}${(Number(b.imported) || 0) >= (Number(b.doneJobs) || 0) ? " - imported" : ""}`;
  else if (b.status === "paused") sub = "Paused";
  else if (b.status === "cancelled") sub = "Cancelled";
  else if (b.failed) sub = `${b.failed} failed`;
  card.__meta.textContent = sub;
  const done = Number(b.done) || 0;
  if (card.__lastDone === undefined || done > card.__lastDone) card.__lastMoved = Date.now();
  card.__lastDone = done;
  const active = b.status === "downloading" && Date.now() - (card.__lastMoved || 0) < 8000;
  card.classList.toggle("is-active", active);
  if (card.__season) {
    const seasons = b.seasons || "";
    card.__season.hidden = !seasons;
    if (seasons && card.__season.textContent !== seasons) card.__season.textContent = seasons;
  }
  card.__fill.style.width = Math.max(0, Math.min(100, pct)) + "%";
  const image = b.poster || (b.imageItem
    ? `api/remote/image?account=${encodeURIComponent(b.accountId)}&item=${encodeURIComponent(b.imageItem)}`
    : "");
  if (image !== card.__imageItem) {
    card.__imageItem = image;
    card.__poster.replaceChildren();
    if (image) {
      const img = document.createElement("img");
      img.alt = "";
      img.src = image;
      img.addEventListener("error", () => {
        img.remove();
        if (!card.__poster.querySelector(".card-fallback")) card.__poster.appendChild(sortNode("div", "card-fallback", "?"));
      });
      card.__poster.appendChild(img);
    } else {
      card.__poster.appendChild(sortNode("div", "card-fallback", "?"));
    }
  }
}

function renderRemoteBatches(batches) {
  const wrap = el.cards;
  if (!wrap) return;
  const seen = new Set();
  const ordered = [];
  remoteBatchById.clear();
  for (const b of batches) {
    seen.add(b.id);
    remoteBatchById.set(b.id, b);
    let card = remoteCardPool.get(b.id);
    if (!card) {
      card = remoteBatchCard(b);
      remoteCardPool.set(b.id, card);
    }
    updateRemoteBatchCard(card, b);
    ordered.push(card);
  }
  for (const [id, card] of remoteCardPool) {
    if (seen.has(id)) continue;
    card.remove();
    remoteCardPool.delete(id);
  }
  const current = [...wrap.querySelectorAll(".remote-batch-card")];
  if (current.length !== ordered.length || current.some((card, i) => card !== ordered[i])) {
    for (const card of ordered) wrap.appendChild(card);
  }
}

function openRemoteBatchMenu(x, y, b) {
  if (!b) return;
  closeMenu();
  const add = (glyphName, label, action, danger) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "menu-item" + (danger ? " danger" : "");
    const glyph = document.createElement("span");
    glyph.className = "menu-glyph";
    glyph.innerHTML = icon(glyphName);
    btn.appendChild(glyph);
    btn.appendChild(document.createTextNode(label));
    btn.addEventListener("click", () => {
      closeMenu();
      action();
    });
    el.menu.appendChild(btn);
  };
  const sep = () => {
    const line = document.createElement("div");
    line.className = "menu-sep";
    el.menu.appendChild(line);
  };
  const poster = () => remoteCardPool.get(b.id)?.querySelector(".card-poster");
  const chosen = remoteSelection();
  const list = chosen.length ? chosen : [b];
  const each = (fn) => {
    for (const x of list) fn(x);
  };
  const act = (action) => each((x) => void remoteBatchAction(x, action));
  add("play", "Start", () => act("start"));
  add("play", "Force start", () => act("force-start"));
  add("pause", "Pause", () => act("stop"));
  const failed = list.reduce((n, x) => n + (Number(x.failed) || 0), 0);
  if (failed) {
    add("refresh", `Retry failed (${failed})`, () =>
      each((x) => {
        if (Number(x.failed)) void retryRemoteBatch(x);
      })
    );
  }
  sep();
  const sortable = list.filter((x) => (Number(x.doneJobs) || 0) > 0 && (Number(x.imported) || 0) < (Number(x.doneJobs) || 0));
  if (sortable.length) {
    add("sort", sortable.length > 1 ? `Import ${sortable.length} downloads\u2026` : "Sort into library\u2026", () =>
      sortable.length > 1 ? openRemoteBulkSort(sortable) : openRemoteSort(b)
    );
  }
  add("search", "Identify\u2026", () => {
    if (list.length !== 1) {
      showBanner("Identify works on one download at a time.");
      return;
    }
    openIdentify(0, b);
  });
  sep();
  add("copy", "Copy torrent path", () =>
    copyText(list.length === 1 ? list[0].path || "" : list.map((x) => x.path || "").join("\n"), "remote path")
  );
  add("info", "Properties", () => openRemoteBatch(b, poster()));
  sep();
  add("x", "Remove\u2026", () => removeRemoteBatches(list, false));
  add("trash", "Remove and delete data\u2026", () => removeRemoteBatches(list, true), true);
  el.menu.hidden = false;
  const pad = 8;
  const rect = el.menu.getBoundingClientRect();
  el.menu.style.left = Math.min(x, window.innerWidth - rect.width - pad) + "px";
  el.menu.style.top = Math.min(y, window.innerHeight - rect.height - pad) + "px";
}
async function remoteJobAction(job, action) {
  try {
    await api("api/remote/jobs/action", {
      method: "POST",
      body: JSON.stringify({ action, id: job.id, accountId: job.accountId }),
    });
    await loadRemoteJobs();
    void tick();
  } catch (err) {
    remoteMsg(String(err.message || err), true);
  }
}

async function remoteBatchAction(b, action) {
  try {
    await api("api/remote/jobs/action", {
      method: "POST",
      body: JSON.stringify({ action, batchId: b.id, accountId: b.accountId }),
    });
    await tick();
    if (!el.remoteModal.hidden) await loadRemoteJobs();
  } catch (err) {
    showBanner(String(err.message || err));
  }
}

async function retryRemoteBatch(b) {
  try {
    const res = await api("api/remote/jobs/retry", { method: "POST", body: JSON.stringify({ batchId: b.id, accountId: b.accountId }) });
    showBanner(`${res.retried || 0} file(s) queued for retry.`, true);
    await tick();
    if (!el.remoteModal.hidden) await loadRemoteJobs();
  } catch (err) {
    showBanner(String(err.message || err));
  }
}

async function cancelRemoteBatch(b) {
  try {
    await api("api/remote/jobs/cancel", { method: "POST", body: JSON.stringify({ batchId: b.id }) });
    await tick();
    if (!el.remoteModal.hidden) await loadRemoteJobs();
  } catch (err) {
    showBanner(String(err.message || err));
  }
}

async function removeRemoteBatch(b, deleteData) {
  return removeRemoteBatches([b], deleteData);
}

async function removeRemoteBatches(list, deleteData) {
  if (!list.length) return;
  const one = list.length === 1;
  const text = deleteData
    ? one
      ? `Delete the staged files for "${list[0].title}"? This cannot be undone.`
      : `Delete the staged files for ${list.length} remote downloads? This cannot be undone.`
    : one
      ? `Remove "${list[0].title}" from the download list? The staged files stay on disk.`
      : `Remove ${list.length} remote downloads from the list? The staged files stay on disk.`;
  const ok = await askConfirm(text, {
    title: deleteData ? "Delete staged files" : "Remove remote downloads",
    confirm: deleteData ? "Delete" : "Remove",
    danger: deleteData,
  });
  if (!ok) return;
  try {
    for (const b of list) {
      await api("api/remote/jobs/action", {
        method: "POST",
        body: JSON.stringify({ action: deleteData ? "remove-data" : "remove", batchId: b.id, accountId: b.accountId }),
      });
    }
    await tick();
    if (!el.remoteModal.hidden) await loadRemoteJobs();
  } catch (err) {
    showBanner(String(err.message || err));
  }
}

async function importRemoteBatch(b) {
  try {
    await api("api/remote/jobs/import", { method: "POST", body: JSON.stringify({ batchId: b.id }) });
    showBanner("Import started.", true);
    await tick();
  } catch (err) {
    showBanner(String(err.message || err));
  }
}
function renderCards(rows, batches) {
  if (view !== "cards") return;
  if (prefGet("group-series") === "on") {
    renderGroupCards(rows, batches);
    return;
  }
  // Stable order: table sorts carry over, otherwise alphabetical. The raw
  // server order shuffles as transfer rates change, which is maddening here.
  const ordered = sortKey
    ? rows
    : [...rows].sort((a, b) => {
      const an = (a.name || "").toLowerCase();
      const bn = (b.name || "").toLowerCase();
      return an < bn ? -1 : 1;
    });
  lastVisible = ordered;

  const seen = new Set();
  const orderedCards = [];

  for (const t of ordered) {
    seen.add(t.id);
    let card = cardPool.get(t.id);
    if (!card) {
      card = cardFor(t);
      cardPool.set(t.id, card);
    }
    updateCard(card, t);
    orderedCards.push(card);
  }
  for (const [id, card] of cardPool) {
    if (seen.has(id)) continue;
    card.remove();
    cardPool.delete(id);
  }
  // Only touch the DOM when the order actually changed. Re-appending cards
  // that are already in place moves every one of them, which repaints each
  // poster and reads as the grid reloading several times a second.
  const currentCards = [...el.cards.querySelectorAll(":scope > .card[data-id]")];
  const sameOrder = currentCards.length === orderedCards.length &&
    currentCards.every((card, i) => card === orderedCards[i]);
  if (!sameOrder) {
    for (const card of orderedCards) el.cards.appendChild(card);
  }
  renderRemoteBatches(batches || []);
  if (el.cardsEmpty) {
    el.cardsEmpty.remove();
    el.cardsEmpty = null;
  }

  paintCards();
  cardDiag();
  for (const t of ordered) {
    if (!artCache.has(t.id)) void fetchArt(t.id, t.name);
    else if (needsArtRetry(t)) void fetchArt(t.id, t.name, true);
  }
}

function pad2(value) {
  return String(value).padStart(2, "0");
}

function seriesKeyOf(t) {
  const name = String(t.name || "");
  let m = /^(.*?)[.\s_-]+S\d{1,3}(?:E\d{1,4})?\b/i.exec(name);
  if (!m) m = /^(.*?)[.\s_-]+S\d{1,3}\b/i.exec(name);
  if (!m) return "";
  return m[1].replace(/[._]+/g, " ").replace(/\s+/g, " ").trim().toLowerCase();
}

const groupCardPool = new Map();

function buildGroupCard(key) {
  const card = document.createElement("div");
  card.className = "card group-card";
  const poster = document.createElement("div");
  poster.className = "card-poster";
  card.appendChild(poster);
  const badge = document.createElement("span");
  badge.className = "card-type tv";
  badge.textContent = "SERIES";
  card.appendChild(badge);
  const season = document.createElement("span");
  season.className = "card-season";
  card.appendChild(season);
  const shade = document.createElement("div");
  shade.className = "card-shade";
  const nm = document.createElement("div");
  nm.className = "card-name";
  shade.appendChild(nm);
  const metaEl = document.createElement("div");
  metaEl.className = "card-meta";
  shade.appendChild(metaEl);
  const bar = document.createElement("div");
  bar.className = "card-bar";
  const fill = document.createElement("div");
  fill.className = "card-bar-fill";
  bar.appendChild(fill);
  shade.appendChild(bar);
  card.appendChild(shade);
  const ids = [];
  card.addEventListener("click", () => {
    if (ids.every((id) => selected.has(id))) return;
    selected.clear();
    ids.forEach((id) => selected.add(id));
    anchorId = ids[0];
    focusId = ids[0];
    renderCached();
  });
  card.addEventListener("dblclick", (ev) => {
    ev.preventDefault();
    openMovie(ids[0], poster);
  });
  card.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    if (!ids.every((id) => selected.has(id))) {
      selected.clear();
      ids.forEach((id) => selected.add(id));
      anchorId = ids[0];
      focusId = ids[0];
      renderCached();
    }
    openMenu(ev.clientX, ev.clientY);
  });
  return { card, ids, poster, nm, metaEl, seasonEl: season, fill };
}

function updateGroupCard(entry, g) {
  const first = g.members[0];
  const art = artCache.get(first.id) || null;
  const title = (art && art.title) || g.key.replace(/\b\w/g, (c) => c.toUpperCase());
  if (entry.nm.textContent !== title) entry.nm.textContent = title;
  if (art && art.poster && entry.poster.dataset.url !== art.poster) {
    entry.poster.style.backgroundImage = `url("${art.poster}")`;
    entry.poster.dataset.url = art.poster;
    entry.poster.classList.add("has-art");
    const fb = entry.poster.querySelector(".card-fallback");
    if (fb) fb.remove();
  }
  const active = g.members.filter((m) => transferring(m)).length;
  const total = g.members.reduce((n, m) => n + (m.totalSize || 0), 0);
  const pct = Math.round(g.members.reduce((n, m) => n + (m.percentDone || 0) * 100, 0) / g.members.length);
  const label = `${g.members.length} episode${g.members.length === 1 ? "" : "s"} · ${active ? `${active} active · ` : ""}${bytes(total)}`;
  if (entry.metaEl.textContent !== label) entry.metaEl.textContent = label;
  entry.card.title = `${title}\n${label}\n${g.members.map((m) => m.name).join("\n")}`;
  const seasonNumbers = [...new Set(g.members.map((m) => episodeBadge(m.name)).filter(Boolean).map((b) => Number(b.slice(1).split("E")[0])))];
  seasonNumbers.sort((a, b) => a - b);
  const seasonText = seasonNumbers.length
    ? (seasonNumbers[0] === seasonNumbers[seasonNumbers.length - 1]
      ? `S${pad2(seasonNumbers[0])}`
      : `S${pad2(seasonNumbers[0])}-S${pad2(seasonNumbers[seasonNumbers.length - 1])}`)
    : "";
  entry.seasonEl.hidden = !seasonText;
  if (seasonText && entry.seasonEl.textContent !== seasonText) entry.seasonEl.textContent = seasonText;
  entry.fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
  entry.ids.length = 0;
  entry.ids.push(...g.members.map((m) => m.id));
  const allSelected = entry.ids.every((id) => selected.has(id));
  entry.card.classList.toggle("selected", allSelected);
}

function renderGroupCards(rows, batches) {
  lastVisible = rows;
  const groups = [];
  const index = new Map();
  const singles = [];
  for (const t of rows) {
    const key = seriesKeyOf(t);
    if (!key) {
      singles.push(t);
      continue;
    }
    let g = index.get(key);
    if (!g) {
      g = { key, members: [] };
      index.set(key, g);
      groups.push(g);
    }
    g.members.push(t);
  }
  const liveKeys = new Set();
  const ordered = [];
  for (const t of singles) {
    let card = cardPool.get(t.id);
    if (!card) {
      card = cardFor(t);
      cardPool.set(t.id, card);
    }
    ordered.push(card);
    liveKeys.add("t" + t.id);
  }
  for (const g of groups) {
    if (g.members.length === 1) {
      const t = g.members[0];
      let card = cardPool.get(t.id);
      if (!card) {
        card = cardFor(t);
        cardPool.set(t.id, card);
      }
      ordered.push(card);
      liveKeys.add("t" + t.id);
      continue;
    }
    const key = "g:" + g.key;
    let entry = groupCardPool.get(key);
    if (!entry) {
      entry = buildGroupCard(key);
      groupCardPool.set(key, entry);
    }
    updateGroupCard(entry, g);
    ordered.push(entry.card);
    liveKeys.add(key);
  }
  for (const [key, entry] of groupCardPool) {
    if (!liveKeys.has(key)) {
      entry.card.remove();
      groupCardPool.delete(key);
    }
  }
  for (const [id, card] of cardPool) {
    if (!liveKeys.has("t" + id)) {
      card.remove();
      cardPool.delete(id);
    }
  }
  const kids = el.cards.children;
  const sameOrder = ordered.length === kids.length && ordered.every((c, i) => kids[i] === c);
  if (!sameOrder) {
    for (const c of ordered) el.cards.appendChild(c);
  }
  renderRemoteBatches(batches || []);
  if (el.cardsEmpty) {
    el.cardsEmpty.remove();
    el.cardsEmpty = null;
  }
  paintCards();
  cardDiag();
  for (const g of groups) {
    const t = g.members[0];
    if (!artCache.has(t.id)) void fetchArt(t.id, t.name);
  }
}

function updateCard(card, t) {
  const pct = Math.floor((t.percentDone || 0) * 100);
  const type = cardType(t);
  const art = artCache.get(t.id) || null;
  card.classList.toggle("selected", selected.has(t.id));
  setClass(card, "is-active", transferring(t));

  const typeBadge = card.querySelector(".card-type");
  if (typeBadge) {
    typeBadge.className = "card-type " + type;
    typeBadge.textContent = typeLabel(type);
  }
  const seasonBadge = episodeBadge(t.name);
  if (card.__season) {
    card.__season.hidden = !seasonBadge;
    if (seasonBadge && card.__season.textContent !== seasonBadge) card.__season.textContent = seasonBadge;
  }

  // Arr badge appears and disappears, so it is swapped rather than patched.
  const haveBadge = card.querySelector(".card-badge");
  const wantBadge = arrProblem(t);
  if (wantBadge && (!haveBadge || haveBadge.classList.contains("stuck") !== (t.arr.state === "stuck"))) {
    if (haveBadge) haveBadge.remove();
    const ab = arrBadge(t);
    ab.classList.add("card-badge");
    card.appendChild(ab);
  } else if (!wantBadge && haveBadge) {
    haveBadge.remove();
  } else if (wantBadge && haveBadge) {
    haveBadge.title = arrProblemText(t);
  }

  card.title = `${t.name}\n${statusLabel(t)} ${pct}%`;

  // Progress and status change every poll, so they are written here. The name
  // and meta line are left to paintCards, which only touches them when the
  // artwork arrives.
  const fill = card.querySelector(".card-bar-fill");
  if (fill) fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
}

function episodeBadge(name) {
  const text = String(name || "");
  const seasonEpisode = /\bS(\d{1,3})(?:E(\d{1,4}))?\b/i.exec(text);
  if (seasonEpisode) {
    const season = String(seasonEpisode[1]).padStart(2, "0");
    return seasonEpisode[2] ? `S${season}E${String(seasonEpisode[2]).padStart(2, "0")}` : `S${season}`;
  }
  const cross = /\b(\d{1,3})x(\d{1,4})\b/i.exec(text);
  if (cross) return `S${String(cross[1]).padStart(2, "0")}E${String(cross[2]).padStart(2, "0")}`;
  return "";
}

function cardFor(t) {
  const pct = Math.floor((t.percentDone || 0) * 100);
  const type = cardType(t);
  const art = artCache.get(t.id) || null;

  const card = document.createElement("div");
  card.className = "card" + (selected.has(t.id) ? " selected" : "");
  card.dataset.id = String(t.id);

  const poster = document.createElement("div");
  poster.className = "card-poster";
  if (art && art.poster) {
    poster.style.backgroundImage = `url("${art.poster}")`;
    poster.dataset.url = art.poster;
    poster.classList.add("has-art");
  } else {
    const fb = document.createElement("div");
    fb.className = "card-fallback";
    fb.textContent = "?";
    fb.title = "No poster found";
    poster.appendChild(fb);
  }
  card.appendChild(poster);

  const badge = document.createElement("span");
  badge.className = "card-type " + type;
  badge.textContent = typeLabel(type);
  card.appendChild(badge);

  const season = document.createElement("span");
  season.className = "card-season";
  season.hidden = true;
  card.appendChild(season);
  card.__season = season;

  if (arrProblem(t)) {
    const ab = arrBadge(t);
    ab.classList.add("card-badge");
    card.appendChild(ab);
  }

  const shade = document.createElement("div");
  shade.className = "card-shade";
  const nm = document.createElement("div");
  nm.className = "card-name";
  nm.textContent = (art && art.title) || t.name;
  shade.appendChild(nm);
  const meta = document.createElement("div");
  meta.className = "card-meta";
  meta.textContent = cardMetaText(t, art);
  shade.appendChild(meta);
  const bar = document.createElement("div");
  bar.className = "card-bar";
  const fill = document.createElement("div");
  fill.className = "card-bar-fill";
  fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
  bar.appendChild(fill);
  shade.appendChild(bar);
  card.appendChild(shade);

  card.title = `${t.name}\n${statusLabel(t)} ${pct}%`;
  // Same selection model as the table: plain click selects one, Ctrl/Cmd
  // toggles, Shift takes a range. Right-click selects-and-opens the menu.
  card.addEventListener("click", (ev) => {
    toggleSelect(t.id, ev.ctrlKey || ev.metaKey, ev.shiftKey);
  });
  // Double click opens the detail overlay. Single click still selects, which
  // is what makes multi-select work.
  card.addEventListener("dblclick", (ev) => {
    ev.preventDefault();
    openMovie(t.id, card.querySelector(".card-poster") || card);
  });
  card.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    if (!selected.has(t.id)) {
      selected.clear();
      selected.add(t.id);
      anchorId = t.id;
      focusId = t.id;
      renderCached();
    }
    openMenu(ev.clientX, ev.clientY);
  });
  return card;
}

// cardDiag keeps the build tag stable. Layout geometry used to be reported
// here too, which is worth remembering as a method: the applied CSS can be
// stale while the served CSS is correct, so reading a real resolved box off the
// page settles questions a server-side check cannot. It was removed only
// because the specific bug it was watching for is fixed and the CLIPPED
// warning now fires on every card.
function cardDiag() {
  const tag = document.getElementById("build-tag");
  if (!tag) return;
  const base = tag.dataset.base || tag.textContent.split(" · ")[0];
  tag.dataset.base = base;
  // The build tag and nothing else. It used to also report the card and poster
  // geometry and shout CLIPPED when they disagreed, which was for a card-sizing
  // bug that is long fixed; it now fires constantly and reads like an error,
  // which is worse than useless when something else is actually broken.
  const text = base;
  // Only touch the DOM when something actually changed. This runs on every
  // poll, and rewriting identical text still mutates the node and repaints.
  if (tag.textContent !== text) {
    tag.textContent = text;
    tag.title = `build ${base}. Changes on every update: if this differs from the one I quote, hard-refresh.`;
    tag.classList.remove("diag-bad");
  }
}

// cardMetaText builds the "2021 · Downloading · 57%" line. Shared by initial
// paint and late art arrivals so both agree.
function cardMetaText(t, art) {
  const pct = Math.floor((t.percentDone || 0) * 100);
  const bits = [];
  if (art && art.year) bits.push(String(art.year));
  bits.push(statusLabel(t));
  bits.push(`${pct}%`);
  return bits.join(" · ");
}

// paintCards fills in posters and clean titles that arrived after first
// paint. Cards persist between renders, so this only has to apply the change
// once per title rather than rebuilding the grid.
function paintCards() {
  if (view !== "cards") return;
  for (const card of el.cards.querySelectorAll(".card[data-id]")) {
    const id = Number(card.dataset.id);
    const art = artCache.get(id);
    if (!art || !art.title) continue;
    const t = torrentById(id);
    const nm = card.querySelector(".card-name");
    if (nm) nm.textContent = art.title;
    const meta = card.querySelector(".card-meta");
    if (meta && t) meta.textContent = cardMetaText(t, art);
    if (!art.poster) continue;
    const poster = card.querySelector(".card-poster");
    if (poster && poster.dataset.url !== art.poster) {
      poster.style.backgroundImage = `url("${art.poster}")`;
      poster.dataset.url = art.poster;
      poster.classList.add("has-art");
      poster.replaceChildren();
    }
  }
  cardDiag();
}

// A lookup made before Transmission has the real name must not stick for the
// life of the page, and a transient miss should get another chance. Cached
// misses are retried when the name changes or, a few times, after a minute.
function needsArtRetry(t) {
  const asked = artAsked.get(t.id);
  if (!asked) return false;
  const art = artCache.get(t.id);
  if (art && art.poster) return false;
  if (asked.name !== (t.name || "")) return true;
  return asked.tries < ART_RETRY_MAX && Date.now() - asked.at > ART_RETRY_MS;
}

async function fetchArt(id, name, force) {
  if (artPending.has(id)) return;
  if (!force && artCache.has(id)) return;
  const prev = artAsked.get(id);
  const key = name || "";
  artAsked.set(id, {
    name: key,
    at: Date.now(),
    tries: prev && prev.name === key ? prev.tries + 1 : 1,
  });
  artPending.add(id);
  try {
    const a = await api(`api/artwork?id=${encodeURIComponent(id)}`);
    // Cache anything with a title, poster or not: parsed clean names apply
    // to cards even when TMDB has no poster for them.
    artCache.set(id, a && a.title ? a : null);
  } catch {
    artCache.set(id, null);
  }
  artPending.delete(id);
  paintCards();
}

function kvGrid(pairs) {
  const dl = document.createElement("dl");
  dl.className = "kv";
  for (const [k, v] of pairs) {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    dl.appendChild(dt);
    dl.appendChild(dd);
  }
  return dl;
}

function decodePieces(b64, count) {
  try {
    const bin = atob(b64);
    const out = new Array(count);
    for (let i = 0; i < count; i++) {
      const byte = bin.charCodeAt(i >> 3);
      out[i] = !!(byte & (0x80 >> (i & 7)));
    }
    return out;
  } catch {
    return null;
  }
}

function pieceStrip(bits, maxCells) {
  const wrap = document.createElement("div");
  wrap.className = "pieces";
  if (!bits || !bits.length) {
    wrap.textContent = "No piece data.";
    return wrap;
  }
  const stride = Math.max(1, Math.ceil(bits.length / maxCells));
  for (let i = 0; i < bits.length; i += stride) {
    const c = document.createElement("i");
    if (bits[i]) c.className = "have";
    wrap.appendChild(c);
  }
  return wrap;
}

// renderDetail rebuilds the panel only when something it shows has changed.
// It runs on every poll, and rebuilding it each time made the panel visibly
// reset three times a second.
let renderedDetailKey = "";

function renderDetail(force) {
  syncTabs();
  const d = lastDetail && lastDetail.id === focusId ? lastDetail.data : null;
  const key = [focusId, detailTab, d ? d.hashString || d.id : "none", lastDetail && lastDetail.stamp].join("|");
  if (!force && key === renderedDetailKey) return;
  renderedDetailKey = key;

  el.detailBody.replaceChildren();
  el.detailBody.classList.remove("swap");
  // Force reflow so the swap animation replays on every render.
  void el.detailBody.offsetWidth;
  el.detailBody.classList.add("swap");
  if (!d) return;

  if (detailTab === "general") {
    const pct = Math.floor((d.percentDone || 0) * 100);
    const head = document.createElement("div");
    head.className = "detail-title";
    head.textContent = d.name || "";
    el.detailBody.appendChild(head);

    const bar = document.createElement("div");
    bar.className = "detail-bar";
    const fill = document.createElement("div");
    fill.className = "detail-bar-fill";
    fill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
    const lab = document.createElement("span");
    lab.textContent = `${pct}%`;
    bar.appendChild(fill);
    bar.appendChild(lab);
    el.detailBody.appendChild(bar);

    const bits = d.pieceCount > 0 ? decodePieces(d.pieces || "", d.pieceCount) : null;
    if (bits) {
      const have = bits.filter(Boolean).length;
      const cap = document.createElement("div");
      cap.className = "detail-cap";
      cap.textContent = `${have} of ${bits.length} pieces`;
      el.detailBody.appendChild(cap);
      el.detailBody.appendChild(pieceStrip(bits, 1200));
    }

    el.detailBody.appendChild(kvGrid([
      ["Status", statusLabel(d)],
      ["Error", d.errorString || "–"],
      ["Downloaded", `${bytes(d.downloadedEver)} of ${bytes(d.totalSize)}`],
      ["Uploaded", `${bytes(d.uploadedEver)} (ratio ${ratioFmt(d.uploadRatio)})`],
      ["Download speed", rate(d.rateDownload)],
      ["Upload speed", rate(d.rateUpload)],
      ["Download limit", limitFmt(d.downloadLimited, d.downloadLimit)],
      ["Upload limit", limitFmt(d.uploadLimited, d.uploadLimit)],
      ["Queue position", typeof d.queuePosition === "number" ? `#${d.queuePosition + 1}` : "–"],
      ["Location", d.downloadDir || "–"],
    ]));
    return;
  }

  if (detailTab === "trackers") {
    if (!d.trackers || !d.trackers.length) {
      el.detailBody.textContent = "No trackers.";
      return;
    }
    const table = document.createElement("table");
    table.className = "mini";
    table.innerHTML = "<thead><tr><th>Tier</th><th>Tracker</th><th>Seeds</th><th>Peers</th><th>Last result</th></tr></thead>";
    const tb = document.createElement("tbody");
    for (const t of d.trackers) {
      const tr = document.createElement("tr");
      const cells = [
        String(t.tier ?? "–"),
        hostOf(t.announce),
        countOrDash(t.seeders),
        countOrDash(t.leechers),
        (t.lastAnnounceResult || "–").slice(0, 120),
      ];
      for (const c of cells) {
        const td = document.createElement("td");
        td.textContent = c;
        tr.appendChild(td);
      }
      tr.title = t.announce || "";
      tb.appendChild(tr);
    }
    table.appendChild(tb);
    el.detailBody.appendChild(table);
    return;
  }

  if (detailTab === "peers") {
    if (!d.peers || !d.peers.length) {
      el.detailBody.textContent = "No connected peers.";
      return;
    }
    const cap = 200;
    const table = document.createElement("table");
    table.className = "mini";
    table.innerHTML = "<thead><tr><th>Address</th><th>Client</th><th>Done</th><th>Down</th><th>Up</th><th>Flags</th></tr></thead>";
    const tb = document.createElement("tbody");
    for (const p of d.peers.slice(0, cap)) {
      const tr = document.createElement("tr");
      const cells = [
        p.address || "–",
        (p.clientName || "–").slice(0, 40),
        `${Math.floor((p.progress || 0) * 100)}%`,
        rate(p.rateToClient),
        rate(p.rateToPeer),
        p.flags || "",
      ];
      for (const c of cells) {
        const td = document.createElement("td");
        td.textContent = c;
        tr.appendChild(td);
      }
      tb.appendChild(tr);
    }
    table.appendChild(tb);
    el.detailBody.appendChild(table);
    if (d.peers.length > cap) {
      const more = document.createElement("div");
      more.className = "detail-cap";
      more.textContent = `…and ${d.peers.length - cap} more`;
      el.detailBody.appendChild(more);
    }
    return;
  }

  if (detailTab === "files") {
    if (!d.files || !d.files.length) {
      el.detailBody.textContent = "No files.";
      return;
    }
    const list = document.createElement("div");
    list.className = "files";
    for (const f of d.files) {
      const row = document.createElement("div");
      row.className = "file" + (f.wanted === false ? " skipped" : "");
      const nm = document.createElement("div");
      nm.className = "file-name";
      nm.textContent = f.name;
      nm.title = f.name;
      const meta = document.createElement("div");
      meta.className = "file-meta";
      meta.textContent = `${bytes(f.bytesCompleted)} / ${bytes(f.length)}`;
      const bar = document.createElement("div");
      bar.className = "cellbar";
      const fill = document.createElement("div");
      fill.className = "cellbar-fill";
      fill.style.width = `${Math.floor((f.percentDone || 0) * 100)}%`;
      bar.appendChild(fill);
      row.appendChild(nm);
      row.appendChild(meta);
      row.appendChild(bar);
      list.appendChild(row);
    }
    el.detailBody.appendChild(list);
    return;
  }

  if (detailTab === "stats") {
    el.detailBody.appendChild(kvGrid([
      ["Added", dateFmt(d.addedDate)],
      ["Created", dateFmt(d.dateCreated)],
      ["Last active", dateFmt(d.activityDate)],
      ["Creator", d.creator || "–"],
      ["Comment", d.comment || "–"],
      ["Hash", d.hashString || "–"],
      ["Pieces", d.pieceCount > 0 ? `${d.pieceCount} × ${bytes(d.pieceSize)}` : "–"],
      ["Have", `${bytes(d.haveValid)} verified${d.haveUnchecked ? ` (+${bytes(d.haveUnchecked)} unchecked)` : ""}`],
      ["Labels", (d.labels && d.labels.length ? d.labels.join(", ") : "–")],
    ]));
    return;
  }

  if (detailTab === "pieces") {
    const bits = d.pieceCount > 0 ? decodePieces(d.pieces || "", d.pieceCount) : null;
    if (!bits) {
      el.detailBody.textContent = "No piece data.";
      return;
    }
    const have = bits.filter(Boolean).length;
    const cap = document.createElement("div");
    cap.className = "detail-cap";
    cap.textContent = `${have} of ${bits.length} pieces · ${bytes(d.pieceSize)} each`;
    el.detailBody.appendChild(cap);
    el.detailBody.appendChild(pieceStrip(bits, 4000));
  }
}

// ---- data -----------------------------------------------------------------

async function api(path, options) {
  const opts = { ...(options || {}) };
  const isForm = typeof FormData !== "undefined" && opts.body instanceof FormData;
  // FormData must keep the Content-Type unset so the browser can supply the
  // multipart boundary itself; forcing application/json breaks the upload.
  if (isForm) {
    delete opts.headers;
  } else {
    opts.headers = { "Content-Type": "application/json", ...(opts.headers || {}) };
  }

  const res = await fetch(path, {
    credentials: "same-origin",
    ...opts,
  });

  let body = null;
  try {
    body = await res.json();
  } catch {
    // Non-JSON (proxy error page, etc.) — fall through with a generic message.
  }

  if (!res.ok) {
    const err = new Error((body && body.error) || `Request failed (${res.status})`);
    err.status = res.status;
    throw err;
  }
  return body;
}

async function tick() {
  try {
    const data = await api("api/torrents");
    showBanner("");
    render(data);
    if (data.pollSeconds) schedule(data.pollSeconds * 1000);
  } catch (err) {
    if (err.status === 401) {
      stopPolling();
      stopBackdropRotation();
      lastData = null;
      isAdmin = false;
      selected.clear();
      focusId = null;
      show("login");
      return;
    }
    showBanner(err.message);
    schedule(5000); // back off a little on errors
  } finally {
    firstLoad = false;
  }
}

function schedule(ms) {
  stopPolling();
  timer = setTimeout(tick, ms);
}

function stopPolling() {
  if (timer) {
    clearTimeout(timer);
    timer = null;
  }
}

// ---- events ---------------------------------------------------------------

el.togglePassword.addEventListener("click", () => {
  const showing = el.password.type === "text";
  const reveal = !showing;

  el.password.type = reveal ? "text" : "password";
  // A class, not the hidden attribute: these icons are SVG elements, and
  // `hidden` does not apply to the SVG namespace.
  el.togglePassword.classList.toggle("is-revealing", reveal);
  el.togglePassword.setAttribute("aria-pressed", String(reveal));
  el.togglePassword.setAttribute(
    "aria-label",
    reveal ? "Hide password" : "Show password"
  );
  el.togglePassword.title = reveal ? "Hide password" : "Show password";

  // Keep the caret where the user left it.
  el.password.focus({ preventScroll: true });
  try {
    const end = el.password.value.length;
    el.password.setSelectionRange(end, end);
  } catch {
    // setSelectionRange can throw on some input types; password is fine.
  }
});

function loginFail(message) {
  el.loginError.textContent = message;
  el.loginError.hidden = false;
  el.loginError.classList.remove("shake");
  // Force the animation to replay on repeated failures.
  void el.loginError.offsetWidth;
  el.loginError.classList.add("shake");
}

// loginWith performs the sign-in for a method. Empty username and password
// are allowed only for the transauth auto-login path, where the daemon
// credentials come from config rather than the form.
async function loginWith(method, username, password, remember) {
  el.loginError.hidden = true;
  el.loginButton.disabled = true;
  el.loginButton.classList.add("loading");
  el.loginButtonLabel.textContent = "Signing in…";
  try {
    const result = await api("api/login", {
      method: "POST",
      body: JSON.stringify({ username, password, remember: !!remember, method }),
    });
    isAdmin = !!(result && result.isAdmin);
    el.password.value = "";
    firstLoad = true;
    // filterMode and sortKey are deliberately not reset here: the tab and
    // ordering are remembered preferences, so signing back in restores the
    // arrangement rather than throwing it away.
    selected.clear();
    focusId = null;
    lastDetail = null;
    mbRestoreView();
    applyView();
    startBackdropRotation(result && result.backdrop);
    el.search.value = "";
    lastData = null;
    showLoading();
    tick();
    return true;
  } catch (err) {
    loginFail(err.message);
    return false;
  } finally {
    el.loginButton.disabled = false;
    el.loginButton.classList.remove("loading");
    el.loginButtonLabel.textContent = "Sign in";
  }
}

el.loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  el.loginError.hidden = true;

  const username = el.username.value.trim();
  const viaTrans = authMethod === "trans";
  if (!username) {
    loginFail(viaTrans ? "Enter your Transmission username." : "Enter your Jellyfin username.");
    el.username.focus();
    return;
  }
  if (!el.password.value) {
    loginFail("Enter your password.");
    el.password.focus();
    return;
  }

  await loginWith(authMethod, username, el.password.value, el.remember.checked);
});

if (el.authSwitch) {
  el.authSwitch.addEventListener("click", (ev) => {
    const b = ev.target.closest("[data-method]");
    if (!b) return;
    setAuthMethod(b.dataset.method);
  });
  window.addEventListener("resize", moveAuthInk);
}

el.logout.addEventListener("click", async () => {
  try {
    await api("api/logout", { method: "POST" });
  } catch {
    // Even if the call fails, drop local state.
  }
  stopPolling();
  stopBackdropRotation();
  lastData = null;
  lastDetail = null;
  isAdmin = false;
  selected.clear();
  focusId = null;
  show("login");
  el.username.focus();
});

// ---- auth method wiring ---------------------------------------------------

for (const b of el.toolbar.querySelectorAll("button[data-action]")) {
  // The arr buttons carry a data-action so they look like their neighbours,
  // but they post to their own endpoints with their own request shape and
  // already have dedicated handlers below. Letting them through here sent a
  // second request to /api/torrents/action with an action that endpoint has
  // never heard of, and the user saw that failure banner instead of the real
  // outcome.
  if (b.dataset.action.startsWith("arr-")) continue;
  b.addEventListener("click", () => toolbarAction(b.dataset.action));
}

if (el.viewToggle) {
  el.viewToggle.addEventListener("click", () => {
    if (mbView && !mbView.hidden) {
      mbClose();
      return;
    }
    setView(view === "cards" ? "list" : "cards");
  });
}

if (el.cardSortKey) {
  el.cardSortKey.addEventListener("change", () => {
    const key = el.cardSortKey.value;
    // Clearing the field returns cards to the default alphabetical order.
    sortKey = key || null;
    if (key) sortDir = 1;
    syncCardSort();
    saveSortPrefs();
    renderCached();
  });
}
if (el.cardSortDir) {
  el.cardSortDir.addEventListener("click", () => {
    if (!sortKey) return;
    sortDir = -sortDir;
    syncCardSort();
    saveSortPrefs();
    renderCached();
  });
}

// ---- title detail overlay --------------------------------------------------
// Opened from a card or a row. Shows what TMDB knows about the title and what
// Transmission knows about the download, in one place, without leaving the
// dashboard. Artwork and cast come from /api/artwork, which is already
// fetched for card view, so most opens are instant.

// Face visibility is no longer a thing here. Worth recording why, because the
// same idea gets reached again: backface-visibility is the obvious tool for
// hiding the far side of a turn, and it does work in Chromium. It is not
// dependable across engines once an ancestor carries a backdrop-filter, and the
// overlay blurs the dashboard behind it, which flattens the subtree. Where it
// is ignored the poster keeps painting through the turn and arrives mirrored.
// That whole class of problem is why the case is rendered in WebGL now: six
// faces and a camera, rather than planes and a hope.

// ---- the case -----------------------------------------------------------------
//
// The turn is WebGL now, and that is not a stylistic choice. Every previous
// attempt asked the browser to infer a solid out of planes, which needs
// preserve-3d to survive, backface-visibility to be honoured, and no ancestor
// filtering or animating opacity. Each of those failed here at least once, and
// the symptom was always the same: a flat card rather than a box. A real
// renderer is handed six faces and a camera, so there is nothing left to
// infer and no ancestor able to flatten it.
//
// What this keeps: the landed panel is still the live DOM one, so the text is
// selectable, the piece map scrolls and everything else in it behaves. The
// canvas only has to resemble the panel for the length of the turn.
const TURN_MS = 1150;
const TURN_CLOSE_MS = 420;

// The module publishes itself and announces it. Waiting on the announcement
// rather than on the global matters: box.js is a module, so it evaluates after
// the classic app.js and a card can be opened before it has arrived.
const boxReady = new Promise((res) => {
  if (window.__mtvBox) return res(window.__mtvBox);
  const onReady = (e) => res(e.detail);
  window.addEventListener("mtv:box-ready", onReady, { once: true });
  // Nothing renders the turn without it, so a module that never arrives is a
  // silent failure. Resolve with null and let the caller fall back rather than
  // hang the overlay on a promise that will not settle.
  setTimeout(() => res(window.__mtvBox || null), 3000);
});

// Shows the poster as the front of the case. Taken from the card that was
// clicked so the turn starts from the artwork the user actually chose.
function posterURLFrom(sourceEl, t) {
  if (t && t.art && t.art.poster) return t.art.poster;
  if (sourceEl) {
    const bg = sourceEl.style.backgroundImage;
    const m = /url\(["']?(.*?)["']?\)/.exec(bg || "");
    if (m && m[1] && m[1] !== "none") return m[1];
  }
  return null;
}

// Draws the back of the sleeve onto a 2D context. Only has to be right for the
// length of the turn: the real DOM panel replaces it the instant the case
// lands. Laid out to match that panel closely so the swap is not a jolt.
// ---- printing the reverse of the sleeve ---------------------------------------
//
// The back of a DVD is not a settings page. It is a printed insert, and most
// of what makes it read as one is furniture rather than information: a still
// along the top, a tagline pulled above the title, dense condensed credits, a
// technical strip, and then, low down where the reading eye stops and the
// retail eye starts, a barcode beside the studio marks and the fine print.
// A sleeve without those things looks like a settings page printed on card,
// which is exactly what this was.
const caseInk = {
  bg0: "#141821",
  bg1: "#0a0d13",
  card: "#ffffff",
  mute: "#aeb9c8",
  faint: "#6f7b8c",
  rule: "rgba(255,255,255,0.13)",
  warm: "#f59e0b",
};

// A deterministic generator so a barcode is stable between repaints: the same
// film always gets the same bars, rather than a new pattern every time the
// artwork arrives and the texture is drawn again.
function seededBars(seed) {
  let s = 0;
  const str = String(seed || "dvd");
  for (let i = 0; i < str.length; i++) s = (s * 31 + str.charCodeAt(i)) >>> 0;
  s = (s || 1) >>> 0;
  return () => {
    s = (s * 1664525 + 1013904223) >>> 0;
    return s / 4294967296;
  };
}

function wrapInto(g, text, maxW) {
  const out = [];
  let line = "";
  for (const word of String(text).split(/\s+/).filter(Boolean)) {
    const trial = line ? line + " " + word : word;
    if (g.measureText(trial).width > maxW && line) {
      out.push(line);
      line = word;
    } else line = trial;
  }
  if (line) out.push(line);
  return out;
}

function trackedCaps(g, text, x, y, spacing) {
  let cx = x;
  for (const ch of text.toUpperCase()) {
    g.fillText(ch, cx, y);
    cx += g.measureText(ch).width + spacing;
  }
  return cx - x;
}

// The still along the top of the sleeve has to be a decoded image before the
// texture is painted, and drawImage on a URL string throws rather than
// quietly drawing nothing. Loaded once per URL and cached, since the artwork
// does not change while the panel is open.
const caseStills = new Map();
function loadCaseStill(url) {
  if (!url) return Promise.resolve(null);
  if (caseStills.has(url)) return caseStills.get(url);
  const p = new Promise((resolve) => {
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = url;
  });
  caseStills.set(url, p);
  return p;
}

function paintCaseBack(g, w, h, t, art, still) {
  const pad = Math.round(w * 0.068);
  const col = w - pad * 2;

  // Ground: a vertical wash, lighter at the top where the print usually is.
  const bg = g.createLinearGradient(0, 0, 0, h);
  bg.addColorStop(0, caseInk.bg0);
  bg.addColorStop(1, caseInk.bg1);
  g.fillStyle = bg;
  g.fillRect(0, 0, w, h);

  // The context starts on an alphabetic baseline, and every figure below is
  // placed from its top, so pin it here rather than relying on whichever block
  // happened to run first.
  g.textBaseline = "top";
  g.textAlign = "left";

  // ---- copy, read once ---------------------------------------------------------
  // TMDB hands over one prose overview and nothing else that reads like a
  // logline, so there is no honest second line to print. It used to be lifted
  // onto the sleeve as a pull quote, which set the opening of the synopsis
  // twice; there is one paragraph now, and it is set in full.
  const over = (art && art.overview ? String(art.overview).trim() : "")
    .replace(/\s+/g, " ");
  const title = (art && art.title) || (t && t.name) || "";

  const titleLH = Math.round(h * 0.062);
  const titleSize = Math.round(w * 0.082);
  g.font = `800 ${titleSize}px system-ui, sans-serif`;
  const titleLines = wrapInto(g, title, col).slice(0, 3);

  // The byline under the title, set small and tracked. Completeness is stated
  // once, in the technical strip at the foot of the sleeve: printing it here as
  // well set the same figure twice, an inch apart, which read as a fault.
  const bits = [];
  if (art && art.year) bits.push(String(art.year));
  if (art && art.rating) bits.push(`${art.rating.toFixed(1)} STARS`);
  bits.push(t ? statusLabel(t) : "");
  const byline = bits.filter(Boolean).join("   ·   ").slice(0, 74);
  const bylineH = Math.round(h * 0.03);

  // ---- the foot of the sleeve, measured before the copy is set -----------------
  // Everything below the copy is anchored up from the technical strip, so the
  // print sits where a sleeve's print sits and the room left for the paragraph
  // is measured rather than assumed.
  const stripY = h - Math.round(h * 0.215);
  const bottomEnd = stripY - Math.round(h * 0.032);

  const feats = [];
  if (t) {
    if (t.seeders) feats.push("Seeded from " + countOrDash(t.seeders) + " sources");
    feats.push(bytes(t.totalSize) + " of video");
    // The folder a file landed in, as the last real segment of the path. Trailing
    // separators are common in these directories, and splitting without
    // trimming first leaves an empty last segment, which draws a feature line
    // with nothing after the colon.
    const leafDir = t.downloadDir
      ? String(t.downloadDir).replace(/[\\/]+$/, "").split(/[\\/]/).pop()
      : "";
    if (leafDir) feats.push("Filed under " + leafDir);
  }
  const headLH = Math.round(h * 0.03);
  const featLH = Math.round(h * 0.024);
  const editionH = t ? headLH + feats.length * featLH + Math.round(h * 0.014) : 0;

  const creditLH = Math.round(h * 0.019);
  let creditLines = [];
  if (art && art.cast && art.cast.length) {
    g.font = `500 ${Math.round(w * 0.024)}px system-ui, sans-serif`;
    creditLines = wrapInto(g, art.cast.slice(0, 18).join("   ·   "), col);
  }

  // ---- the picture, and how much of the back it takes --------------------------
  // Two fifths to start with, because a band the height of a bookmark reads as a
  // header rule rather than a sleeve. Whatever the copy below does not need is
  // handed to the picture instead of being left as a gap, which is what a sleeve
  // does with the space it has.
  const artMin = Math.round(h * 0.42);
  const artMax = Math.round(h * 0.56);
  const ruleGap = Math.round(h * 0.016);
  const copyGap = Math.round(h * 0.034);
  const gap = Math.round(h * 0.02);
  const synTopAt = (artH) => artH + ruleGap + copyGap;

  // ---- synopsis, set to fill the room it has -----------------------------------
  // The whole paragraph, sized to the space rather than the space cut to the
  // type. A sleeve that stops its own synopsis mid-sentence reads as a fault.
  const synopsis = over || "No synopsis available.";
  const synMin = Math.round(w * 0.0215);
  const synMax = Math.round(w * 0.038);
  const fitSynopsis = (room) => {
    for (let s = synMax; s >= synMin; s--) {
      g.font = `400 ${s}px system-ui, sans-serif`;
      const lh = Math.round(s * 1.46);
      const lines = wrapInto(g, synopsis, col);
      if (lines.length * lh <= room) return { size: s, lh, lines };
    }
    return null;
  };
  const foot = (dropCredits, dropEdition) =>
    bottomEnd -
    (dropEdition ? 0 : editionH) -
    (dropCredits ? 0 : creditLines.length * creditLH) -
    gap -
    synTopAt(artMin);

  // With the cast list, then without it: the credits are the first thing to go,
  // because a cut synopsis is worse than a missing cast list. Then the edition
  // list, which is the last thing that can be dropped before the paragraph
  // itself has to be cut.
  let room = foot(false, false);
  let fitted = fitSynopsis(room);
  if (!fitted && creditLines.length) {
    room = foot(true, false);
    fitted = fitSynopsis(room);
    if (fitted) creditLines = [];
  }
  if (!fitted && t) {
    room = foot(true, true);
    fitted = fitSynopsis(room);
    if (fitted) creditLines = [];
  }

  let synSize;
  let synLH;
  let synLines;
  if (fitted) {
    synSize = fitted.size;
    synLH = fitted.lh;
    synLines = fitted.lines;
  } else {
    // Nothing legible fits. Set it at the floor and mark the cut, rather than
    // stopping mid-word.
    room = foot(true, true);
    creditLines = [];
    synSize = synMin;
    g.font = `400 ${synSize}px system-ui, sans-serif`;
    synLH = Math.round(synSize * 1.46);
    const all = wrapInto(g, synopsis, col);
    const maxLines = Math.max(2, Math.floor(room / synLH));
    synLines = all.slice(0, maxLines);
    if (all.length > maxLines) {
      synLines[maxLines - 1] = synLines[maxLines - 1].replace(/\s+\S*$/, "") + "…";
    }
  }

  // The picture takes whatever the paragraph left over, up to a point. What
  // survives that is split above and below the copy rather than left in one lump
  // under it.
  const synBlock = synLines.length * synLH;
  const artGrow = Math.min(Math.max(0, room - synBlock), artMax - artMin);
  const artH = artMin + artGrow;
  const synTop = synTopAt(artH);
  const lead = Math.min(
    Math.round(h * 0.05),
    Math.max(0, Math.floor((room - synBlock - artGrow) / 2))
  );

  // ---- the picture -------------------------------------------------------------
  if (still && still.complete && still.naturalWidth) {
    g.save();
    g.beginPath();
    g.rect(0, 0, w, artH);
    g.clip();
    // Cover-fit the still to the band rather than stretching it, or a 16:9
    // backdrop squashed into a tall panel comes out distorted.
    const scale = Math.max(w / still.naturalWidth, artH / still.naturalHeight);
    const dw = still.naturalWidth * scale;
    const dh = still.naturalHeight * scale;
    g.drawImage(still, (w - dw) / 2, (artH - dh) / 2, dw, dh);
    g.restore();
    // Fade the still into the ground so it does not end on a hard line.
    const fade = g.createLinearGradient(0, artH * 0.55, 0, artH);
    fade.addColorStop(0, "rgba(10,13,19,0)");
    fade.addColorStop(1, caseInk.bg0);
    g.fillStyle = fade;
    g.fillRect(0, 0, w, artH);
  }

  // ---- title, set on the picture -----------------------------------------------
  // Bottom-aligned in the band, so a long title grows up into the picture
  // instead of pushing the copy under it off the sleeve.
  const titleTop = artH - (titleLines.length * titleLH + bylineH) - Math.round(h * 0.022);

  // A wash under the type so the title reads whatever the picture is doing.
  const scrimTop = Math.max(0, titleTop - Math.round(h * 0.1));
  const scrim = g.createLinearGradient(0, scrimTop, 0, artH);
  scrim.addColorStop(0, "rgba(10,13,19,0)");
  scrim.addColorStop(0.45, "rgba(10,13,19,0.74)");
  scrim.addColorStop(1, "rgba(10,13,19,0.96)");
  g.fillStyle = scrim;
  g.fillRect(0, scrimTop, w, artH - scrimTop);

  let y = titleTop;
  g.font = `800 ${titleSize}px system-ui, sans-serif`;
  g.fillStyle = caseInk.card;
  g.shadowColor = "rgba(0,0,0,0.8)";
  g.shadowBlur = Math.round(w * 0.014);
  g.shadowOffsetY = Math.round(w * 0.002);
  for (const l of titleLines) {
    g.fillText(l, pad, y);
    y += titleLH;
  }
  g.shadowColor = "transparent";
  g.shadowBlur = 0;
  g.shadowOffsetY = 0;

  g.font = `500 ${Math.round(w * 0.028)}px system-ui, sans-serif`;
  g.fillStyle = caseInk.mute;
  trackedCaps(g, byline, pad, y, Math.max(1, w * 0.002));

  // A rule off the bottom of the picture, the way a sleeve separates display
  // type from body copy.
  y = artH + ruleGap;
  g.strokeStyle = caseInk.rule;
  g.lineWidth = Math.max(1, w * 0.0018);
  g.beginPath();
  g.moveTo(pad, y);
  g.lineTo(w - pad, y);
  g.stroke();

  // ---- the synopsis ------------------------------------------------------------
  g.font = `400 ${synSize}px system-ui, sans-serif`;
  g.fillStyle = caseInk.mute;
  let sy = synTop + lead;
  for (const l of synLines) {
    g.fillText(l, pad, sy);
    sy += synLH;
  }

  // ---- what arrived, then the cast, above the technical strip -------------------
  if (t) {
    let ey = bottomEnd - creditLines.length * creditLH - editionH;
    g.font = `700 ${Math.round(w * 0.03)}px system-ui, sans-serif`;
    g.fillStyle = caseInk.warm;
    trackedCaps(g, "IN THIS EDITION", pad, ey, Math.max(1, w * 0.003));
    ey += headLH;
    g.font = `400 ${Math.round(w * 0.028)}px system-ui, sans-serif`;
    g.fillStyle = caseInk.mute;
    for (const f of feats) {
      g.fillText("·   " + f, pad, ey);
      ey += featLH;
    }
  }

  // Credits, set small and dense like the real thing, pinned under the list.
  if (creditLines.length) {
    let cy = bottomEnd - creditLines.length * creditLH;
    g.font = `500 ${Math.round(w * 0.024)}px system-ui, sans-serif`;
    g.fillStyle = caseInk.faint;
    for (const l of creditLines) {
      g.fillText(l, pad, cy);
      cy += creditLH;
    }
  }

  // ---- technical strip ---------------------------------------------------------
  // A bordered row of figures, which is how a sleeve states its format. Its top
  // edge is fixed above the barcode, which shares the band below it with the
  // marks, so there is no room to push it further down.
  g.strokeStyle = caseInk.rule;
  g.lineWidth = Math.max(1, w * 0.0016);
  g.strokeRect(pad, stripY, col, Math.round(h * 0.052));
  g.beginPath();
  for (let i = 1; i < 3; i++) {
    const x = pad + (col / 3) * i;
    g.moveTo(x, stripY);
    g.lineTo(x, stripY + Math.round(h * 0.052));
  }
  g.stroke();
  const specs = [
    ["SIZE", t ? bytes(t.totalSize) : "—"],
    ["COMPLETE", t ? Math.floor((t.percentDone || 0) * 100) + "%" : "—"],
    ["ADDED", t && t.addedDate ? new Date(t.addedDate * 1000).toLocaleDateString() : "—"],
  ];
  specs.forEach(([label, value], i) => {
    const cx = pad + (col / 3) * i + Math.round(w * 0.018);
    g.font = `500 ${Math.round(w * 0.02)}px system-ui, sans-serif`;
    g.fillStyle = caseInk.faint;
    trackedCaps(g, label, cx, stripY + Math.round(h * 0.011), Math.max(1, w * 0.0025));
    g.font = `600 ${Math.round(w * 0.032)}px system-ui, sans-serif`;
    g.fillStyle = caseInk.card;
    g.fillText(String(value).slice(0, 18), cx, stripY + Math.round(h * 0.027));
  });

  // ---- logos and barcode, sharing the bottom band ------------------------------
  // The barcode lives down here rather than up with the copy. It is retail
  // furniture, not something anyone reads: on a real sleeve it sits low, near
  // the studio marks and the fine print, where a cashier's eye goes and the
  // reader's does not.
  const logoY = stripY + Math.round(h * 0.082);
  const logoH = Math.round(h * 0.034);

  // Barcode, right-aligned in the band, sized to sit level with the logos.
  const bcW = Math.round(col * 0.46);
  const bcH = Math.round(h * 0.062);
  const bcX = w - pad - bcW;
  const bcY = logoY - Math.round(h * 0.014);
  g.save();
  g.translate(bcX, bcY);
  g.fillStyle = "#f3f5f8";
  g.fillRect(0, 0, bcW, bcH);
  // Deterministic from the torrent hash, so the same film always carries the
  // same bars. It is not a real product code and does not claim to be one.
  const rnd = seededBars(t && (t.hashString || t.name));
  g.fillStyle = "#0a0c10";
  let bx = Math.round(bcW * 0.05);
  const barTop = Math.round(bcH * 0.13);
  const barH = Math.round(bcH * 0.63);
  while (bx < bcW * 0.95) {
    const wide = rnd() > 0.62 ? 3 : 1;
    if (rnd() > 0.34) g.fillRect(bx, barTop, wide, barH);
    bx += wide + 1 + Math.floor(rnd() * 3);
  }
  g.font = `500 ${Math.round(bcH * 0.16)}px system-ui, sans-serif`;
  g.fillStyle = "#0a0c10";
  g.textAlign = "center";
  g.textBaseline = "alphabetic";
  g.fillText(
    "5 " + String(Math.floor(rnd() * 1e12)).padStart(12, "0") + " 0",
    bcW / 2,
    bcH - Math.round(bcH * 0.07)
  );
  g.restore();
  g.textAlign = "left";
  g.textBaseline = "top";

  // Abstract marks rather than real studio trademarks: a disc, a rounded tile
  // and a waveform read as "logos" without putting anyone else's brand on a
  // library that has nothing to do with them. Kept to the left of the barcode.
  let lx = pad;
  g.strokeStyle = "rgba(255,255,255,0.32)";
  g.lineWidth = Math.max(1, w * 0.0018);
  g.beginPath();
  g.arc(lx + logoH * 0.5, logoY + logoH * 0.5, logoH * 0.46, 0, Math.PI * 2);
  g.stroke();
  g.beginPath();
  g.arc(lx + logoH * 0.5, logoY + logoH * 0.5, logoH * 0.13, 0, Math.PI * 2);
  g.stroke();
  lx += logoH * 1.7;
  g.strokeRect(lx, logoY + logoH * 0.1, logoH * 1.7, logoH * 0.8);
  lx += logoH * 2.5;
  g.beginPath();
  for (let i = 0; i <= 12; i++) {
    const x = lx + (logoH * 2.2 * i) / 12;
    const yy = logoY + logoH * (0.5 + (i % 3 === 0 ? -0.34 : i % 3 === 1 ? 0.16 : -0.1));
    if (i === 0) g.moveTo(x, yy);
    else g.lineTo(x, yy);
  }
  g.stroke();

  // ---- fine print --------------------------------------------------------------
  g.font = `400 ${Math.round(w * 0.0165)}px system-ui, sans-serif`;
  g.fillStyle = "rgba(255,255,255,0.26)";
  const legal =
    "This sleeve is generated from metadata for a personal library and is not a retail package. " +
    "No affiliation with the rights holders. Artwork belongs to its owner.";
  const legalLines = wrapInto(g, legal, col);
  let ly = h - Math.round(h * 0.028) - (legalLines.length - 1) * h * 0.015;
  for (const l of legalLines) {
    g.fillText(l, pad, ly);
    ly += Math.round(h * 0.015);
  }

  // A hairline inset so the print has an edge and the sleeve reads as card.
  g.strokeStyle = "rgba(255,255,255,0.07)";
  g.lineWidth = Math.max(1, w * 0.0014);
  g.strokeRect(w * 0.004, w * 0.004, w - w * 0.008, h - w * 0.008);
}

async function flipOpen(sourceEl, t) {
  const box = await boxReady;
  const card = el.flipCard;
  if (!card) return;

  // The panel sits beside the case rather than replacing it, so it is shown
  // for the whole time the case is up. It used to be hidden during the turn
  // and swapped in at the end, which threw away the one thing the user could
  // turn.
  card.hidden = false;
  card.style.transform = "";

  if (!box) {
    // No WebGL at all: just the panel, and nothing pretending otherwise.
    if (el.caseHint) el.caseHint.hidden = true;
    return;
  }

  box.open({
    posterURL: posterURLFrom(sourceEl, t),
    title: (t && t.name) || "",
    paintBack: (g, w, h) => paintCaseBack(g, w, h, t, t && t.art, null),
    onLanded: () => {
      if (el.caseHint) el.caseHint.hidden = false;
    },
  });
}

// The artwork fetch lands after the case has usually started turning, so the
// first back texture is drawn from whatever was known at open time, which is
// often nothing but a filename. Repainting it once the real metadata arrives
// is the difference between the reverse of the case naming the film and saying
// there is no synopsis available. The still is fetched first, because a
// texture cannot paint an image that has not decoded.
//
// The sleeve is also repainted on every poll, because the percentage printed
// on it goes stale exactly like the panel's does. That is why the decoded
// still is held here rather than looked up again: going back through the
// promise each time draws the sleeve twice per update, once bare and once with
// the picture, which reads as a flicker.
let caseStillImg = null;
let caseBackKey = "";

function repaintCaseBack(t, art, force) {
  const box = window.__mtvBox;
  if (!box || box.disposed || !t) return;
  // Keyed on what the sleeve actually prints. Redrawing it is a 1024px canvas
  // and a texture upload, which is not worth doing for a torrent that has not
  // moved since the last poll. The id is in the key so that reopening a
  // different title at the same percentage cannot be mistaken for no change.
  const key = [t.id, statusLabel(t), Math.floor((t.percentDone || 0) * 100), art && art.title].join("|");
  if (!force && key === caseBackKey) return;
  caseBackKey = key;
  const merged = Object.assign({}, t);
  if (art) merged.art = art;
  box.updateBack((g, w, h) => paintCaseBack(g, w, h, merged, art, caseStillImg));
}

function refreshCaseBack(t, art) {
  const box = window.__mtvBox;
  if (!box || !t) return;
  const id = t.id;
  // The front can still be the blank sleeve when the artwork lands after the
  // case has opened, which is exactly what happens on a fresh download.
  box.updateFront(art && art.poster, art && art.title);
  // The spine carries the film's own title rather than the release name, once
  // the metadata is in. Before that it reads "Venom.Let.There.Be.Carnage.2021".
  box.updateSpine(art && art.title);
  repaintCaseBack(t, art, true);
  const url = art && art.backdrop;
  if (!url || caseStillImg) return;
  const openBatch = remoteCaseBatchId;
  loadCaseStill(url).then((img) => {
    // The panel may have been closed, or another title opened, while the still
    // was in flight — and that title's sleeve must not be printed with this
    // film's still.
    if (openBatch != null ? remoteCaseBatchId !== openBatch : movieOpenId !== id) return;
    if (!window.__mtvBox || window.__mtvBox.disposed) return;
    caseStillImg = img;
    repaintCaseBack(t, art, true);
  });
}

function flipClose() {
  const box = window.__mtvBox;
  if (box) box.close({});
  if (el.caseHint) el.caseHint.hidden = true;
  return Promise.resolve();
}

let movieOpenId = null;
let remoteCaseBatchId = null;
let remoteCaseTorrent = null;
let lastFocused = null;

// Remote batches get the same 3D case as a torrent. The panel is simpler
// because there is no piece map or tracker set, but the poster and spine are
// the same artwork the card uses.
function openRemoteBatch(b, sourceEl) {
  const img = sourceEl && sourceEl.querySelector ? sourceEl.querySelector("img") : null;
  const imageURL = (type) =>
    `api/remote/image?account=${encodeURIComponent(b.accountId)}&item=${encodeURIComponent(b.imageItem)}&type=${type}`;
  const art = { title: b.title || "Remote download", poster: img ? img.src : "", overview: b.overview || "", year: b.year || 0 };
  if (!art.poster && b.poster) art.poster = b.poster;
  if (b.backdrop) art.backdrop = b.backdrop;
  if (b.imageItem) {
    if (!art.poster) art.poster = imageURL("Primary");
    if (!art.backdrop) art.backdrop = imageURL("backdrop");
  }
  movieOpenId = null;
  remoteCaseBatchId = b.id;
  movieArt = art;
  movieDetail = null;
  movieStamp = "";
  caseStillImg = null;
  lastFocused = document.activeElement;
  const ov = el.movieOverlay;
  ov.hidden = false;
  ov.classList.remove("closing");
  void ov.offsetWidth;
  ov.classList.add("opening");
  const frac = b.total > 0 ? b.done / b.total : (b.jobs ? b.doneJobs / b.jobs : 0);
  const t = {
    id: b.id, name: b.title || "Remote download", percentDone: frac,
    status: b.status === "done" ? 0 : 4, isFinished: b.status === "done",
    totalSize: b.total, downloadedEver: b.done, rateDownload: 0, rateUpload: 0,
    eta: -1, peersConnected: 0, labels: [], downloadDir: "", art,
  };
  remoteCaseTorrent = t;
  flipOpen(sourceEl, t);
  if (b.imageItem && !b.manual) {
    api(`api/remote/item?account=${encodeURIComponent(b.accountId)}&item=${encodeURIComponent(b.imageItem)}`)
      .then((d) => {
        if (remoteCaseBatchId !== b.id || el.movieOverlay.hidden) return;
        if (d.overview) art.overview = d.overview;
        if (d.year) art.year = d.year;
        if (!d.backdrop) delete art.backdrop;
        movieArt = art;
        refreshCaseBack(t, art);
      })
      .catch(() => {});
  }
  const body = el.movieBody;
  body.replaceChildren();
  const slate = sortNode("div", "movie-slate");
  const state = sortNode("div", "movie-state");
  state.appendChild(sortNode("span", "movie-dot state-downloading"));
  state.appendChild(sortNode("span", "movie-state-word", remoteJobLabel(b.status)));
  state.appendChild(sortNode("span", "movie-state-pct", Math.round(frac * 100) + "%"));
  slate.appendChild(state);
  slate.appendChild(sortNode("div", "movie-facts", `${b.doneJobs || 0} / ${b.jobs || 0} files · ${bytes(b.done)}`));
  body.appendChild(slate);

  const sec = sortNode("section", "movie-section");
  sec.appendChild(sortNode("h4", null, "Download"));
  const bar = sortNode("div", "cellbar");
  bar.classList.toggle("is-active", b.status === "downloading");
  const fill = sortNode("div", "cellbar-fill");
  fill.style.width = Math.max(0, Math.min(100, Math.round(frac * 100))) + "%";
  bar.appendChild(fill);
  bar.appendChild(sortNode("span", "cellbar-label", Math.round(frac * 100) + "%"));
  sec.appendChild(bar);
  if (b.failed) {
    sec.appendChild(sortNode("p", "sort-warn", `${b.failed} file(s) failed`));
    const retry = sortNode("button", "ghost-btn remote-case-retry", "Retry failed");
    retry.type = "button";
    retry.addEventListener("click", () => void retryRemoteBatch(b));
    sec.appendChild(retry);
  }
  const controls = sortNode("div", "remote-job-actions");
  if (b.status === "paused" || b.status === "error") {
    const start = sortNode("button", "primary-btn remote-case-retry", "Start");
    start.type = "button";
    start.addEventListener("click", () => void remoteBatchAction(b, "start"));
    controls.appendChild(start);
    const force = sortNode("button", "ghost-btn remote-case-retry", "Force start");
    force.type = "button";
    force.addEventListener("click", () => void remoteBatchAction(b, "force-start"));
    controls.appendChild(force);
  } else if (b.status === "queued" || b.status === "downloading") {
    const stop = sortNode("button", "ghost-btn remote-case-retry", "Stop");
    stop.type = "button";
    stop.addEventListener("click", () => void remoteBatchAction(b, "stop"));
    controls.appendChild(stop);
  }
  if ((Number(b.doneJobs) || 0) > 0 && (Number(b.imported) || 0) < (Number(b.doneJobs) || 0)) {
    const sort = sortNode("button", "primary-btn remote-case-retry", "Sort into library…");
    sort.type = "button";
    sort.addEventListener("click", () => void openRemoteSort(b));
    controls.appendChild(sort);
  }
  if (controls.children.length) sec.appendChild(controls);
  body.appendChild(sec);

  const filesSec = sortNode("section", "movie-section");
  filesSec.appendChild(sortNode("h4", null, "Files"));
  const filesList = sortNode("div", "remote-case-files");
  filesList.appendChild(sortNode("p", "sort-facts", "Reading files…"));
  filesSec.appendChild(filesList);
  body.appendChild(filesSec);
  void fillRemoteCaseFiles(b, filesList);
}

async function openMovie(id, sourceEl) {
  const t = torrentById(id);
  if (!t) return;
  movieOpenId = id;
  remoteCaseBatchId = null;
  remoteCaseTorrent = null;
  // Everything cached for the previous title goes with it: the still belongs
  // to another film, the panel's registry points at a box that is no longer
  // connected, and the stamp of a previous payload would let the first poll
  // skip the repaint this title needs.
  movieArt = null;
  movieDetail = null;
  movieStamp = "";
  movieLive = null;
  caseStillImg = null;
  lastFocused = document.activeElement;
  const ov = el.movieOverlay;
  ov.hidden = false;
  ov.classList.remove("closing");
  void ov.offsetWidth;
  ov.classList.add("opening");

  const body = el.movieBody;
  body.replaceChildren();
  const t2 = torrentById(id);
  if (t2) body.appendChild(movieSkeleton(t2));
  // Fire and forget: the turn has its own clock and the panel loads on its own
  // fetch, so there is nothing here worth awaiting.
  flipOpen(sourceEl, t);

  try {
    const [art, detail] = await Promise.all([
      api(`api/artwork?id=${encodeURIComponent(id)}`).catch(() => null),
      api(`api/torrent?id=${encodeURIComponent(id)}`).catch(() => null),
    ]);
    if (movieOpenId !== id) return;
    movieArt = art;
    movieDetail = detail;
    movieStamp = movieLiveStamp(torrentById(id) || t2, detail);
    // Repaint the reverse of the case now that there is something to put on
    // it. The turn starts before this fetch returns, so without it the back of
    // the case is drawn from a filename and a status line and nothing else.
    refreshCaseBack(torrentById(id) || t2, art);
    try {
      body.replaceChildren();
      body.appendChild(movieContent(torrentById(id) || t2, art, detail));
    } catch (err) {
      // A failure inside the renderer must not leave the panel blank, and the
      // real reason is worth seeing rather than a generic apology.
      body.replaceChildren();
      body.appendChild(movieSkeleton(t2, "Could not load details: " + String((err && err.message) || err)));
    }
    // Stagger the sections in once real content is in, so the panel arrives
    // rather than snapping into place.
    el.movieCard.classList.remove("stagger");
    void el.movieCard.offsetWidth;
    el.movieCard.classList.add("stagger");
  } catch (err) {
    if (movieOpenId === id) {
      body.replaceChildren();
      body.appendChild(movieSkeleton(t2, "Could not load details: " + String((err && err.message) || err)));
    }
  }
}

function closeMovie() {
  movieOpenId = null;
  remoteCaseBatchId = null;
  // The registry, the artwork and the still all belong to the title being
  // dismissed, and the next one to open must not inherit any of them.
  movieLive = null;
  movieArt = null;
  movieDetail = null;
  movieStamp = "";
  caseStillImg = null;
  const ov = el.movieOverlay;
  if (ov.hidden) return;
  ov.classList.add("closing");
  ov.classList.remove("opening");
  // Turn the card back to its poster before it is hidden, so closing is the
  // same gesture in reverse rather than a separate fade.
  flipClose();
  const done = () => {
    ov.hidden = true;
    ov.classList.remove("closing");
    if (el.flipCard) el.flipCard.style.transform = "";
    if (lastFocused && lastFocused.focus) lastFocused.focus();
    lastFocused = null;
  };
  setTimeout(done, 220);
}

function movieSkeleton(t, note) {
  const box = document.createElement("div");
  box.className = "movie-skeleton";
  const h = document.createElement("div");
  h.className = "sk sk-title";
  box.appendChild(h);
  const l = document.createElement("div");
  l.className = "sk sk-line";
  box.appendChild(l);
  const l2 = document.createElement("div");
  l2.className = "sk sk-line short";
  box.appendChild(l2);
  if (note) {
    const p = document.createElement("p");
    p.className = "movie-note";
    p.textContent = note;
    box.appendChild(p);
  }
  return box;
}

// ---- the panel beside the case ----------------------------------------------
// The record this panel prints belongs to a download that is still moving, so
// it is patched in place from the same poll that moves the list behind it.
// Rebuilding it whole would re-run the stagger on every tick and throw away
// the reader's place in the piece map, which is the map's whole purpose.
let movieLive = null;

// The full record rather than four lines of it. The panel has room for the
// numbers a sleeve has no place to print, and that room is the reason it stands
// beside the case at all. Rows appear only when there is something to put in
// them: a column of dashes reads as broken, not as empty. Read by both the
// first build and every update, so the two cannot disagree about which rows
// there are.
function movieStatRows(t, d) {
  const x = d || t;
  const rows = [
    ["Size", bytes(x.totalSize)],
    ["Downloaded", bytes(x.downloadedEver)],
  ];
  if (d) {
    rows.push(["Uploaded", bytes(d.uploadedEver)]);
    rows.push(["Ratio", ratioFmt(d.uploadRatio)]);
  }
  rows.push(["Down speed", rate(x.rateDownload)]);
  rows.push(["Up speed", rate(x.rateUpload)]);
  const left = eta(x.eta);
  if (left) rows.push(["ETA", left]);
  rows.push(["Seeds", countOrDash(t.seeders)]);
  rows.push(["Peers", String(x.peersConnected || 0)]);
  if (x.queuePosition > 0) rows.push(["Queue", `#${x.queuePosition}`]);
  if (d) {
    rows.push(["Added", dateFmt(d.addedDate)]);
    rows.push(["Last active", dateFmt(d.activityDate)]);
  }
  rows.push(["Location", x.downloadDir || "–"]);
  if (x.labels && x.labels.length) rows.push(["Labels", x.labels.join(", ")]);
  if (x.hashString) rows.push(["Hash", String(x.hashString).slice(0, 16)]);
  return rows;
}

function fillStats(dl, rows) {
  dl.replaceChildren();
  for (const [k, v] of rows) {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    dl.append(dt, dd);
  }
}

// Counted from the bitmap, not from haveValid. Transmission's haveValid is a
// count of bytes, not of pieces, so printing it here produced figures like
// "485363918 of 804 pieces". The detail tab has always counted the bitmap and
// had it right; this is the same line, wrong.
function piecesCap(bits, pieceSize) {
  const have = bits.filter(Boolean).length;
  return `${have} of ${bits.length} pieces · ${bytes(pieceSize)} each`;
}

// syncPieceStrip re-classes the cells already in the map rather than building
// the map again. Both the stride and the cell count are fixed by the piece
// count and the width, so the only thing that moves between polls is which
// cells are lit.
function syncPieceStrip(wrap, bits, maxCells) {
  const stride = Math.max(1, Math.ceil(bits.length / maxCells));
  const want = [];
  for (let i = 0; i < bits.length; i += stride) want.push(bits[i] ? "have" : "");
  if (wrap.children.length !== want.length) {
    wrap.replaceChildren(...pieceStrip(bits, maxCells).childNodes);
    return;
  }
  for (let i = 0; i < want.length; i++) {
    if (wrap.children[i].className !== want[i]) wrap.children[i].className = want[i];
  }
}

// The arr state can change while the panel is open — a stuck download is
// re-scanned, an unimported one is taken — so the line is not written once.
function syncMovieWarn(box, L, t) {
  const want = t.arr && (t.arr.state === "stuck" || t.arr.state === "unimported")
    ? arrProblemText(t)
    : "";
  if (want === L.warnText) return;
  L.warnText = want;
  if (L.warn) {
    L.warn.remove();
    L.warn = null;
  }
  if (!want) return;
  const warn = document.createElement("div");
  warn.className = "movie-warn " + t.arr.state;
  warn.textContent = want;
  box.appendChild(warn);
  L.warn = warn;
}

function movieContent(t, art, d) {
  const box = document.createElement("div");
  if (!t) return box;
  const live = d || t;

  // No hero, and no title. Both are on the case standing beside this panel: the
  // poster on its front, the title six inches high on its face, the synopsis
  // printed across its back. Repeating them here made the panel a second copy
  // of the object next to it and left the turn with nothing to reveal. What is
  // left is the download's own record — the one thing a sleeve cannot show.
  const slate = document.createElement("div");
  slate.className = "movie-slate";

  const state = document.createElement("div");
  state.className = "movie-state";
  const dot = document.createElement("span");
  dot.className = "movie-dot state-" + statusClass(live);
  state.appendChild(dot);
  const stateWord = document.createElement("span");
  stateWord.className = "movie-state-word";
  stateWord.textContent = statusLabel(live) || "Unknown";
  state.appendChild(stateWord);
  const percent = document.createElement("span");
  percent.className = "movie-state-pct";
  // percentDone is a fraction, and rounding down matches the progress bar
  // under it rather than disagreeing by a point.
  percent.textContent = `${Math.floor((live.percentDone || 0) * 100)}%`;
  state.appendChild(percent);
  slate.appendChild(state);

  // Score and genre, but not the year. The sleeve already states the year, and
  // on its own — which is what it is whenever the score and the genres are
  // missing — it read as a stray number sitting under the state for no reason.
  const facts = [];
  if (art && art.rating) facts.push(`${art.rating.toFixed(1)} ★`);
  if (art && art.genres) facts.push(...art.genres);
  if (facts.length) {
    const factsEl = document.createElement("div");
    factsEl.className = "movie-facts";
    factsEl.textContent = facts.join("  ·  ");
    slate.appendChild(factsEl);
  }
  if (isAdmin) {
    const actions = document.createElement("div");
    actions.className = "movie-actions";
    const idBtn = document.createElement("button");
    idBtn.type = "button";
    idBtn.className = "ghost-btn identify-btn";
    idBtn.innerHTML = `${icon("search")}<span>Identify…</span>`;
    idBtn.addEventListener("click", () => openIdentify(t.id));
    actions.appendChild(idBtn);
    slate.appendChild(actions);
  }
  box.appendChild(slate);

  // No synopsis either: it is printed on the back of the case, and repeating it
  // here made the turn pointless.

  // Cast
  if (art && art.cast && art.cast.length) {
    const sec = document.createElement("section");
    sec.className = "movie-section";
    const h = document.createElement("h4");
    h.textContent = "Cast";
    sec.appendChild(h);
    const chips = document.createElement("div");
    chips.className = "movie-cast";
    for (const name of art.cast.slice(0, 10)) {
      const c = document.createElement("span");
      c.className = "cast-chip";
      c.textContent = name;
      chips.appendChild(c);
    }
    sec.appendChild(chips);
    box.appendChild(sec);
  }

  // Download: progress bar, speeds, and the piece map.
  const sec = document.createElement("section");
  sec.className = "movie-section";
  const h = document.createElement("h4");
  h.textContent = "Download";
  sec.appendChild(h);

  const bar = document.createElement("div");
  bar.className = "cellbar";
  const fill = document.createElement("div");
  fill.className = "cellbar-fill";
  fill.style.width = `${Math.max(0, Math.min(100, Math.floor((live.percentDone || 0) * 100)))}%`;
  bar.appendChild(fill);
  const lab = document.createElement("span");
  lab.className = "cellbar-label";
  lab.textContent = `${Math.floor((live.percentDone || 0) * 100)}%`;
  bar.appendChild(lab);
  sec.appendChild(bar);

  const stats = document.createElement("dl");
  stats.className = "movie-stats";
  fillStats(stats, movieStatRows(t, d));
  sec.appendChild(stats);

  // Everything the poll has to reach is registered here, once. These are the
  // panel's own nodes; the updater only ever writes through them.
  movieLive = {
    box, t, d,
    dot, stateWord, percent,
    barFill: fill, barLabel: lab,
    stats, section: sec,
    cap: null, strip: null, warn: null, warnText: null,
  };

  // The piece map only exists once a payload has arrived carrying piece data,
  // which is after this panel is first built from the list's own row.
  if (d && d.pieceCount > 0) {
    const bits = decodePieces(d.pieces || "", d.pieceCount);
    if (bits) {
      movieLive.cap = document.createElement("div");
      movieLive.cap.className = "movie-cap";
      movieLive.cap.textContent = piecesCap(bits, d.pieceSize);
      movieLive.strip = pieceStrip(bits, 420);
      sec.appendChild(movieLive.cap);
      sec.appendChild(movieLive.strip);
    }
  }
  box.appendChild(sec);

  // Arr state, if it has one.
  syncMovieWarn(box, movieLive, t);
  return box;
}

// ---- keeping the overlay current --------------------------------------------
// The overlay is opened from the list and then sits on top of it, but it is
// built from one payload. Without this it states whatever the numbers were at
// the moment the title was opened, which on an active download is a percentage
// that stops climbing — the one thing on screen that is not true any more.
let movieArt = null;      // artwork for the open title, fetched once
let movieDetail = null;   // the last api/torrent payload for it
let movieStamp = "";      // skip the repaint when none of it has moved

function updateMovieLive(t, d) {
  const L = movieLive;
  // isConnected is false once the panel has been replaced, which is what a
  // stale registry looks like after the panel is rebuilt for another title.
  if (!L || !L.box.isConnected || !t) return;
  if (d) L.d = d;
  const dd = L.d;
  const live = dd || t;

  // percentDone is a fraction, and rounding down matches the progress bar
  // under it rather than disagreeing by a point.
  const pct = Math.floor((live.percentDone || 0) * 100);
  L.dot.className = "movie-dot state-" + statusClass(live);
  L.stateWord.textContent = statusLabel(live) || "Unknown";
  L.percent.textContent = `${pct}%`;
  L.barFill.style.width = `${Math.max(0, Math.min(100, pct))}%`;
  L.barLabel.textContent = `${pct}%`;
  fillStats(L.stats, movieStatRows(t, dd));

  if (dd && dd.pieceCount > 0) {
    const bits = decodePieces(dd.pieces || "", dd.pieceCount);
    if (bits) {
      if (!L.cap) {
        L.cap = document.createElement("div");
        L.cap.className = "movie-cap";
        L.strip = document.createElement("div");
        L.strip.className = "pieces";
        L.section.append(L.cap, L.strip);
      }
      L.cap.textContent = piecesCap(bits, dd.pieceSize);
      syncPieceStrip(L.strip, bits, 420);
    }
  }
  syncMovieWarn(L.box, L, t);
}

// movieLiveStamp is everything the overlay shows, run together. The overlay
// polls alongside the list and this is what decides whether the repaint is
// worth doing at all — repainting the case is a canvas and a texture upload.
function movieLiveStamp(t, d) {
  const x = d || t;
  return [
    x.id, x.status, x.percentDone, x.rateDownload, x.rateUpload, x.eta,
    t.seeders, x.peersConnected, x.queuePosition, x.downloadedEver, x.totalSize,
    t.arr ? t.arr.state : "",
    d ? d.uploadedEver : "",
    d ? d.uploadRatio : "",
    d ? d.activityDate : "",
    // The tail of the bitmap. The piece count is fixed, so the cells the cap
    // counts are the ones whose movement shows up here first.
    d ? String(d.pieces || "").slice(-32) : "",
  ].join("|");
}

function updateRemoteBatchOverlay(b) {
  const body = el.movieBody;
  if (!body) return;
  const frac = b.total > 0 ? b.done / b.total : (b.jobs ? b.doneJobs / b.jobs : 0);
  const pct = Math.max(0, Math.min(100, Math.round(frac * 100)));
  const word = body.querySelector(".movie-state-word");
  const statePct = body.querySelector(".movie-state-pct");
  const facts = body.querySelector(".movie-facts");
  const fill = body.querySelector(".cellbar-fill");
  const label = body.querySelector(".cellbar-label");
  const bar = body.querySelector(".cellbar");
  if (bar) bar.classList.toggle("is-active", b.status === "downloading");
  if (word) word.textContent = remoteJobLabel(b.status);
  if (statePct) statePct.textContent = pct + "%";
  if (facts) facts.textContent = `${b.doneJobs || 0} / ${b.jobs || 0} files · ${bytes(b.done)}`;
  if (fill) fill.style.width = pct + "%";
  if (label) label.textContent = pct + "%";
  if (remoteCaseTorrent && remoteCaseTorrent.id === b.id) {
    remoteCaseTorrent.percentDone = frac;
    remoteCaseTorrent.totalSize = b.total;
    remoteCaseTorrent.downloadedEver = b.done;
    remoteCaseTorrent.status = b.status === "done" ? 0 : 4;
    remoteCaseTorrent.isFinished = b.status === "done";
    remoteCaseTorrent.name = b.title || remoteCaseTorrent.name;
    repaintCaseBack(remoteCaseTorrent, movieArt);
  }
  const filesList = body.querySelector(".remote-case-files");
  if (filesList) void fillRemoteCaseFiles(b, filesList);
}

function fillRemoteCaseFiles(b, filesList) {
  return api("api/remote/jobs").then((data) => {
    if (remoteCaseBatchId !== b.id || el.movieOverlay.hidden) return;
    const files = (data.jobs || [])
      .filter((job) => job.batchId === b.id)
      .sort((a, c) => String(a.dest || a.title || "").localeCompare(String(c.dest || c.title || "")));
    filesList.replaceChildren();
    if (!files.length) {
      filesList.appendChild(sortNode("p", "sort-facts", "No file details yet."));
      return;
    }
    for (const job of files) {
      const row = sortNode("div", "remote-case-file");
      row.title = job.dest || "";
      row.appendChild(sortNode("span", "remote-case-name", job.title || job.itemId));
      const pct = job.total > 0 ? Math.round((job.done / job.total) * 100) : 0;
      row.appendChild(sortNode("span", "remote-case-meta", `${remoteJobLabel(job.status)} · ${bytes(job.done)}${job.total ? ` / ${bytes(job.total)}` : ""} · ${pct}%`));
      filesList.appendChild(row);
    }
  }).catch((err) => {
    if (remoteCaseBatchId === b.id) filesList.replaceChildren(sortNode("p", "sort-warn", String((err && err.message) || err)));
  });
}

async function refreshMovieOverlay() {
  if (el.movieOverlay.hidden) return;
  if (remoteCaseBatchId != null) {
    const batch = (lastData && lastData.remoteBatches || []).find((item) => item.id === remoteCaseBatchId);
    if (batch) updateRemoteBatchOverlay(batch);
    return;
  }
  const id = movieOpenId;
  if (id == null) return;
  const t = torrentById(id);
  if (!t) return;
  let d = movieDetail;
  try {
    d = await api(`api/torrent?id=${encodeURIComponent(id)}`);
  } catch {
    // Hold the last good payload rather than blanking half the panel with
    // dashes because one request failed.
  }
  // The overlay may have been closed, or another title opened, while that was
  // in flight.
  if (movieOpenId !== id) return;
  movieDetail = d;
  const stamp = movieLiveStamp(t, d);
  if (stamp === movieStamp) return;
  movieStamp = stamp;
  try {
    updateMovieLive(t, d);
    repaintCaseBack(t, movieArt);
  } catch (err) {
    // A fault in here must not stop the poll that drives the list behind the
    // overlay, which is the thing the user is actually watching.
    console.warn("Could not update the title panel:", err);
  }
}

if (el.movieOverlay) {
  el.movieOverlay.addEventListener("click", (ev) => {
    if (ev.target === el.movieOverlay || ev.target.closest("#movie-close")) closeMovie();
  });
  el.movieOverlay.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") closeMovie();
  });
}

// escapeHTML guards the title list in the re-grab confirmation, which is
// built from release names that are not ours to trust.
function escapeHTML(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[c]);
}

// selectAllVisible mirrors the header checkbox: it selects what is on screen,
// which respects the active filter and search rather than the whole session.
function selectAllVisible() {
  for (const t of lastVisible) selected.add(t.id);
  anchorId = lastVisible.length ? lastVisible[0].id : null;
  focusId = anchorId;
  renderCached();
}

// regrabName labels a torrent for the confirmation list. Release names split
// on dots, so cutting at the first one would turn "Blade.Runner.2049.2017"
// into "Blade". Prefer the resolved title, and cap the length rather than
// chopping mid-word.
function regrabName(t) {
  const art = artCache.get(t.id);
  const raw = (art && art.title) || t.name || "";
  return raw.length > 46 ? raw.slice(0, 44).trimEnd() + "…" : raw;
}

// ---- clipboard magnets ----------------------------------------------------
// A browser cannot watch the clipboard like the desktop client. The closest
// safe version is a one-time permission prompt, a read on focus once granted,
// and a button that reads on a real user gesture.

let clipboardInit = false;
let clipboardWatch = false;
let clipboardLast = "";
let addFromClipboard = false;
let clipboardSuppressUntil = 0;

function suppressClipboard(ms) {
  clipboardSuppressUntil = Date.now() + (ms || 5000);
}

function magnetFrom(text) {
  const m = /magnet:\?[^\s"'<>]+/i.exec(String(text || ""));
  return m && /xt=urn:btih:/i.test(m[0]) ? m[0] : "";
}

function clipboardSupported() {
  return !!(window.isSecureContext && navigator.clipboard && navigator.clipboard.readText);
}

async function initClipboardPrompt() {
  if (clipboardInit || !isAdmin) return;
  clipboardInit = true;
  if (!clipboardSupported()) return;
  const pref = prefGet("clipboard-magnets");
  if (pref === "off") return;
  if (pref === "on") {
    startClipboardWatch();
    return;
  }
  try {
    if (navigator.permissions && navigator.permissions.query) {
      const state = await navigator.permissions.query({ name: "clipboard-read" });
      if (state.state === "granted") {
        prefSet("clipboard-magnets", "on");
        startClipboardWatch();
        return;
      }
    }
  } catch {}
  el.clipboardPrompt.hidden = false;
}

function startClipboardWatch() {
  if (clipboardWatch) {
    void checkClipboardMagnet();
    return;
  }
  clipboardWatch = true;
  // Only a tab switch counts as returning; focusing the page with a right
  // click must not open the clipboard prompt over a context menu.
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) void checkClipboardMagnet();
  });
  void checkClipboardMagnet();
}

async function checkClipboardMagnet() {
  if (!clipboardWatch || document.hidden || !isAdmin || Date.now() < clipboardSuppressUntil) return;
  try {
    const magnet = magnetFrom(await navigator.clipboard.readText());
    if (!magnet || magnet === clipboardLast) return;
    clipboardLast = magnet;
    if (!el.addModal.hidden) {
      if (el.addUrl.value.trim()) return;
    } else {
      if (document.querySelector(".modal:not([hidden]), #movie-overlay:not([hidden])")) return;
      openAdd();
    }
    el.addUrl.value = magnet;
    addFromClipboard = true;
    el.addDropHint.textContent = "Magnet link from the clipboard";
    el.addError.hidden = true;
  } catch {}
}

async function enableClipboard() {
  if (!clipboardSupported()) {
    el.clipboardPrompt.hidden = true;
    showBanner("This browser does not expose the clipboard to the page.", true);
    return;
  }
  try {
    await navigator.clipboard.readText();
    prefSet("clipboard-magnets", "on");
    el.clipboardPrompt.hidden = true;
    startClipboardWatch();
    showBanner("Clipboard magnet detection is on.", true);
  } catch {
    prefSet("clipboard-magnets", "off");
    el.clipboardPrompt.hidden = true;
    showBanner("Clipboard access was denied. Use Paste magnet in Add instead.", true);
  }
}

async function pasteMagnet() {
  if (!clipboardSupported()) {
    el.addError.textContent = "This browser does not expose the clipboard to the page.";
    el.addError.hidden = false;
    return;
  }
  try {
    const magnet = magnetFrom(await navigator.clipboard.readText());
    if (!magnet) {
      el.addError.textContent = "The clipboard does not contain a magnet link.";
      el.addError.hidden = false;
      return;
    }
    el.addUrl.value = magnet;
    addFromClipboard = true;
    el.addDropHint.textContent = "Magnet link from the clipboard";
    el.addError.hidden = true;
    el.addUrl.focus();
  } catch (err) {
    el.addError.textContent = `Could not read the clipboard: ${(err && err.message) || err}`;
    el.addError.hidden = false;
  }
}

async function clearClipboard() {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText("");
    }
  } catch {}
  clipboardLast = "";
}

// ---- remote Jellyfin ------------------------------------------------------
// Accounts are independent. Each one keeps its own token and browse position;
// jobs are tagged with the account that started them.

let remoteState = null;
let remoteTimer = null;
let remotePicks = new Set();
let remotePickAnchor = null;
let remotePickContext = null;

function remoteNode(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
}

function remoteMsg(text, isError) {
  el.remoteMsg.textContent = text || "";
  el.remoteMsg.className = "remote-msg" + (isError ? " error" : "");
}

function openRemote(embedded) {
  if (!embedded) el.remoteModal.hidden = false;
  remoteState = { accounts: [], accountId: "", view: null, series: null, views: [], items: [], seasons: [], root: "", filter: "" };
  remotePicks.clear();
  remotePickAnchor = null;
  el.remoteAddForm.hidden = true;
  el.remoteAccount.replaceChildren();
  el.remoteBrowse.replaceChildren();
  el.remoteJobs.replaceChildren();
  el.remoteSearch.value = "";
  remoteMsg("Reading accounts…");
  renderRemoteBrowse();
  if (!remoteTimer) remoteTimer = setInterval(loadRemoteJobs, 2000);
  void loadRemoteRoot();
  void loadRemoteAccounts();
  void loadRemoteJobs();
}

function closeRemote() {
  const embedded = document.querySelector("#rr-body .remote-card");
  mbRemoteLeave();
  if (embedded) {
    mbOpen("discover");
    return;
  }
  el.remoteModal.hidden = true;
}

function mbRemoteLeave() {
  const card = document.querySelector("#rr-body .remote-card");
  if (card) {
    card.classList.remove("rr-remote");
    const modal = document.getElementById("remote-modal");
    if (modal) modal.appendChild(card);
  }
  if (remoteTimer) {
    clearInterval(remoteTimer);
    remoteTimer = null;
  }
  remoteState = null;
}

async function loadRemoteRoot() {
  try {
    const data = await api("api/remote/root");
    if (remoteState) remoteState.root = data.root || "";
  } catch {}
}

async function loadRemoteAccounts() {
  if (!remoteState) return;
  try {
    const data = await api("api/remote/accounts");
    if (!remoteState) return;
    remoteState.accounts = data.accounts || [];
  } catch (err) {
    remoteMsg(String(err.message || err), true);
    renderRemoteBrowse();
    return;
  }
  const sel = el.remoteAccount;
  sel.replaceChildren();
  for (const a of remoteState.accounts) {
    const opt = document.createElement("option");
    opt.value = a.id;
    opt.textContent = a.label || a.username || a.url;
    sel.appendChild(opt);
  }
  el.remoteLogout.hidden = remoteState.accounts.length === 0;
  if (!remoteState.accounts.length) {
    remoteState.accountId = "";
    remoteState.view = null;
    remoteState.series = null;
    remoteMsg("");
    renderRemoteBrowse();
    return;
  }
  const saved = prefGet("remote-account");
  const pick = remoteState.accounts.some((a) => a.id === saved) ? saved : remoteState.accounts[0].id;
  sel.value = pick;
  remoteState.accountId = pick;
  await loadRemoteViews();
}

async function selectRemoteAccount(id) {
  if (!remoteState || !id) return;
  remoteState.accountId = id;
  remoteState.view = null;
  remoteState.series = null;
  remoteState.filter = "";
  el.remoteSearch.value = "";
  prefSet("remote-account", id);
  await loadRemoteViews();
}

async function loadRemoteViews() {
  if (!remoteState || !remoteState.accountId) return;
  remoteMsg("Reading libraries…");
  try {
    const data = await api(`api/remote/views?account=${encodeURIComponent(remoteState.accountId)}`);
    if (!remoteState) return;
    remoteState.views = data.items || [];
    remoteState.view = null;
    remoteState.series = null;
    remoteMsg("");
  } catch (err) {
    remoteMsg(String(err.message || err), true);
    remoteState.views = [];
  }
  renderRemoteBrowse();
}

async function loadRemoteItems(view) {
  if (!remoteState) return;
  remoteState.view = view;
  remoteState.series = null;
  remoteState.filter = "";
  remotePicks.clear();
  remotePickAnchor = null;
  el.remoteSearch.value = "";
  remoteMsg("Reading " + view.name + "…");
  try {
    const data = await api(`api/remote/items?account=${encodeURIComponent(remoteState.accountId)}&parent=${encodeURIComponent(view.id)}`);
    if (!remoteState) return;
    remoteState.items = data.items || [];
    remoteMsg("");
  } catch (err) {
    remoteState.items = [];
    remoteMsg(String(err.message || err), true);
  }
  renderRemoteBrowse();
  void enrichRemoteSizes(view);
}

function remoteIconButton(title, svg, onClick) {
  const btn = remoteNode("button", "remote-icon-btn");
  btn.type = "button";
  btn.title = title;
  btn.setAttribute("aria-label", title);
  btn.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${svg}</svg>`;
  btn.addEventListener("click", onClick);
  return btn;
}

function remoteThumb(item, fallbackId) {  const d = remoteNode("div", "remote-thumb");
  const id = item && item.image ? item.id : fallbackId;
  if (id && remoteState) {
    d.style.backgroundImage = `url("api/remote/image?account=${encodeURIComponent(remoteState.accountId)}&item=${encodeURIComponent(id)}")`;
  } else {
    d.classList.add("empty");
  }
  return d;
}

async function queueAllSeasons(series) {
  remoteMsg("Reading seasons…");
  try {
    const data = await api(`api/remote/seasons?account=${encodeURIComponent(remoteState.accountId)}&series=${encodeURIComponent(series.id)}`);
    const ids = [];
    for (const season of data.items || []) {
      const eps = await api(`api/remote/episodes?account=${encodeURIComponent(remoteState.accountId)}&series=${encodeURIComponent(series.id)}&season=${encodeURIComponent(season.id)}`);
      ids.push(...(eps.items || []).map((e) => e.id));
    }
    if (!ids.length) {
      remoteMsg("That series has no downloadable episodes.", true);
      return;
    }
    await queueRemoteIds(ids, `Queued ${ids.length} episodes…`, `${series.name} — All seasons`, series.id);
  } catch (err) {
    remoteMsg(String(err.message || err), true);
  }
}

async function loadRemoteSeasons(series) {
  if (!remoteState) return;
  remoteState.series = series;
  remoteState.filter = "";
  remotePicks.clear();
  remotePickAnchor = null;
  el.remoteSearch.value = "";
  remoteMsg("Reading seasons…");
  try {
    const data = await api(`api/remote/seasons?account=${encodeURIComponent(remoteState.accountId)}&series=${encodeURIComponent(series.id)}`);
    if (!remoteState) return;
    remoteState.seasons = data.items || [];
    remoteMsg("");
  } catch (err) {
    remoteState.seasons = [];
    remoteMsg(String(err.message || err), true);
  }
  renderRemoteBrowse();
}

async function queueRemoteIds(ids, label, batchTitle, imageItem, replace) {
  if (!remoteState || !ids.length) return;
  remoteMsg(label);
  try {
    const res = await api("api/remote/jobs", {
      method: "POST",
      body: JSON.stringify({ accountId: remoteState.accountId, root: remoteState.root, batchTitle, imageItem, itemIds: ids, replace: !!replace }),
    });
    const errors = res.errors || [];
    remoteMsg(`${(res.jobs || []).length} queued${errors.length ? `, ${errors.length} failed: ${errors[0]}` : ""}`, errors.length > 0);
    await loadRemoteJobs();
    void tick();
  } catch (err) {
    remoteMsg(String(err.message || err), true);
  }
}

async function queueSeason(series, season, replace) {
  remoteMsg("Reading episodes…");
  try {
    const data = await api(`api/remote/episodes?account=${encodeURIComponent(remoteState.accountId)}&series=${encodeURIComponent(series.id)}&season=${encodeURIComponent(season.id)}`);
    const ids = (data.items || []).map((e) => e.id);
    if (!ids.length) {
      remoteMsg("That season has no downloadable episodes.", true);
      return;
    }
    const title = `${series.name} — ${season.name || "Season " + season.indexNumber}`;
    await queueRemoteIds(ids, `Queuing ${ids.length} episodes…`, title, series.id, replace);
  } catch (err) {
    remoteMsg(String(err.message || err), true);
  }
}

async function queueMovie(item, replace) {
  await queueRemoteIds([item.id], "Queuing " + item.name + "…", item.name, item.id, replace);
}

async function loadRemoteJobs() {
  if (!remoteState) return;
  try {
    const data = await api("api/remote/jobs");
    renderRemoteJobs(data.jobs || []);
  } catch {}
}

function remoteItemSub(item) {
  const type = item.type === "Series" ? "Series" : "Movie";
  const size = item.size ? bytes(item.size) : "";
  const localText = item.local ? (item.localSize ? `In library ${bytes(item.localSize)}` : "In library") : "";
  return { parts: [type, size], localText };
}

function fillRemoteSub(node, parts, localText) {
  node.replaceChildren();
  node.appendChild(document.createTextNode(parts.filter(Boolean).join(" · ")));
  if (localText) {
    node.appendChild(document.createTextNode(" · "));
    node.appendChild(remoteNode("span", "remote-local", localText));
  }
}

function remoteSub(parts, localText) {
  const p = remoteNode("p", "remote-sub", "");
  fillRemoteSub(p, parts, localText);
  return p;
}

function refreshRemoteSizeLabels() {
  if (!remoteState || remoteState.series) return;
  const byID = new Map(remoteState.items.map((item) => [item.id, item]));
  el.remoteBrowse.querySelectorAll("[data-size-for]").forEach((node) => {
    const item = byID.get(node.dataset.sizeFor);
    if (!item) return;
    const info = remoteItemSub(item);
    fillRemoteSub(node, info.parts, info.localText);
  });
}

async function enrichRemoteSizes(view) {
  if (!remoteState || !view) return;
  try {
    const data = await api(`api/remote/sizes?account=${encodeURIComponent(remoteState.accountId)}&parent=${encodeURIComponent(view.id)}`);
    if (!remoteState || !remoteState.view || remoteState.view.id !== view.id || remoteState.series) return;
    const sizes = new Map((data.items || []).map((entry) => [entry.id, entry]));
    for (const item of remoteState.items) {
      const hit = sizes.get(item.id);
      if (!hit) continue;
      if (hit.size) item.size = hit.size;
      if (hit.local) item.local = true;
      if (hit.localSize) item.localSize = hit.localSize;
    }
    refreshRemoteSizeLabels();
  } catch {}
}

function remotePickToggle(id, shift, list) {
  const ids = (list || []).map((item) => item.id);
  if (shift && remotePickAnchor) {
    const from = ids.indexOf(remotePickAnchor);
    const to = ids.indexOf(id);
    if (from >= 0 && to >= 0) {
      const [start, end] = from < to ? [from, to] : [to, from];
      for (let i = start; i <= end; i++) remotePicks.add(ids[i]);
    }
  } else if (remotePicks.has(id)) {
    remotePicks.delete(id);
    remotePickAnchor = id;
  } else {
    remotePicks.add(id);
    remotePickAnchor = id;
  }
  syncRemotePicks();
  updateRemotePickBar();
}

function syncRemotePicks() {
  document.querySelectorAll("[data-pick-id]").forEach((box) => {
    box.checked = remotePicks.has(box.dataset.pickId);
  });
}

function updateRemotePickBar() {
  const bar = document.getElementById("remote-pickbar");
  if (!bar) return;
  bar.hidden = remotePicks.size === 0;
  const label = bar.querySelector("[data-pick-count]");
  if (label) label.textContent = `${remotePicks.size} selected`;
}

async function downloadRemotePicks() {
  const ctx = remotePickContext;
  if (!ctx || !remotePicks.size) return;
  const chosen = ctx.list.filter((item) => remotePicks.has(item.id));
  if (!chosen.length) return;
  const noun = ctx.kind === "seasons" ? "season" : "title";
  if (!(await askConfirm(`Download ${chosen.length} ${noun}${chosen.length === 1 ? "" : "s"}?`))) return;
  const btn = document.querySelector("#remote-pickbar [data-pick-download]");
  if (btn) btn.disabled = true;
  try {
    for (const item of chosen) {
      if (ctx.kind === "seasons") await queueSeason(ctx.series, item, !!item.local);
      else if (item.type === "Series") await queueAllSeasons(item);
      else await queueMovie(item, !!item.local);
    }
    remotePicks.clear();
    syncRemotePicks();
    updateRemotePickBar();
    remoteMsg("");
    await loadRemoteJobs();
  } catch (err) {
    remoteMsg(String(err.message || err), true);
  } finally {
    if (btn) btn.disabled = false;
  }
}

function remotePickBox(id, list) {
  const box = document.createElement("input");
  box.type = "checkbox";
  box.className = "remote-pick";
  box.dataset.pickId = id;
  box.checked = remotePicks.has(id);
  box.title = "Select";
  box.addEventListener("click", (ev) => ev.stopPropagation());
  box.addEventListener("change", (ev) => {
    ev.stopPropagation();
    remotePickToggle(id, ev.shiftKey, list);
  });
  return box;
}

function renderRemoteBrowse() {
  if (!remoteState) return;
  const b = el.remoteBrowse;
  b.replaceChildren();
  const filter = (remoteState.filter || "").trim().toLowerCase();
  const match = (text) => !filter || String(text || "").toLowerCase().includes(filter);
  if (el.remoteSearch) el.remoteSearch.disabled = !remoteState.accountId;
  if (!remoteState.accounts.length) {
    b.appendChild(remoteNode("p", "remote-empty", "Add a Jellyfin server to browse its libraries."));
    return;
  }
  const crumb = remoteNode("div", "remote-crumb");
  const back = remoteNode("button", "remote-crumb-btn", "Libraries");
  back.type = "button";
  back.addEventListener("click", () => {
    remoteState.view = null;
    remoteState.series = null;
    remoteState.filter = "";
    el.remoteSearch.value = "";
    renderRemoteBrowse();
  });
  crumb.appendChild(back);
  if (remoteState.view) {
    const view = remoteState.view;
    crumb.appendChild(remoteNode("span", "remote-crumb-sep", "/"));
    const viewCrumb = remoteNode("button", "remote-crumb-btn", view.name);
    viewCrumb.type = "button";
    viewCrumb.addEventListener("click", () => void loadRemoteItems(view));
    crumb.appendChild(viewCrumb);
  }
  if (remoteState.series) {
    const series = remoteState.series;
    crumb.appendChild(remoteNode("span", "remote-crumb-sep", "/"));
    const seriesCrumb = remoteNode("button", "remote-crumb-btn", series.name);
    seriesCrumb.type = "button";
    seriesCrumb.addEventListener("click", () => void loadRemoteSeasons(series));
    crumb.appendChild(seriesCrumb);
  }
  b.appendChild(crumb);

  const posterMode = remoteState.view && !remoteState.series;
  const list = remoteNode("div", "remote-list remote-cards" + (posterMode ? " poster-cards" : " wide-cards"));
  b.appendChild(list);
  const pickbar = remoteNode("div", "remote-pickbar");
  pickbar.id = "remote-pickbar";
  pickbar.hidden = true;
  pickbar.appendChild(sortNode("span", "remote-pick-count", ""));
  pickbar.querySelector("span").dataset.pickCount = "1";
  const clear = sortNode("button", "ghost-btn", "Clear");
  clear.type = "button";
  clear.addEventListener("click", () => {
    remotePicks.clear();
    syncRemotePicks();
    updateRemotePickBar();
  });
  const download = sortNode("button", "primary-btn", "Download selected");
  download.type = "button";
  download.dataset.pickDownload = "1";
  download.addEventListener("click", () => void downloadRemotePicks());
  pickbar.appendChild(clear);
  pickbar.appendChild(download);
  b.insertBefore(pickbar, list);
  updateRemotePickBar();

  if (remoteState.series) {
    const seasons = remoteState.seasons.filter((season) =>
      match(`${remoteState.series.name} ${season.name || ""} ${season.indexNumber || ""}`));
    if (!seasons.length) {
      b.appendChild(remoteNode("p", "remote-empty", filter ? "No matching seasons." : "No seasons found."));
      return;
    }
    remotePickContext = { kind: "seasons", list: seasons, series: remoteState.series };
    for (const season of seasons) {
      const row = remoteNode("div", "remote-row");
      row.appendChild(remotePickBox(season.id, seasons));
      row.appendChild(remoteThumb(season, remoteState.series.id));
      const meta = remoteNode("div", "remote-meta");
      meta.appendChild(remoteNode("p", "remote-name", season.name || "Season " + season.indexNumber));
      const size = season.size ? bytes(season.size) : "";
      const seasonBits = [season.indexNumber ? `Season ${season.indexNumber}` : "Season", remoteState.series.name, size].filter(Boolean);
      const localText = season.local ? (season.localSize ? `In library ${bytes(season.localSize)}` : "In library") : "";
      meta.appendChild(remoteSub(seasonBits, localText));
      row.appendChild(meta);
      const replace = !!season.local;
      const btn = remoteNode("button", "primary-btn remote-action", replace ? "Replace season" : "Download season");
      btn.type = "button";
      btn.addEventListener("click", () => void queueSeason(remoteState.series, season, replace));
      row.appendChild(btn);
      list.appendChild(row);
    }
    return;
  }

  if (remoteState.view) {
    const items = remoteState.items.filter((item) =>
      match(`${item.name || ""} ${item.productionYear || ""}`));
    if (!items.length) {
      b.appendChild(remoteNode("p", "remote-empty", filter ? "No matching titles." : "Nothing in this library."));
      return;
    }
    remotePickContext = { kind: "items", list: items };
    for (const item of items) {
      const row = remoteNode("div", "remote-row");
      row.dataset.itemId = item.id;
      row.appendChild(remotePickBox(item.id, items));
      row.appendChild(remoteThumb(item));
      const meta = remoteNode("div", "remote-meta");
      meta.appendChild(remoteNode("p", "remote-name", item.name + (item.productionYear ? ` (${item.productionYear})` : "")));
      const info = remoteItemSub(item);
      const sub = remoteSub(info.parts, info.localText);
      sub.dataset.sizeFor = item.id;
      meta.appendChild(sub);
      row.appendChild(meta);
      const tmdbID = parseInt((item.providerIds && item.providerIds.Tmdb) || "0", 10);
      const open = () => {
        mbRemoteLeave();
        void mbOpenTitle(item.type === "Series" ? "tv" : "movie", tmdbID);
      };
      row.addEventListener("click", (ev) => {
        if (ev.target.closest("button") || ev.target.closest("input")) return;
        if (ev.shiftKey || ev.ctrlKey || ev.metaKey) {
          ev.preventDefault();
          remotePickToggle(item.id, ev.shiftKey, items);
          return;
        }
        if (tmdbID > 0) open();
      });
      if (tmdbID > 0) {
        row.classList.add("remote-clickable");
        row.tabIndex = 0;
        row.addEventListener("keydown", (ev) => {
          if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); open(); }
        });
      }
      const actions = remoteNode("div", "remote-card-actions");
      if (item.type === "Series") {
        actions.appendChild(remoteIconButton("Download all seasons", '<path d="M12 3v12"></path><path d="m7 10 5 5 5-5"></path><path d="M5 21h14"></path>', () => void queueAllSeasons(item)));
        actions.appendChild(remoteIconButton("Choose seasons", '<path d="M8 6h13M8 12h13M8 18h13"></path><path d="M3 6h.01M3 12h.01M3 18h.01"></path>', () => void loadRemoteSeasons(item)));
      } else {
        const replace = !!item.local;
        const btn = remoteNode("button", "primary-btn remote-action", replace ? "Replace" : "Download");
        btn.type = "button";
        btn.addEventListener("click", () => void queueMovie(item, replace));
        actions.appendChild(btn);
      }
      row.appendChild(actions);
      list.appendChild(row);
    }
    return;
  }

  const views = remoteState.views.filter((view) => match(`${view.name || ""} ${view.collectionType || ""}`));
  if (!views.length) {
    b.appendChild(remoteNode("p", "remote-empty", filter ? "No matching libraries." : "No libraries found."));
    return;
  }
  for (const view of views) {
    const row = remoteNode("div", "remote-row remote-clickable");
    row.tabIndex = 0;
    row.appendChild(remoteThumb(view));
    const meta = remoteNode("div", "remote-meta");
    meta.appendChild(remoteNode("p", "remote-name", view.name));
    meta.appendChild(remoteNode("p", "remote-sub", view.collectionType || "Library"));
    row.appendChild(meta);
    const open = () => void loadRemoteItems(view);
    row.addEventListener("click", open);
    row.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); open(); }
    });
    list.appendChild(row);
  }
}

function remoteJobLabel(status) {
  switch (status) {
    case "queued": return "Queued";
    case "downloading": return "Downloading";
    case "paused": return "Paused";
    case "done": return "Done";
    case "cancelled": return "Cancelled";
    case "error": return "Failed";
    default: return status || "";
  }
}

function renderRemoteJobs(jobs) {
  const box = el.remoteJobs;
  box.replaceChildren();
  if (!jobs.length) {
    box.appendChild(remoteNode("p", "remote-empty", "No remote downloads yet."));
    return;
  }
  for (const job of jobs) {
    const row = remoteNode("div", "remote-job");
    const top = remoteNode("div", "remote-job-top");
    top.appendChild(remoteNode("span", "remote-job-name", job.title || job.itemId));
    const status = remoteNode("span", "remote-job-status " + job.status, remoteJobLabel(job.status));
    top.appendChild(status);
    row.appendChild(top);
    const pct = job.total > 0 ? Math.max(0, Math.min(100, Math.round((job.done / job.total) * 100))) : 0;
    const bar = remoteNode("div", "remote-job-bar");
    const fill = remoteNode("div", "remote-job-fill");
    fill.style.width = pct + "%";
    bar.appendChild(fill);
    row.appendChild(bar);
    let sub = `${bytes(job.done)}${job.total ? " / " + bytes(job.total) + ` · ${pct}%` : ""}`;
    if (job.error) sub = job.error;
    if (job.importError) sub = "Import failed: " + job.importError;
    if (job.imported) sub = "Imported into the library";
    row.appendChild(remoteNode("p", "remote-sub", sub));
    if (job.dest) row.appendChild(remoteNode("p", "remote-path", job.dest));
    const actions = remoteNode("div", "remote-job-actions");
    if (job.status === "queued" || job.status === "downloading") {
      const stop = remoteNode("button", "ghost-btn remote-action", "Stop");
      stop.type = "button";
      stop.addEventListener("click", () => void remoteJobAction(job, "stop"));
      actions.appendChild(stop);
      const cancel = remoteNode("button", "ghost-btn remote-action", "Cancel");
      cancel.type = "button";
      cancel.addEventListener("click", async () => {
        try {
          await api("api/remote/jobs/cancel", { method: "POST", body: JSON.stringify({ id: job.id }) });
          await loadRemoteJobs();
        } catch (err) {
          remoteMsg(String(err.message || err), true);
        }
      });
      actions.appendChild(cancel);
    } else if (job.status === "paused") {
      const start = remoteNode("button", "primary-btn remote-action", "Start");
      start.type = "button";
      start.addEventListener("click", () => void remoteJobAction(job, "start"));
      actions.appendChild(start);
      const force = remoteNode("button", "ghost-btn remote-action", "Force start");
      force.type = "button";
      force.addEventListener("click", () => void remoteJobAction(job, "force-start"));
      actions.appendChild(force);
    } else if (job.status === "error") {
      const b = remoteNode("button", "primary-btn remote-action", "Retry");
      b.type = "button";
      b.addEventListener("click", async () => {
        try {
          await api("api/remote/jobs/retry", { method: "POST", body: JSON.stringify({ id: job.id }) });
          await loadRemoteJobs();
          void tick();
        } catch (err) {
          remoteMsg(String(err.message || err), true);
        }
      });
      actions.appendChild(b);
    } else if (job.status === "done" && !job.imported) {
      const b = remoteNode("button", "primary-btn remote-action", "Import");
      b.type = "button";
      b.addEventListener("click", async () => {
        remoteMsg("Asking the arr to import…");
        try {
          await api("api/remote/jobs/import", { method: "POST", body: JSON.stringify({ id: job.id }) });
          remoteMsg("Import started.");
          await loadRemoteJobs();
        } catch (err) {
          remoteMsg(String(err.message || err), true);
        }
      });
      actions.appendChild(b);
    }
    if (actions.children.length) row.appendChild(actions);
    box.appendChild(row);
  }
}

let findrrItems = [];
let findrrFilter = "all";
let findrrType = "all";
let findrrSort = "seeders";
let findrrBusy = false;

function findrrResolution(title) {
  const text = String(title || "").toLowerCase();
  if (/\b(2160p|4k|uhd)\b/.test(text)) return "2160p";
  if (/\b1080p\b/.test(text)) return "1080p";
  if (/\b(720p|720)\b/.test(text)) return "720p";
  if (/\b480p\b/.test(text)) return "480p";
  return "";
}

function findrrMessage(text, error) {
  el.findrrMsg.hidden = !text;
  el.findrrMsg.textContent = text || "";
  el.findrrMsg.className = "findrr-msg" + (error ? " error" : "");
}

function findrrVisible() {
  const rows = findrrItems.filter((item) => {
    if (findrrType === "movie" && item.category !== 2000) return false;
    if (findrrType === "tv" && item.category !== 5000) return false;
    return findrrFilter === "all" || findrrResolution(item.title) === findrrFilter;
  });
  const sorted = rows.slice();
  if (findrrSort === "size-desc") sorted.sort((a, b) => b.size - a.size);
  else if (findrrSort === "size-asc") sorted.sort((a, b) => a.size - b.size);
  else if (findrrSort === "title") sorted.sort((a, b) => a.title.localeCompare(b.title));
  else sorted.sort((a, b) => b.seeders - a.seeders);
  return sorted;
}

function findrrRow(item) {
  const row = remoteNode("div", "findrr-row");
  const poster = remoteNode("div", "findrr-poster" + (item.poster ? " has-art" : ""));
  if (item.poster) poster.style.backgroundImage = `url("${item.poster}")`;
  else poster.appendChild(remoteNode("span", "findrr-fallback", "?"));
  row.appendChild(poster);

  const body = remoteNode("div", "findrr-body");
  body.appendChild(remoteNode("p", "findrr-title", item.title || "release"));
  const meta = remoteNode("div", "findrr-meta");
  const resolution = findrrResolution(item.title);
  if (resolution) meta.appendChild(remoteNode("span", "findrr-badge", resolution === "2160p" ? "4K" : resolution));
  if (item.provider) meta.appendChild(remoteNode("span", "findrr-provider", item.provider));
  meta.appendChild(remoteNode("span", "findrr-fact", bytes(item.size)));
  const seedClass = item.seeders >= 50 ? " good" : item.seeders >= 5 ? " mid" : " bad";
  const seeds = remoteNode("span", "findrr-fact findrr-seed" + seedClass);
  seeds.innerHTML = icon("arrowUp");
  seeds.appendChild(document.createTextNode(` ${item.seeders}`));
  meta.appendChild(seeds);
  if (item.local) meta.appendChild(remoteNode("span", "findrr-local", `In library ${bytes(item.localSize)}`));
  body.appendChild(meta);
  row.appendChild(body);

  const actions = remoteNode("div", "findrr-actions");
  const copy = remoteNode("button", "findrr-icon-btn", "");
  copy.type = "button";
  copy.title = "Copy magnet link";
  copy.setAttribute("aria-label", "Copy magnet link");
  copy.innerHTML = icon("copy");
  copy.addEventListener("click", () => copyText(item.magnet, "magnet link"));
  actions.appendChild(copy);
  const btn = remoteNode("button", "primary-btn findrr-download", "Download");
  btn.type = "button";
  btn.addEventListener("click", () => void downloadFindrr(item, btn));
  actions.appendChild(btn);
  row.appendChild(actions);
  return row;
}

function paintFindrr() {
  const rows = findrrVisible();
  el.findrrResults.replaceChildren();
  if (!findrrItems.length) {
    el.findrrCount.textContent = "Search for a title";
    el.findrrResults.appendChild(remoteNode("p", "findrr-empty", "Search for a movie or show."));
    return;
  }
  el.findrrCount.textContent = rows.length === findrrItems.length
    ? `${rows.length} release${rows.length === 1 ? "" : "s"}`
    : `${rows.length} of ${findrrItems.length} releases`;
  if (!rows.length) {
    el.findrrResults.appendChild(remoteNode("p", "findrr-empty", "No releases at this resolution."));
    return;
  }
  for (const item of rows) el.findrrResults.appendChild(findrrRow(item));
}

function renderFindrr(items) {
  findrrItems = items;
  paintFindrr();
}

function openFindrr() {
  if (!el.findrrModal) return;
  el.findrrModal.hidden = false;
  findrrMessage("");
  el.findrrClear.hidden = !el.findrrQuery.value;
  paintFindrr();
  el.findrrQuery.focus();
  el.findrrQuery.select();
}

function closeFindrr() {
  el.findrrModal.hidden = true;
  findrrMessage("");
}

async function runFindrr() {
  if (findrrBusy) return;
  const q = el.findrrQuery.value.trim();
  if (!q) {
    findrrMessage("Type a title to search.", true);
    el.findrrQuery.focus();
    return;
  }
  findrrBusy = true;
  el.findrrSubmit.disabled = true;
  el.findrrSubmit.textContent = "Searching…";
  findrrMessage("");
  el.findrrCount.textContent = "Searching…";
  el.findrrResults.replaceChildren();
  for (let i = 0; i < 4; i++) {
    const sk = remoteNode("div", "findrr-row findrr-skeleton");
    sk.appendChild(remoteNode("div", "findrr-poster"));
    const body = remoteNode("div", "findrr-body");
    body.appendChild(remoteNode("span", "findrr-sk-line wide"));
    body.appendChild(remoteNode("span", "findrr-sk-line"));
    sk.appendChild(body);
    el.findrrResults.appendChild(sk);
  }
  try {
    const data = await api("api/findrr?q=" + encodeURIComponent(q));
    if (!findrrBusy) return;
    renderFindrr(data.items || []);
    if (!findrrItems.length) findrrMessage("No releases found.", true);
  } catch (err) {
    findrrItems = [];
    paintFindrr();
    findrrMessage(String(err.message || err), true);
  } finally {
    findrrBusy = false;
    el.findrrSubmit.disabled = false;
    el.findrrSubmit.textContent = "Search";
    el.findrrClear.hidden = !el.findrrQuery.value;
  }
}

async function downloadFindrr(item, btn) {
  const body = new FormData();
  body.append("url", item.magnet);
  body.append("paused", "false");
  btn.disabled = true;
  btn.textContent = "Adding…";
  try {
    await api("api/torrent/add", { method: "POST", body });
    btn.textContent = "Added";
    btn.closest(".findrr-row")?.classList.add("added");
    showBanner(`Added ${item.title}.`, true);
  } catch (err) {
    btn.disabled = false;
    btn.textContent = "Download";
    showBanner(String(err.message || err));
  }
}
if (el.findrrOpen) {
  el.findrrOpen.addEventListener("click", openFindrr);
  el.findrrClose.addEventListener("click", closeFindrr);
  el.findrrModal.addEventListener("click", (ev) => {
    if (ev.target === el.findrrModal) closeFindrr();
  });
  el.findrrForm.addEventListener("submit", (ev) => {
    ev.preventDefault();
    void runFindrr();
  });
  el.findrrQuery.addEventListener("input", () => {
    el.findrrClear.hidden = !el.findrrQuery.value;
  });
  el.findrrClear.addEventListener("click", () => {
    el.findrrQuery.value = "";
    el.findrrClear.hidden = true;
    el.findrrQuery.focus();
  });
  el.findrrSort.addEventListener("change", () => {
    findrrSort = el.findrrSort.value;
    paintFindrr();
  });
  el.findrrFilters.addEventListener("click", (ev) => {
    const chip = ev.target.closest(".findrr-chip");
    if (!chip) return;
    findrrFilter = chip.dataset.res || "all";
    for (const button of el.findrrFilters.querySelectorAll(".findrr-chip")) {
      button.classList.toggle("on", button === chip);
    }
    paintFindrr();
  });
  el.findrrTypes.addEventListener("click", (ev) => {
    const chip = ev.target.closest(".findrr-chip");
    if (!chip) return;
    findrrType = chip.dataset.type || "all";
    for (const button of el.findrrTypes.querySelectorAll(".findrr-chip")) {
      button.classList.toggle("on", button === chip);
    }
    paintFindrr();
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.findrrModal.hidden) closeFindrr();
    if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "k" && el.findrrOpen && !el.findrrOpen.hidden) {
      ev.preventDefault();
      openFindrr();
    }
  });
}

if (el.groupSeriesBtn) {
  const applyGroupState = () => {
    const on = prefGet("group-series") === "on";
    el.groupSeriesBtn.classList.toggle("on", on);
    el.groupSeriesBtn.setAttribute("aria-pressed", String(on));
  };
  applyGroupState();
  el.groupSeriesBtn.addEventListener("click", () => {
    const on = prefGet("group-series") === "on" ? "off" : "on";
    prefSet("group-series", on);
    applyGroupState();
    cardPool.forEach((c) => c.remove());
    cardPool.clear();
    groupCardPool.forEach((e) => e.card.remove());
    groupCardPool.clear();
    renderCached();
  });
}

if (el.remoteAccount) {
  if (el.remoteClose) el.remoteClose.addEventListener("click", closeRemote);
  if (el.remoteCancel) el.remoteCancel.addEventListener("click", closeRemote);
  el.remoteModal.addEventListener("click", (ev) => {
    if (ev.target === el.remoteModal) closeRemote();
  });
  el.remoteAccount.addEventListener("change", () => void selectRemoteAccount(el.remoteAccount.value));
  el.remoteSearch.addEventListener("input", () => {
    if (!remoteState) return;
    remoteState.filter = el.remoteSearch.value;
    renderRemoteBrowse();
  });
  el.remoteAddToggle.addEventListener("click", () => {
    el.remoteAddForm.hidden = !el.remoteAddForm.hidden;
    if (!el.remoteAddForm.hidden) el.remoteUrl.focus();
  });
  el.remoteAddCancel.addEventListener("click", () => {
    el.remoteAddForm.hidden = true;
  });
  el.remoteLogout.addEventListener("click", async () => {
    if (!remoteState || !remoteState.accountId) return;
    const ok = await askConfirm("Log out of this remote server? Queued downloads for it will be cancelled.", {
      title: "Log out remote server",
      confirm: "Log out",
      danger: true,
    });
    if (!ok) return;
    try {
      await api("api/remote/logout", { method: "POST", body: JSON.stringify({ id: remoteState.accountId }) });
      await loadRemoteAccounts();
      await loadRemoteJobs();
    } catch (err) {
      remoteMsg(String(err.message || err), true);
    }
  });
  el.remoteAddForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const body = {
      label: el.remoteLabel.value.trim(),
      url: el.remoteUrl.value.trim(),
      username: el.remoteUser.value.trim(),
      password: el.remotePass.value,
    };
    if (!body.url || !body.username || !body.password) {
      remoteMsg("Server, username and password are required.", true);
      return;
    }
    remoteMsg("Connecting…");
    try {
      const res = await api("api/remote/accounts", { method: "POST", body: JSON.stringify(body) });
      el.remotePass.value = "";
      el.remoteAddForm.hidden = true;
      prefSet("remote-account", res.account.id);
      await loadRemoteAccounts();
      remoteMsg("Connected.");
    } catch (err) {
      remoteMsg(String(err.message || err), true);
    }
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.remoteModal.hidden) closeRemote();
  });
}

// ---- add a download -------------------------------------------------------
// Mirrors Transmission's own add dialog: a .torrent file or a pasted link,
// with the destination left to the daemon's configured default so this never
// becomes a second place to change it.

function openAdd() {
  el.addModal.hidden = false;
  el.addError.hidden = true;
  el.addForm.reset();
  addFromClipboard = false;
  el.addDropHint.textContent = "Choose a .torrent file, or drop one here";
  el.addDrop.classList.remove("has-file");
  el.addFile.value = "";
  (el.addUrl.value ? el.addUrl : el.addFile).focus();
}

function closeAdd() {
  el.addModal.hidden = true;
  el.addForm.reset();
  addFromClipboard = false;
}

if (el.addOpen) {
  el.addOpen.addEventListener("click", openAdd);
  el.addClose.addEventListener("click", closeAdd);
  el.addCancel.addEventListener("click", closeAdd);
  el.addModal.addEventListener("click", (ev) => {
    if (ev.target === el.addModal) closeAdd();
  });
  el.addPaste.addEventListener("click", pasteMagnet);
  el.addUrl.addEventListener("paste", (ev) => {
    const magnet = magnetFrom(ev.clipboardData && ev.clipboardData.getData("text"));
    if (!magnet) return;
    ev.preventDefault();
    el.addUrl.value = magnet;
    addFromClipboard = true;
    el.addDropHint.textContent = "Magnet link from the clipboard";
  });

  // Show the chosen file rather than leaving a bare filename in a native input.
  el.addFile.addEventListener("change", () => {
    const f = el.addFile.files && el.addFile.files[0];
    if (f) {
      el.addDrop.classList.add("has-file");
      el.addDropHint.textContent = `${f.name} · ${(f.size / 1024).toFixed(0)} KB`;
    }
  });

  // Drag and drop onto the same zone.
  for (const ev of ["dragenter", "dragover"]) {
    el.addDrop.addEventListener(ev, (e) => {
      e.preventDefault();
      el.addDrop.classList.add("dragging");
    });
  }
  for (const ev of ["dragleave", "drop"]) {
    el.addDrop.addEventListener(ev, (e) => {
      e.preventDefault();
      el.addDrop.classList.remove("dragging");
    });
  }
  el.addDrop.addEventListener("drop", (e) => {
    const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (!f) return;
    if (!/\.torrent$/i.test(f.name)) {
      el.addError.textContent = "That does not look like a .torrent file.";
      el.addError.hidden = false;
      return;
    }
    try {
      el.addFile.files = e.dataTransfer.files;
    } catch {
      el.addError.textContent = "Your browser will not let this page read that file. Use Choose instead.";
      el.addError.hidden = false;
      return;
    }
    el.addDrop.classList.add("has-file");
    el.addDropHint.textContent = `${f.name} · ${(f.size / 1024).toFixed(0)} KB`;
  });

  el.addForm.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    el.addError.hidden = true;
    const file = el.addFile.files && el.addFile.files[0];
    const url = el.addUrl.value.trim();
    if (!file && !url) {
      el.addError.textContent = "Choose a .torrent file or paste a link.";
      el.addError.hidden = false;
      return;
    }
    // An uploaded file wins, matching the daemon's own precedence.
    const fromClipboard = addFromClipboard && !!url && !file;
    if (file && url) el.addUrl.value = "";

    const body = new FormData();
    if (file) body.append("file", file, file.name);
    if (url) body.append("url", url);
    body.append("paused", el.addStart.checked ? "false" : "true");

    el.addSubmit.disabled = true;
    el.addSubmit.textContent = "Adding…";
    try {
      const res = await api("api/torrent/add", { method: "POST", body });
      closeAdd();
      if (fromClipboard) void clearClipboard();
      showBanner(res.message || "Added.", !!res.duplicate);
      lastData = null;
      await tick();
    } catch (err) {
      el.addError.textContent = String(err.message || err);
      el.addError.hidden = false;
    } finally {
      el.addSubmit.disabled = false;
      el.addSubmit.textContent = "Add";
    }
  });
}

document.addEventListener("paste", (ev) => {
  if (!isAdmin) return;
  const tag = (ev.target && ev.target.tagName) || "";
  if (tag === "INPUT" || tag === "TEXTAREA") return;
  const magnet = magnetFrom(ev.clipboardData && ev.clipboardData.getData("text"));
  if (!magnet) return;
  ev.preventDefault();
  if (el.addModal.hidden) openAdd();
  el.addUrl.value = magnet;
  addFromClipboard = true;
  el.addDropHint.textContent = "Magnet link from the clipboard";
  el.addError.hidden = true;
});

if (el.clipboardPrompt) {
  el.clipboardEnable.addEventListener("click", enableClipboard);
  el.clipboardDismiss.addEventListener("click", () => {
    prefSet("clipboard-magnets", "off");
    el.clipboardPrompt.hidden = true;
  });
}

// confirmRegrab is the stop between "click" and real indexer traffic. It
// always states the count first: a re-grab can pull tens of gigabytes.
function confirmRegrab(count, names) {
  return new Promise((resolve) => {
    const box = document.createElement("div");
    box.className = "confirm-overlay";
    box.innerHTML =
      '<div class="confirm-card" role="dialog" aria-modal="true" aria-label="Confirm re-grab">' +
      '<h3>Search again?</h3>' +
      `<p>${count} selected download${count === 1 ? "" : "s"} ${count === 1 ? "has" : "have"} no file in the library, and will be searched for again. That can use real bandwidth.</p>` +
      (names ? `<p class="confirm-names">${escapeHTML(names)}</p>` : "") +
      '<div class="confirm-actions">' +
      '<button type="button" class="ghost-btn" data-no>Cancel</button>' +
      '<button type="button" class="primary-btn" data-yes>Search again</button>' +
      "</div></div>";
    document.body.appendChild(box);
    const done = (v) => {
      box.remove();
      resolve(v);
    };
    box.addEventListener("click", (ev) => {
      if (ev.target === box || ev.target.closest("[data-no]")) return done(false);
      if (ev.target.closest("[data-yes]")) return done(true);
    });
    box.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") done(false);
      if (ev.key === "Enter") done(true);
    });
    box.querySelector("[data-yes]").focus();
  });
}

if (el.arrRegrab) {
  el.arrRegrab.addEventListener("click", async () => {
    // Scoped to the current selection, never a sweep: a mass re-grab is a
    // large irreversible commitment of bandwidth.
    const chosen = [...selected]
      .map((id) => torrentById(id))
      .filter((t) => t && t.arr && t.arr.state === "unimported");
    if (!chosen.length) {
      showBanner(selected.size
        ? "None of the selected downloads are missing a file."
        : "Select the downloads you want searched again first.");
      return;
    }

    const names = chosen.slice(0, 4).map(regrabName);
    const more = chosen.length > names.length ? ` and ${chosen.length - names.length} more` : "";
    if (!(await confirmRegrab(chosen.length, `${names.join(", ")}${more}`))) return;

    el.arrRegrab.disabled = true;
    const label = el.arrRegrab.querySelector("span:last-child");
    const was = label ? label.textContent : "";
    if (label) label.textContent = "Searching…";
    try {
      const res = await api("api/arr-regrab", {
        method: "POST",
        body: JSON.stringify({ hashes: chosen.map((t) => t.hashString), which: "both" }),
      });
      if (res && res.sent) {
        showBanner(`Search started for ${res.sent} download${res.sent === 1 ? "" : "s"}. This can take a while.`, true);
      } else {
        showBanner((res && res.errors && res.errors[0]) || "Nothing was re-grabbed.");
      }
      lastData = null;
      await tick();
    } catch (err) {
      showBanner("Re-grab failed: " + String(err.message || err));
    } finally {
      el.arrRegrab.disabled = false;
      if (label) label.textContent = was;
    }
  });
}

initResizer();
initFolderPicker();
normalizePrefs();
syncCardSort();

// Re-scan asks the arrs to retry importing. Admin-only server side; the
// button stays hidden for everyone else.
if (el.arrRefresh) {
  el.arrRefresh.addEventListener("click", async () => {
    el.arrRefresh.disabled = true;
    const label = el.arrRefresh.querySelector("span:last-child");
    const was = label ? label.textContent : "";
    if (label) label.textContent = "Scanning…";
    try {
      const res = await api("api/arr-refresh?which=both", { method: "POST" });
      const done = (res && res.refreshed) || [];
      const names = (done || []).map((n) => (n === "sonarr" ? "Sonarr" : "Radarr"));
      if (names.length) {
        const list = names.length > 1 ? `${names[0]} and ${names[1]}` : names[0];
        showBanner(`${list} asked to re-check ${names.length > 1 ? "their" : "its"} download folder. Imports may appear shortly.`, true);
      } else {
        showBanner((res && res.error) || "Nothing to refresh");
      }
      // Drop the cached payload so the next poll shows the new state.
      lastData = null;
      await tick();
    } catch (err) {
      showBanner("Re-scan failed: " + String(err.message || err));
    } finally {
      el.arrRefresh.disabled = false;
      if (label) label.textContent = was;
    }
  });
}

// ---- sort into library ----------------------------------------------------
// A download the arrs did not add has no home. This asks Radarr or Sonarr what
// it makes of the finished folder and shows the answer: which film or episode
// it matched, the file it would write, and anything already sitting at that
// path. The arr does the moving whenever it will; when it refuses -- because
// the library already holds a better copy, or because the title is not tracked
// -- the same screen offers to move the file there anyway. Nothing is ever
// replaced without being asked, and the name at risk is always shown first.

let sortState = null;
let sortToken = 0;

function arrName(name) {
  if (name === "radarr") return "Radarr";
  if (name === "sonarr") return "Sonarr";
  if (name === "local") return "MediaBridge";
  return name || "the arr";
}

function sortNode(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
}

let browsePickCallback = null;
let browseCurrentPath = "";
let browseRecentCache = [];

async function rememberSortRoot(path) {
  path = String(path || "").trim();
  if (!path) return;
  browseRecentCache = [path, ...browseRecentCache.filter((item) => item !== path)].slice(0, 8);
  try {
    const data = await api("api/fs/recent", { method: "POST", body: JSON.stringify({ path }) });
    if (data && Array.isArray(data.recent)) browseRecentCache = data.recent;
  } catch {}
}

async function openFolderPicker(start, onPick) {
  browsePickCallback = onPick;
  el.browseModal.hidden = false;
  el.browsePath.value = start || "";
  el.browsePick.disabled = !start;
  await loadBrowseDir(start || "");
}

function closeFolderPicker() {
  browsePickCallback = null;
  el.browseModal.hidden = true;
}

async function loadBrowseDir(path) {
  try {
    const data = await api("api/fs/list" + (path ? `?path=${encodeURIComponent(path)}` : ""));
    browseCurrentPath = data.path || "";
    el.browsePath.value = browseCurrentPath;
    el.browsePick.disabled = !browseCurrentPath;
    el.browseRoots.replaceChildren();
    if (Array.isArray(data.recent)) browseRecentCache = data.recent;
    const seen = new Set();
    const roots = [
      ...browseRecentCache.map((path) => ({ name: path, path, recent: true })),
      ...(data.roots || []),
    ];
    for (const root of roots) {
      if (seen.has(root.path)) continue;
      seen.add(root.path);
      const b = sortNode("button", "browse-root" + (root.recent ? " recent" : ""), root.name);
      b.type = "button";
      b.title = root.recent ? "Recently used" : root.path;
      b.addEventListener("click", () => void loadBrowseDir(root.path));
      el.browseRoots.appendChild(b);
    }
    el.browseDirs.replaceChildren();
    if (data.parent) {
      const up = sortNode("button", "browse-dir", "..");
      up.type = "button";
      up.addEventListener("click", () => void loadBrowseDir(data.parent));
      el.browseDirs.appendChild(up);
    }
    for (const dir of data.dirs || []) {
      const b = sortNode("button", "browse-dir", dir.name);
      b.type = "button";
      b.title = dir.path;
      b.addEventListener("click", () => void loadBrowseDir(dir.path));
      el.browseDirs.appendChild(b);
    }
    if (!data.dirs || !data.dirs.length) {
      el.browseDirs.appendChild(sortNode("p", "sort-facts", "No subfolders."));
    }
  } catch (err) {
    el.browseDirs.replaceChildren(sortNode("p", "sort-note error", err.message));
  }
}

function initFolderPicker() {
  if (!el.browseModal) return;
  el.browseClose.addEventListener("click", closeFolderPicker);
  el.browseCancel.addEventListener("click", closeFolderPicker);
  el.browseModal.addEventListener("click", (ev) => {
    if (ev.target === el.browseModal) closeFolderPicker();
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.browseModal.hidden) closeFolderPicker();
  });
  const go = () => void loadBrowseDir(el.browsePath.value.trim());
  el.browseGo.addEventListener("click", go);
  el.browsePath.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter") { ev.preventDefault(); go(); }
  });
  el.browsePick.addEventListener("click", () => {
    const pick = browsePickCallback;
    const path = browseCurrentPath;
    closeFolderPicker();
    if (pick && path) {
      rememberSortRoot(path);
      pick(path);
    }
  });
}

function sortCheck(label, checked, onChange, disabled) {  const wrap = sortNode("label", "sort-check");
  if (disabled) wrap.classList.add("off");
  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.checked = !!checked;
  cb.disabled = !!disabled;
  cb.addEventListener("change", () => onChange(cb.checked));
  wrap.appendChild(cb);
  wrap.appendChild(document.createTextNode(" " + label));
  return wrap;
}

function closeSort() {
  sortState = null;
  bulkState = null;
  sortToken++;
  bulkToken++;
  el.sortModal.hidden = true;
  el.sortBody.replaceChildren();
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  el.sortCancel.hidden = false;
}

async function openSort(id) {
  sortState = {
    id,
    arr: "",
    preview: null,
    art: null,
    videoSel: new Set(),
    subSel: new Set(),
    remove: true,
    deleteData: true,
    override: false,
    copy: false,
    destRoot: "",
    done: false,
  };
  el.sortModal.hidden = false;
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  el.sortApply.disabled = true;
  el.sortApply.textContent = "Sort";
  el.sortCancel.hidden = false;
  el.sortBody.replaceChildren(sortNode("p", "sort-loading", "Reading the download…"));

  // Poster art is a nicety and must never hold up the dialog.
  api(`api/artwork?id=${encodeURIComponent(id)}`)
    .then((a) => {
      if (sortState && sortState.id === id && a && a.poster) {
        sortState.art = a.poster;
        if (sortState.preview) renderSort();
      }
    })
    .catch(() => {});

  await loadSort();
}

async function openRemoteSort(b) {
  sortState = {
    remoteBatchId: b.id,
    id: 0,
    arr: "",
    preview: null,
    art: b.imageItem ? `api/remote/image?account=${encodeURIComponent(b.accountId)}&item=${encodeURIComponent(b.imageItem)}` : null,
    videoSel: new Set(),
    subSel: new Set(),
    remove: false,
    deleteData: false,
    override: !!b.replace,
    copy: false,
    destRoot: "",
    done: false,
  };
  el.sortModal.hidden = false;
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  el.sortApply.disabled = true;
  el.sortApply.textContent = "Sort";
  el.sortCancel.hidden = false;
  el.sortBody.replaceChildren(sortNode("p", "sort-loading", "Reading the download…"));
  await loadSort();
}

async function loadSort() {
  if (!sortState) return;
  const st = sortState;
  const token = ++sortToken;
  el.sortApply.disabled = true;
  el.sortBody.replaceChildren(
    sortNode("p", "sort-loading", st.arr ? `Asking ${arrName(st.arr)}…` : "Asking Radarr and Sonarr…")
  );
  try {
    const p = await api(st.remoteBatchId ? "api/remote/batches/sort" : "api/torrent/sort", {
      method: "POST",
      body: JSON.stringify(st.remoteBatchId ? { batchId: st.remoteBatchId, arr: st.arr || "", destRoot: st.destRoot } : { id: st.id, arr: st.arr || "", destRoot: st.destRoot }),
    });
    if (sortState !== st || token !== sortToken) return;
    sortState.done = false;
    sortState.preview = p;
    sortState.arr = p.arr || st.arr;
    sortState.videoSel = new Set((p.matches || []).map((m) => m.path));
    sortState.subSel = new Set((p.files || []).filter((f) => f.kind === "subtitle").map((f) => f.path));
    el.sortCancel.hidden = false;
    el.sortApply.textContent = "Sort";
    renderSort();
  } catch (err) {
    if (!sortState || token !== sortToken) return;
    el.sortBody.replaceChildren(sortNode("p", "sort-note error", err.message));
    el.sortMsg.textContent = err.message;
    el.sortMsg.className = "sort-msg error";
  }
}

// sortPlan is the single place that decides whether the arr or mediabridge does the
// work, so the button, the wording and the request can never disagree.
function sortPlan(st) {
  const p = st.preview;
  const selected = (p.matches || []).filter((m) => st.videoSel.has(m.path));
  const blocked = selected.filter((m) => !m.matched || m.blocked || !m.destFolder);
  const exists = selected.filter((m) => m.destExists);
  const local = p.arr === "local";
  return { selected, blocked, exists, engine: local || blocked.length || st.override ? "move" : "arr" };
}

function sortRejection(m) {
  if (m.rejections && m.rejections.length) return m.rejections[0].reason;
  return "";
}

function sortVerdict(st, plan) {
  const p = st.preview;
  const local = p.arr === "local";
  const who = local ? "MediaBridge" : arrName(p.arr);
  if (!plan.selected.length) return "Choose at least one video file to sort.";
  if (st.override) {
    return local
      ? "MediaBridge will replace the file already there."
      : `mediabridge will replace the file already there, then ask ${who} to re-scan.`;
  }
  if (local) {
    if (plan.exists.length) return "A file is already at the destination; enable replace to overwrite it.";
    return "MediaBridge will rename the file and move it into your library.";
  }
  if (plan.blocked.length) {
    const m = plan.blocked[0];
    const why = m.matched && sortRejection(m) ? sortRejection(m) : `it does not have a place for ${m.name}`;
    return `${who} will not import this: ${why} mediabridge can move it into ${m.destFolder ? "the same folder" : "your library"} instead.`;
  }
  if (plan.exists.length) return `A file is already at the destination, so ${who} decides whether this replaces it.`;
  return `${who} will rename the file and put it in your library.`;
}

function renderSort() {
  const st = sortState;
  if (!st || !st.preview) return;
  const p = st.preview;
  el.sortBody.replaceChildren();

  // Header: art, the release, the folder it is sitting in, and the arr switch.
  const head = sortNode("div", "sort-head");
  const art = sortNode("div", "sort-art" + (st.art ? " has-art" : ""));
  if (st.art) art.style.backgroundImage = `url("${st.art}")`;
  head.appendChild(art);

  const meta = sortNode("div", "sort-meta");
  const nm = sortNode("p", "sort-name", p.name);
  nm.title = p.name;
  meta.appendChild(nm);
  meta.appendChild(sortNode("p", "sort-path", p.folder || "the folder could not be found on disk"));
  head.appendChild(meta);

  if (p.arr && p.arr !== "local") {
    const sw = sortNode("div", "sort-arr");
    for (const name of ["radarr", "sonarr"]) {
      const b = sortNode("button", "sort-arr-btn" + (st.arr === name ? " on" : ""), arrName(name));
      b.type = "button";
      b.addEventListener("click", () => {
        if (!sortState || sortState.arr === name) return;
        sortState.arr = name;
        loadSort();
      });
      sw.appendChild(b);
    }
    head.appendChild(sw);
  }
  el.sortBody.appendChild(head);

  if (p.error) {
    el.sortBody.appendChild(sortNode("p", "sort-note error", p.error));
    el.sortApply.disabled = true;
    el.sortMsg.textContent = "";
    el.sortMsg.className = "sort-msg";
    return;
  }

  if (p.arr === "local") {
    const sec = sortNode("section", "sort-sec sort-dest-sec");
    sec.appendChild(sortNode("h3", null, "Save to"));
    const row = sortNode("div", "sort-root");
    const input = document.createElement("input");
    input.type = "text";
    input.className = "sort-root-input";
    input.value = st.destRoot || "";
    input.placeholder = "Default library root";
    input.spellcheck = false;
    const commit = () => {
      const value = input.value.trim();
      if (value === st.destRoot) return;
      st.destRoot = value;
      loadSort();
    };
    input.addEventListener("change", commit);
    input.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter") { ev.preventDefault(); commit(); }
    });
    row.appendChild(input);
    const browse = sortNode("button", "ghost-btn", "Browse…");
    browse.type = "button";
    browse.addEventListener("click", () => {
      void openFolderPicker(st.destRoot || "", (path) => {
        if (!sortState) return;
        sortState.destRoot = path;
        loadSort();
      });
    });
    row.appendChild(browse);
    const reset = sortNode("button", "ghost-btn", "Default");
    reset.type = "button";
    reset.addEventListener("click", () => {
      if (!st.destRoot) return;
      st.destRoot = "";
      loadSort();
    });
    row.appendChild(reset);
    sec.appendChild(row);
    sec.appendChild(sortNode("p", "sort-facts", "Applies to every file in this download. Leave blank for the configured library root."));
    el.sortBody.appendChild(sec);
  }

  // What the download holds: the videos, the subtitles, and the junk that
  // stays behind.
  const files = p.files || [];
  if (files.length) {
    const sec = sortNode("section", "sort-sec");
    sec.appendChild(sortNode("h3", null, "In this download"));
    const list = sortNode("div", "sort-files");
    for (const f of files) {
      const row = sortNode("label", "sort-file kind-" + f.kind);
      const cb = document.createElement("input");
      cb.type = "checkbox";
      if (f.kind === "video") {
        cb.checked = st.videoSel.has(f.path);
        cb.addEventListener("change", () => {
          if (cb.checked) st.videoSel.add(f.path);
          else st.videoSel.delete(f.path);
          renderSort();
        });
      } else if (f.kind === "subtitle") {
        cb.checked = st.subSel.has(f.path);
        cb.addEventListener("change", () => {
          if (cb.checked) st.subSel.add(f.path);
          else st.subSel.delete(f.path);
          renderSort();
        });
      } else {
        cb.disabled = true;
      }
      row.appendChild(cb);
      row.appendChild(sortNode("span", "sort-file-name", f.rel));
      row.appendChild(sortNode("span", "sort-file-size", bytes(f.size)));
      row.appendChild(sortNode("span", "sort-file-tag", f.kind === "other" ? f.reason || "not media" : f.kind));
      list.appendChild(row);
    }
    sec.appendChild(list);
    el.sortBody.appendChild(sec);
  }

  // What the arr made of it, and where each file would go.
  const matches = p.matches || [];
  if (matches.length) {
    const sec = sortNode("section", "sort-sec");
    sec.appendChild(sortNode("h3", null, "Where it goes"));
    sec.appendChild(sortTree(st, matches));
    el.sortBody.appendChild(sec);
  }

  const plan = sortPlan(st);
  if (plan.engine === "move" && plan.exists.length) {
    el.sortBody.appendChild(
      sortCheck(
        "Replace the file already at the destination",
        st.override,
        (v) => {
          st.override = v;
          renderSort();
        }
      )
    );
    el.sortBody.lastChild.classList.add("sort-override");
  }

  const opts = sortNode("div", "sort-opts");
  opts.appendChild(
    sortCheck("Copy instead of moving", st.copy, (v) => {
      st.copy = v;
      renderSort();
    })
  );
  if (!st.remoteBatchId) {
    opts.appendChild(
      sortCheck(
        "Remove the torrent once it is sorted",
        st.remove && !st.copy,
        (v) => {
          st.remove = v;
          renderSort();
        },
        st.copy
      )
    );
    if (st.remove && !st.copy) {
      opts.appendChild(
        sortCheck("…and delete the files it leaves behind", st.deleteData, (v) => {
          st.deleteData = v;
          renderSort();
        })
      );
    }
  }
  el.sortBody.appendChild(opts);

  const verdict = sortNode("p", "sort-verdict", sortVerdict(st, plan));
  if (plan.blocked.length || st.override) verdict.classList.add("warn");
  el.sortBody.appendChild(verdict);

  el.sortApply.disabled = !plan.selected.length;
  el.sortApply.textContent = plan.engine === "move" ? "Force move" : "Import";
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
}

function sortTree(st, matches) {
  const groups = new Map();
  for (const m of matches) {
    const key = m.mediaType === "episode"
      ? `tv|${m.title}|${m.seasonNumber || 0}`
      : `movie|${m.title}|${m.year || 0}`;
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(m);
  }
  const wrap = sortNode("div", "sort-tree-list");
  for (const list of groups.values()) {
    const first = list[0];
    const details = document.createElement("details");
    details.className = "sort-tree";
    details.open = true;
    const summary = document.createElement("summary");
    summary.className = "sort-tree-head";
    const title = first.title ? first.title + (first.year ? ` (${first.year})` : "") : first.name;
    summary.appendChild(sortNode("span", "sort-tree-title", title));
    if (first.mediaType === "episode") {
      summary.appendChild(sortNode("span", "sort-tree-badge", `S${String(first.seasonNumber || 0).padStart(2, "0")}`));
    }
    summary.appendChild(sortNode("span", "sort-tree-count", `${list.length} file${list.length === 1 ? "" : "s"}`));
    details.appendChild(summary);
    const body = sortNode("div", "sort-tree-body");
    if (first.destFolder) body.appendChild(sortDestLine("into", first.destFolder));
    for (const m of list) body.appendChild(sortMatchRow(st, m));
    details.appendChild(body);
    wrap.appendChild(details);
  }
  return wrap;
}

function sortMatchRow(st, m) {
  const row = sortNode("div", "sort-tree-row");
  const tag = m.mediaType === "episode" ? (m.episodeLabel || "Episode") : "Movie";
  row.appendChild(sortNode("span", "sort-tree-ep", tag));
  const main = sortNode("div", "sort-tree-main");
  main.appendChild(sortNode("span", "sort-file-name", m.finalName || m.name));
  const facts = [];
  if (m.qualityName) facts.push(m.qualityName);
  if (m.languageNames && m.languageNames.length) facts.push(m.languageNames.join(", "));
  if (m.releaseGroup) facts.push(m.releaseGroup);
  if (facts.length) main.appendChild(sortNode("span", "sort-facts", facts.join(" · ")));
  row.appendChild(main);
  if (m.destExists) {
    row.appendChild(sortNode("span", "sort-warn", `already there · ${m.destExistingName || ""}`));
  } else if (!m.matched) {
    row.appendChild(sortNode("span", "sort-warn", `${arrName(st.preview.arr)} does not know this title`));
  } else if (m.blocked) {
    row.appendChild(sortNode("span", "sort-warn", sortRejection(m) || "blocked"));
  }
  return row;
}

function sortMatchCard(st, m) {
  const chosen = st.videoSel.has(m.path);
  const card = sortNode("div", "sort-match" + (chosen ? "" : " off"));

  const top = sortNode("div", "sort-match-top");
  const title = m.title ? m.title + (m.year ? ` (${m.year})` : "") : m.name;
  top.appendChild(sortNode("span", "sort-match-title", title));
  const tag = !m.matched ? "Not tracked" : m.mediaType === "movie" ? "Movie" : m.episodeLabel || "Episode";
  top.appendChild(sortNode("span", "sort-match-badge", tag));
  card.appendChild(top);

  const facts = [];
  if (m.qualityName) facts.push(m.qualityName);
  if (m.languageNames && m.languageNames.length) facts.push(m.languageNames.join(", "));
  if (m.releaseGroup) facts.push(m.releaseGroup);
  if (facts.length) card.appendChild(sortNode("p", "sort-facts", facts.join(" · ")));

  if (m.destFolder) {
    card.appendChild(sortDestLine("into", m.destFolder));
    card.appendChild(sortDestLine("as", m.finalName + (m.nameApprox ? "  (the name is a guess)" : "")));
  }

  if (m.destExists) {
    const w = sortNode("p", "sort-warn");
    w.appendChild(sortNode("strong", null, "Already there: "));
    w.appendChild(document.createTextNode(`${m.destExistingName} · ${bytes(m.destExistingSize)}`));
    card.appendChild(w);
  }

  if (!m.matched) {
    card.appendChild(sortNode("p", "sort-warn", `${arrName(st.preview.arr)} does not know this title.`));
  } else if (m.blocked) {
    card.appendChild(sortNode("p", "sort-warn", `${arrName(st.preview.arr)} will not take it: ${sortRejection(m)}`));
  }
  return card;
}

function sortDestLine(label, value) {
  const p = sortNode("p", "sort-dest");
  p.appendChild(sortNode("span", "sort-dest-label", label + " "));
  p.appendChild(sortNode("span", "sort-dest-path", value));
  return p;
}

async function applySort() {
  const st = sortState;
  if (!st || !st.preview || st.done) return;
  const plan = sortPlan(st);
  if (!plan.selected.length) return;
  if (st.destRoot) void rememberSortRoot(st.destRoot);

  const body = {
    torrentId: st.remoteBatchId ? 0 : st.id,
    arr: st.preview.arr,
    engine: plan.engine,
    paths: plan.selected.map((m) => m.path),
    copy: st.copy,
    override: st.override,
    includeSubtitle: st.subSel.size > 0,
    removeTorrent: !st.remoteBatchId && st.remove && !st.copy,
    deleteData: !st.remoteBatchId && st.remove && !st.copy && st.deleteData,
    destRoot: st.destRoot,
  };
  const sortPath = st.remoteBatchId
    ? `api/remote/batches/sort/apply?batchId=${encodeURIComponent(st.remoteBatchId)}`
    : "api/torrent/sort/apply";

  el.sortApply.disabled = true;
  el.sortCancel.hidden = true;
  el.sortMsg.textContent = st.copy ? "Copying…" : "Moving…";
  el.sortMsg.className = "sort-msg";

  try {
    const res = await api(sortPath, { method: "POST", body: JSON.stringify(body) });
    renderSortResult(res);
    if (st.remoteBatchId) {
      await tick();
      if (!el.remoteModal.hidden) await loadRemoteJobs();
    }
  } catch (err) {
    el.sortMsg.textContent = err.message;
    el.sortMsg.className = "sort-msg error";
    el.sortApply.disabled = false;
    el.sortApply.textContent = plan.engine === "move" ? "Force move" : "Import";
    el.sortCancel.hidden = false;
  }
}

function renderSortResult(res) {
  const st = sortState;
  if (!st) return;
  st.done = true;
  el.sortBody.replaceChildren();

  const head = sortNode("div", "sort-done");
  head.appendChild(sortNode("p", "sort-done-title", res.summary || "Done."));
  const how = res.engine === "move" ? "moved by mediabridge" : "imported by " + arrName(res.arr);
  head.appendChild(sortNode("p", "sort-facts", [arrName(res.arr), how].filter(Boolean).join(" · ")));
  el.sortBody.appendChild(head);

  if (res.moved && res.moved.length) {
    const sec = sortNode("section", "sort-sec");
    sec.appendChild(sortNode("h3", null, res.moved.length === 1 ? "File" : "Files"));
    for (const mv of res.moved) {
      const row = sortNode("div", "sort-move");
      row.appendChild(sortNode("p", "sort-dest-path", mv.to));
      row.appendChild(sortNode("p", "sort-dest-label", "from " + mv.from));
      sec.appendChild(row);
    }
    el.sortBody.appendChild(sec);
  }

  if (res.replaced && res.replaced.length) {
    el.sortBody.appendChild(sortNode("p", "sort-warn", "Replaced: " + res.replaced.join(", ")));
  }
  for (const w of res.warnings || []) {
    el.sortBody.appendChild(sortNode("p", "sort-warn", w));
  }
  if (res.torrentRemoved) {
    el.sortBody.appendChild(sortNode("p", "sort-facts", "The torrent is gone from Transmission."));
  }

  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  el.sortCancel.hidden = true;
  el.sortApply.disabled = false;
  el.sortApply.textContent = "Done";
}

// ---- identify ---------------------------------------------------------------
// A manual TMDB match, kept per torrent so the release name can be wrong
// without the poster being wrong forever.

let identifyId = null;
let identifyRemoteId = null;
let identifyToken = 0;

// The dialog should open with the name a person would type, not the release
// folder: groups, extensions, dots and the trailing year all hurt the search.
function identifyQueryText(t) {
  let s = (t.clean || t.name || "").replace(/\.(mkv|mp4|m4v|avi|mov|wmv|flv|webm|mpg|mpeg|m2ts|iso|srt|ts)$/i, "");
  s = s.replace(/[._]+/g, " ").replace(/\s+/g, " ").trim();
  s = s.replace(/\s*-\s*[A-Z0-9]{2,16}$/, "").trim();
  s = s.replace(/\s*\((19|20)\d{2}\)\s*$/, "").trim();
  s = s.replace(/\b(19|20)\d{2}\b.*$/, "").trim();
  return s || (t.name || "").trim();
}

function openIdentify(id, remoteBatch) {
  const t = remoteBatch
    ? { name: remoteBatch.title || "", clean: remoteBatch.title || "", mediaType: remoteBatch.mediaType === "episode" ? "tv" : "movie" }
    : torrentById(id);
  if (!t) return;
  identifyId = remoteBatch ? 0 : id;
  identifyRemoteId = remoteBatch ? remoteBatch.id : null;
  el.identifyModal.hidden = false;
  el.identifyMsg.textContent = "";
  el.identifyMsg.className = "sort-msg";
  el.identifyResults.replaceChildren();
  el.identifyClear.hidden = !isAdmin || (remoteBatch && !remoteBatch.manual);

  let title = "";
  let year = 0;
  let mediaType = t.mediaType || "";
  if (remoteBatch) {
    title = (remoteBatch.title || "").replace(/\s*[\u2014\u2013-]\s*Season\s*\d+.*$/i, "").trim();
    year = remoteBatch.year || 0;
  } else {
    const art = artCache.get(id);
    const manual = !!(art && art.manual);
    title = manual ? (art.title || "") : identifyQueryText(t);
    year = manual ? (art.year || 0) : 0;
    mediaType = manual ? ((art && art.mediaType) || "") : (t.mediaType || "");
  }
  const m = /\((19|20)\d{2}\)\s*$/.exec(title);
  if (m) {
    if (!year) year = Number(m[0].slice(1, 5));
    title = title.slice(0, m.index).trim();
  }
  if (!remoteBatch && !year) {
    const ym = /\b(19|20)\d{2}\b/.exec(t.name || "");
    if (ym) year = Number(ym[0]);
  }
  el.identifyQuery.value = title;
  el.identifyYear.value = year || "";
  el.identifyType.value = mediaType;
  el.identifyQuery.focus();
  el.identifyQuery.select();
  if (title) void runIdentifySearch();
}

function closeIdentify() {
  identifyId = null;
  identifyRemoteId = null;
  identifyToken++;
  el.identifyModal.hidden = true;
  el.identifyResults.replaceChildren();
  el.identifyMsg.textContent = "";
}

async function runIdentifySearch() {
  if (!identifyId && !identifyRemoteId) return;
  const query = el.identifyQuery.value.trim();
  if (!query) {
    el.identifyMsg.textContent = "Type a title or an IMDb id.";
    el.identifyMsg.className = "sort-msg error";
    return;
  }
  const token = ++identifyToken;
  el.identifyResults.replaceChildren();
  el.identifyMsg.textContent = "Searching…";
  el.identifyMsg.className = "sort-msg";

  const params = new URLSearchParams({ q: query });
  if (el.identifyType.value) params.set("type", el.identifyType.value);
  const year = el.identifyYear.value.trim();
  if (year) params.set("year", year);

  try {
    const data = await api("api/artwork/search?" + params.toString());
    if (token !== identifyToken) return;
    if (!data.enabled) {
      el.identifyMsg.textContent = "TMDB is not configured.";
      el.identifyMsg.className = "sort-msg error";
      return;
    }
    const results = data.results || [];
    if (!results.length) {
      el.identifyMsg.textContent = "No matches.";
      el.identifyMsg.className = "sort-msg error";
      return;
    }
    el.identifyMsg.textContent = `${results.length} match${results.length === 1 ? "" : "es"}`;
    for (const r of results) el.identifyResults.appendChild(identifyResultCard(r));
  } catch (err) {
    if (token !== identifyToken) return;
    el.identifyMsg.textContent = String((err && err.message) || err);
    el.identifyMsg.className = "sort-msg error";
  }
}

function identifyResultCard(r) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "identify-result";
  const poster = document.createElement("div");
  poster.className = "identify-poster" + (r.poster ? " has-art" : "");
  if (r.poster) poster.style.backgroundImage = `url("${r.poster}")`;
  b.appendChild(poster);
  const body = document.createElement("div");
  body.className = "identify-body";
  const name = document.createElement("p");
  name.className = "identify-name";
  name.textContent = r.title || "Untitled";
  body.appendChild(name);
  const meta = document.createElement("p");
  meta.className = "identify-meta";
  const kind = r.mediaType === "tv" ? "Series" : r.mediaType === "game" ? "Game" : r.mediaType === "software" ? "App" : "Movie";
  meta.textContent = [r.year || "", kind].filter(Boolean).join(" · ");
  body.appendChild(meta);
  if (r.overview) {
    const p = document.createElement("p");
    p.className = "identify-overview";
    p.textContent = r.overview;
    body.appendChild(p);
  }
  b.appendChild(body);
  b.addEventListener("click", () => applyIdentify(r));
  return b;
}

async function applyIdentify(r) {
  const id = identifyId;
  const remoteId = identifyRemoteId;
  if (!id && !remoteId) return;
  el.identifyMsg.textContent = "Saving…";
  el.identifyMsg.className = "sort-msg";
  try {
    const art = await api("api/artwork/select", {
      method: "POST",
      body: JSON.stringify(
        remoteId
          ? { batchId: remoteId, tmdbId: r.id, mediaType: r.mediaType, provider: r.provider }
          : { id, tmdbId: r.id, mediaType: r.mediaType, provider: r.provider }
      ),
    });
    if (remoteId) {
      const b = remoteBatchById.get(remoteId);
      if (b) {
        b.poster = art.poster;
        b.backdrop = art.backdrop;
        b.overview = art.overview;
        b.year = art.year;
        b.manual = true;
      }
      const reopened = remoteCaseBatchId === remoteId;
      if (reopened) closeMovie();
      closeIdentify();
      showBanner(`Identified as ${art.title}${art.year ? ` (${art.year})` : ""}.`, true);
      await tick();
      if (reopened) {
        const open = remoteBatchById.get(remoteId);
        if (open) openRemoteBatch(open);
      }
      return;
    }
    art.manual = true;
    artCache.set(id, art);
    paintCards();
    refreshOpenMovie(id, art);
    closeIdentify();
    showBanner(`Identified as ${art.title}${art.year ? ` (${art.year})` : ""}.`, true);
    tick();
  } catch (err) {
    el.identifyMsg.textContent = String((err && err.message) || err);
    el.identifyMsg.className = "sort-msg error";
  }
}

async function clearIdentify() {
  const id = identifyId;
  const remoteId = identifyRemoteId;
  if (remoteId) {
    try {
      await api("api/artwork/select", {
        method: "POST",
        body: JSON.stringify({ batchId: remoteId, clear: true }),
      });
      const b = remoteBatchById.get(remoteId);
      if (b) {
        b.poster = "";
        b.backdrop = "";
        b.overview = "";
        b.year = 0;
        b.manual = false;
      }
      closeIdentify();
      await tick();
      showBanner("Identification cleared.", true);
    } catch (err) {
      el.identifyMsg.textContent = String((err && err.message) || err);
      el.identifyMsg.className = "sort-msg error";
    }
    return;
  }
  if (!id) return;
  try {
    await api("api/artwork/select", {
      method: "POST",
      body: JSON.stringify({ id, clear: true }),
    });
    artCache.delete(id);
    const card = cardPool.get(id);
    if (card) {
      card.remove();
      cardPool.delete(id);
    }
    closeIdentify();
    renderCached();
    const t = torrentById(id);
    if (t) void fetchArt(id, t.name, true);
    showBanner("Identification cleared.", true);
    tick();
  } catch (err) {
    el.identifyMsg.textContent = String((err && err.message) || err);
    el.identifyMsg.className = "sort-msg error";
  }
}

function refreshOpenMovie(id, art) {
  if (movieOpenId !== id) return;
  movieArt = art;
  const t = torrentById(id);
  if (!t) return;
  refreshCaseBack(t, art);
  el.movieBody.replaceChildren();
  el.movieBody.appendChild(movieContent(t, art, movieDetail));
}

// ---- bulk import ------------------------------------------------------------
// One tree for several finished downloads: a row per torrent, folded by
// default, so a season pack with fifty files does not fill the dialog.

let bulkState = null;
let bulkToken = 0;

function bulkReady(item) {
  return !item.loading && !item.error && item.preview &&
    (item.preview.percentDone || 0) >= 1 &&
    (item.preview.matches || []).length > 0;
}

async function openBulkSort(ids) {
  closeSort();
  const token = ++bulkToken;
  bulkState = {
    items: ids.map((id) => ({
      id,
      t: torrentById(id),
      preview: null,
      checked: false,
      expanded: false,
      loading: true,
      error: "",
      result: null,
    })),
    copy: false,
    remove: true,
    deleteData: true,
    override: false,
    applying: false,
    done: false,
  };
  el.sortModal.hidden = false;
  el.sortCancel.hidden = false;
  el.sortApply.disabled = true;
  el.sortApply.textContent = "Import";
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  renderBulkSort();

  for (const item of bulkState.items) {
    if (!item.t) {
      item.loading = false;
      item.error = "This torrent is gone.";
      renderBulkSort();
      continue;
    }
    try {
      const p = await api("api/torrent/sort", {
        method: "POST",
        body: JSON.stringify({ id: item.id, arr: "" }),
      });
      if (token !== bulkToken || !bulkState) return;
      item.preview = p;
      item.error = p.error || "";
    } catch (err) {
      if (token !== bulkToken || !bulkState) return;
      item.error = String((err && err.message) || err);
    }
    item.loading = false;
    item.checked = bulkReady(item);
    renderBulkSort();
  }
}

async function openRemoteBulkSort(batches) {
  closeSort();
  const token = ++bulkToken;
  bulkState = {
    remote: true,
    items: batches.map((b) => ({
      id: b.id,
      batch: b,
      t: { id: 0, name: b.title || "Remote download" },
      art: b.imageItem
        ? { poster: `api/remote/image?account=${encodeURIComponent(b.accountId)}&item=${encodeURIComponent(b.imageItem)}` }
        : null,
      preview: null,
      checked: false,
      expanded: false,
      loading: true,
      error: "",
      result: null,
    })),
    copy: false,
    remove: false,
    deleteData: false,
    override: false,
    applying: false,
    done: false,
  };
  el.sortModal.hidden = false;
  el.sortCancel.hidden = false;
  el.sortApply.disabled = true;
  el.sortApply.textContent = "Import";
  el.sortMsg.textContent = "";
  el.sortMsg.className = "sort-msg";
  renderBulkSort();

  for (const item of bulkState.items) {
    try {
      const p = await api("api/remote/batches/sort", {
        method: "POST",
        body: JSON.stringify({ batchId: item.id, arr: "" }),
      });
      if (token !== bulkToken || !bulkState) return;
      item.preview = p;
      item.error = p.error || "";
    } catch (err) {
      if (token !== bulkToken || !bulkState) return;
      item.error = String((err && err.message) || err);
    }
    item.loading = false;
    item.checked = bulkReady(item);
    renderBulkSort();
  }
}

function bulkPlan(item) {
  const p = item.preview;
  return sortPlan({
    preview: p,
    videoSel: new Set((p.matches || []).map((m) => m.path)),
    override: bulkState.override,
    copy: bulkState.copy,
    remove: bulkState.remove,
    deleteData: bulkState.deleteData,
  });
}

function renderBulkSort() {
  const b = bulkState;
  if (!b) return;
  el.sortBody.replaceChildren();

  const ready = b.items.filter(bulkReady).length;
  const head = sortNode("div", "bulk-head");
  head.appendChild(sortNode("p", "bulk-title", b.applying ? "Importing…" : `${ready} of ${b.items.length} ready`));
  head.appendChild(sortNode("p", "bulk-sub", "Expand a download to see its files and destination."));
  el.sortBody.appendChild(head);

  const tree = sortNode("div", "bulk-tree");
  for (const item of b.items) tree.appendChild(bulkRow(item));
  el.sortBody.appendChild(tree);

  const opts = sortNode("div", "sort-opts");
  opts.appendChild(sortCheck("Copy instead of moving", b.copy, (v) => {
    b.copy = v;
    renderBulkSort();
  }));
  if (!b.remote) {
    opts.appendChild(sortCheck("Remove each torrent once it is sorted", b.remove && !b.copy, (v) => {
      b.remove = v;
      renderBulkSort();
    }, b.copy));
    if (b.remove && !b.copy) {
      opts.appendChild(sortCheck("…and delete the files it leaves behind", b.deleteData, (v) => {
        b.deleteData = v;
        renderBulkSort();
      }));
    }
  }
  if (b.items.some((i) => i.preview && (i.preview.matches || []).some((m) => m.destExists))) {
    opts.appendChild(sortCheck("Replace files already at the destination", b.override, (v) => {
      b.override = v;
      renderBulkSort();
    }));
  }
  el.sortBody.appendChild(opts);

  const count = b.items.filter((i) => i.checked && bulkReady(i)).length;
  el.sortApply.disabled = b.applying || (!b.done && count === 0);
  el.sortApply.textContent = b.applying ? "Importing…" : b.done ? "Done" : `Import ${count}`;
  el.sortCancel.hidden = b.done;
}

function bulkRow(item) {
  const b = bulkState;
  const row = sortNode("div", "bulk-item" + (item.checked ? " on" : ""));
  const head = sortNode("div", "bulk-row");

  const caret = document.createElement("button");
  caret.type = "button";
  caret.className = "bulk-caret";
  caret.textContent = item.expanded ? "▾" : "▸";
  caret.setAttribute("aria-label", item.expanded ? "Collapse" : "Expand");
  caret.addEventListener("click", () => {
    item.expanded = !item.expanded;
    renderBulkSort();
  });
  head.appendChild(caret);

  const cb = document.createElement("input");
  cb.type = "checkbox";
  cb.checked = item.checked;
  cb.disabled = !bulkReady(item) || b.applying || b.done;
  cb.addEventListener("change", () => {
    item.checked = cb.checked;
    renderBulkSort();
  });
  head.appendChild(cb);

  const art = item.art || artCache.get(item.id);
  const thumb = sortNode("div", "bulk-thumb" + (art && art.poster ? " has-art" : ""));
  if (art && art.poster) thumb.style.backgroundImage = `url("${art.poster}")`;
  head.appendChild(thumb);

  const meta = sortNode("div", "bulk-meta");
  meta.appendChild(sortNode("p", "bulk-name", (item.t && ((art && art.title) || item.t.clean || item.t.name)) || "Unknown"));
  let sub = "";
  if (item.loading) {
    sub = "Reading the download…";
  } else if (item.error) {
    sub = item.error;
  } else if (item.result) {
    sub = item.result.summary || (item.result.error ? "Failed." : "Done.");
  } else if (item.preview) {
    const p = item.preview;
    const n = (p.matches || []).length;
    sub = `${arrName(p.arr)} · ${n} file${n === 1 ? "" : "s"}`;
    const dest = n && p.matches[0].destFolder;
    if (dest) sub += ` → ${dest}`;
  }
  const subEl = sortNode("p", "bulk-sub", sub);
  if (item.error) subEl.classList.add("error");
  meta.appendChild(subEl);
  head.appendChild(meta);

  if (item.result && item.result.error) {
    head.appendChild(sortNode("span", "bulk-badge bad", "Failed"));
  } else if (item.result) {
    head.appendChild(sortNode("span", "bulk-badge ok", "Done"));
  }
  row.appendChild(head);

  if (item.expanded) {
    const body = sortNode("div", "bulk-detail");
    if (item.preview) {
      const p = item.preview;
      const files = (p.files || []).filter((f) => f.kind !== "other");
      if (files.length) {
        const list = sortNode("div", "bulk-files");
        for (const f of files) {
          const fr = sortNode("div", "bulk-file");
          fr.appendChild(sortNode("span", "bulk-file-kind", f.kind === "video" ? "video" : "sub"));
          fr.appendChild(sortNode("span", "bulk-file-name", f.rel));
          fr.appendChild(sortNode("span", "bulk-file-size", bytes(f.size)));
          list.appendChild(fr);
        }
        body.appendChild(list);
      }
      const fake = {
        preview: p,
        videoSel: new Set((p.matches || []).map((m) => m.path)),
        override: b.override,
      };
      for (const m of p.matches || []) body.appendChild(sortMatchCard(fake, m));
      if (p.error) body.appendChild(sortNode("p", "sort-note error", p.error));
    }
    if (item.result) {
      if (item.result.error) body.appendChild(sortNode("p", "sort-note error", item.result.error));
      if (item.result.moved && item.result.moved.length) {
        body.appendChild(sortNode("p", "sort-facts", `${item.result.moved.length} file(s) moved.`));
      }
      for (const w of item.result.warnings || []) body.appendChild(sortNode("p", "sort-warn", w));
    }
    row.appendChild(body);
  }
  return row;
}

async function applyBulkSort() {
  const b = bulkState;
  if (!b || b.applying || b.done) return;
  const chosen = b.items.filter((i) => i.checked && bulkReady(i));
  if (!chosen.length) return;

  b.applying = true;
  renderBulkSort();
  let ok = 0;
  let failed = 0;
  for (const item of chosen) {
    if (bulkState !== b) return;
    const plan = bulkPlan(item);
    const remote = !!b.remote;
    const body = {
      torrentId: remote ? 0 : item.id,
      arr: item.preview.arr,
      engine: plan.engine,
      paths: plan.selected.map((m) => m.path),
      copy: b.copy,
      override: b.override,
      includeSubtitle: (item.preview.files || []).some((f) => f.kind === "subtitle"),
      removeTorrent: !remote && b.remove && !b.copy,
      deleteData: !remote && b.remove && !b.copy && b.deleteData,
    };
    const endpoint = remote
      ? `api/remote/batches/sort/apply?batchId=${encodeURIComponent(item.id)}`
      : "api/torrent/sort/apply";
    try {
      item.result = await api(endpoint, { method: "POST", body: JSON.stringify(body) });
      ok++;
    } catch (err) {
      item.result = { error: String((err && err.message) || err), summary: "Failed." };
      failed++;
    }
    renderBulkSort();
  }
  if (bulkState !== b) return;
  b.applying = false;
  b.done = true;
  el.sortMsg.textContent = `${ok} imported${failed ? `, ${failed} failed` : ""}.`;
  el.sortMsg.className = failed ? "sort-msg error" : "sort-msg";
  renderBulkSort();
  tick();
}

if (el.identifyModal) {
  el.identifyClose.addEventListener("click", closeIdentify);
  el.identifyCancel.addEventListener("click", closeIdentify);
  el.identifyModal.addEventListener("click", (ev) => {
    if (ev.target === el.identifyModal) closeIdentify();
  });
  el.identifyForm.addEventListener("submit", (ev) => {
    ev.preventDefault();
    void runIdentifySearch();
  });
  el.identifyType.addEventListener("change", () => {
    if (!identifyId) return;
    el.identifyResults.replaceChildren();
    el.identifyMsg.textContent = "";
    if (el.identifyQuery.value.trim()) void runIdentifySearch();
  });
  el.identifyClear.addEventListener("click", clearIdentify);
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.identifyModal.hidden) closeIdentify();
  });
}

if (el.sortModal) {
  el.sortClose.addEventListener("click", closeSort);
  el.sortCancel.addEventListener("click", closeSort);
  el.sortModal.addEventListener("click", (ev) => {
    if (ev.target === el.sortModal) closeSort();
  });
  el.sortApply.addEventListener("click", () => {
    if (bulkState) {
      if (bulkState.done) {
        closeSort();
        tick();
        return;
      }
      applyBulkSort();
      return;
    }
    if (sortState && sortState.done) {
      closeSort();
      tick();
      return;
    }
    applySort();
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !el.sortModal.hidden) closeSort();
  });
}

if (el.settingsOpen) {
  el.settingsOpen.addEventListener("click", openSettings);
}
el.settingsClose.addEventListener("click", closeSettings);
el.settingsCancel.addEventListener("click", closeSettings);
el.settingsApply.addEventListener("click", applySettings);
el.settingsModal.addEventListener("click", (ev) => {
  if (ev.target === el.settingsModal) closeSettings();
});
document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && !el.settingsModal.hidden) closeSettings();
});
for (const b of el.settingsTabs.querySelectorAll("button[data-stab]")) {
  b.addEventListener("click", () => {
    settingsTab = b.dataset.stab;
    renderSettingsTabs();
    renderSettingsBody();
  });
}

for (const b of el.detailTabs.querySelectorAll("button[data-tab]")) {
  b.addEventListener("click", () => {
    detailTab = b.dataset.tab;
    renderDetail();
  });
}

// Copy the selected rows. Reading the selection rather than refetching means
// the clipboard matches what was picked, not whatever the poller happens to
// have pulled in meanwhile. Right-click is the raw release names.
if (el.copyList) {
  el.copyList.addEventListener("click", () => runCopyList(false));
  el.copyList.addEventListener("contextmenu", (ev) => {
    ev.preventDefault();
    runCopyList(true);
  });
}

// Debounced filter: re-render locally, no fetch per keystroke.
el.search.addEventListener("input", () => {
  syncSearchClear();
  clearTimeout(filterTimer);
  filterTimer = setTimeout(renderCached, 120);
});

// The clear affordance only exists while there is something to clear.
function syncSearchClear() {
  if (el.searchClear) el.searchClear.hidden = !el.search.value;
}
if (el.searchClear) {
  el.searchClear.addEventListener("click", () => {
    el.search.value = "";
    syncSearchClear();
    renderCached();
    el.search.focus();
  });
}

document.addEventListener("click", (ev) => {
  if (!el.menu.hidden && !el.menu.contains(ev.target)) closeMenu();
});

// Ctrl/Cmd+A selects everything currently visible. Suppressed while typing in
// the search box or any field, where it means "select this text" instead.
document.addEventListener("keydown", (ev) => {
  if (ev.key !== "a" && ev.key !== "A") return;
  if (!(ev.ctrlKey || ev.metaKey) || ev.altKey) return;
  const t = ev.target;
  if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)) return;
  if (el.dashView.hidden || !lastVisible.length) return;
  ev.preventDefault();
  if (ev.shiftKey) {
    // Ctrl+Shift+A clears, matching the select-all checkbox toggle.
    selected.clear();
    anchorId = null;
    focusId = null;
  } else {
    selectAllVisible();
  }
  renderCached();
});

document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && el.addModal && !el.addModal.hidden) closeAdd();
});
document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape") closeMenu();
});

// ---- boot -----------------------------------------------------------------

hydrateIcons(document);
buildHead();

// ---- sign-in methods ------------------------------------------------------
// The server reports which methods exist; the page renders only those. Order
// comes from defaultAuth so an operator can put Transmission first.

let authMethod = "jelly";
let authAvailable = { jelly: true, trans: false, preferred: "jelly", daemonRequiresAuth: false };

function setAuthMethod(method) {
  authMethod = method === "trans" && authAvailable.trans ? "trans" : "jelly";
  const jelly = authMethod === "jelly";
  el.loginHeading.textContent = jelly ? "Sign in with Jellyfin" : "Sign in with Transmission";
  el.username.placeholder = jelly ? "Your Jellyfin username" : "Transmission username";
  el.password.placeholder = jelly ? "Your Jellyfin password" : "Transmission password";
  // The reassurance banner must name whichever account is actually in use.
  if (el.loginNote) {
    el.loginNote.textContent = jelly
      ? "Uses your Jellyfin account. Nothing is stored here."
      : "Checks your Transmission daemon. Nothing is stored here.";
  }
  el.username.autocomplete = jelly ? "username" : "username";
  for (const b of document.querySelectorAll("#auth-switch [data-method]")) {
    b.setAttribute("aria-selected", String(b.dataset.method === authMethod));
  }
  moveAuthInk();
  el.username.focus();
}

// applyAuthMethods renders the switch and picks the preferred method.
// Nothing is printed about why an option is unavailable: config keys are
// operator-facing and do not belong on a sign-in page.
function applyAuthMethods(methods) {
  if (!methods) return;
  authAvailable = methods;
  const sw = el.authSwitch;
  if (methods.trans) {
    sw.hidden = false;
    setAuthMethod(methods.preferred === "trans" ? "trans" : "jelly");
  } else {
    sw.hidden = true;
    setAuthMethod("jelly");
  }
}

function moveAuthInk() {
  const active = el.authSwitch.querySelector('[aria-selected="true"]');
  if (!active || el.authSwitch.hidden) return;
  el.authInk.style.left = active.offsetLeft + "px";
  el.authInk.style.width = active.offsetWidth + "px";
}

(async function boot() {
  try {
    const state = await api("api/session");
    if (state.authenticated) {
      isAdmin = !!state.isAdmin;
      firstLoad = true;
      mbRestoreView();
      applyView();
      startBackdropRotation(state.backdrop);
      showLoading();
      tick();
      return;
    }

    applyAuthMethods(state.authMethods);

    // transauth: the daemon is the gate, so skip the form entirely.
    if (state.autoLogin) {
      show("login");
      await loginWith("trans", "", "");
      return;
    }

    show("login");
    el.username.focus();
  } catch {
    show("login");
  }
})();

// ---- native library --------------------------------------------------------
const mbLib = { tab: "discover", catalog: [], lookup: [], requests: [] };
const mbView = document.getElementById("rr-view");
const mbBody = document.getElementById("rr-body");
const mbMsg = document.getElementById("rr-msg");
const mbTitles = {
  discover: ["Discover", "Search titles and releases, or request something new"],
  library: ["Catalog", "Everything MediaBridge tracks, with what Jellyfin has"],
  requests: ["Requests", "Asks from Jellyfin users, waiting on a decision or a download"],
  remote: ["Remote Jellyfin", "Pull movies and seasons from another Jellyfin server"],
  limits: ["Settings", "Quality, languages, and automation for native downloads"],
  indexers: ["Indexers", "Sources used for every release search"],
};

function mbEscape(value) {
  return escapeHTML(String(value == null ? "" : value));
}

function mbSay(text, bad) {
  if (!mbMsg) return;
  mbMsg.textContent = text || "";
  mbMsg.hidden = !text;
  mbMsg.classList.toggle("bad", !!bad);
}

function mbPoster(url, title) {
  if (url) return `<img loading="lazy" src="${mbEscape(url)}" alt="">`;
  const match = String(title || "").match(/[A-Za-z\u00C0-\u024F]/);
  return `<span class="rr-poster" aria-hidden="true">${mbEscape(match ? match[0].toUpperCase() : "?")}</span>`;
}

function mbSeasons(type) {
  if (type !== "tv") return Promise.resolve([]);
  return askText("Seasons", "", "Season numbers to monitor, comma separated. Leave blank for all aired seasons.").then((value) => {
    if (value === null) return null;
    return String(value)
      .split(",")
      .map((part) => parseInt(part.trim(), 10))
      .filter((n) => Number.isFinite(n) && n > 0);
  });
}

async function mbOpen(tab) {
  if (!mbView) return;
  if (tab) mbLib.tab = tab;
  if (!isAdmin && (mbLib.tab === "remote" || mbLib.tab === "limits")) mbLib.tab = "discover";
  show("rr");
  mbRenderTabs();
  await mbLoad();
}

function mbRestoreView() {
  let view = "dash";
  let tab = "discover";
  try {
    view = localStorage.getItem("mediabridge.view") || "dash";
    tab = localStorage.getItem("mediabridge.tab") || "discover";
  } catch {}
  if (view !== "rr") {
    show("dash");
    return;
  }
  if (!mbTitles[tab]) tab = "discover";
  if (!isAdmin && (tab === "remote" || tab === "limits")) tab = "discover";
  mbLib.tab = tab;
  mbOpen();
}

function mbClose() {
  show("dash");
  if (typeof lastData !== "undefined" && lastData) renderCached();
}

function mbSetCount(text) {
  const node = document.getElementById("rr-count");
  if (node) node.textContent = text || "";
}

function mbRenderTabs() {
  document.querySelectorAll("#rr-tabs [data-rrtab]").forEach((btn) => {
    btn.classList.toggle("on", btn.dataset.rrtab === mbLib.tab);
  });
  const [title, sub] = mbTitles[mbLib.tab] || mbTitles.library;
  const titleNode = document.getElementById("rr-title");
  const subNode = document.getElementById("rr-sub");
  if (titleNode) titleNode.textContent = title;
  if (subNode) subNode.textContent = sub;
  const remoteTab = document.querySelector('#rr-tabs [data-rrtab="remote"]');
  if (remoteTab) remoteTab.hidden = !isAdmin;
  const limitsTab = document.querySelector('#rr-tabs [data-rrtab="limits"]');
  if (limitsTab) limitsTab.hidden = !isAdmin;
  mbSetCount("");
}

async function mbLoad() {
  if (!mbBody) return;
  const embeddedRemote = mbBody.querySelector(".remote-card");
  if (embeddedRemote && mbLib.tab !== "remote") mbRemoteLeave();
  mbSay("");
  if (mbLib.tab === "remote") {
    if (!isAdmin) {
      mbBody.innerHTML = `<p class="rr-empty">Remote Jellyfin requires a Jellyfin administrator.</p>`;
      return;
    }
    if (!embeddedRemote) {
      const card = document.querySelector("#remote-modal .remote-card");
      if (!card) return;
      card.classList.add("rr-remote");
      mbBody.replaceChildren(card);
    }
    openRemote(true);
    return;
  }
  mbBody.innerHTML = `<p class="rr-empty">Loading…</p>`;
  try {
    if (mbLib.tab === "discover") await mbRenderDiscover();
    else if (mbLib.tab === "library") await mbRenderLibrary();
    else if (mbLib.tab === "requests") await mbRenderRequests();
    else if (mbLib.tab === "limits") await mbRenderSettings();
    else await mbRenderIndexers();
  } catch (err) {
    mbBody.innerHTML = `<p class="rr-empty">${mbEscape(err.message)}</p>`;
  }
}

async function mbRenderDiscover() {
  const data = await api("api/rr/discover");
  const sections = data.sections || [];
  const total = sections.reduce((n, s) => n + (s.items || []).length, 0);
  mbSetCount(`${total} titles`);
  mbBody.innerHTML = `
    <form id="rr-discover-form" class="rr-search">
      <input id="rr-discover-query" type="search" placeholder="Search movies and TV, or a scene release" spellcheck="false" autocomplete="off" value="${mbEscape(mbLib.discoverQuery || "")}">
      <button type="submit" class="primary-btn">Search</button>
    </form>
    <div id="rr-discover-results"></div>
    <div id="rr-discover-sections">${sections.map((section) => `
      <section class="rr-section">
        <h3 class="rr-section-title">${mbEscape(section.title)}</h3>
        <div class="rr-grid">${(section.items || []).map((item) => {
          let action = "";
          if (item.catalogId) action = `<span class="rr-badge ${item.available ? "ok" : ""}">${item.available ? "available" : "in catalog"}</span>`;
          else action = `<button type="button" class="ghost-btn" data-rr-act="request" data-type="${mbEscape(item.mediaType)}" data-tmdb="${item.id}">Request</button>`;
          return `<div class="rr-item link" data-title-type="${mbEscape(item.mediaType)}" data-title-id="${item.id}">
            ${mbPoster(item.poster, item.title)}
            <div class="rr-item-body">
              <div class="rr-item-title">${mbEscape(item.title)}</div>
              <div class="rr-item-sub">${mbEscape((item.mediaType === "tv" ? "TV" : "Movie") + (item.year ? " · " + item.year : ""))}</div>
              <div class="rr-item-actions">${action}</div>
            </div>
          </div>`;
        }).join("")}</div>
      </section>`).join("")}</div>`;
  const form = document.getElementById("rr-discover-form");
  const input = document.getElementById("rr-discover-query");
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    mbLib.discoverQuery = input.value.trim();
    mbDiscoverSearch(mbLib.discoverQuery);
  });
  input.addEventListener("search", () => {
    if (!input.value.trim()) {
      mbLib.discoverQuery = "";
      mbDiscoverSearch("");
    }
  });
  if (mbLib.discoverQuery) mbDiscoverSearch(mbLib.discoverQuery);
}

function mbReleaseRow(item) {
  const local = item.local ? `<span class="rr-badge ok">in library</span>` : "";
  return `<div class="rr-row">
    <div class="rr-row-main">
      <div class="rr-row-title">${mbEscape(item.title)}${local}</div>
      <div class="rr-row-sub">${mbEscape(`${bytes(item.size)} · ${item.seeders} seeders · ${item.magnet ? "magnet" : "file"}`)}</div>
    </div>
    <div class="rr-row-actions">
      <button type="button" class="ghost-btn" data-rr-act="download" data-magnet="${mbEscape(item.magnet || "")}">Download</button>
    </div>
  </div>`;
}

async function mbOpenTitle(mediaType, id, fromPerson) {
  mbLib.returnTab = mbLib.tab || "discover";
  mbLib.currentTitle = { mediaType, id };
  mbLib.titleFromPerson = fromPerson || 0;
  mbSetCount("");
  mbBody.innerHTML = `<p class="rr-empty">Loading…</p>`;
  try {
    const data = await api(`api/rr/title?type=${encodeURIComponent(mediaType)}&id=${id}`);
    const d = data.detail || {};
    const catalog = data.catalog;
    const request = data.request;
    const bits = [d.year, d.runtime ? `${d.runtime} min` : "", d.status, d.seasonCount ? `${d.seasonCount} seasons` : "", d.rating ? `${d.rating.toFixed(1)} (${d.votes || 0})` : ""].filter(Boolean);
    const genres = (d.genres || []).join(" · ");
    const orgs = [...(d.networks || []), ...(d.studios || [])].filter((value, index, all) => all.indexOf(value) === index).slice(0, 4).join(" · ");
    const backdrop = d.backdrop
      ? `linear-gradient(rgba(8,11,16,.78), rgba(8,11,16,.94)), url('${mbEscape(d.backdrop)}')`
      : `linear-gradient(rgba(8,11,16,.9), rgba(8,11,16,.96))`;
    const actions = [];
    if (request) actions.push(`<button type="button" class="ghost-btn danger" data-detail-act="cancel" data-request="${mbEscape(request.id)}">Remove request</button>`);
    else actions.push(`<button type="button" class="primary-btn" data-detail-act="request">Request</button>`);
    if (isAdmin) actions.push(`<button type="button" class="ghost-btn" data-detail-act="pick">Pick release</button>`);
    if (isAdmin && catalog) {
      actions.push(`<button type="button" class="ghost-btn" data-detail-act="search">Auto search</button>`);
      actions.push(`<button type="button" class="ghost-btn" data-detail-act="unmonitor">Remove from catalog</button>`);
    }
    if (isAdmin && !catalog) actions.push(`<button type="button" class="ghost-btn" data-detail-act="add">Add to catalog</button>`);
    mbBody.innerHTML = `<div class="rr-detail">
      <button type="button" class="ghost-btn rr-detail-back" data-detail-act="back">Back</button>
      <div class="rr-detail-hero" style="background-image:${backdrop}">
        <div class="rr-detail-poster">${mbPoster(d.poster, d.title)}</div>
        <div class="rr-detail-info">
          <h2>${mbEscape(d.title || "")}</h2>
          <p class="rr-detail-meta">${mbEscape(bits.join(" · ") + (genres ? " · " + genres : ""))}</p>
          ${d.tagline ? `<p class="rr-detail-tagline">${mbEscape(d.tagline)}</p>` : ""}
          <p class="rr-detail-overview">${mbEscape(d.overview || "No overview available.")}</p>
          ${orgs ? `<p class="rr-detail-facts">${mbEscape(orgs)}</p>` : ""}
          <div class="rr-detail-actions">
            ${data.available ? `<span class="rr-badge ok">available</span>` : ""}
            ${catalog ? `<span class="rr-badge">in catalog</span>` : ""}
            ${request ? `<span class="rr-badge warn">${mbEscape(request.status)}</span>` : ""}
            ${actions.join("")}
          </div>
        </div>
      </div>
      ${(d.seasons || []).length ? `<section class="rr-detail-section">
        <h3 class="rr-section-title">Seasons</h3>
        <div class="rr-season-list">${d.seasons.map((season) => `<div class="rr-season-row">
          <span class="rr-season-num">S${season.seasonNumber}</span>
          <span class="rr-season-meta">${season.episodeCount} episodes${season.airDate ? " · " + mbEscape(season.airDate) : ""}</span>
          <button type="button" class="ghost-btn" data-detail-season="${season.seasonNumber}">Request season</button>
        </div>`).join("")}</div>
      </section>` : ""}
      ${(d.cast || []).length ? `<section class="rr-detail-section">
        <h3 class="rr-section-title">Cast</h3>
        <div class="rr-cast">${d.cast.map((member) => `<div class="rr-cast-card link" data-person-id="${member.id}">
          ${member.photo ? `<img loading="lazy" src="${mbEscape(member.photo)}" alt="">` : `<span class="rr-cast-photo"></span>`}
          <span class="rr-cast-name">${mbEscape(member.name)}</span>
          ${member.character ? `<span class="rr-cast-role">${mbEscape(member.character)}</span>` : ""}
        </div>`).join("")}</div>
      </section>` : ""}
      ${(d.recommendations || []).length ? `<section class="rr-detail-section">
        <h3 class="rr-section-title">More like this</h3>
        <div class="rr-grid">${d.recommendations.map((rec) => `<div class="rr-item link" data-title-type="${mbEscape(rec.mediaType)}" data-title-id="${rec.id}">
          ${mbPoster(rec.poster, rec.title)}
          <div class="rr-item-body">
            <div class="rr-item-title">${mbEscape(rec.title)}</div>
            <div class="rr-item-sub">${mbEscape((rec.mediaType === "tv" ? "TV" : "Movie") + (rec.year ? " · " + rec.year : ""))}</div>
          </div>
        </div>`).join("")}</div>
      </section>` : ""}
    </div>`;
    mbBody.querySelectorAll("[data-detail-act]").forEach((btn) => {
      btn.addEventListener("click", () => mbDetailAction(btn.dataset.detailAct, btn.dataset.request || ""));
    });
    mbBody.querySelectorAll("[data-detail-season]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const season = parseInt(btn.dataset.detailSeason, 10);
        try {
          await api("api/rr/requests", { method: "POST", body: JSON.stringify({ mediaType, tmdbId: id, seasons: [season] }) });
          mbSay(`Requested season ${season}`);
          await mbOpenTitle(mediaType, id);
        } catch (err) { mbSay(err.message, true); }
      });
    });
    mbBody.querySelectorAll("[data-person-id]").forEach((card) => {
      card.addEventListener("click", () => mbOpenPerson(parseInt(card.dataset.personId, 10), { mediaType, id }));
    });
  } catch (err) {
    mbBody.innerHTML = `<p class="rr-empty">${mbEscape(err.message)}</p>`;
  }
}

async function mbOpenPerson(id, fromTitle) {
  mbLib.personReturn = fromTitle || null;
  mbBody.innerHTML = `<p class="rr-empty">Loading…</p>`;
  try {
    const person = await api("api/rr/person?id=" + encodeURIComponent(id));
    const credits = person.credits || [];
    const facts = [person.knownFor, person.birthday, person.placeOfBirth].filter(Boolean).join(" · ");
    const back = async () => {
      if (mbLib.personReturn) {
        const target = mbLib.personReturn;
        mbLib.personReturn = null;
        return mbOpenTitle(target.mediaType, target.id, 0);
      }
      mbLib.tab = mbLib.returnTab || "discover";
      mbRenderTabs();
      return mbLoad();
    };
    mbBody.innerHTML = `<div class="rr-detail">
      <button type="button" class="ghost-btn rr-detail-back" id="rr-person-back">Back</button>
      <div class="rr-person-head">
        <div class="rr-person-photo">${person.photo ? `<img src="${mbEscape(person.photo)}" alt="">` : ""}</div>
        <div class="rr-person-info">
          <h2>${mbEscape(person.name || "")}</h2>
          <p class="rr-detail-meta">${mbEscape(facts)}</p>
          <p class="rr-detail-overview">${mbEscape(person.biography || "No biography available.")}</p>
        </div>
      </div>
      <h3 class="rr-section-title" style="margin-top:18px">Credits</h3>
      <div class="rr-grid">${credits.map((credit) => {
        const badge = credit.available ? `<span class="rr-badge ok">available</span>` : credit.catalogId ? `<span class="rr-badge">in catalog</span>` : "";
        return `<div class="rr-item link" data-title-type="${mbEscape(credit.mediaType)}" data-title-id="${credit.id}" data-title-person="${person.id}">
          ${mbPoster(credit.poster, credit.title)}
          <div class="rr-item-body">
            <div class="rr-item-title">${mbEscape(credit.title)}</div>
            <div class="rr-item-sub">${mbEscape((credit.mediaType === "tv" ? "TV" : "Movie") + (credit.year ? " · " + credit.year : ""))}</div>
            <div class="rr-item-actions">${badge}</div>
          </div>
        </div>`;
      }).join("")}</div>
    </div>`;
    document.getElementById("rr-person-back").addEventListener("click", back);
  } catch (err) {
    mbBody.innerHTML = `<p class="rr-empty">${mbEscape(err.message)}</p>`;
  }
}

async function mbDetailAction(act, requestID) {
  const current = mbLib.currentTitle || {};
  const { mediaType, id } = current;
  try {
    if (act === "pick") {
      await mbOpenReleases(mediaType, id, requestID || "");
      return;
    }
    if (act === "back") {
      if (mbLib.titleFromPerson) {
        await mbOpenPerson(mbLib.titleFromPerson);
        return;
      }
      mbLib.tab = mbLib.returnTab || "discover";
      mbRenderTabs();
      await mbLoad();
      return;
    }
    if (act === "request") {
      const seasons = await mbSeasons(mediaType);
      if (seasons === null) return;
      await api("api/rr/requests", { method: "POST", body: JSON.stringify({ mediaType, tmdbId: id, seasons }) });
      mbSay("Request saved");
      await mbOpenTitle(mediaType, id);
      return;
    }
    if (act === "cancel") {
      await api("api/rr/requests/remove", { method: "POST", body: JSON.stringify({ id: requestID }) });
      mbSay("Request removed");
      await mbOpenTitle(mediaType, id);
      return;
    }
    if (act === "add") {
      await api("api/rr/catalog", { method: "POST", body: JSON.stringify({ mediaType, tmdbId: id }) });
      mbSay("Added to the catalog");
      await mbOpenTitle(mediaType, id);
      return;
    }
    if (act === "unmonitor") {
      await api("api/rr/catalog/remove", { method: "POST", body: JSON.stringify({ id: `${mediaType}:${id}` }) });
      mbSay("Removed from the catalog");
      await mbOpenTitle(mediaType, id);
      return;
    }
    if (act === "search") {
      await api("api/rr/search", { method: "POST", body: JSON.stringify({ id: `${mediaType}:${id}` }) });
      mbSay("Search started");
    }
  } catch (err) {
    mbSay(err.message, true);
  }
}

async function mbOpenReleases(mediaType, tmdbId, requestID) {
  const itemID = `${mediaType}:${tmdbId}`;
  try {
    if (!mbLib.catalog.some((item) => item.id === itemID)) {
      await api("api/rr/catalog", { method: "POST", body: JSON.stringify({ mediaType, tmdbId }) });
    }
  } catch (err) {
    mbSay(err.message, true);
    return;
  }
  let season = 0;
  if (mediaType === "tv") {
    const seasons = await mbSeasons("tv");
    if (seasons === null) return;
    season = (seasons && seasons[0]) || 0;
  }
  mbBody.innerHTML = `<p class="rr-empty">Searching releases…</p>`;
  mbSay("");
  try {
    const [data, meta] = await Promise.all([
      api(`api/rr/releases?id=${encodeURIComponent(itemID)}${season ? `&season=${season}` : ""}`),
      api(`api/rr/title?type=${encodeURIComponent(mediaType)}&id=${tmdbId}`).catch(() => null),
    ]);
    const releases = data.releases || [];
    mbLib.pickerReleases = releases;
    const poster = (meta && meta.detail && meta.detail.poster) || "";
    const back = () => {
      if (requestID) { mbLib.tab = "requests"; mbRenderTabs(); return mbLoad(); }
      return mbOpenTitle(mediaType, tmdbId);
    };
    const cards = releases.map((rel, index) => {
      const rejected = rel.rejected ? `<span class="rr-badge warn">${mbEscape(rel.rejected)}</span>` : "";
      const metaText = `${rel.quality.name || "Unknown"} · ${bytes(rel.size)} · ${rel.seeders} seeders`;
      return `<div class="rr-item pick-item">
        ${mbPoster(poster, rel.title)}
        <div class="rr-item-body">
          <div class="rr-item-title">${mbEscape(rel.title)}</div>
          <div class="rr-item-sub">${mbEscape(metaText)}</div>
          <div class="rr-item-actions">${rejected}<button type="button" class="ghost-btn" data-pick-grab="${index}">Grab</button></div>
        </div>
      </div>`;
    }).join("");
    mbBody.innerHTML = `<button type="button" class="ghost-btn rr-detail-back" id="rr-picker-back">Back</button>${cards ? `<div class="rr-grid">${cards}</div>` : `<p class="rr-empty">No releases found.</p>`}`;
    document.getElementById("rr-picker-back").addEventListener("click", back);
    mbBody.querySelectorAll("[data-pick-grab]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const rel = mbLib.pickerReleases[parseInt(btn.dataset.pickGrab, 10)];
        if (!rel || btn.dataset.busy === "1" || btn.dataset.done === "1") return;
        btn.dataset.busy = "1";
        btn.disabled = true;
        btn.classList.add("is-busy");
        btn.textContent = "Adding…";
        mbSay(`Adding ${rel.quality.name || "release"} to Transmission…`);
        try {
          await api("api/rr/grab", { method: "POST", body: JSON.stringify({ id: itemID, hash: rel.hash, season, force: true }) });
          if (requestID) await api("api/rr/requests/status", { method: "POST", body: JSON.stringify({ id: requestID, status: "approved", skipSearch: true }) });
          btn.dataset.busy = "0";
          btn.dataset.done = "1";
          btn.classList.remove("is-busy");
          btn.classList.add("is-added");
          btn.textContent = "Added";
          mbSay(`Added to Transmission: ${rel.title}`);
        } catch (err) {
          btn.dataset.busy = "0";
          btn.disabled = false;
          btn.classList.remove("is-busy");
          btn.textContent = "Grab";
          mbSay(err.message, true);
        }
      });
    });
  } catch (err) {
    mbBody.innerHTML = `<p class="rr-empty">${mbEscape(err.message)}</p>`;
  }
}

async function mbDiscoverSearch(query) {
  const results = document.getElementById("rr-discover-results");
  const sections = document.getElementById("rr-discover-sections");
  if (!results || !sections) return;
  if (!query) {
    results.innerHTML = "";
    sections.hidden = false;
    return;
  }
  sections.hidden = true;
  results.innerHTML = `<p class="rr-empty">Searching…</p>`;
  const lookup = await api("api/rr/lookup?q=" + encodeURIComponent(query)).catch(() => ({ results: [] }));
  let findrr = { items: [] };
  if (isAdmin) findrr = await api("api/findrr?q=" + encodeURIComponent(query)).catch(() => ({ items: [] }));
  let html = `<h3 class="rr-section-title">Titles</h3>` + mbLookupCards(lookup.results || []);
  if (isAdmin) {
    const items = findrr && Array.isArray(findrr.items) ? findrr.items : [];
    html += `<h3 class="rr-section-title">Releases</h3>` + (items.length ? items.map(mbReleaseRow).join("") : `<p class="rr-empty">No releases for that search.</p>`);
  }
  results.innerHTML = html;
}

function mbCatalogCard(item) {
  const badge = item.available
    ? `<span class="rr-badge ok">available</span>`
    : `<span class="rr-badge warn">missing</span>`;
  const sub = item.mediaType === "tv"
    ? `${item.year || ""}${(item.missingSeasons || []).length ? " · missing S" + item.missingSeasons.join(", S") : " · complete"}${item.missingEpisodes ? " · " + item.missingEpisodes + " eps" : ""}`
    : `${item.year || ""}${item.fileQuality ? " · q" + item.fileQuality : ""}`;
  const clickable = item.tmdbId > 0;
  return `<div class="rr-item${clickable ? " link" : ""}"${clickable ? ` data-title-type="${mbEscape(item.mediaType)}" data-title-id="${item.tmdbId}"` : ""}>
    ${mbPoster(item.poster, item.title)}
    <div class="rr-item-body">
      <div class="rr-item-title">${mbEscape(item.title)}</div>
      <div class="rr-item-sub">${mbEscape(sub)}${item.monitored ? "" : " · unmonitored"}</div>
      <div class="rr-item-actions">${badge}</div>
    </div>
  </div>`;
}

function mbRenderCatalogGrid() {
  const target = document.getElementById("rr-catalog");
  if (!target) return;
  const filter = mbLib.catalogFilter || "all";
  const sort = mbLib.catalogSort || "title";
  let items = mbLib.catalog.slice();
  if (filter === "missing") items = items.filter((item) => !item.available);
  if (filter === "available") items = items.filter((item) => item.available);
  if (sort === "year") items.sort((a, b) => (b.year || 0) - (a.year || 0));
  else if (sort === "status") items.sort((a, b) => Number(a.available) - Number(b.available) || a.title.localeCompare(b.title));
  else items.sort((a, b) => a.title.localeCompare(b.title));
  target.innerHTML = items.length ? items.map(mbCatalogCard).join("") : `<p class="rr-empty">Nothing matches that filter.</p>`;
}

async function mbRenderLibrary() {
  const data = await api("api/rr/catalog");
  mbLib.catalog = data.items || [];
  const missing = mbLib.catalog.filter((item) => !item.available).length;
  const available = mbLib.catalog.length - missing;
  mbSetCount(`${mbLib.catalog.length} titles`);
  mbBody.innerHTML = `
    <div class="rr-search">
      <input id="rr-query" type="search" placeholder="Search TMDB for a movie or show" spellcheck="false" autocomplete="off">
      <button type="button" id="rr-lookup-go" class="primary-btn">Search</button>
    </div>
    <div class="rr-toolbar">
      <div class="rr-chips" id="rr-cat-filters">
        <button type="button" data-cat-filter="all" class="${(mbLib.catalogFilter || "all") === "all" ? "on" : ""}">All ${mbLib.catalog.length}</button>
        <button type="button" data-cat-filter="missing" class="${mbLib.catalogFilter === "missing" ? "on" : ""}">Missing ${missing}</button>
        <button type="button" data-cat-filter="available" class="${mbLib.catalogFilter === "available" ? "on" : ""}">Available ${available}</button>
      </div>
      <select id="rr-cat-sort" class="rr-sort" aria-label="Sort catalog">
        <option value="title"${(mbLib.catalogSort || "title") === "title" ? " selected" : ""}>Title A-Z</option>
        <option value="year"${mbLib.catalogSort === "year" ? " selected" : ""}>Newest first</option>
        <option value="status"${mbLib.catalogSort === "status" ? " selected" : ""}>Missing first</option>
      </select>
    </div>
    <div id="rr-lookup"></div>
    <div id="rr-catalog" class="rr-grid"></div>`;
  mbRenderCatalogGrid();
  const input = document.getElementById("rr-query");
  const go = () => mbLookup(input.value);
  document.getElementById("rr-lookup-go").addEventListener("click", go);
  input.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter") { ev.preventDefault(); go(); }
  });
  document.getElementById("rr-cat-filters").addEventListener("click", (ev) => {
    const btn = ev.target.closest("[data-cat-filter]");
    if (!btn) return;
    mbLib.catalogFilter = btn.dataset.catFilter;
    document.querySelectorAll("#rr-cat-filters button").forEach((b) => b.classList.toggle("on", b === btn));
    mbRenderCatalogGrid();
  });
  document.getElementById("rr-cat-sort").addEventListener("change", (ev) => {
    mbLib.catalogSort = ev.target.value;
    mbRenderCatalogGrid();
  });
  input.focus();
}

function mbLookupCards(items) {
  if (!items.length) return `<p class="rr-empty">No matches.</p>`;
  return `<div class="rr-grid">${items
    .map((res) => {
      const id = `${res.mediaType}:${res.id}`;
      let action = "";
      if (res.catalogId) action = `<span class="rr-badge ok">in catalog</span>`;
      else if (isAdmin) action = `<button type="button" class="primary-btn" data-rr-act="add" data-id="${mbEscape(id)}" data-type="${mbEscape(res.mediaType)}" data-tmdb="${res.id}">Add</button>`;
      const request = res.catalogId ? "" : `<button type="button" class="ghost-btn" data-rr-act="request" data-type="${mbEscape(res.mediaType)}" data-tmdb="${res.id}">Request</button>`;
      return `<div class="rr-item link" data-title-type="${mbEscape(res.mediaType)}" data-title-id="${res.id}">
        ${mbPoster(res.poster, res.title)}
        <div class="rr-item-body">
          <div class="rr-item-title">${mbEscape(res.title)}</div>
          <div class="rr-item-sub">${mbEscape((res.mediaType === "tv" ? "TV" : "Movie") + (res.year ? " · " + res.year : ""))}</div>
          <div class="rr-item-actions">${action}${request}</div>
        </div>
      </div>`;
    })
    .join("")}</div>`;
}

async function mbLookup(query) {
  const target = document.getElementById("rr-lookup");
  if (!target) return;
  query = String(query || "").trim();
  if (!query) { target.innerHTML = ""; return; }
  target.innerHTML = `<p class="rr-empty">Searching…</p>`;
  try {
    const data = await api("api/rr/lookup?q=" + encodeURIComponent(query));
    mbLib.lookup = data.results || [];
    target.innerHTML = `<p class="findrr-sub" style="margin:0 0 8px">Results</p>` + mbLookupCards(mbLib.lookup);
  } catch (err) {
    target.innerHTML = `<p class="rr-empty">${mbEscape(err.message)}</p>`;
  }
}

function mbRequestRows(items) {
  if (!items.length) return `<p class="rr-empty">No requests.</p>`;
  return items
    .map((req) => {
      const actions = isAdmin
        ? `<button type="button" class="ghost-btn" data-rr-act="approve" data-id="${mbEscape(req.id)}" title="Approve and auto-pick the best release">Auto</button>
           <button type="button" class="ghost-btn" data-rr-act="pickreq" data-id="${mbEscape(req.id)}" data-type="${mbEscape(req.mediaType)}" data-tmdb="${req.tmdbId}">Pick</button>
           <button type="button" class="ghost-btn" data-rr-act="decline" data-id="${mbEscape(req.id)}">Decline</button>`
        : "";
      return `<div class="rr-row">
        ${mbPoster(req.poster, req.title)}
        <div class="rr-row-main">
          <div class="rr-row-title">${mbEscape(req.title)}</div>
          <div class="rr-row-sub">${mbEscape(req.userName + " · " + req.status + (req.seasons && req.seasons.length ? " · S" + req.seasons.join(", S") : ""))}</div>
        </div>
        <div class="rr-row-actions">${actions}</div>
      </div>`;
    })
    .join("");
}

async function mbRenderRequests() {
  const data = await api("api/rr/requests");
  mbLib.requests = data.items || [];
  mbSetCount(`${mbLib.requests.length} request${mbLib.requests.length === 1 ? "" : "s"}`);
  mbBody.innerHTML = `<p class="findrr-sub" style="margin:0 0 10px">${mbLib.requests.length} request(s)</p>` + mbRequestRows(mbLib.requests);
}

async function mbRenderSettings() {
  const [data, userData] = await Promise.all([
    api("api/rr/settings"),
    api("api/rr/users").catch(() => ({ users: [] })),
  ]);
  const users = userData.users || [];
  const profiles = data.profiles || [];
  const resolutions = [[0, "Profile default"], [480, "480p"], [720, "720p"], [1080, "1080p"], [2160, "2160p"]];
  const languages = data.languages || [];
  const allowed = new Set(data.allowedLanguages || []);
  mbBody.innerHTML = `<form id="rr-settings-form" class="rr-settings">
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Quality and size</h3><p>Hard caps applied to every native search and grab</p></div>
      </div>
      <label>Quality profile
        <select name="profile">${profiles.map((p) => `<option value="${mbEscape(p.id)}"${p.id === data.profile ? " selected" : ""}>${mbEscape(p.name)}</option>`).join("")}</select>
      </label>
      <label>Maximum resolution
        <select name="maxResolution">${resolutions.map(([value, label]) => `<option value="${value}"${value === data.maxResolution ? " selected" : ""}>${label}</option>`).join("")}</select>
      </label>
      <label>Movie max size (GB)<input type="number" name="movieMaxSizeGB" min="0" step="0.5" value="${data.movieMaxSizeGB || 0}"></label>
      <label>TV max size (GB)<input type="number" name="tvMaxSizeGB" min="0" step="0.5" value="${data.tvMaxSizeGB || 0}"></label>
      <label>Minimum seeders<input type="number" name="minSeeders" min="0" step="1" value="${data.minSeeders || 0}"></label>
      <label class="rr-check wide"><input type="checkbox" name="blockAdult"${data.blockAdult ? " checked" : ""}> Block XXX / porn releases</label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Library folders</h3><p>Where movies and TV are placed after download</p></div>
      </div>
      <label class="wide">Movies root<input name="libraryMovies" value="${mbEscape(data.libraryMovies || "")}" placeholder="F:\\Videos\\Movies"></label>
      <label class="wide">TV root<input name="libraryTV" value="${mbEscape(data.libraryTV || "")}" placeholder="F:\\Videos\\TV"></label>
      <label>Library mode
        <select name="libraryMode">
          <option value="auto"${(data.libraryMode || "auto") === "auto" ? " selected" : ""}>Auto</option>
          <option value="local"${data.libraryMode === "local" ? " selected" : ""}>Local sorting</option>
          <option value="arr"${data.libraryMode === "arr" ? " selected" : ""}>Legacy arrs</option>
        </select>
      </label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Languages</h3><p>Reject release names tagged with audio you do not want; nothing selected means any language</p></div>
      </div>
      <div class="rr-languages wide">${languages.map((lang) => `<label class="rr-check"><input type="checkbox" name="language" value="${mbEscape(lang.code)}"${allowed.has(lang.code) ? " checked" : ""}> ${mbEscape(lang.name)}</label>`).join("")}</div>
      <label class="rr-check wide"><input type="checkbox" name="allowMultiAudio"${data.allowMultiAudio ? " checked" : ""}> Allow multi-audio releases</label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Automation</h3><p>How the wanted list and new requests behave</p></div>
      </div>
      <label class="rr-check"><input type="checkbox" name="autoSearch"${data.autoSearch ? " checked" : ""}> Background search</label>
      <label class="rr-check"><input type="checkbox" name="autoApprove"${data.autoApprove ? " checked" : ""}> Auto-approve requests</label>
      <label>Search interval (minutes)<input type="number" name="searchIntervalMinutes" min="1" step="1" value="${data.searchIntervalMinutes || 30}"></label>
      <label>Max grabs per pass<input type="number" name="maxGrabs" min="1" step="1" value="${data.maxGrabs || 3}"></label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Anti-bot bypass</h3><p>FlareSolverr or Byparr for indexers behind Cloudflare</p></div>
      </div>
      <label class="rr-check wide"><input type="checkbox" name="solverEnabled"${data.solverEnabled ? " checked" : ""}> Enable bypass</label>
      <label class="wide">Solver URL<input name="solverURL" value="${mbEscape(data.solverURL || "http://127.0.0.1:8191")}"></label>
      <label>Solver timeout (seconds)<input type="number" name="solverTimeoutSeconds" min="5" max="300" step="5" value="${data.solverTimeoutSeconds || 60}"></label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Webhooks</h3><p>POST request events to one endpoint; no events selected means all</p></div>
      </div>
      <label class="rr-check wide"><input type="checkbox" name="webhookEnabled"${data.webhookEnabled ? " checked" : ""}> Enable webhook</label>
      <label class="wide">Webhook URL<input name="webhookURL" value="${mbEscape(data.webhookURL || "")}" placeholder="https://example.com/hooks/mediabridge"></label>
      <div class="rr-languages wide">${(data.webhookEventNames || []).map((name) => `<label class="rr-check"><input type="checkbox" name="webhookEvent" value="${mbEscape(name)}"${(data.webhookEvents || []).includes(name) ? " checked" : ""}> ${mbEscape(name)}</label>`).join("")}</div>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Cache</h3><p>Local copies of remote Jellyfin thumbnails; oldest files are removed first</p></div>
      </div>
      <label>Thumbnail cache (MB)<input type="number" name="thumbnailMaxMB" min="0" max="102400" step="64" value="${data.thumbnailMaxMB || 0}"></label>
    </section>
    <section class="rr-form">
      <div class="rr-form-head">
        <div><h3>Users</h3><p>Per Jellyfin account request and auto-approve policy</p></div>
      </div>
      <div class="rr-users wide">${users.length ? users.map((user) => `<div class="rr-user-row" data-user-id="${mbEscape(user.id)}" data-user-name="${mbEscape(user.name)}">
        <div class="rr-user-main">
          <span class="rr-user-name">${mbEscape(user.name || user.id)}</span>
          <span class="rr-user-sub">${user.requests || 0} request${user.requests === 1 ? "" : "s"}${user.admin ? " · administrator" : ""}</span>
        </div>
        <label class="rr-check"><input type="checkbox" data-user-allow${user.allowRequests ? " checked" : ""}> Requests</label>
        <label class="rr-check"><input type="checkbox" data-user-auto${user.autoApprove ? " checked" : ""}> Auto-approve</label>
      </div>`).join("") : `<p class="rr-hint">No Jellyfin users found. Check the Jellyfin API key.</p>`}</div>
    </section>
    <div class="rr-form-actions"><button type="submit" class="primary-btn">Save settings</button></div>
  </form>`;
  const form = document.getElementById("rr-settings-form");
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const fd = new FormData(form);
    try {
      await api("api/rr/settings", {
        method: "POST",
        body: JSON.stringify({
          profile: fd.get("profile"),
          maxResolution: parseInt(fd.get("maxResolution"), 10) || 0,
          movieMaxSizeGB: parseFloat(fd.get("movieMaxSizeGB")) || 0,
          tvMaxSizeGB: parseFloat(fd.get("tvMaxSizeGB")) || 0,
          minSeeders: parseInt(fd.get("minSeeders"), 10) || 0,
          autoSearch: fd.get("autoSearch") === "on",
          autoApprove: fd.get("autoApprove") === "on",
          searchIntervalMinutes: parseInt(fd.get("searchIntervalMinutes"), 10) || 30,
          maxGrabs: parseInt(fd.get("maxGrabs"), 10) || 3,
          allowedLanguages: [...form.querySelectorAll('input[name="language"]:checked')].map((input) => input.value),
          allowMultiAudio: fd.get("allowMultiAudio") === "on",
          blockAdult: fd.get("blockAdult") === "on",
          libraryMovies: fd.get("libraryMovies"),
          libraryTV: fd.get("libraryTV"),
          libraryMode: fd.get("libraryMode"),
          solverEnabled: fd.get("solverEnabled") === "on",
          solverURL: fd.get("solverURL"),
          solverTimeoutSeconds: parseInt(fd.get("solverTimeoutSeconds"), 10) || 60,
          webhookEnabled: fd.get("webhookEnabled") === "on",
          webhookURL: fd.get("webhookURL"),
          webhookEvents: [...form.querySelectorAll('input[name="webhookEvent"]:checked')].map((input) => input.value),
          thumbnailMaxMB: parseInt(fd.get("thumbnailMaxMB"), 10) || 0,
        }),
      });
      mbSay("Settings saved");
    } catch (err) { mbSay(err.message, true); }
  });
  form.querySelectorAll("[data-user-id]").forEach((row) => {
    row.querySelectorAll("input").forEach((input) => {
      input.addEventListener("change", async () => {
        try {
          await api("api/rr/users", {
            method: "POST",
            body: JSON.stringify({
              id: row.dataset.userId,
              name: row.dataset.userName,
              allowRequests: row.querySelector("[data-user-allow]").checked,
              autoApprove: row.querySelector("[data-user-auto]").checked,
            }),
          });
          mbSay("User settings saved");
        } catch (err) { mbSay(err.message, true); }
      });
    });
  });
}

async function mbRenderIndexers() {
  const data = await api("api/rr/indexers");
  const list = data.indexers || [];
  mbSetCount(`${list.filter((ix) => ix.enabled).length} active`);
  const rows = list
    .map((ix) => `<div class="rr-row">
      <div class="rr-row-main">
        <div class="rr-row-title">${mbEscape(ix.name)}<span class="rr-badge ${ix.enabled ? "ok" : ""}">${ix.enabled ? "on" : "off"}</span></div>
        <div class="rr-row-sub">${mbEscape(ix.kind + (ix.url ? " · " + ix.url : ""))}</div>
      </div>
      <div class="rr-row-actions">${isAdmin ? `<button type="button" class="ghost-btn" data-rr-act="unindex" data-id="${mbEscape(ix.id)}">Remove</button>` : ""}</div>
    </div>`)
    .join("");
  const form = isAdmin
    ? `<form id="rr-index-form" class="rr-form">
        <div class="rr-form-head">
          <div><h3>Add indexer</h3><p>Torznab, Torrentio, or a public source</p></div>
          <span class="rr-badge">optional</span>
        </div>
        <label>Name<input name="name" placeholder="My indexer" required></label>
        <label>Type
          <select name="kind">
            <option value="torznab">Torznab</option>
            <option value="torrentio">Torrentio</option>
            <option value="yts">YTS</option>
            <option value="apibay">The Pirate Bay</option>
            <option value="nyaa">Nyaa</option>
          </select>
        </label>
        <label class="wide">Base URL<input name="url" placeholder="https://host"></label>
        <label>API path<input name="apiPath" placeholder="/api"></label>
        <label>API key<input name="apiKey" placeholder="optional"></label>
        <label class="rr-check wide"><input type="checkbox" name="enabled" checked> Enabled</label>
        <div class="rr-form-actions"><button type="submit" class="primary-btn">Add indexer</button></div>
      </form>`
    : "";
  const tools = isAdmin ? `<div class="rr-index-tools"><span class="rr-hint">Import or export the indexer list as JSON</span><div><button type="button" id="rr-index-export" class="ghost-btn">Export</button><button type="button" id="rr-index-import" class="ghost-btn">Import</button><input id="rr-index-file" type="file" accept=".json,application/json" hidden></div></div>` : "";
  mbBody.innerHTML = form + tools + (rows || `<p class="rr-empty">No indexers configured.</p>`);
  document.getElementById("rr-index-export")?.addEventListener("click", async () => {
    try {
      const data = await api("api/rr/indexers/export");
      const blob = new Blob([JSON.stringify(data.indexers || [], null, 2)], { type: "application/json" });
      const link = document.createElement("a");
      link.href = URL.createObjectURL(blob);
      link.download = "mediabridge-indexers.json";
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    } catch (err) { mbSay(err.message, true); }
  });
  document.getElementById("rr-index-import")?.addEventListener("click", () => document.getElementById("rr-index-file").click());
  document.getElementById("rr-index-file")?.addEventListener("change", async (ev) => {
    const file = ev.target.files[0];
    if (!file) return;
    try {
      const parsed = JSON.parse(await file.text());
      const indexers = Array.isArray(parsed) ? parsed : parsed.indexers || [];
      const res = await api("api/rr/indexers/import", { method: "POST", body: JSON.stringify({ indexers }) });
      mbSay(`Imported ${res.saved || 0} indexers`);
      await mbRenderIndexers();
    } catch (err) { mbSay(err.message, true); }
  });
  const elForm = document.getElementById("rr-index-form");
  if (elForm) {
    elForm.addEventListener("submit", async (ev) => {
      ev.preventDefault();
      const fd = new FormData(elForm);
      try {
        await api("api/rr/indexers", {
          method: "POST",
          body: JSON.stringify({
            name: fd.get("name"), kind: fd.get("kind"), url: fd.get("url"),
            apiPath: fd.get("apiPath"), apiKey: fd.get("apiKey"), enabled: fd.get("enabled") === "on",
          }),
        });
        mbSay("Indexer saved");
        await mbRenderIndexers();
      } catch (err) { mbSay(err.message, true); }
    });
  }
}

async function mbAddCatalog(mediaType, tmdbId) {
  const seasons = await mbSeasons(mediaType);
  if (seasons === null) return;
  try {
    await api("api/rr/catalog", { method: "POST", body: JSON.stringify({ mediaType, tmdbId, seasons }) });
    mbSay("Added to the catalog");
    await mbRenderLibrary();
  } catch (err) { mbSay(err.message, true); }
}

async function mbRequest(mediaType, tmdbId) {
  const seasons = await mbSeasons(mediaType);
  if (seasons === null) return;
  try {
    await api("api/rr/requests", { method: "POST", body: JSON.stringify({ mediaType, tmdbId, seasons }) });
    mbSay("Request saved");
    mbLib.tab = "requests";
    mbRenderTabs();
    await mbLoad();
  } catch (err) { mbSay(err.message, true); }
}

if (mbBody) {
  document.getElementById("rr-open")?.addEventListener("click", () => {
    if (mbView && !mbView.hidden) mbClose();
    else mbOpen();
  });
  document.getElementById("rr-back")?.addEventListener("click", mbClose);
  document.getElementById("rr-tabs")?.addEventListener("click", (ev) => {
    const btn = ev.target.closest("[data-rrtab]");
    if (!btn) return;
    mbLib.tab = btn.dataset.rrtab;
    try { localStorage.setItem("mediabridge.tab", mbLib.tab); } catch {}
    mbRenderTabs();
    mbLoad();
  });
  mbBody.addEventListener("click", async (ev) => {
    const card = ev.target.closest("[data-title-type]");
    if (card && !ev.target.closest("button")) {
      await mbOpenTitle(card.dataset.titleType, parseInt(card.dataset.titleId, 10), parseInt(card.dataset.titlePerson || "0", 10));
      return;
    }
    const btn = ev.target.closest("[data-rr-act]");
    if (!btn) return;
    const act = btn.dataset.rrAct;
    try {
      if (act === "add") await mbAddCatalog(btn.dataset.type, parseInt(btn.dataset.tmdb, 10));
      else if (act === "request") await mbRequest(btn.dataset.type, parseInt(btn.dataset.tmdb, 10));
      else if (act === "download") {
        if (!btn.dataset.magnet) return;
        const fd = new FormData();
        fd.append("url", btn.dataset.magnet);
        fd.append("paused", "false");
        await api("api/torrent/add", { method: "POST", body: fd });
        mbSay("Added to Transmission");
      } else if (act === "search") {
        await api("api/rr/search", { method: "POST", body: JSON.stringify({ id: btn.dataset.id }) });
        mbSay("Search started");
      } else if (act === "remove") {
        if (!(await askConfirm("Remove this title from the catalog? Downloaded files stay on disk."))) return;
        await api("api/rr/catalog/remove", { method: "POST", body: JSON.stringify({ id: btn.dataset.id }) });
        await mbRenderLibrary();
      } else if (act === "approve" || act === "decline") {
        const status = act === "approve" ? "approved" : "declined";
        await api("api/rr/requests/status", { method: "POST", body: JSON.stringify({ id: btn.dataset.id, status }) });
        await mbRenderRequests();
      } else if (act === "pickreq") {
        await mbOpenReleases(btn.dataset.type, parseInt(btn.dataset.tmdb, 10), btn.dataset.id);
      } else if (act === "unindex") {
        if (!(await askConfirm("Remove this indexer?"))) return;
        await api("api/rr/indexers/remove", { method: "POST", body: JSON.stringify({ id: btn.dataset.id }) });
        await mbRenderIndexers();
      }
    } catch (err) { mbSay(err.message, true); }
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && mbView && !mbView.hidden) mbClose();
  });
}
