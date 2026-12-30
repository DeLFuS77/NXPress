"use strict";

// the fields of a template, one to a row: what each writes, an example, and its name as Switch
// Library Manager writes it (#43); the ones of the folders of Extract alone end in true. The rows are
// made once; their texts follow the language.
const templateFields = [
  ["{name}", "{TITLE_NAME}", "fieldName", "Moonlit Orchard"],
  ["{id}", "{TITLE_ID}", "fieldId", "0100A1B2C3D40000"],
  ["{version}", "{VERSION}", "fieldVersion", "131072"],
  ["{version_txt}", "{VERSION_TXT}", "fieldVersionTxt", "1.0.5"],
  ["{type}", "{TYPE}", "fieldType", "BASE · UPD · DLC"],
  ["{titles}", "", "fieldTitles", "4"],
  ["{contents}", "{PACKAGE_CONTENTS}", "fieldContents", "1G+1U+2D"],
  ["{size_gb}", "{SIZE_GB}", "fieldSizeGb", "2.7GB"],
  ["{size_mb}", "{SIZE_MB}", "fieldSizeMb", "2650MB"],
  ["{dlc_number}", "{DLC_NUMBER}", "fieldDlcNumber", "1"],
  ["{language}", "{LANGUAGE}", "fieldLanguage", "En,Ja,Fr,De"],
  ["{region}", "{REGION}", "fieldRegion", "World · Japan"],
  ["{modified}", "{MODIFIED}", "fieldModified", "Modified"],
  ["{experimental}", "", "fieldExperimental", "NCZSECT2"],
  ["{layout}", "", "fieldLayout", "Merged · Split", true],
];
const fieldsOf = extract => templateFields.filter(([, , , , extractOnly]) => extract || !extractOnly);
function fillFields() {
  for (const table of document.querySelectorAll("table.fields")) {
    table.innerHTML = `<thead><tr><th data-t="fieldsField"></th><th data-t="fieldsWrites"></th></tr></thead><tbody></tbody>`;
    for (const [field, upper, key, example] of fieldsOf("extract" in table.dataset)) {
      const tr = document.createElement("tr");
      tr.innerHTML = `<td><code></code><small></small></td><td><span></span><small class="example"></small></td>`;
      tr.querySelector("code").textContent = field;
      // it may go on below after a "_" (see table.fields wbr)
      tr.querySelector("td small").innerHTML = upper.replaceAll("_", "_<wbr>");
      tr.querySelector("span").dataset.t = key;
      tr.querySelector(".example").textContent = example;
      table.tBodies[0].append(tr);
    }
  }
}

// the new names of the files, for the template written
let previewTimer = 0;
function previewNames() {
  clearTimeout(previewTimer);
  previewTimer = setTimeout(async () => {
    const paths = state.items.map(item => item.path);
    if (!paths.length || !state.keys) return;
    const names = await app().NewNames(paths, state.template, $("keep-named").checked);
    paths.forEach((path, i) => { const row = state.rows.get(path); if (row) { row.preview = names[i]; paint(row); } });
    // two files that would get the same name are told before anything is renamed
    warnSoon();
  }, 300);
}

function settings() {
  return {
    level: +$("level").value, block: $("target-block").checked,
    // the threads of the whole work, shared among its files, the most files at once (0: Auto) and
    // the biggest files first; the threads of each file are left to them
    totalThreads: Math.max(1, Math.round(+$("total-threads").value) || 1), multi: +$("multi").value, biggestFirst: $("biggest-first").checked,
    overwrite: $("overwrite").checked, removeSource: $("remove").checked, removeDumps: $("remove-dumps").checked, output: state.output, dat: state.dat, verifyLevel: state.verifyLevel,
    nupRawBig: $("nup-raw-big").checked, packNx: state.packFormat === "nx",
    watch: $("watch").checked, noCache: $("no-cache").checked, template: state.template, keepNamed: $("keep-named").checked,
    packGames: $("pack-games").checked, packEmu: $("pack-emu").checked, packTemplate: state.packTemplate, extractTemplate: state.extractTemplate, extractParts: extractParts(),
    // Convert: NSP and NSZ into game cards instead of game cards into NSP and NSZ (#127)
    toCard: $("convert-to-card").checked,
    lowPriority: $("low-priority").checked,
    // recovery data (.par2) for the percent chosen of each new file, and Verify repairing with it
    par2: $("par2").checked ? +$("par2-percent").value : 0, par2Percent: +$("par2-percent").value,
    repair: $("repair").checked,
    // one box for the two experimental formats: each file gets the one it needs, or none
    sparse: $("extra").checked, archive: $("extra").checked,
    // Optimize for install, in Compress and Recompress
    optimize: $("optimize").checked,
    // the update of a game in sparse storage left as it is with it, in Compress and Recompress
    skipSparseUpdates: $("skip-sparse-updates").checked,
    // Compress and Recompress: the DLC left as they are, and the folder what is left goes to as
    // its turn comes
    skipDlc: $("skip-dlc").checked, moveSkipped: state.moveSkipped,
    // Compress and Recompress: a file a tool changed left as it is (#171)
    skipModified: $("skip-modified").checked,
  };
}

