"use strict";

const modes = ["compress", "decompress", "recompress", "trim", "verify", "convert", "split", "extract", "pack", "info", "fat32", "rename"];
// the menu, by what the modes are for
const groups = [
  ["groupSpace", ["compress", "decompress", "recompress", "trim"]],
  ["groupOrganize", ["pack", "split", "extract", "fat32", "convert", "rename"]],
  ["groupCheck", ["verify", "info"]],
];
// what each mode takes, to show it; Compress with Optimize for install takes what --optimize takes
const takesOptimize = "NSP NSZ XCI XCZ";
const takesShown = {
  compress: "NSP XCI", decompress: "NSZ XCZ NUP NX", recompress: "NSZ XCZ", trim: "XCI NSP/NSZ:takesUpdates", verify: "NSP NSZ XCI XCZ NUP NX :takesCode", convert: "XCI XCZ",
  split: "NSP NSZ XCI XCZ", extract: "NSP NSZ XCI XCZ", pack: "NSP NSZ XCI XCZ :takesDumps", info: "NSP NSZ XCI XCZ NUP NX", fat32: "NSP NSZ XCI XCZ NUP NX", rename: "NSP NSZ XCI XCZ NUP",
};

// a NUP holds its game decrypted: it is read and verified without keys
const isNup = path => /\.(nup|nx)$/i.test(path);
// the cover of a dump folder, until its game is read: a folder
const folderIcon = `<svg class="cover-folder" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7.5V18a1.5 1.5 0 0 0 1.5 1.5h15A1.5 1.5 0 0 0 21 18V9a1.5 1.5 0 0 0-1.5-1.5h-7.2L10.6 5.5H4.5A1.5 1.5 0 0 0 3 7.5z"/></svg>`;
// whether a work needs the keys: not to recompress or for FAT32, nor for a list of NUP files and
// dump folders only
// Recompress needs them only with the extra compression or Optimize for install, which go
// through an NSP (#92, #132)
// Combine with dump folders only: each becomes a NUP of its own, so the choice between a SuperNSP
// per game and one file with everything does not apply, and the template names each NUP
const onlyDumps = () => state.mode === "pack" && state.items.length > 0 && state.items.every(item => item.dump || isNup(item.path));
// Combine makes the dump folders, NUP and .nx files of the list into this format for emulators
const packNx = () => state.packFormat === "nx";
// what a NUP or .nx of the list becomes in Combine: the other format, or nothing when it is in the
// one chosen already
const emuTarget = path => /\.nx$/i.test(path) ? (packNx() ? "" : ".nup") : /\.nup$/i.test(path) ? (packNx() ? ".nx" : "") : "";
// the template names a file per game: a SuperNSP per game, or the NUP of each dump folder
const packEach = () => $("pack-games").checked || $("pack-emu").checked || onlyDumps();
// One NUP or .nx per game: of the NSP, NSZ, XCI and XCZ files given
const packEmu = () => $("pack-emu").checked && !onlyDumps();
const needsKeys = mode => (mode === "recompress" ? $("extra").checked || $("optimize").checked : mode !== "fat32") && !(state.items.length > 0 && state.items.every(item => isNup(item.path) || item.dump));

