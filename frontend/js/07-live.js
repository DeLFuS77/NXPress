"use strict";

// paintLive shows, while a work goes on, its total of threads, files at once and order (the
// fields of Advanced), which NXPress takes from the next file on, the threads in use, and Low
// priority, which it takes at once; a change waits in a mark until a file starts with it (asked
// by ItsmeAJ on GBAtemp)
function paintLive() {
  const run = state.lastRun;
  const mode = run ? run.mode : "";
  const files = state.busy && liveFiles.includes(mode) && !(run.request && run.request.optimize);
  const shared = files && liveThreads.includes(mode);
  $("live").hidden = !state.busy || mode === "measure" || mode === "estimate";
  $("live-multi-field").hidden = !files;
  $("live-total-field").hidden = $("live-biggest-field").hidden = !shared;
  // a work resumed from a window before the total has none, until one is set
  $("live-use").hidden = !shared || !(run.request.totalThreads > 0 || state.threadsAtWork.size);
  const total = $("total-threads");
  $("live-total").textContent = total.value;
  $("live-total-down").disabled = +total.value <= 1;
  $("live-total-up").disabled = +total.value >= +total.max;
  $("live-multi").value = $("multi").value;
  $("live-biggest-first").checked = $("biggest-first").checked;
  $("live-low-priority").checked = $("low-priority").checked;
  paintThreadsInUse();
  const pending = state.livePending;
  $("live-pending").hidden = !pending || !files;
  if (pending) $("live-pending").textContent = t("livePending")(pending.total, filesText(pending.multi), pending.shared);
}
// paintThreadsInUse tells the threads of the total held by the files at work, as they start and
// end: one square for each thread, in blue while a file holds it. A total lowered while the work
// goes on can have more in use for a while, until files end.
function paintThreadsInUse() {
  const total = Math.max(1, +$("total-threads").value || 1);
  let used = 0;
  for (const threads of state.threadsAtWork.values()) used += threads;
  $("live-use-text").textContent = t("threadsInUse")(used, total);
  const strip = $("live-use-strip");
  const squares = Math.max(total, used);
  if (strip.childElementCount !== squares) strip.replaceChildren(...Array.from({ length: squares }, () => document.createElement("i")));
  strip.classList.toggle("dense", squares > 32);
  [...strip.children].forEach((square, i) => square.classList.toggle("on", i < used));
}
// paintThreads shows the threads a file at work took of the total: beside its name, and on its
// cover in the grid
function paintThreads(row) {
  const game = row.tr.querySelector(".game");
  let chip = game.querySelector(".threads-chip");
  if (!(row.threads > 0)) { chip?.remove(); return; }
  if (!chip) {
    chip = document.createElement("span");
    chip.className = "threads-chip";
    game.append(chip);
  }
  chip.textContent = t("fileThreads")(row.threads);
}
// liveChanged gives the work going on the total of threads, the files at once and the order set
// in the fields of Advanced, from the next file on: they are kept with the settings, so the next
// work takes them as they were left; the log tells the change once the clicks stop
let liveTimer = 0;
function liveChanged() {
  save("settings", settings());
  const total = +$("total-threads").value, multi = +$("multi").value;
  const shared = !!state.lastRun && liveThreads.includes(state.lastRun.mode);
  if (shared) app().SetLiveTotal(total, $("biggest-first").checked);
  // the threads of each file are left to the files at once, or with a total to its share
  app().SetLive(0, multi);
  state.livePending = { total, multi, shared };
  clearTimeout(liveTimer);
  liveTimer = setTimeout(() => addLog(t("liveChanged")(total, filesText(multi), shared)), 1200);
  paintLive();
}
// stepTotal moves the total of threads by step, a whole number between 1 and the processors of
// the computer (0 puts one typed within them), and tells whether it changed
function stepTotal(step) {
  const field = $("total-threads");
  const value = Math.max(1, Math.min(+field.max || 64, (Math.round(+field.value) || 1) + step));
  if (String(value) === field.value) return false;
  field.value = value;
  return true;
}
// setLowPriority puts NXPress below the other programs, or back, at once: also while it works
function setLowPriority(low) {
  $("low-priority").checked = $("live-low-priority").checked = low;
  save("settings", settings());
  app().SetLowPriority(low);
}
let warnTimer = 0;
function warnSoon() {
  clearTimeout(warnTimer);
  warnTimer = setTimeout(() => {
    const warnings = listWarnings();
    for (const row of state.rows.values()) {
      const warn = warnings.get(row) || "";
      if (warn !== (row.warn || "")) { row.warn = warn; paint(row); }
    }
  }, 100);
}