// Compress or Recompress with Optimize for install on: the games with their updates, into one NSZ
// each
const optimizing = () => ["compress", "recompress"].includes(state.mode) && $("optimize").checked;
// Convert from NSP and NSZ into game cards
const toCard = () => state.mode === "convert" && $("convert-to-card").checked;
// the files the list takes: Optimize for install takes NSZ and XCZ too, and Convert into game
// cards NSP and NSZ
const expandMode = () => (optimizing() ? "optimize" : toCard() ? "tocard" : state.mode);

// presets: the settings of a compression kept with a name
// the presets of NXPress take the threads a new window starts with: the usable processors in
// total, the files at once left to them, and the biggest first
const defaultThreads = () => ({ totalThreads: state.setup.threads, multi: 0, biggestFirst: true });
const builtinPresets = () => [
  { name: t("presetInstallers"), level: 18, block: false, builtin: true },
  { name: t("presetEmulators"), level: 18, block: true, builtin: true },
  { name: t("presetFast"), level: 3, block: false, builtin: true },
  // the smallest files: the highest level, for installers, and with the extra compression too,
  // which asks first, as its box does (#125)
  { name: t("presetMax"), level: 19, block: false, builtin: true, extra: false },
  { name: t("presetMaxExtra"), level: 19, block: false, builtin: true, extra: true },
];
// threadsOf gives the threads kept in saved settings or a preset: the total, the most files at
// once (0: Auto) and the order, within what this computer offers. Kept before there was a total,
// they held the threads of each file and the files at once: their product is the total, more than
// one file at once stays the most at work, one file at once (the default then) becomes Auto, so
// the threads are shared among the files, and the biggest go first. Null when they hold no threads.
function threadsOf(kept) {
  const cpus = +$("total-threads").max || 64;
  const whole = value => Number.isInteger(value) && value > 0 ? value : 0;
  const multi = Math.min(mostFilesAtOnce, whole(kept.multi));
  if (whole(kept.totalThreads)) return { totalThreads: Math.min(cpus, kept.totalThreads), multi, biggestFirst: kept.biggestFirst !== false };
  if (whole(kept.threads)) return { totalThreads: Math.min(cpus, kept.threads * Math.max(1, multi)), multi: multi > 1 ? multi : 0, biggestFirst: true };
  return null;
}
// setThreads puts threads (see threadsOf) in the fields of Advanced
function setThreads(threads) {
  $("total-threads").value = threads.totalThreads;
  $("multi").value = String(threads.multi);
  $("biggest-first").checked = threads.biggestFirst;
}
// the preset chosen is kept by what it is, not by its place in the list, which changes when one
// is deleted: "builtin:<n>" for the ones of NXPress (their names follow the language), its name
// for the others
function presetKey(all, index) {
  const preset = all[index];
  return !preset ? "" : preset.builtin ? "builtin:" + index : preset.name;
}

// a template field is as tall as its text, which wraps; a new line is no part of a name
function fitTemplate(field) {
  if (/[\r\n]/.test(field.value)) field.value = field.value.replace(/\s*[\r\n]+\s*/g, " ");
  field.style.height = "auto";
  field.style.height = field.scrollHeight + 2 + "px";
}