// the icon of each section: lines drawn on a grid of 24, in the color of the text
const icons = {
  compress: '<path d="M12 3v6m0 0-3-3m3 3 3-3M12 21v-6m0 0-3 3m3-3 3 3M5 12h14"/>',
  decompress: '<path d="M12 9V3m0 0-3 3m3-3 3 3M12 15v6m0 0-3-3m3 3 3-3M5 12h14"/>',
  recompress: '<path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v4h-4"/>',
  trim: '<circle cx="6" cy="7" r="2.5"/><circle cx="6" cy="17" r="2.5"/><path d="M8.2 8.4 20 18M8.2 15.6 20 6"/>',
  verify: '<path d="M12 3 4.5 6v6c0 4.3 3.2 7.7 7.5 9 4.3-1.3 7.5-4.7 7.5-9V6z"/><path d="m8.5 12 2.5 2.5 4.5-5"/>',
  convert: '<path d="M4 8h13m0 0-3-3m3 3-3 3M20 16H7m0 0 3-3m-3 3 3 3"/>',
  split: '<path d="M12 3v7m0 0-6 6v5m6-11 6 6v5"/>',
  // a folder with a file coming out
  extract: '<path d="M8 8.5H4.5A1.5 1.5 0 0 0 3 10v8a1.5 1.5 0 0 0 1.5 1.5h15A1.5 1.5 0 0 0 21 18v-8a1.5 1.5 0 0 0-1.5-1.5H16"/><path d="M12 15V4m0 0L9 7m3-3 3 3"/>',
  pack: '<path d="m3 7 9-4 9 4-9 4z"/><path d="M3 7v10l9 4 9-4V7M12 11v10"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.5"/>',
  fat32: '<path d="M7 3h7l4 4v14H7z"/><path d="M10 6v3m3-3v3"/>',
  rename: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="m14 6 4 4"/>',
  // the log of the works: a clock going back
  worklog: '<path d="M3.8 12a8.2 8.2 0 1 0 2.4-5.8"/><path d="M3.5 3.8v3.9h3.9"/><path d="M12 7.5V12l3 2"/>',
};
const icon = name => `<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">${icons[name] || ""}</svg>`;
// the color of the tile of an icon, by the group of its section
const tones = { groupSpace: "space", groupOrganize: "organize", groupCheck: "check" };
const tile = (name, group) => `<span class="tile tone-${tones[group] || "neutral"}">${icon(name)}</span>`;