// the places of NXPress in the Explorer (#87, #88): each button adds what is not there, or there
// for another copy of NXPress, and takes away what is there for this one; green when it is
// there, orange when it needs a look
function paintExplorer() {
  const places = state.explorer;
  for (const [button, status, place] of [["explorer-menu", "menu-status", places.menu], ["explorer-files", "files-status", places.files]]) {
    $(button).textContent = place === "here" ? t("sendToOff") : place === "moved" ? t("explorerAgain") : t("sendToOn");
    $(status).textContent = place === "here" ? t("explorerAdded") : place === "moved" ? t("explorerMoved") : "";
    $(status).classList.toggle("ok", place === "here");
    $(status).classList.toggle("warn", place === "moved");
  }
  // the types another program still opens, which Windows lets only the user give to NXPress
  $("files-others").textContent = places.files === "here" && places.others.length ? t("explorerOthers")(places.others.join(", ")) : "";
  $("open-start-row").hidden = places.files !== "here";
  $("open-start").checked = load("openStart", false);
}
// the entries of the menu of the Explorer, by the names of the sections
const menuTexts = () => ({ verify: t("verify"), info: t("info"), compress: t("compress"), decompress: t("decompress"), pack: t("pack") });
const menuNames = () => Object.values(menuTexts()).join("|");
async function setExplorer(call, after) {
  try {
    state.explorer = await call();
    if (after) after();
  } catch (error) {
    setStatus(String(error));
    state.explorer = await app().ExplorerPlaces().catch(() => state.explorer);
  }
  render();
}

// files from the Explorer while the window is open: dropped on NXPress or sent to it, opened with
// a double click (#87) or from its menu (#88). They make a new list in their section, which Undo
// takes back; the ones that come within a few seconds join it, as the Explorer starts an NXPress
// for each file chosen. While a work goes on they wait for its end.
async function takeOpened() {
  let opened = [];
  try { opened = await app().TakeOpened(); } catch { return; }
  for (const files of opened) await receiveOpened(files);
}
async function receiveOpened(opened) {
  if (!opened.files.length) return;
  if (state.busy || state.starting) {
    state.openedWaiting.push(opened);
    showToast(t("openedLater")(state.openedWaiting.reduce((sum, waiting) => sum + waiting.files.length, 0)));
    return;
  }
  const section = modes.includes(opened.section) ? opened.section : state.mode;
  const now = Date.now();
  const joins = now - state.openedAt < 3000 && state.mode === section;
  state.openedAt = now;
  state.view = "";
  if (joins) {
    await refill(opened.files, false);
    state.openedCount += opened.files.length;
  } else {
    const before = { mode: state.mode, items: state.items.slice(), sources: state.sources.slice(), removed: [...state.removed] };
    state.mode = section;
    save("mode", section);
    await refill(opened.files, true);
    state.openedCount = opened.files.length;
    state.openedBefore = before.items.length ? before : null;
  }
  if (state.openedBefore) showToast(t("openedNew")(state.openedCount), () => {
    const before = state.openedBefore;
    state.openedBefore = null;
    clearList();
    state.mode = before.mode;
    save("mode", before.mode);
    addOrigins(before.sources);
    for (const path of before.removed) state.removed.add(path);
    for (const item of before.items) add(item);
    if (state.mode === "rename") previewNames();
    previewPacks();
    render();
  });
  render();
  if (opened.open && load("openStart", false)) startSoon();
}
// a double click starts checking by itself when asked (#87), once the files stop coming
let startTimer = 0;
function startSoon() {
  clearTimeout(startTimer);
  startTimer = setTimeout(() => {
    startTimer = 0;
    if (!state.busy && !state.starting && state.mode === "verify" && state.items.length) start();
    // a restart waited for this check: with none to do, it restarts now
    else if (state.restartAfterWork) restartUpdated();
  }, 1500);
}