function renderPresets() {
  const select = $("preset");
  const all = [...builtinPresets(), ...savedPresets()];
  // when NXPress opens, the preset last chosen is shown again
  let chosen = select.value;
  if (state.restorePreset !== undefined) {
    chosen = String(all.findIndex((preset, i) => presetKey(all, i) === state.restorePreset));
    delete state.restorePreset;
  }
  select.innerHTML = "";
  const none = new Option(t("presetNone"), "");
  select.append(none);
  all.forEach((preset, i) => select.append(new Option(preset.name, String(i))));
  select.value = chosen === "-1" ? "" : chosen;
  $("preset-delete").hidden = !select.value || all[+select.value].builtin;
  $("preset-name").placeholder = t("presetName");
  save("preset", select.value === "" ? "" : presetKey(all, +select.value));
  paintPresetName();
}
// the name typed for saved settings (#93): new, the name of saved settings, which Save replaces,
// or one of the settings of NXPress, which is not taken; told without telling capitals apart
function presetNameState() {
  const name = $("preset-name").value.trim().toLowerCase();
  if (!name) return { kind: "" };
  if (builtinPresets().some(preset => preset.name.toLowerCase() === name)) return { kind: "builtin" };
  const index = savedPresets().findIndex(preset => preset.name.toLowerCase() === name);
  return index >= 0 ? { kind: "replace", index } : { kind: "new" };
}
// Save becomes Replace, in orange, while the name is in use, and a line under it tells why
function paintPresetName() {
  const { kind } = presetNameState();
  $("preset-save").textContent = t(kind === "replace" ? "presetReplace" : "presetSave");
  $("preset-save").classList.toggle("replace", kind === "replace");
  $("preset-save").disabled = kind === "builtin";
  $("preset-warning").textContent = kind === "replace" ? t("presetExists")($("preset-name").value.trim()) : kind === "builtin" ? t("presetBuiltin") : "";
  $("preset-warning").hidden = !$("preset-warning").textContent;
}
function applyPreset() {
  const preset = [...builtinPresets(), ...savedPresets()][+$("preset").value];
  if (!preset) return;
  $("level").value = preset.level;
  $(preset.block ? "target-block" : "target-solid").checked = true;
  // the threads of a preset saved before there was a total become one (see threadsOf)
  const threads = threadsOf(preset);
  if (threads) setThreads(threads);
  // the presets of NXPress say whether the extra compression goes with them: turned on, it asks
  // first, and stays off if that is not accepted
  if (preset.extra === false && $("extra").checked) $("extra").checked = false;
  if (preset.extra === true && !$("extra").checked) {
    $("extra").checked = true;
    $("extra").onchange();
    return;
  }
  save("settings", settings());
  render();
}