const $ = id => document.getElementById(id);
// motion is left out when Windows asks for less of it
const calm = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;
// enter plays the animation of a class again on the elements given
function replay(className, ...elements) {
  for (const element of elements) {
    if (!element) continue;
    element.classList.remove(className);
    void element.offsetWidth;
    element.classList.add(className);
  }
}
// countUp shows a size growing to its value, in the text format gives
function countUp(element, bytes, format, html) {
  const put = text => { if (html) element.innerHTML = text; else element.textContent = text; };
  if (calm()) { put(format(bytes)); return; }
  const start = performance.now(), length = 900;
  const step = now => {
    const share = Math.min(1, (now - start) / length);
    put(format(bytes * (1 - Math.pow(1 - share, 3))));
    if (share < 1 && element.isConnected) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}
const app = () => window.go.main.App;
const state = {
  theme: "auto", mode: "compress", language: "en", items: [], rows: new Map(), busy: false, keys: "", output: "", dat: "",
  setup: null, sources: [], removed: new Set(), off: {}, paused: false, starting: false, lastRun: null, shutdownAt: 0, template: "", sort: { key: "", dir: 1 }, skipGames: {}, extractTemplate: "", extractMerged: false, leftDlc: new Set(), extractGames: [], dlcOpen: "", verifyLevel: "full", packFormat: "nup",
  // the newest version published of each title ID asked (null when the list does not know it),
  // and the day of the list of versions: null until it is read, "" when there is none
  published: new Map(), versionsDate: null,
  // the DLC of each game asked, by its title ID (null when the list of DLC does not know it), once
  // the lists are read (#160)
  dlc: new Map(), dlcReady: false,
  // the log of the works, the oldest first, its text file, the works open in it, and whether it
  // shows only the ones with problems (#69)
  worklog: [], worklogFile: "", worklogOpen: new Set(), worklogProblems: false,
  // the works a search opens by itself stay closed after Collapse all, until the search changes
  worklogFindClosed: false,
  // the places of NXPress in the Explorer (#87, #88), and the files it gave while the window was
  // open: the ones waiting for the work to end, when the last came, how many make the list, and
  // the list they took the place of, for Undo
  explorer: { menu: "", files: "", others: [] }, openedWaiting: [], openedAt: 0, openedCount: 0, openedBefore: null,
  // a new version installed from NXPress (#91): its step and bytes while it goes, what kept it
  // from installing it, the version installed, and whether the restart waits for the work
  installing: null, installError: "", installed: "", restartAfterWork: false,
  // the tools left out of the side menu in Settings (#140)
  hiddenTools: new Set(),
  // Compress: the folder what is left as it is goes to as its turn comes ("" : it stays), the
  // total of threads and the files at once changed while a work goes on, until a file starts
  // with them, and the threads each file at work holds of the total, by its path
  moveSkipped: "", livePending: null, threadsAtWork: new Map(),
  // where the originals go once their new files are checked (Settings › General): "trash", the
  // recycle bin, or "delete", for good
  removal: "trash",
  // the cover of a file that holds a game and its update (Settings › Appearance): "game", or
  // "update", the one of its newest update, which the console shows once it is installed (#158)
  cover: "game",
};

// load gives a value kept by the page, or fallback when there is none or it is not what valid
// expects (by default, a value of the kind of fallback): a value spoilt by hand or by another
// version must not stop the window
function load(name, fallback, valid = sameKind(fallback)) {
  try {
    const value = localStorage.getItem("nxpress." + name);
    if (value === null) return fallback;
    const parsed = JSON.parse(value);
    return valid(parsed) ? parsed : fallback;
  } catch { return fallback; }
}
function sameKind(fallback) {
  if (fallback === null) return () => true;
  if (Array.isArray(fallback)) return Array.isArray;
  if (typeof fallback === "object") return value => !!value && typeof value === "object" && !Array.isArray(value);
  return value => typeof value === typeof fallback;
}
// the checks of the values kept that hold more than one value
const isObject = value => !!value && typeof value === "object" && !Array.isArray(value);
const isLifetime = value => isObject(value) && Number.isFinite(value.bytes) && Number.isFinite(value.files);
const isReport = value => isObject(value) && Array.isArray(value.rows) && value.rows.every(row => isObject(row) && ["ok", "failed", "modified", "skipped", "cancelled"].includes(row.status));
const isPending = value => isObject(value) && modes.includes(value.mode) && isObject(value.request) && Array.isArray(value.request.files);
// the settings saved with a name, the ones that can be read
const savedPresets = () => load("presets", []).filter(preset => isObject(preset) && typeof preset.name === "string" && Number.isFinite(preset.level));
// the list as rows or as a grid of covers: each section keeps its own (#84); one not chosen yet
// shows the one chosen before for all of them
function viewOf(mode) {
  const view = load("views", {})[mode] || load("view", "list");
  return view === "grid" ? "grid" : "list";
}
function save(name, value) {
  try { localStorage.setItem("nxpress." + name, JSON.stringify(value)); } catch { }
}
// a text of the language chosen, else the English one
const t = key => (texts[state.language] && texts[state.language][key] !== undefined ? texts[state.language] : texts.en)[key];

function time(seconds) {
  if (seconds < 60) return seconds + " s";
  const m = Math.floor(seconds / 60), s = seconds % 60;
  return m < 60 ? `${m} min ${s} s` : `${Math.floor(m / 60)} h ${m % 60} min`;
}
// a size with the decimal mark of the language chosen (8,0 MB in Spanish)
const sizeFormats = {};
function size(bytes) {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes, unit = 0;
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++; }
  const digits = unit ? 1 : 0, key = state.language + digits;
  sizeFormats[key] = sizeFormats[key] || new Intl.NumberFormat(state.language, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false });
  return sizeFormats[key].format(value) + " " + units[unit];
}
// a day as the language writes it (21 oct 2026 in Spanish for 2026-10-21), "" for none
function day(date) {
  try { return date ? new Intl.DateTimeFormat(state.language, { dateStyle: "medium" }).format(new Date(date + "T00:00:00")) : ""; } catch { return date; }
}
// a path in a field cut at its start (direction: rtl) keeps its order with a mark of left to
// right at both ends: else "E:\Games" shows as "\Games:E" and brackets turn round
const ltr = path => "\u200E" + path + "\u200E";

// what to do about an error, by what it says
function adviceFor(error) {
  const text = error.toLowerCase();
  if (text.includes("changed by a tool")) return "adviceChanged";
  if (text.includes("not signed")) return "adviceUnsigned";
  if (/content id|hash|damaged|does not match|corrupt/.test(text)) return "adviceDamaged";
  if (/key|titlekek|title key|prod\.keys|rights id/.test(text)) return "adviceKeys";
  if (/no space|not enough space|disk full/.test(text)) return "adviceSpace";
  if (/access is denied|permission|in use|being used/.test(text)) return "adviceAccess";
  return "adviceGeneric";
}

