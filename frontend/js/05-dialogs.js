"use strict";

function hideRowMenu() {
  const menu = $("row-menu");
  if (menu.hidden) return;
  const inside = menu.contains(document.activeElement);
  menu.hidden = true;
  if (inside) refocus(menuOpener);
  menuOpener = null;
}
// refocus gives the focus back to an element that had it, when it can still take it
function refocus(element) {
  if (element && element !== document.body && element.isConnected && !element.disabled && !element.closest("[hidden]")) element.focus({ preventScroll: true });
}
// openDialog opens a dialog over the window and, once closed, gives the focus back to what
// opened it (once the work it started has drawn the window again)
function openDialog(dialog, opener = document.activeElement) {
  if (dialog.open) return;
  dialog.addEventListener("close", () => setTimeout(() => refocus(opener)), { once: true });
  dialog.showModal();
}

// the name of a file to show: the one of its game when read, else its name without [ID][version]
function shownName(row) {
  if (row.game && row.game.name) return row.game.name;
  return row.item.name.replace(/(\s*\[[^\]]*\])+\s*$/, "").trim() || row.item.name;
}

// a notice at the bottom of the window, with Undo when there is something to undo
let toastTimer = 0;
let undoLast = null;
function showToast(text, undo) {
  // a notice waits for the dialog open (the card at the end of a work) to close, so it is not
  // shown under it, as the library app does
  const dialog = document.querySelector("dialog[open]");
  if (dialog) { dialog.addEventListener("close", () => showToast(text, undo), { once: true }); return; }
  clearTimeout(toastTimer);
  $("toast-text").textContent = text;
  $("toast-undo").hidden = !undo;
  undoLast = undo || null;
  $("toast").hidden = false;
  replay("enter", $("toast"));
  toastTimer = setTimeout(() => { $("toast").hidden = true; undoLast = null; }, undo ? 6000 : 2500);
}
// the files of a Rename get their names back, and their rows with them
async function undoRenames(pairs) {
  const back = await app().UndoRenames(pairs) || [];
  for (const pair of back) {
    const row = state.rows.get(pair.to);
    if (!row) continue;
    row.item.path = pair.from;
    row.item.name = pair.from.split(/[\\/]/).pop();
    row.output = "";
    row.status = "";
    state.rows.delete(pair.to);
    state.rows.set(pair.from, row);
    state.sources = state.sources.map(path => path === pair.to ? pair.from : path);
  }
  render();
  showToast(t("renamesUndone")(back.length, pairs.length - back.length));
}
function undo() {
  if (!undoLast || state.busy) return;
  const action = undoLast;
  undoLast = null;
  $("toast").hidden = true;
  action();
}
// files taken out of the list come back with Undo, where they were, and with where they came from
// (restore puts it back)
function takenOut(items, name, restore) {
  const kept = items.slice();
  showToast(kept.length === 1 ? t("toastRemoved")(name || kept[0].name) : t("toastCleared")(kept.length), () => {
    if (restore) restore();
    for (const item of kept) add(item);
    previewPacks();
    render();
  });
}

// the card at the end of a work that wrote files: what it saved, how long it took, and the
// files that saved the most
function showDone(event, status) {
  const writes = ["compress", "decompress", "recompress", "trim", "convert", "split", "extract", "pack", "fat32"];
  if (event.cancelled || !state.lastRun || !writes.includes(state.lastRun.mode)) return;
  const rows = [...state.rows.values()].filter(row => row.run === state.lastRun.started);
  if (!rows.length) return;
  const smaller = rows.filter(row => row.status === "ok" && row.after > 0 && row.item.size > row.after);
  // the originals in the recycle bin still take their room: what they save is told apart, as
  // saved once the recycle bin is emptied
  const savings = smaller.filter(row => !inBin(row))
    .map(row => ({ row, saved: row.item.size - row.after })).sort((a, b) => b.saved - a.saved);
  const saved = savings.reduce((sum, entry) => sum + entry.saved, 0);
  const held = smaller.filter(inBin).reduce((sum, row) => sum + row.item.size - row.after, 0);
  $("done-saved").hidden = saved === 0;
  if (saved > 0) countUp($("done-saved"), saved, bytes => t("saved")(bytes));
  $("done-bin").hidden = held === 0;
  $("done-bin").textContent = held > 0 ? t("doneInBin")(held) : "";
  $("done-stats").textContent = status;
  $("done-top-block").hidden = savings.length < 2;
  $("done-top").innerHTML = "";
  for (const { row, saved: amount } of savings.slice(0, 3)) {
    const item = document.createElement("li");
    item.innerHTML = `<span></span><b></b>`;
    item.querySelector("span").textContent = shownName(row);
    item.querySelector("b").textContent = size(amount);
    $("done-top").append(item);
  }
  const output = rows.find(row => row.output);
  $("done-folder").hidden = !output;
  $("done-folder").onclick = () => { if (output) app().ShowFile(output.output); };
  // the card wears the color of the game that saved the most; with nothing saved it stays
  // neutral, and red only when every file failed
  const best = savings.length ? savings[0].row : null;
  const tone = best && best.game && coverTone(best.game);
  const allFailed = rows.every(row => row.status === "failed");
  $("done-dialog").style.setProperty("--done-tone", saved + held > 0 ? tone || "var(--ok)" : allFailed ? "var(--bad)" : "var(--tone-neutral)");
  // after the third work that saved space, once and never again: a star on GitHub
  const works = load("worksSaved", 0) + (saved + held > 0 ? 1 : 0);
  save("worksSaved", works);
  $("done-star").hidden = works < 3 || load("starAsked", false);
  openDialog($("done-dialog"));
}