async function start(mode, extra) {
  // a work is starting: a second press waits for it instead of asking for another
  if (state.starting) return;
  if (state.busy) { app().Cancel(); return; }
  mode = typeof mode === "string" ? mode : state.mode;
  // the work shows on its page, with what it needs or what it does: the settings give way to it
  if (state.view) { state.view = ""; render(); }
  // what the work needs is told by its own mode: Verify only this, in a section that needs no
  // keys, still needs them
  if (!state.keys && needsKeys(mode)) { setStatus({ key: "needKeys" }); return; }
  if (!state.items.length) { setStatus({ key: mode === "measure" ? "measureNeedsGame" : "needFiles" }); return; }
  const chosen = settings();
  save("settings", chosen);
  const watches = chosen.watch && ["compress", "decompress", "recompress", "trim", "verify"].includes(mode);
  // a watch looks at the folders added; the files alone are taken too
  let files = watches ? [...new Set([...state.sources, ...state.items.map(item => item.path)])] : state.items.map(item => item.path);
  // the measure takes the first game it can compress among the NSP and XCI of the list; the
  // one it takes shows its progress, the others keep their state
  const measuring = mode === "measure";
  if (measuring) {
    files = state.items.filter(item => /\.(nsp|xci)$/i.test(item.path)).map(item => item.path);
    if (!files.length) { setStatus({ key: "measureNeedsGame" }); return; }
  }
  // the files left out in Combine and Split are not given to the work
  if (hasPicks(mode)) {
    files = files.filter(path => !offOf(mode).has(path));
    if (!files.length) { setStatus({ key: "pickNone" }); return; }
  }
  if (mode === "extract" && !$("extract-none").hidden) { setStatus({ key: "extractNone" }); return; }
  // origins: the folders dropped or chosen, which a pack of their files goes next to (#45)
  // the image chosen in Combine for each dump folder, which its NUP takes instead of titledb's
  const nupIcons = {};
  const nupIconCrops = {};
  if (mode === "pack") for (const item of state.items) if (item.dump && item.cover) {
    nupIcons[item.path] = item.cover.path;
    if (item.cover.crop) nupIconCrops[item.path] = item.cover.crop;
  }
  // what to take out of each NUP in Split (#138)
  const splitParts = {};
  if (mode === "split") for (const item of state.items) if (item.splitParts && /\.nup$/i.test(item.path)) splitParts[item.path] = item.splitParts;
  const request = { mode, files, ...chosen, watch: watches, levels: false, skipGames: [...skipOf(mode)], origins: state.sources, published: $("published").checked, nupIcons, nupIconCrops, splitParts, trash: state.removal !== "delete", noTrash: "", ...(extra || {}) };
  // only the works that compress share a total of threads, the biggest first; the others take
  // the files at once alone, Auto being one at a time
  if (!sharesThreads(mode)) Object.assign(request, { totalThreads: 0, biggestFirst: false });
  // dump folders only: each NUP is named by the template, whichever way of Combine was left chosen
  if (mode === "pack" && onlyDumps()) request.packGames = true, request.packEmu = false;
  files = request.files;
  // Verify only this asks for no watch, whatever the box says
  const watch = !!request.watch;
  // a new work keeps the computer on: the count of the turning off asked by the work before stops
  if (state.shutdownAt) keepOn();
  // while the space is looked at, the work is starting: its buttons wait (the one pressed gets
  // the focus back after the dialog of the space)
  const opener = document.activeElement;
  state.starting = true;
  render();
  let allowed = false;
  try { allowed = await spaceAllows(request, opener) && await binAllows(request, opener); } finally { state.starting = false; }
  // the button pressed lost the focus while it waited: it gets it back
  if (!allowed) { render(); refocus(opener); return; }
  // the work is marked as running before NXPress is asked to start it, as its first events (and
  // the end of a quick one) can come before the answer; what changes is put back if it does not
  // start, so another work still running keeps its rows
  const before = { lastRun: state.lastRun, paused: state.paused, pending: load("pending", null, isPending), rows: [] };
  // the rows of the work wear its start, to count them and only them
  const started = Date.now();
  const fresh = { status: "waiting", step: "", done: 0, total: 0, note: "", output: "", error: "", after: 0, run: started };
  for (const row of state.rows.values()) if (!measuring && (files.includes(row.item.path) || watch)) {
    before.rows.push([row, Object.fromEntries(Object.keys(fresh).map(key => [key, row[key]]))]);
    Object.assign(row, fresh);
  }
  clearLog();
  setStatus();
  resetSpeed();
  state.busy = true;
  state.paused = false;
  state.threadsAtWork.clear();
  // bytes: the size of the files given, which the new file of a pack weighs in the progress
  const bytes = state.items.filter(item => files.includes(item.path)).reduce((sum, item) => sum + (item.size || 0), 0);
  state.lastRun = { mode, request, started, watch, skipped: 0, bytes };
  // the files left are kept, to go on with them after a close
  if (!watch && ["compress", "decompress", "recompress", "trim", "convert", "fat32"].includes(mode)) save("pending", { mode, request });
  app().SetTaskbar("normal", 0, 1);
  render();
  if (document.activeElement === document.body) refocus(opener);
  try {
    await app().Start(request);
    // a new pack shows its own new file: the one of a pack before leaves the list
    if (mode === "pack") for (const row of [...state.rows.values()]) if (row.item.result && row.run !== started) { row.tr.remove(); state.rows.delete(row.item.path); }
  } catch (error) {
    state.busy = false;
    state.paused = before.paused;
    state.lastRun = before.lastRun;
    save("pending", before.pending);
    for (const [row, fields] of before.rows) Object.assign(row, fields);
    app().SetTaskbar("none", 0, 0);
    setStatus(String(error));
  }
  render();
}

// spaceAllows tells, before anything is written, the drives where the new files may not fit,
// and starts only when asked to; a file that fills its drive fails, and its original stays
function spaceAllows(request, opener) {
  return app().SpaceCheck(request).then(short => {
    if (!short || !short.length) return true;
    const list = $("space-list");
    list.innerHTML = "";
    for (const drive of short) {
      const item = document.createElement("li");
      item.innerHTML = `<b></b><span></span>`;
      item.querySelector("b").textContent = drive.folder;
      item.querySelector("span").textContent = t("spaceLine")(size(drive.need), size(drive.free));
      list.append(item);
    }
    return new Promise(resolve => {
      $("space-start").onclick = () => { resolve(true); $("space-dialog").close(); };
      $("space-dialog").onclose = () => resolve(false);
      openDialog($("space-dialog"), opener);
    });
  }).catch(() => true);
}