function render() {
  // the column of the state shows once a file of the list has one, or while files are at work
  $("files").classList.toggle("no-state", !state.busy && ![...state.rows.values()].some(row => row.status));
  // the experimental options open by themselves when one of them is on
  if (["extra", "optimize"].some(id => $(id) && $(id).checked)) $("extra-options").open = true;
  paintOfficial();
  paintPicks();
  paintCheckFilter();
  warnSoon();
  document.documentElement.lang = state.language;
  // the question asked as the window closes with files at work, in this language too
  if (state.closeLanguage !== state.language) {
    state.closeLanguage = state.language;
    app().CloseTexts(t("closeAsk"), t("closeYes"), t("closeNo")).catch(() => { });
  }
  // the menu of the Explorer has the names of the page: written again in another language (#88)
  // and when a new version changes a name
  if (state.explorer.menu === "here" && load("menuNames", "") !== menuNames()) {
    save("menuNames", menuNames());
    app().RelabelExplorerMenu(menuTexts()).catch(() => { });
  }
  paintStatus();
  // the box that takes the originals away says where they go: the recycle bin, or for good
  const toBin = state.removal !== "delete";
  $("remove-text").dataset.t = toBin ? "removeTrash" : "remove";
  $("remove-dumps-hint").dataset.t = toBin ? "removeDumpsTrashHint" : "removeDumpsHint";
  // a text with one of its own for Recompress says that one there (#132)
  document.querySelectorAll("[data-t]").forEach(element => { element.textContent = t((state.mode === "recompress" && element.dataset.tRecompress) || element.dataset.t); });
  document.querySelectorAll("[data-t-title]").forEach(element => { element.title = t(element.dataset.tTitle); });
  // the name of a button that shows an icon, or no text on a narrow window
  document.querySelectorAll("[data-t-label]").forEach(element => { element.setAttribute("aria-label", t(element.dataset.tLabel)); });
  document.querySelectorAll("[data-t-placeholder]").forEach(element => { element.placeholder = t(element.dataset.tPlaceholder); });
  // the section chosen with the keyboard keeps the focus while the menu is drawn again
  const focused = $("modes").contains(document.activeElement) ? document.activeElement.dataset.mode : "";
  $("modes").innerHTML = "";
  for (const [group, members] of groups) {
    const shown = members.filter(mode => !state.hiddenTools.has(mode));
    if (!shown.length && group !== "groupCheck") continue;
    const title = document.createElement("div");
    title.className = "group";
    title.textContent = t(group);
    $("modes").append(title);
    for (const mode of shown) {
      const button = document.createElement("button");
      button.innerHTML = tile(mode, group) + "<span><b></b><small></small></span>";
      button.dataset.mode = mode;
      button.querySelector("b").textContent = t(mode);
      // the menu keeps its tiles only on a narrow window: the name shows on hover
      button.title = t(mode);
      button.querySelector("small").textContent = t("hint" + mode[0].toUpperCase() + mode.slice(1));
      // Combine and Split say what they do with NUP files too, on a line of its own (#141)
      const nup = t("hint" + mode[0].toUpperCase() + mode.slice(1) + "Nup");
      if (nup) {
        const line = document.createElement("small");
        line.textContent = nup;
        button.querySelector("small").after(line);
      }
      button.className = mode === state.mode && !state.view ? "on" : "";
      // the tile chosen pops; the menu is drawn again while it does, and the pop goes on where it was
      const since = performance.now() - (state.chosenAt || 0);
      if (mode === state.mode && !state.view && since < 300) { button.classList.add("chosen"); button.style.setProperty("--since", -since + "ms"); }
      button.onclick = () => {
        // while a work runs a section changes nothing, but it leaves the settings for the work
        if (state.busy) { if (state.view) { state.view = ""; render(); } return; }
        const changed = state.view || mode !== state.mode;
        // a section leaves the page of the settings
        if (state.view) { state.view = ""; render(); }
        if (changed) state.chosenAt = performance.now();
        setMode(mode);
        if (changed) { render(); replay("enter", document.querySelector("#work .page-head"), $("drop"), $("settings")); }
      };
      $("modes").append(button);
    }
    // the log of the works, with what checks them (#69): a page, not a section of files
    if (group === "groupCheck") {
      const button = document.createElement("button");
      button.innerHTML = tile("worklog", group) + "<span><b></b><small></small></span>";
      button.dataset.mode = "worklog";
      button.querySelector("b").textContent = t("worklog");
      button.title = t("worklog");
      button.querySelector("small").textContent = t("hintWorklog");
      button.className = state.view === "worklog" ? "on" : "";
      button.onclick = openWorklog;
      $("modes").append(button);
    }
  }
  if (focused) $("modes").querySelector(`[data-mode="${focused}"]`)?.focus({ preventScroll: true });
  // the log takes the place of the list of the section, and its settings the one of the options
  const worklog = state.view === "worklog";
  document.querySelectorAll("[data-for]").forEach(element => { element.hidden = worklog ? element.dataset.for !== "worklog" : !element.dataset.for.split(" ").includes(state.mode); });
  $("work").classList.toggle("worklog-view", worklog);
  if (worklog) paintWorklog();
  // the page of the settings takes the place of the section and its options
  const preferences = state.view === "preferences";
  $("work").hidden = preferences;
  // a section without options (Details) gives the room of their column to the list
  $("settings").hidden = preferences || ![...$("settings").children].some(block => !block.hidden);
  $("preferences").hidden = !preferences;
  $("open-preferences").classList.toggle("on", preferences);
  // with none, said in red, as the side menu says it (#146)
  $("keys-path").textContent = state.keys || t("keysNone");
  $("pref-no-keys").hidden = !!state.keys;
  $("keys-path").classList.toggle("bad", !state.keys);
  paintPublished();
  // the saves of Eden are looked at again each time Settings opens
  if (preferences && !eden.looked) app().EdenRefresh();
  eden.looked = preferences;
  paintEden();
  const page = worklog ? "worklog" : state.mode;
  $("title").textContent = t(page);
  // the section in the color of its group, its tile beside its title
  const group = worklog ? "groupCheck" : (groups.find(([, members]) => members.includes(state.mode)) || [""])[0];
  $("title-tile").className = `tile tone-${tones[group] || "neutral"}`;
  $("title-tile").innerHTML = icon(page);
  $("about").textContent = t("about" + page[0].toUpperCase() + page.slice(1));
  $("takes").innerHTML = "";
  for (const entry of (optimizing() ? takesOptimize : toCard() ? "NSP NSZ" : takesShown[state.mode]).split(" ")) {
    // "NSP/NSZ:takesUpdates": the kinds of file, and which of them it works on; ":takesDumps"
    // alone: what it takes besides files
    const [type, which] = entry.split(":");
    const tag = document.createElement("i");
    tag.textContent = which ? (type ? `${type} (${t(which)})` : t(which)) : type;
    $("takes").append(tag);
  }
  $("language-select").value = state.language;
  if (state.pendingCount) $("resume-text").textContent = t("resumeFound")(state.pendingCount);
  paintUpdate();
  for (const button of document.querySelectorAll("button[data-theme]")) button.classList.toggle("on", button.dataset.theme === state.theme);
  for (const button of document.querySelectorAll("button[data-removal]")) {
    const on = button.dataset.removal === state.removal;
    button.classList.toggle("on", on);
    button.setAttribute("aria-checked", on);
  }
  for (const button of document.querySelectorAll("button[data-cover]")) {
    const on = button.dataset.cover === state.cover;
    button.classList.toggle("on", on);
    button.setAttribute("aria-checked", on);
  }
  paintPalettes();
  paintToolChoices();
  // the list as rows, or as a grid of covers, as the section shown was left (#84)
  const view = viewOf(state.mode);
  $("files").classList.toggle("grid", view === "grid");
  for (const button of document.querySelectorAll("[data-view]")) { button.classList.toggle("on", button.dataset.view === view); button.setAttribute("aria-checked", button.dataset.view === view); }
  // what Verify checks: the button chosen, and a sentence for it
  for (const button of document.querySelectorAll("[data-verify-level]")) {
    const on = button.dataset.verifyLevel === state.verifyLevel;
    button.classList.toggle("on", on);
    button.setAttribute("aria-checked", on);
  }
  $("verify-level-hint").textContent = t({ full: "verifyFullHint", signature: "verifySignatureHint", both: "verifyBothHint" }[state.verifyLevel]);
  $("keys-banner").hidden = !!state.keys || !needsKeys(state.mode);
  // in the sections that take NUP files, the banner says they need no keys
  $("keys-nup").hidden = !["verify", "info", "rename"].includes(state.mode);
  $("toolbar").hidden = state.items.length === 0;
  applyListFind();
  // the list stays as it is while its files are at work, also from the keyboard
  for (const id of ["clear", "add-files", "add-folder", "empty-files", "empty-folder"]) $(id).disabled = state.busy;
  $("drop").classList.toggle("filled", state.items.length > 0);
  // the level falls in light (1 to 6), medium (7 to 14) or maximum (15 to 19)
  const level = +$("level").value;
  const band = level <= 6 ? "3" : level <= 14 ? "12" : "19";
  for (const button of document.querySelectorAll("[data-level]")) button.classList.toggle("on", button.dataset.level === band);
  // Delete originals deletes the files a work was given; the dump folders Combine packs, unless
  // the box under it asks for them too, and the NUP files Decompress unpacks stay as they are
  // (#79): the warning tells it for the list shown
  const kept = state.items.filter(item => state.mode === "pack" ? item.dump : state.mode === "decompress" && isNup(item.path)).length;
  const dumps = state.mode === "pack" && kept > 0;
  $("remove-dumps-option").hidden = !dumps || !$("remove").checked;
  // the format for emulators, when the list holds a dump folder, a NUP or a .nx
  $("nup-block").hidden = !(state.mode === "pack" && (packEmu() || state.items.some(item => item.dump || isNup(item.path))));
  for (const button of document.querySelectorAll("[data-pack-format]")) {
    const on = button.dataset.packFormat === state.packFormat;
    button.classList.toggle("on", on);
    button.setAttribute("aria-checked", on);
  }
  $("pack-format-hint").textContent = t(packNx() ? "emuNxHint" : "emuNupHint");
  $("nup-raw-big-field").hidden = packNx();
  const keptText = dumps ? ($("remove-dumps").checked ? (toBin ? "removeDumpsTrashGo" : "removeDumpsGo") : "removeKeepsDumps") : "removeKeepsNup";
  $("remove-warning").textContent = [(kept < state.items.length || !kept) && t(toBin ? "removeTrashWarning" : "removeWarning"), kept && t(keptText)].filter(Boolean).join(" ");
  // Extract keeps the originals always, and makes no recovery data
  $("remove-warning").hidden = !$("remove").checked || state.mode === "extract";
  $("par2-amount").hidden = !$("par2").checked || state.mode === "extract";
  // the folders a watch looks at (#77): the ones added with Add folder or dropped, not the files
  // added on their own
  const watched = state.sources.filter(path => !/\.(nsp|nsz|xci|xcz|nup|nx)$/i.test(path));
  $("watch-folders").textContent = watched.length ? t("watchFolders")(watched.length, watched.map(path => path.split(/[\\/]/).filter(Boolean).pop() || path).join(", ")) : t("watchNoFolders");
  $("watch-folders").title = watched.join("\n");
  $("watch-folders").hidden = !$("watch").checked;
  // the files that use the extra compression do not go with the installers above as they are; it
  // is for Compress only, where its box is
  $("extra-target-warning").hidden = !$("extra").checked || !["compress", "recompress"].includes(state.mode);
  // with the extra compression the game in sparse storage is compressed, and Optimize for install
  // takes the two together: the box has nothing to do then
  $("skip-sparse-updates").disabled = $("extra").checked || $("optimize").checked;
  // Optimize for install leaves the DLC as they are already, and moves nothing
  $("skip-dlc").disabled = $("choose-move-skipped").disabled = $("optimize").checked;
  $("move-skipped").textContent = state.moveSkipped ? ltr(state.moveSkipped) : t("moveSkippedNone");
  $("move-skipped").title = state.moveSkipped;
  $("move-skipped").classList.toggle("empty", !state.moveSkipped);
  $("reset-move-skipped").hidden = !state.moveSkipped;
  $("keys").textContent = t("keys")(state.keys);
  $("keys").title = state.keys;
  $("keys").className = "side-keys" + (state.keys ? "" : " bad");
  $("level-value").textContent = $("level").value;
  // the slider tells its level with the band it falls in
  $("level").setAttribute("aria-valuetext", `${level} · ${t({ 3: "light", 12: "medium", 19: "maximum" }[band])}`);
  $("level-hint").textContent = t("levelHint")(level);
  // what the level trades, as a picture: higher levels make smaller files, more slowly
  $("gauge-size").style.width = (100 - (level - 1) * 1.6) + "%";
  $("gauge-speed").style.width = Math.max(8, 100 - (level - 1) * 5.1) + "%";
  // one file with everything goes next to the files, in the folder of the first one
  const nextTo = t(state.mode === "pack" && !packEach() || state.mode === "extract" ? "nextToFiles" : "nextTo");
  $("output").textContent = state.output ? ltr(state.output) : nextTo;
  $("output").title = state.output;
  // a path is cut at its start, to show its end; the sentence shown when there is none is read whole
  $("output").classList.toggle("empty", !state.output);
  $("reset-output").hidden = !state.output;
  $("reset-output").title = nextTo;
  $("reset-output").setAttribute("aria-label", nextTo);
  // a SuperNSP per game, or one file with everything: both named by a template
  $("pack-kind").hidden = onlyDumps();
  $("pack-template-title").textContent = t(onlyDumps() || packEmu() ? (packNx() ? "nxTemplate" : "nupTemplate") : $("pack-games").checked ? "packTemplate" : "packOneName");
  $("pack-games-fields").hidden = !($("pack-games").checked || $("pack-emu").checked) || onlyDumps();
  for (const field of [$("template"), $("pack-template"), $("extract-template")]) if (field.offsetParent) fitTemplate(field);
  paintExtract();
  $("dat").textContent = state.dat ? ltr(state.dat) : t("noDat");
  $("dat").title = state.dat;
  $("dat").classList.toggle("empty", !state.dat);
  $("reset-dat").hidden = !state.dat;
  const watching = state.busy && state.lastRun && state.lastRun.watch;
  $("start").textContent = state.busy ? (watching ? t("stop") : t("cancel")) : t("start")(state.mode);
  $("start").className = "primary big" + (state.busy ? " stop" : "");
  // while a work starts (the space is looked at) its buttons wait for it
  $("start").disabled = !!state.starting || !state.busy && state.items.length === 0;
  $("estimate").disabled = state.busy || !!state.starting || state.items.length === 0;
  $("compare-levels").disabled = state.busy || !!state.starting || state.items.length === 0;
  // with no file it still answers, telling what it needs
  $("measure").disabled = state.busy || !!state.starting;
  // the computer is named as its system names it
  const system = (state.setup.platform || "").split("/")[0];
  $("measure").textContent = t(system === "darwin" ? "measureMac" : system === "windows" ? "measurePc" : "measureComputer");
  $("pause").hidden = !state.busy;
  paintLive();
  $("pause").textContent = state.paused ? t("resume") : t("pause");
  $("report").hidden = state.busy || !state.lastRun || ![...state.rows.values()].some(row => ["ok", "failed", "modified", "skipped"].includes(row.status));
  $("shutdown-option").hidden = watching || state.mode === "rename" || state.mode === "info";
  // hibernate only where the computer can, and forcing only to turn off: hibernating closes no
  // program (#62)
  const canHibernate = !!(state.setup && state.setup.hibernate);
  $("when-done-hibernate").hidden = !canHibernate;
  if (!canHibernate && $("when-done").value === "hibernate") $("when-done").value = "";
  $("shutdown-force-option").hidden = $("shutdown-option").hidden || $("when-done").value !== "off";
  $("shutdown-force-option").title = t("shutdownForceHint");
  $("explorer-group").hidden = !state.setup.sendTo;
  $("send-to").textContent = state.setup.sendToEnabled ? t("sendToOff") : t("sendToOn");
  paintExplorer();
  $("empty").hidden = state.items.length > 0;
  $("files").hidden = state.items.length === 0;
  document.body.classList.toggle("busy", state.busy);
  renderPresets();
  renderSound();
  summary();
  for (const row of state.rows.values()) paint(row);
  sortRows();
  refreshHelp();
}