// the notes of the results, which come in English, in the language chosen
function noteText(note) {
  const own = texts[state.language] && texts[state.language].notes || {};
  const english = texts.en.notes || {};
  for (const [pattern, key] of noteRules) {
    const replacement = own[key] !== undefined ? own[key] : english[key];
    if (replacement !== undefined) note = note.replace(pattern, replacement);
  }
  return note;
}

// the line of state under the list, kept as what it says, a text of the window with its figures
// ({key, args, after}) or a note of NXPress, so it is said again in another language
let statusParts = [];
function setStatus(...parts) {
  statusParts = parts;
  paintStatus();
}
function addStatus(part) {
  statusParts.push(part);
  paintStatus();
}
function paintStatus() {
  $("status").textContent = statusParts.map(part => {
    if (typeof part === "string") return noteText(part);
    const text = t(part.key);
    return (typeof text === "function" ? text(...(part.args || [])) : text) + (part.after || "");
  }).filter(Boolean).join(" · ");
}
// onePack tells a work that writes one file with all the files given into a file chosen by
// name, as the window did before 1.3.0 (a work of then, resumed): its result is that file. One
// file with everything named by its template tells its files as a SuperNSP per game does
const onePack = run => !!run && run.mode === "pack" && !run.request.packGames && !!run.request.pack;

// stepsOf are the steps of a file in the work running, in their order: the work, then the check
// of what it wrote; a trimmed NSP is checked while it is written, so it has one step
function stepsOf(row) {
  const mode = (state.lastRun && state.lastRun.mode) || state.mode;
  // splitting and joining for FAT32 share their mode: the work is the one this file was doing
  if (row.step && !row.step.startsWith("Verifying")) row.work = row.step.split(" ")[0];
  const work = { compress: "Compressing", recompress: "Recompressing", fat32: row.work || "Splitting" }[mode];
  if (work) return [work, "Verifying"];
  // a dump folder is packed into a NUP or a .nx, then read back whole; a NUP or a .nx becomes the
  // other through a folder of its own
  if (mode === "pack" && row.item.dump) return ["Packaging", "Verifying"];
  if (mode === "pack" && isNup(row.item.path)) return emuTarget(row.item.path) ? ["Unpacking", "Packaging", "Verifying"] : [];
  if (mode === "trim" && /\.xc[iz]$/i.test(row.item.path)) return ["Trimming", "Verifying"];
  return [];
}

// the colour of a step, as in the library app: the check green, the work orange
function stepTone(step) {
  return step === "Verifying" ? "check" : "work";
}

function stepText(step) {
  const table = texts[state.language] && texts[state.language].steps || {};
  const [first, ...rest] = step.split(" ");
  return [table[first] || first, ...rest].join(" ");
}