// binAllows tells, before anything is written, the originals the work would send to the recycle
// bin that cannot go there (their drive has none, or they do not fit in it), by drive, and asks
// whether to keep them or delete them for good; Escape starts nothing. The command line never
// asks: it keeps them.
const takesOriginals = ["compress", "decompress", "recompress", "trim", "convert", "split", "pack", "fat32"];
function binAllows(request, opener) {
  if (!request.removeSource || !request.trash || !takesOriginals.includes(request.mode)) return Promise.resolve(true);
  return app().TrashCheck(request).then(drives => {
    if (!drives || !drives.length) return true;
    const list = $("no-bin-list");
    list.innerHTML = "";
    for (const drive of drives) {
      const item = document.createElement("li");
      item.innerHTML = `<b></b><span></span>`;
      item.querySelector("b").textContent = drive.drive;
      item.querySelector("span").textContent = t("noBinLine")(drive.files, drive.size) + (drive.tooBig ? " · " + t("noBinTooBig") : "");
      list.append(item);
    }
    return new Promise(resolve => {
      let answer = false;
      const choose = what => () => { request.noTrash = what; answer = true; $("no-bin-dialog").close(); };
      $("no-bin-keep").onclick = choose("keep");
      $("no-bin-delete").onclick = choose("delete");
      $("no-bin-dialog").onclose = () => resolve(answer);
      openDialog($("no-bin-dialog"), opener);
      // what cannot be undone is never the answer of Enter
      $("no-bin-keep").focus();
    });
  }).catch(() => true);
}

// measuredThreads are the threads a measure found, as the window takes them: the threads of each
// file of the fastest setting times its files at once make the total, and its files at once stay
// the most at work, one file at once too: a measure that found one file the fastest (a hard disk)
// keeps it, unlike the settings kept before there was a total (threadsOf)
const measuredThreads = report => {
  const threads = threadsOf({ threads: report.threads, multi: report.multi });
  return threads ? { ...threads, multi: Math.max(1, Math.min(mostFilesAtOnce, report.multi || 1)) } : defaultThreads();
};
// showMeasure tells what a measure found in a dialog: every setting tried, as fast as it went,
// and the one applied
function showMeasure(report) {
  $("measure-intro").textContent = t("measureIntro")(report.processors, report.level, report.block);
  const rows = $("measure-rows");
  rows.innerHTML = "";
  const fastest = Math.max(1, ...report.trials.map(trial => trial.speed));
  for (const trial of report.trials) {
    const tr = document.createElement("tr");
    if (trial.best) tr.className = "best";
    tr.innerHTML = `<td></td><td></td><td><div class="speed"><span></span><div class="bar"><div></div></div></div></td>`;
    tr.cells[0].textContent = trial.threads;
    tr.cells[1].textContent = trial.multi;
    tr.querySelector(".speed span").textContent = `${trial.speed} MB/s` + (trial.best ? ` · ${t("measureApplied")}` : "");
    tr.querySelector(".bar div").style.width = (trial.speed / fastest * 100).toFixed(1) + "%";
    rows.append(tr);
  }
  $("measure-result").textContent = t("measureResult")(measuredThreads(report).totalThreads, report.multi, report.speed, time(report.seconds10GB));
  // a heavier setting a little faster was not taken: the window tells why
  $("measure-kept").hidden = !report.faster;
  if (report.faster) $("measure-kept").textContent = t("measureKept")(report.faster.threads, report.faster.multi, report.faster.speed);
  openDialog($("measure-dialog"));
}

// the report of the last work, to paste in an issue or a thread
function report() {
  const run = state.lastRun || {};
  const r = run.request || {};
  const lines = [
    `NXPress ${state.setup.version} · ${state.setup.platform}` + (state.official === "unofficial" || (!state.setup.officialBuild && state.official !== "dev") ? " · unofficial build" : state.official === "dev" ? " · development build" : ""),
    `${run.mode} · level ${r.level} · ${r.block ? "blocks" : "solid"} · ` + (r.totalThreads > 0 ? `total threads ${r.totalThreads} · files at once ${r.multi || "auto"}` + (r.biggestFirst ? " · biggest first" : "") : `threads ${r.threads || "auto"} · files at once ${r.multi || 1}`) + (r.watch ? " · watch" : ""),
    run.status || "",
    "",
  ];
  for (const row of state.rows.values()) {
    const game = row.game ? ` [${row.game.titleId} v${row.game.version} ${row.game.type}${row.game.titles > 1 ? ", " + row.game.titles + " titles" : ""}]` : "";
    lines.push(`- ${row.item.name}${row.item.size === null ? "" : ` (${size(row.item.size)})`}${game}: ${row.status || "-"}` + (row.error ? ` — ${row.error}` : row.note ? ` — ${row.note}` : ""));
  }
  if ($("log").textContent) lines.push("", $("log").textContent.trim());
  return lines.join("\n");
}