// summary tells what the list holds, how far the work is, and what it saved.
function summary() {
  renderSpeed();
  renderLifetime();
  const rows = [...state.rows.values()];
  const text = $("summary-text");
  const bar = $("total-bar");
  text.textContent = "";
  bar.hidden = true;
  if (state.busy) {
    // the files of this work, not the ones done by a work before: all the list, the one file
    // verified alone, the files a watch finds; a pack of one file and a measure are one result
    const run = state.lastRun;
    const working = workRows();
    const count = onePack(run) || (run && run.mode === "measure") ? 1 : working.length;
    const ended = row => ["ok", "failed", "modified", "skipped"].includes(row.status);
    const done = Math.min(count, working.filter(ended).length);
    const share = Math.min(1, working.reduce((sum, row) => sum + rowShare(row), 0) / Math.max(1, count));
    text.textContent = (state.paused ? t("paused") + " · " : "") + t("working")(done, count, Math.floor(share * 100));
    if (state.lastRun && state.lastRun.watch) text.textContent = t("watching") + " · " + text.textContent;
    bar.hidden = false;
    bar.firstElementChild.style.width = (share * 100).toFixed(1) + "%";
    return;
  }
  if (!rows.length) {
    text.textContent = t("nothing");
    return;
  }
  const picked = pickedItems();
  text.textContent = t("selected")(picked.length, picked.reduce((sum, item) => sum + (item.size || 0), 0));
  // what went to the recycle bin is saved once it is emptied
  const saved = rows.reduce((sum, row) => sum + (row.status === "ok" && row.after > 0 && row.item.size > row.after && !inBin(row) ? row.item.size - row.after : 0), 0);
  if (saved > 0) {
    const tag = document.createElement("span");
    tag.className = "saved";
    tag.textContent = " · " + t("saved")(saved);
    text.append(tag);
    if (state.celebrate) countUp(tag, saved, bytes => " · " + t("saved")(bytes));
  }
  state.celebrate = false;
}