// warnings of the list, from the games read: an update with a newer one beside it, a title given
// twice; in Combine and Extract also an update or a DLC without its game; in Combine, a DLC that needs a newer game
// than the list brings; and, with the versions published, a newer version out
function listWarnings() {
  const read = [...state.rows.values()].filter(row => !row.item.result && row.game && row.game.titleId);
  const games = new Map();
  for (const row of read) {
    const id = row.game.type === "BASE" ? row.game.titleId : row.game.gameId;
    if (!id) continue;
    if (!games.has(id)) games.set(id, { base: false, reach: -1 });
    const game = games.get(id);
    if (row.game.type === "BASE") game.base = true;
    if (row.game.type !== "DLC") game.reach = Math.max(game.reach, row.game.latest || 0);
  }
  const warnings = new Map();
  // in Rename a title given twice matters when both files would get the same name: the same
  // version, with the same extension and in the same folder (an NSP and its NSZ do not clash)
  const extension = row => (row.item.path.match(/\.\w+$/) || [""])[0].toLowerCase();
  const folder = row => row.item.path.replace(/[\\/][^\\/]*$/, "").toLowerCase();
  const twice = (row, other) => other.game.version === row.game.version && (state.mode !== "rename" || extension(other) === extension(row) && folder(other) === folder(row));
  // in Rename, with any template: a file whose new name another file of its folder would end
  // with too (renamed or not); NXPress then leaves it as it is
  if (state.mode === "rename") {
    const rows = [...state.rows.values()].filter(row => !row.item.result);
    const final = row => folder(row) + "/" + (row.preview || row.item.name).toLowerCase();
    const count = new Map();
    for (const row of rows) count.set(final(row), (count.get(final(row)) || 0) + 1);
    for (const row of rows) if (row.preview && row.preview !== row.item.name && count.get(final(row)) > 1) warnings.set(row, t("warnSameName"));
  }
  for (const row of read) {
    if (warnings.has(row)) continue;
    const same = read.filter(other => other !== row && other.game.titleId === row.game.titleId && other.game.type === row.game.type);
    const newer = row.game.type === "UPD" ? same.filter(other => other.game.version > row.game.version).sort((a, b) => b.game.version - a.game.version)[0] : null;
    const game = games.get(row.game.type === "BASE" ? row.game.titleId : row.game.gameId);
    if (newer) warnings.set(row, t("warnNewer")(newer.game.versionTxt || "v" + newer.game.version));
    else if (same.some(other => twice(row, other))) warnings.set(row, t("warnTwice"));
    else if (["pack", "extract"].includes(state.mode) && row.game.type !== "BASE" && row.game.titles === 1 && game && !game.base) warnings.set(row, t("warnNoGame"));
    else if (state.mode === "pack" && row.game.type === "DLC" && row.game.needsGame > 0 && game && game.base && game.reach < row.game.needsGame) warnings.set(row, t("warnNeedsGame")(row.game.needsGame, game.reach));
  }
  publishedWarnings(read, warnings);
  dlcWarnings(read, warnings);
  return warnings;
}
// the title ID the versions of a file are published under: the one of its game for an update,
// its own for a game or a DLC
const publishedId = game => game.type === "UPD" ? game.gameId : game.titleId;
// a newer version published than the list brings: told on the newest file of the game (or of the
// DLC), as "you have" its version (v0 for a game without its update), and not on the older ones,
// which have the warning of the newer one in the list already. Each row keeps what is known, for
// its card.
function publishedWarnings(read, warnings) {
  for (const row of state.rows.values()) row.online = null;
  if (!$("published").checked || !state.versionsDate) return;
  const unknown = [...new Set(read.map(row => publishedId(row.game)).filter(id => id && !state.published.has(id)))];
  if (unknown.length) askPublished(unknown);
  const reach = new Map();
  for (const row of read) {
    const id = publishedId(row.game);
    if (id) reach.set(id, Math.max(reach.has(id) ? reach.get(id) : -1, row.game.latest || 0));
  }
  for (const row of read) {
    const id = publishedId(row.game), newest = id && state.published.get(id);
    if (!newest) continue;
    const have = reach.get(id);
    row.online = { version: newest.version, date: newest.date, reach: have };
    if (!warnings.has(row) && newest.version > have && (row.game.latest || 0) === have) warnings.set(row, t("warnPublished")(newest.version, day(newest.date), have));
  }
}
// asks once for the newest versions published of title IDs, and tells the warnings again once known
function askPublished(ids) {
  for (const id of ids) state.published.set(id, undefined);
  app().Published(ids).then(found => {
    for (const id of ids) state.published.set(id, found[id] || null);
    warnSoon();
  }).catch(() => { for (const id of ids) state.published.delete(id); });
}
// The DLC of the games of the list that are not in it (#160), from the list of the DLC of each
// game: told on the file with the game (the first of the list), after its other warning, and
// kept with it for its card. The list holds the DLC of its files of a DLC and the ones inside a
// SuperNSP, a SuperXCI, a NUP or a dump folder. A DLC without its game, a demo, and a game the
// list of DLC does not know (most games of the Switch 2 alone) tell nothing: not knowing them is
// not having them all.
function dlcWarnings(read, warnings) {
  for (const row of state.rows.values()) row.dlc = null;
  if (!$("published").checked || !state.dlcReady) return;
  const games = new Map(), have = new Set();
  for (const row of read) {
    const game = row.game;
    if (game.type === "BASE" && !game.demo && !games.has(game.titleId)) games.set(game.titleId, row);
    for (const id of game.type === "DLC" ? [game.titleId, ...(game.dlcIds || [])] : game.dlcIds || []) have.add(id.toUpperCase());
  }
  const unknown = [...games.keys()].filter(id => !state.dlc.has(id));
  if (unknown.length) askDLC(unknown);
  for (const [id, row] of games) {
    const known = state.dlc.get(id);
    if (!known) continue;
    row.dlc = missingDLC(known, have);
    if (!row.dlc.missing.length) continue;
    const text = t("warnDlc")(row.dlc.missing.length, row.dlc.total);
    warnings.set(row, warnings.has(row) ? warnings.get(row) + " · " + text : text);
  }
}
// of the DLC of a game out today, how many the list holds and the ones not in it; and the ones
// that come out later, which do not count yet
function missingDLC(known, have) {
  const missing = known.out.filter(dlc => !have.has(dlc.id));
  return { total: known.out.length, have: known.out.length - missing.length, missing, soon: known.soon || [] };
}
// asks once for the DLC of games, and tells the warnings again once known
function askDLC(ids) {
  for (const id of ids) state.dlc.set(id, undefined);
  app().PublishedDLC(ids).then(found => {
    for (const id of ids) state.dlc.set(id, found[id] || null);
    warnSoon();
    // the boxes of the DLC of Extract take their names
    if (state.mode === "extract" && state.dlcOpen) drawPlan();
  }).catch(() => { for (const id of ids) state.dlc.delete(id); });
}
// the name of a DLC without the name of its game before it, as titledb writes many of them
// ("Star Courier – Comet Pack" is "Comet Pack"), or that it has none
function dlcName(item, game) {
  if (!item.name) return t("popDlcNoName")(item.id);
  const name = (game && game.name || "").trim();
  // the name of the game, then a mark between the two: "Star Couriers" is not Star Courier
  const after = item.name.slice(name.length);
  if (name && item.name.toLowerCase().startsWith(name.toLowerCase()) && /^[\s:\-–—|~]/.test(after)) {
    const rest = after.replace(/^[\s:\-–—|~]+/, "");
    if (rest) return rest;
  }
  return item.name;
}
// the versions published of each game, when the setting allows it: downloaded once a day at most,
// else the copy kept, with nothing said when there is no connection (see published.go); the DLC
// of each game come with them
async function loadVersions() {
  if (!$("published").checked) return;
  const date = await app().LoadVersions().catch(() => "");
  if (!$("published").checked) return;
  state.versionsDate = date;
  state.published.clear();
  state.dlc.clear();
  state.dlcReady = true;
  paintPublished();
  warnSoon();
}
// the day of the list of versions under its setting, or that there is none yet
function paintPublished() {
  const date = $("published").checked ? state.versionsDate : null;
  $("published-status").textContent = date === null ? "" : date ? t("publishedOf")(day(date)) : t("publishedNone");
}

// The saves of Eden kept in step with Switch Library Manager Web while NXPress is open (Settings,
// see eden.go): NXPress tells their status as it changes; the page finds and pairs the library,
// chooses the folder and the profiles, and the save of a conflict. found: the libraries found on
// the network (null before a search); said: what the last action of each part answered.
const eden = { status: null, found: null, searching: false, said: {}, looked: false, profiles: "", conflicts: "" };
// a time as long ago, as the language says it (5 min ago)
function edenAgo(seconds) {
  const gone = Math.max(0, Date.now() / 1000 - seconds);
  try {
    const format = new Intl.RelativeTimeFormat(state.language, { numeric: "auto", style: "short" });
    if (gone < 60) return format.format(-Math.round(gone), "second");
    if (gone < 3600) return format.format(-Math.round(gone / 60), "minute");
    if (gone < 86400) return format.format(-Math.round(gone / 3600), "hour");
    return format.format(-Math.round(gone / 86400), "day");
  } catch { return time(Math.round(gone)); }
}