// the word of a state: a check says Verified, and Corrupted when its hashes find the file damaged,
// as other tools say it (#55); a file that could not be checked (a key missing, unreadable) is not
// corrupted, and keeps Failed with its reason
const damaged = (status, error) => status === "failed" && !!error && error !== "cancelled" && adviceFor(error) === "adviceDamaged";
function stateWord(status, mode, isDamaged) {
  if (mode === "verify" && status === "ok") return t("verified");
  if (mode === "verify" && isDamaged) return t("corrupted");
  return t(status);
}

// a file whose original went to the recycle bin, by the note of NXPress: the space it saved is
// free only once the recycle bin is emptied
const inBin = row => /\bin the recycle bin\b/.test(row.note || "");

// the space saved since always, kept in the window: what every work that wrote files saved
// in the units the window shows sizes in (1 GB = 1024 MB), so they read round
const milestones = [100, 250, 500, 1024, 2048, 5120, 10240].map(gb => gb * 2 ** 30);
// a work of this window saved space: only then the empty list tells what NXPress has saved since
// always, not each time the window opens (#48)
let savedHere = false;
function keepSaved(bytes, files) {
  if (bytes <= 0) return;
  savedHere = true;
  const before = load("lifetime", { bytes: 0, files: 0 }, isLifetime);
  const after = { bytes: before.bytes + bytes, files: before.files + files };
  save("lifetime", after);
  // crossing a milestone is told once, with the bar of actions glowing
  const crossed = milestones.filter(mark => before.bytes < mark && after.bytes >= mark).pop();
  if (crossed) setTimeout(() => { showToast(t("milestone")(size(crossed))); replay("glow", document.querySelector(".actions")); }, 1600);
}
// the space saved since always, on the empty list once a work of this window saved some; it counts
// up the first time it shows
let lifetimeShown = false, lifetimeAt = 0;
function renderLifetime() {
  const kept = load("lifetime", { bytes: 0, files: 0 }, isLifetime);
  const element = $("lifetime");
  element.hidden = !(savedHere && kept.bytes > 0);
  if (element.hidden) return;
  if (!lifetimeShown && !$("empty").hidden) {
    lifetimeShown = true;
    lifetimeAt = performance.now();
    // the text is made of figures of this window only: it is drawn as HTML for its bold figure
    countUp(element, kept.bytes, bytes => t("lifetime")(size(bytes), kept.files), true);
  } else if (lifetimeShown && performance.now() - lifetimeAt > 1000) {
    element.innerHTML = t("lifetime")(size(kept.bytes), kept.files);
  }
}

// the speed of the work: the bytes done each second, for a line of the last minute and the time
// left; and the progress on the button of the taskbar
const speed = { samples: [], last: 0, at: 0, taskbarAt: 0 };
// workRows are the rows of the work running, by the start they wear: the files it was given
// (renamed ones too) and the ones a watch or a measure took; of a pack of one file only its new
// file, which tells the progress of all
function workRows() {
  const run = state.lastRun;
  if (!run) return [];
  const rows = [...state.rows.values()].filter(row => row.run === run.started);
  return onePack(run) ? rows.filter(row => row.item.result) : rows;
}
// rowShare is how far a file of the work is, from 0 to 1: a file in steps (the work, then the
// check of what it wrote) counts each step as its part, so it does not fall back at the check
function rowShare(row) {
  if (["ok", "failed", "modified", "skipped"].includes(row.status)) return 1;
  if (row.status !== "work" || !row.total) return 0;
  const share = Math.min(1, row.done / row.total);
  const steps = stepsOf(row);
  const index = steps.indexOf((row.step || "").split(" ")[0]);
  return steps.length > 1 && index >= 0 ? (index + share) / steps.length : share;
}
function workDone() {
  let done = 0, total = 0;
  for (const row of workRows()) {
    // a file weighs its size; the new file of a pack, the size of the files it is made of
    const bytes = (row.item.result ? state.lastRun.bytes : row.item.size) || row.total || 0;
    total += bytes;
    done += rowShare(row) * bytes;
  }
  return { done, total };
}
function trackSpeed() {
  const now = performance.now();
  const { done, total } = workDone();
  if (!speed.at) { speed.at = now; speed.last = done; }
  if (now - speed.at >= 1000) {
    const rate = Math.max(0, (done - speed.last) / ((now - speed.at) / 1000));
    speed.samples = [...speed.samples, rate].slice(-60);
    speed.at = now;
    speed.last = done;
  }
  if (now - speed.taskbarAt >= 700 || done >= total) {
    speed.taskbarAt = now;
    app().SetTaskbar(state.paused ? "paused" : "normal", done, total);
  }
  return { done, total };
}
function resetSpeed() {
  Object.assign(speed, { samples: [], last: 0, at: 0, taskbarAt: 0 });
}
function renderSpeed() {
  $("speed").hidden = !state.busy || speed.samples.length < 2;
  if ($("speed").hidden) return;
  const { done, total } = workDone();
  const samples = speed.samples;
  const top = Math.max(...samples, 1);
  const points = samples.map((value, i) => `${(i / (samples.length - 1)) * 120},${24 - (value / top) * 22 - 1}`);
  $("speed-line").setAttribute("d", "M" + points.join("L"));
  $("speed-area").setAttribute("d", "M0,24L" + points.join("L") + "L120,24Z");
  const recent = samples.slice(-5);
  const rate = recent.reduce((sum, value) => sum + value, 0) / recent.length;
  const left = rate > 0 ? (total - done) / rate : 0;
  $("speed-text").textContent = `${size(rate)}/s` + (left > 0 && !state.paused ? " · " + t("timeLeft")(time(Math.round(left))) : "");
}