function setMode(mode) {
  if (state.busy || mode === state.mode) return;
  state.mode = mode;
  save("mode", mode);
  // the list is made again from all it came from, for the new mode: the files it does not take
  // leave, the ones it takes come, and the files taken out by hand stay out
  refill(state.sources.length ? state.sources : state.items.map(item => item.path), true, true);
  render();
}

// refill adds what the paths given hold for the mode, and keeps the paths as the origins of the
// list: the folders, to watch them, and all of them to fill the list again in another section.
// replace starts a new list; with sameOrigins it is the same list, for another section.
async function refill(paths, replace, sameOrigins) {
  const items = paths.length ? await app().Expand(paths, expandMode()) : [];
  if (replace && sameOrigins) clearRows();
  else if (replace) clearList();
  addOrigins(paths);
  if (!sameOrigins) tellNupElsewhere(paths);
  for (const item of items) if (!sameOrigins || !state.removed.has(item.path)) add(item);
  if (state.mode === "rename") previewNames();
  previewPacks();
  render();
}
function addOrigins(paths) {
  for (const path of paths) if (!state.sources.includes(path)) state.sources.push(path);
}

// clearRows empties the list; clearList also forgets where its files came from
function clearRows() {
  state.checkShown = "";
  state.items = [];
  state.rows.clear();
  state.lastRun = null;
  $("files").tBodies[0].innerHTML = "";
  clearLog();
  setStatus();
}
function clearList() {
  clearRows();
  state.sources = [];
  state.removed = new Set();
}

// add puts a file in the list; the new file of a pack (item.result) shows in it, but is no file
// to work on, so it stays out of the files a work is given
// ---- Combine and Split: which files of the list are worked on ----
// Each file has a box at its left there; all are chosen when they come. A file left out stays in
// the list and is not given to the work. Combine and Split keep their own choice, while NXPress is
// open (brought from the edition of QuickWick, PR #151).
const hasPicks = mode => mode === "pack" || mode === "split";