function listen() {
  const events = window.runtime;
  // the events of a work come together a few times a second (#135): each goes to its own
  // handler, in their order
  const handlers = {};
  const on = (name, handler) => { handlers[name] = handler; events.EventsOn(name, handler); };
  events.EventsOn("batch", list => { for (const event of list || []) if (handlers[event.name]) handlers[event.name](event.data); });
  // the installation of a new version, as it goes (#91)
  events.EventsOn("update-progress", progress => { state.installing = progress; paintUpdate(); });
  // files the Explorer gave to another NXPress, which sent them here
  events.EventsOn("opened", takeOpened);
  // the saves of Eden: their status as it changes, and what a pass brought or found
  events.EventsOn("edenSaves", status => { eden.status = status; paintEden(); });
  events.EventsOn("edenNotice", edenNotice);
  on("progress", event => {
    const row = rowOf(event.file);
    // a file that starts takes the total and the files at once changed while it waited
    if (row.status !== "work" && state.livePending) { state.livePending = null; paintLive(); }
    Object.assign(row, { status: "work", step: event.step, done: event.done, total: event.total, run: state.lastRun && state.lastRun.started });
    paint(row);
    trackSpeed();
    summary();
  });
  // the threads a file takes of the total as it starts, and gives back (0) as it ends: on the
  // file, and in the threads in use under the buttons
  on("threads", event => {
    if (event.threads > 0) {
      state.threadsAtWork.set(event.file, event.threads);
      const row = rowOf(event.file);
      row.threads = event.threads;
      paintThreads(row);
      // a file that starts takes the total and the files at once changed while it waited
      state.livePending = null;
    } else {
      // a file renamed or moved as it ended has its row under its new path already
      state.threadsAtWork.delete(event.file);
      const row = state.rows.get(event.file);
      if (row) { row.threads = 0; paintThreads(row); }
    }
    paintLive();
  });
  on("done", event => {
    // the mode of the work, which is not the section shown when only one file is verified
    const run = state.lastRun;
    const mode = run ? run.mode : state.mode;
    if (onePack(run)) {
      // a pack is one result for all its files: the files it was given
      const given = new Set(run.request.files);
      for (const row of state.rows.values()) if (given.has(row.item.path) && row.item.path !== event.file) Object.assign(row, { status: event.error ? "" : "ok", run: run.started });
    }
    const row = rowOf(event.file);
    if (event.skipped && state.lastRun) state.lastRun.skipped++;
    // its threads go with it, and are told given back next
    row.threads = 0;
    // the files this work went through, for its report
    row.run = state.lastRun && state.lastRun.started;
    Object.assign(row, { status: event.error ? "failed" : event.modified ? "modified" : event.skipped ? "skipped" : "ok", note: event.note || "", output: event.output || "", error: event.error || "", after: event.size || 0, mode: state.lastRun ? state.lastRun.mode : state.mode });
    // a file renamed keeps its row, under its new name and path; so does a file left as it is and
    // moved to the folder of what is skipped, at its new place
    if ((mode === "rename" || event.skipped) && row.output && !event.error) {
      const old = row.item.path;
      // kept for Undo at the end of the work
      if (mode === "rename" && state.lastRun) (state.lastRun.renamed = state.lastRun.renamed || []).push({ from: old, to: row.output });
      row.item.name = row.output.split(/[\\/]/).pop();
      row.item.path = row.output;
      state.rows.delete(old);
      state.rows.set(row.output, row);
      state.sources = state.sources.map(path => path === old ? row.output : path);
    }
    const pending = load("pending", null, isPending);
    if (pending && !event.error) {
      pending.request.files = pending.request.files.filter(path => path !== event.file);
      save("pending", pending.request.files.length ? pending : null);
    }
    paint(row);
    if (mode === "verify") paintCheckFilter();
    if (mode === "info" && !event.error) app().Card(row.item.path).then(card => { row.card = card; renderCard(row); }).catch(() => { });
    trackSpeed();
    summary();
  });
  // what the work tells goes to the log ten times a second at most, added at its end: written again whole and
  // scrolled at each file, a long Details of thousands of files kept the window far behind the
  // work, which had ended long before, so Cancel seemed to do nothing (#135). The log keeps its
  // last megabytes.
  on("say", text => addLog(noteText(text)));
  // a measure puts the setting it chose in the fields, kept with the settings
  events.EventsOn("measured", event => {
    // one total: the threads of each file times the files at once of the fastest setting, which
    // stay the most at work (see measuredThreads)
    setThreads(measuredThreads(event));
    $("preset").value = "";
    save("settings", settings());
    // the fields changed are shown: Advanced opens, and they light up for a moment
    $("advanced").open = true;
    $("total-threads").scrollIntoView({ block: "center", behavior: "smooth" });
    for (const field of [$("total-threads").closest(".stepper"), $("multi")]) {
      field.classList.remove("changed");
      void field.offsetWidth;
      field.classList.add("changed");
    }
    showMeasure(event);
  });
  events.EventsOn("finished", event => {
    state.busy = false;
    state.paused = false;
    state.livePending = null;
    state.threadsAtWork.clear();
    for (const row of state.rows.values()) row.threads = 0;
    clearTimeout(liveTimer);
    for (const row of state.rows.values()) if (row.status === "waiting" || row.status === "work") { row.status = "failed"; row.error = "cancelled"; row.run = state.lastRun && state.lastRun.started; }
    const single = onePack(state.lastRun);
    const total = single || (state.lastRun && state.lastRun.mode === "measure") ? 1 : state.lastRun && !state.lastRun.watch ? state.lastRun.request.files.length : state.items.length;
    // the files skipped by this work, not the ones left so by the work before
    const skippedRows = single || !state.lastRun ? 0 : state.lastRun.skipped;
    const status = event.cancelled ? t("stopped") : t("finished")(total, event.failed, event.seconds, skippedRows);
    setStatus(event.cancelled ? { key: "stopped" } : { key: "finished", args: [total, event.failed, event.seconds, skippedRows] });
    if (state.lastRun) state.lastRun.status = status;
    const logged = keepWork(event, status);
    if (event.cancelled || !event.failed) save("pending", null);
    // long work tells it is done, and turns the computer off when asked
    if (!event.cancelled && event.seconds >= 20) app().Notify("NXPress", status);
    if (!event.cancelled && $("sound").checked) playSound();
    if (!event.cancelled && $("when-done").value && !(state.lastRun && state.lastRun.watch)) startShutdown();
    // the taskbar: red while there are errors to look at, else nothing
    app().SetTaskbar(!event.cancelled && event.failed ? "error" : "none", 1, 1);
    // what this work saved goes to the space saved since always
    if (!event.cancelled && state.lastRun && ["compress", "recompress", "trim", "pack"].includes(state.lastRun.mode)) {
      const ran = [...state.rows.values()].filter(row => row.run === state.lastRun.started && row.status === "ok" && row.after > 0 && row.item.size > row.after);
      keepSaved(ran.reduce((sum, row) => sum + row.item.size - row.after, 0), ran.length);
    }
    // the end of the work: the space saved counts up, and the bar glows when nothing failed
    state.celebrate = !event.cancelled;
    render();
    // the games just extracted are told as there
    if (state.mode === "extract") previewPacks();
    if (!event.cancelled && !event.failed) replay("glow", document.querySelector(".actions"));
    if (!($("when-done").value && !(state.lastRun && state.lastRun.watch))) showDone(event, status);
    // a Rename can be undone from the notice at the bottom, once the card of its end is closed
    const renamed = state.lastRun && state.lastRun.mode === "rename" ? state.lastRun.renamed || [] : [];
    if (renamed.length) showToast(t("renamedFiles")(renamed.length), () => undoRenames(renamed));
    // the files the Explorer gave meanwhile come in now; the new version installed opens once
    // they did, the work they start is over too and its log is written (#91)
    const waiting = state.openedWaiting.splice(0);
    setTimeout(async () => {
      for (const opened of waiting) await receiveOpened(opened);
      await logged;
      if (state.restartAfterWork) restartUpdated();
    }, 0);
  });
  // the computer did not turn off or hibernate: told in the window and by a notice, with what can help
  events.EventsOn("shutdownFailed", reason => {
    hideShutdown();
    const after = reason ? ` (${reason})` : "";
    if (state.powerAction === "hibernate") {
      setStatus({ key: "hibernateFailed", after });
      app().Notify("NXPress", t("hibernateFailed") + after);
      return;
    }
    setStatus({ key: "shutdownFailed", args: [$("shutdown-force").checked], after });
    app().Notify("NXPress", t("shutdownFailed")($("shutdown-force").checked) + after);
  });
  // NXPress called the turning off off by itself (a work started): its count goes
  events.EventsOn("shutdownCancelled", hideShutdown);
  // the window is closed with files at work: the page asks, in the theme of the window (#115);
  // No is the answer of Escape and of the button in focus
  events.EventsOn("closeAsked", () => {
    const dialog = $("close-dialog");
    if (dialog.open) return;
    $("close-yes").onclick = () => { dialog.close(); app().ConfirmClose(); };
    $("close-no").onclick = () => dialog.close();
    openDialog(dialog);
    $("close-no").focus();
  });
  takeDrops(events, takesDrops, paths => refill(paths, false));
}