// a card for a file in Info: its size beside the one as NSP or XCI, and what it works with
function renderCard(row) {
  row.tr.querySelector(".file-card")?.remove();
  const card = row.card;
  if (!card || state.mode !== "info") return;
  const element = document.createElement("div");
  element.className = "file-card";
  if (card.packages) {
    renderNupCard(element, card, row);
    element.append(reportButton(row));
    row.tr.querySelector(".note").after(element);
    return;
  }
  const whole = Math.max(card.decompressed || card.size, card.size);
  const share = whole ? card.size / whole : 1;
  const compressed = card.solid + card.blocks > 0;
  // NXDock installs every one, the extra compression of NXPress too (NCZSECT2 and NCZSECT3)
  const works = card.format ? { NXPress: 1, NXDock: 1, DBI: 0, Tinfoil: 0, Awoo: 0, CyberFoil: 0, Sphaira: 0, emulators: 0 }
    : card.solid > 0 ? { NXDock: 1, DBI: 1, Tinfoil: 1, Awoo: 1, CyberFoil: 1, Sphaira: 1, emulators: 0 }
    : card.blocks > 0 ? { NXDock: 1, DBI: 1, Tinfoil: 1, Awoo: 0, CyberFoil: 1, Sphaira: 1, emulators: 1 }
    : { NXDock: 1, DBI: 1, Tinfoil: 1, Awoo: 1, CyberFoil: 1, Sphaira: 1, emulators: 1 };
  element.innerHTML = `<div class="card-sizes"><span class="kind"></span><div class="card-bar"><div></div></div><small></small></div><div class="tags"></div>`;
  element.querySelector(".kind").textContent = card.kind;
  element.querySelector(".card-bar div").style.width = (share * 100).toFixed(1) + "%";
  element.querySelector("small").textContent = compressed ? t("cardAs")(size(card.size), size(whole), card.kind.startsWith("XC") ? "XCI" : "NSP") : size(card.size) + (card.trimmable > 0 ? " · " + t("cardTrim")(size(card.trimmable)) : "");
  for (const [name, yes] of Object.entries(works)) {
    const tag = document.createElement("i");
    tag.className = yes ? "yes" : "no";
    tag.textContent = name === "emulators" ? t("tagEmulators") : name;
    element.querySelector(".tags").append(tag);
  }
  // NCA rewritten by a tool: it needs sigpatches, and some installers may not take it
  if (card.unsignedNote) {
    const warning = document.createElement("p");
    warning.className = "warning";
    warning.textContent = noteText(card.unsignedNote).replace(/^./, (c) => c.toUpperCase()).replace("--rebuild", "‑‑rebuild");
    element.append(warning);
  }
  // a personalized ticket: the game may start only on the console it was dumped from
  if (card.personalNote) {
    const warning = document.createElement("p");
    warning.className = "warning";
    warning.textContent = noteText(card.personalNote).replace(/^./, (c) => c.toUpperCase());
    element.append(warning);
  }
  const facts = cardFacts(card);
  if (facts) element.append(facts);
  element.append(reportButton(row));
  row.tr.querySelector(".note").after(element);
}