/// the log of the works (#69): each work is kept as it ends, by NXPress in the folder of its
// settings with a text file of it, to read what was done again later: above all after the
// computer was turned off when it was done, when the log shows by itself the next time
const worklogKeeps = [100, 500, 1000, 0];
const worklogKeep = () => { const keep = load("worklogKeep", 500); return worklogKeeps.includes(keep) ? keep : 500; };
const workName = mode => mode === "measure" ? t("measureTitle") : mode === "estimate" ? t("estimateButton") : t(mode) || mode;
// a measure and an estimate compress: they wear the tile of Compress
const workTile = mode => icons[mode] ? tile(mode, (groups.find(([, members]) => members.includes(mode)) || ["groupCheck"])[0]) : tile("compress", "groupSpace");
const isWork = value => isReport(value) && Number.isFinite(value.when) && typeof value.mode === "string";
function keepWork(event, status) {
  const run = state.lastRun;
  const started = run && run.started;
  const mode = run ? run.mode : state.mode;
  const request = (run && run.request) || {};
  const ran = [...state.rows.values()].filter(row => started && row.run === started && ["ok", "failed", "modified", "skipped"].includes(row.status));
  // a work stopped before it did anything leaves nothing to read
  if (!ran.length && event.cancelled) return;
  const rows = ran.map(row => ({
    name: row.game && row.game.name ? `${row.game.name} · ${row.item.name}` : row.item.name,
    status: row.status === "failed" && row.error === "cancelled" ? "cancelled" : row.status,
    damaged: damaged(row.status, row.error),
    note: noteText(row.status === "failed" ? (row.error === "cancelled" ? "" : row.error) : row.note),
  }));
  // what the files written saved, as the space saved since always counts it
  const saved = ["compress", "recompress", "trim", "pack"].includes(mode) ? ran.filter(row => row.status === "ok" && row.after > 0 && row.item.size > row.after).reduce((sum, row) => sum + row.item.size - row.after, 0) : 0;
  const detail = ["compress", "recompress", "estimate", "measure"].includes(mode) && request.level ? t("worklogLevel")(request.level, !!request.block)
    : mode === "verify" && ["full", "signature", "both"].includes(request.verifyLevel) ? t("verify" + request.verifyLevel[0].toUpperCase() + request.verifyLevel.slice(1)) : "";
  // whole numbers: NXPress keeps them as such
  const work = { when: Date.now(), mode, cancelled: !!event.cancelled, status, detail, seconds: Math.round(event.seconds || 0), saved: Math.round(saved), rows, text: "" };
  work.text = workText(work);
  return app().AddToLog(work, worklogKeep()).then(works => { state.worklog = (works || []).filter(isWork); if (state.view === "worklog") render(); }).catch(() => { });
}
// how a work reads in the text file of the log: as the window shows it, in its language
function workText(work) {
  const when = new Date(work.when);
  const two = n => String(n).padStart(2, "0");
  const date = `${when.getFullYear()}-${two(when.getMonth() + 1)}-${two(when.getDate())} ${two(when.getHours())}:${two(when.getMinutes())}`;
  const lines = [[date, workName(work.mode), work.detail, `NXPress ${state.setup.version}`].filter(Boolean).join(" · ")];
  lines.push([work.status, work.saved > 0 ? t("worklogSaved")(size(work.saved)) : ""].filter(Boolean).join(" "));
  const words = work.rows.map(row => stateWord(row.status, work.mode, row.damaged));
  const width = Math.max(0, ...words.map(word => word.length)) + 2;
  work.rows.forEach((row, i) => lines.push(`  ${words[i].padEnd(width)}${row.name}${row.note ? " — " + row.note : ""}`));
  return lines.join("\n");
}
