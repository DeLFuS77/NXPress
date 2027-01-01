"use strict";

async function main() {
  fillFields();
  state.setup = await app().Setup();
  state.keys = state.setup.keys;
  // the theme: the one of the system, or the one chosen
  state.theme = load("theme", "auto", value => ["auto", "light", "dark"].includes(value));
  // on Windows 11 the menu shows the Mica of the system, in the theme chosen
  document.documentElement.classList.toggle("mica", !!state.setup.mica);
  const theme = () => {
    if (state.theme === "auto") document.documentElement.removeAttribute("data-theme");
    else document.documentElement.dataset.theme = state.theme;
    if (state.setup.mica && window.runtime) {
      if (state.theme === "dark") window.runtime.WindowSetDarkTheme();
      else if (state.theme === "light") window.runtime.WindowSetLightTheme();
      else window.runtime.WindowSetSystemDefaultTheme();
    }
  };
  theme();
  // the colors: NXPress's own, or the ones chosen in Settings
  state.palette = load("palette", "nxpress", value => palettes.some(palette => palette[0] === value));
  applyPalette();
  for (const button of document.querySelectorAll("button[data-theme]")) button.onclick = () => { state.theme = button.dataset.theme; save("theme", state.theme); theme(); render(); };
  // the recycle bin unless deleting for good was chosen: the settings of a version before it
  // have none, and the originals go to the recycle bin
  state.removal = load("removal", "trash") === "delete" ? "delete" : "trash";
  for (const button of document.querySelectorAll("button[data-removal]")) button.onclick = () => { state.removal = button.dataset.removal; save("removal", state.removal); render(); };
  // the cover of a file with a game and its update: the one of the game unless the one of its
  // newest update was chosen (#158); the files of the list that hold both are read again with it
  state.cover = load("cover", "game") === "update" ? "update" : "game";
  for (const button of document.querySelectorAll("button[data-cover]")) button.onclick = () => {
    if (state.cover === button.dataset.cover) return;
    state.cover = button.dataset.cover;
    save("cover", state.cover);
    render();
    for (const row of state.rows.values()) if (row.game && row.game.bases && row.game.updates && !row.game.container) describe(row);
  };
  // the language: the one chosen, else the one chosen in the installer of Windows, else the one
  // of the system when NXPress has it
  const system = navigator.language.toLowerCase().slice(0, 2);
  const installed = state.setup.language || "";
  state.language = load("language", texts[installed] ? installed : texts[system] ? system : "en");
  if (!texts[state.language]) state.language = "en";
  for (const [code, name] of languages) if (texts[code]) $("language-select").append(new Option(name, code));
  // another language tells again what is shown: the new version and the games to combine too
  $("language-select").onchange = () => { state.language = $("language-select").value; save("language", state.language); render(); previewPacks(); };
  state.hiddenTools = new Set(load("hiddenTools", []).filter(mode => modes.includes(mode)));
  if (state.hiddenTools.size >= modes.length) state.hiddenTools.clear();
  state.mode = modes.includes(load("mode", "")) ? load("mode", "") : "compress";
  // a section left out of the menu is not the one the window opens in
  if (state.hiddenTools.has(state.mode)) state.mode = modes.find(mode => !state.hiddenTools.has(mode));
  const chosen = load("settings", {});
  // a field of the settings kept is taken only when it is of its kind
  const number = value => Number.isInteger(value) && value > 0 ? value : 0;
  const text = value => typeof value === "string" ? value : "";
  $("level").max = state.setup.maxLevel;
  $("level").value = number(chosen.level) || state.setup.level;
  $(chosen.block ? "target-block" : "target-solid").checked = true;
  // the threads: a total, the most files at once (Auto, or 1 to 16) and the order; the threads of
  // each file and the files at once kept before there was a total become one (see threadsOf)
  $("total-threads").max = state.setup.cpus;
  for (const select of [$("multi"), $("live-multi")]) for (let n = 1; n <= mostFilesAtOnce; n++) select.append(new Option(String(n), String(n)));
  setThreads(threadsOf(chosen) || defaultThreads());
  state.restorePreset = load("preset", "");
  // the log is read, and shown when the computer was turned off at the end of the last work
  const showLog = load("showReport", false);
  save("showReport", false);
  loadWorklog().then(() => { if (showLog) setTimeout(openWorklog, 300); else if (state.view === "worklog") render(); });
  // Advanced is open unless it was closed, and stays as it was left
  $("advanced").open = load("advancedOpen", true);
  $("advanced").ontoggle = () => save("advancedOpen", $("advanced").open);
  $("overwrite").checked = !!chosen.overwrite;
  $("remove").checked = !!chosen.removeSource;
  $("remove-dumps").checked = !!chosen.removeDumps;
  // on unless it was turned off: Eglantine and Lichii read the big files of a NUP at once so
  $("nup-raw-big").checked = chosen.nupRawBig !== false;
  // NUP unless .nx was chosen: the format Eglantine and Lichii both open
  state.packFormat = chosen.packNx ? "nx" : "nup";
  $("watch").checked = !!chosen.watch;
  $("no-cache").checked = !!chosen.noCache;
  $("par2").checked = chosen.par2 > 0;
  $("par2-percent").value = String([1, 3, 5, 10].includes(chosen.par2Percent) ? chosen.par2Percent : 3);
  // Verify repairs with the recovery data unless it was turned off
  $("repair").checked = chosen.repair !== false;
  state.verifyLevel = ["full", "signature", "both"].includes(chosen.verifyLevel) ? chosen.verifyLevel : "full";
  $("keep-named").checked = !!chosen.keepNamed;
  $("low-priority").checked = !!chosen.lowPriority;
  // experimental, and off unless it was turned on
  $("extra").checked = !!(chosen.sparse || chosen.archive);
  // experimental too, and not with the extra compression
  $("optimize").checked = !!chosen.optimize && !$("extra").checked;
  $("skip-sparse-updates").checked = !!chosen.skipSparseUpdates;
  $("skip-dlc").checked = !!chosen.skipDlc;
  $("skip-modified").checked = !!chosen.skipModified;
  state.moveSkipped = text(chosen.moveSkipped);
  $("updates").checked = load("updates", true);
  $("published").checked = load("published", true);
  $("sound").checked = load("sound", false);
  const sort = load("sort", null);
  if (sort && ["", "name", "size", "state"].includes(sort.key)) state.sort = { key: sort.key, dir: sort.dir < 0 ? -1 : 1 };
  state.output = text(chosen.output);
  state.dat = text(chosen.dat);
  state.template = text(chosen.template) || await app().DefaultTemplate();
  $("template").value = state.template;
  // a pack per game unless one file with everything was chosen last
  $(chosen.packEmu === true ? "pack-emu" : chosen.packGames === false ? "pack-one" : "pack-games").checked = true;
  // Convert into NSP and NSZ unless into game cards was chosen last
  $(chosen.toCard === true ? "convert-to-card" : "convert-to-nsp").checked = true;
  state.packTemplate = text(chosen.packTemplate) || await app().DefaultPackTemplate();
  $("pack-template").value = state.packTemplate;
  state.extractTemplate = text(chosen.extractTemplate) || await app().DefaultExtractTemplate();
  $("extract-template").value = state.extractTemplate;
  // what Extract takes, all of it in its own folders unless something else was chosen last; the
  // DLC left out one by one are of the games of a list, so they are not kept
  const taken = chosen.extractParts || {};
  $("extract-game").checked = !taken.noGame;
  $("extract-update").checked = !taken.noUpdate;
  $("extract-dlc").checked = !taken.noDlc;
  state.extractMerged = !!taken.merged;

  $("level").oninput = () => { $("preset").value = ""; render(); };
  document.querySelectorAll("[data-level]").forEach(button => { button.onclick = () => { $("level").value = button.dataset.level; $("preset").value = ""; save("settings", settings()); render(); }; });
  // a field of the panel is kept as soon as it changes, not only when a work starts: closing
  // NXPress without working keeps it too, in step with the settings saved with a name
  for (const type of ["input", "change"]) $("settings").addEventListener(type, () => save("settings", settings()));
  $("keys").onclick = async () => {
    try { const path = await app().ChooseKeys(); if (path) { state.keys = path; for (const row of state.rows.values()) describe(row); } } catch (error) { setStatus(String(error)); }
    render();
  };
  // the files and the folder added are kept as origins of the list, to take them again in another
  // section; the folder also to watch it
  const addFiles = async () => {
    if (state.busy) return;
    const items = await app().ChooseFiles(expandMode()) || [];
    addOrigins(items.map(item => item.path));
    for (const item of items) add(item);
    if (state.mode === "rename") previewNames();
    previewPacks();
    render();
  };
  const addFolder = async () => {
    if (state.busy) return;
    // the folder dialog of Save to gives the folder chosen itself, not only the files of it this
    // section takes: one in a subfolder would else stand for it
    const folder = await app().ChooseOutput();
    if (!folder) return;
    const items = await app().Expand([folder], expandMode()) || [];
    addOrigins([folder]);
    tellNupElsewhere([folder]);
    for (const item of items) add(item);
    if (state.mode === "rename") previewNames();
    previewPacks();
    render();
  };
  $("add-files").onclick = $("empty-files").onclick = addFiles;
  $("add-folder").onclick = $("empty-folder").onclick = addFolder;
  $("keys-choose").onclick = $("keys-change").onclick = $("pref-no-keys-choose").onclick = () => $("keys").click();
  for (const button of document.querySelectorAll("[data-view]")) button.onclick = () => { save("views", { ...load("views", {}), [state.mode]: button.dataset.view }); render(); };
  for (const button of document.querySelectorAll("[data-verify-level]")) button.onclick = () => { state.verifyLevel = button.dataset.verifyLevel; save("settings", settings()); render(); };
  for (const button of document.querySelectorAll("[data-pack-format]")) button.onclick = () => { state.packFormat = button.dataset.packFormat; save("settings", settings()); render(); };
  // the settings wait for the end of a work: they would hide its progress, Cancel and Pause
  $("open-preferences").onclick = () => { if (state.busy || state.starting) return; if (state.view !== "preferences") { state.view = "preferences"; render(); replay("enter", $("preferences")); } };
  $("remove").onchange = $("remove-dumps").onchange = $("watch").onchange = $("par2").onchange = render;
  $("skip-sparse-updates").onchange = $("skip-dlc").onchange = $("skip-modified").onchange = () => save("settings", settings());
  // the folder what Compress leaves as it is goes to as its turn comes; none: it stays
  $("choose-move-skipped").onclick = async () => { const path = await app().ChooseOutput(); if (path) state.moveSkipped = path; save("settings", settings()); render(); };
  $("reset-move-skipped").onclick = () => { state.moveSkipped = ""; save("settings", settings()); render(); };
  // the total of threads of Advanced, by steps or typed, between 1 and the processors
  for (const [id, step] of [["total-threads-down", -1], ["total-threads-up", 1]]) $(id).onclick = () => { if (stepTotal(step)) save("settings", settings()); };
  $("total-threads").onchange = () => { stepTotal(0); save("settings", settings()); };
  // while a work goes on (see paintLive): the fields of Advanced change with them
  $("live-total-down").onclick = () => { if (stepTotal(-1)) liveChanged(); };
  $("live-total-up").onclick = () => { if (stepTotal(1)) liveChanged(); };
  $("live-multi").onchange = () => { $("multi").value = $("live-multi").value; liveChanged(); };
  $("live-biggest-first").onchange = () => { $("biggest-first").checked = $("live-biggest-first").checked; liveChanged(); };
  $("live-low-priority").onchange = () => setLowPriority($("live-low-priority").checked);
  // the experimental option tells first, in detail, what it changes: it is on only once that
  // is accepted, and stays off when the window is closed or Esc is pressed
  $("extra").onchange = () => {
    if (!$("extra").checked) return render();
    $("extra").checked = false;
    // the extra compression makes files installers do not read, which Optimize for install is for
    if ($("optimize").checked) setOptimize(false);
    save("settings", settings());
    $("extra-dialog").showModal();
    $("extra-cancel").focus();
  };
  $("extra-on").onclick = () => {
    $("extra").checked = true;
    $("extra-dialog").close();
    save("settings", settings());
    render();
  };
  $("extra-cancel").onclick = () => $("extra-dialog").close();
  // Optimize for install tells first what it changes, as the extra compression; the list is made
  // again for the files it takes (NSZ and XCZ too) when it is turned on or off
  const setOptimize = on => {
    $("optimize").checked = on;
    if (on && $("extra").checked) $("extra").checked = false;
    save("settings", settings());
    refill(state.sources.length ? state.sources : state.items.map(item => item.path), true, true);
  };
  $("optimize").onchange = () => {
    if (!$("optimize").checked) return setOptimize(false);
    $("optimize").checked = false;
    $("optimize-dialog").showModal();
    $("optimize-cancel").focus();
  };
  $("optimize-on").onclick = () => {
    $("optimize-dialog").close();
    setOptimize(true);
  };
  $("optimize-cancel").onclick = () => $("optimize-dialog").close();
  $("clear").onclick = () => {
    if (state.busy) return;
    const items = state.items.slice(), sources = state.sources.slice(), removed = [...state.removed];
    clearList();
    render();
    if (items.length) takenOut(items, "", () => { addOrigins(sources); for (const path of removed) state.removed.add(path); });
  };
  $("toast-undo").onclick = undo;
  app().SetTaskbar("none", 0, 0);
  $("done-close").onclick = () => $("done-dialog").close();
  const repository = "https://github.com/DeLFuS77/NXPress";
  $("star-yes").onclick = () => { save("starAsked", true); $("done-star").hidden = true; app().OpenURL(repository); };
  $("star-no").onclick = () => { save("starAsked", true); $("done-star").hidden = true; };
  $("star-link").onclick = () => app().OpenURL(repository);
  $("unofficial").onclick = () => app().OpenURL(repository + "/releases/latest");
  $("export").onclick = event => exportMenu(event.currentTarget, exportDetails, exportReport);
  $("report-copy").onclick = () => { window.runtime.ClipboardSetText($("report-text").textContent); showToast(t("fullReportCopied")); };
  $("report-close").onclick = () => $("report-dialog").close();
  $("pop-close").onclick = () => hidePop();
  $("pop-copy").onclick = () => { window.runtime.ClipboardSetText(popText()); showToast(t("detailCopied")); };
  $("pop-report").onclick = () => { const row = popRow; hidePop(); if (row) openReport(row, row.tr.querySelector(".game")); };
  // a click anywhere else closes the card kept open
  document.addEventListener("pointerdown", event => {
    if (popPinned && !$("game-pop").contains(event.target) && !(popRow && popRow.tr.contains(event.target))) hidePop();
  });
  $("worklog-export").onclick = event => exportMenu(event.currentTarget, exportLog);
  // the server NXPress shares with Switch Library Manager Web (#86): its invite does not expire
  $("discord-link").onclick = () => app().OpenURL("https://discord.gg/R33zgrfTHW");
  $("license-link").onclick = () => app().OpenURL(repository + "/blob/main/LICENSE");
  $("code-link").onclick = () => app().OpenURL(repository);
  $("space-cancel").onclick = () => $("space-dialog").close();
  // the window to search an image of a NUP in the eShop (#102), and an image pasted (Ctrl+V)
  $("cover-search").onclick = searchCovers;
  // Combine and Split: all the files shown chosen, or none
  $("pick-all").addEventListener("click", event => event.stopPropagation());
  $("pick-all").onchange = () => {
    if (!hasPicks(state.mode)) return;
    const off = offOf();
    for (const row of state.rows.values()) {
      if (row.tr.classList.contains("find-out") || !row.tr.querySelector(".pick input")) continue;
      if ($("pick-all").checked) off.delete(row.item.path); else off.add(row.item.path);
    }
    pickChanged();
  };
  $("cover-query").addEventListener("keydown", event => { if (event.key === "Enter") { event.preventDefault(); searchCovers(); } });
  $("cover-switch2").onchange = searchCovers;
  $("cover-use").onclick = useCover;
  $("cover-cancel").onclick = () => $("cover-dialog").close();
  $("cover-web").onclick = () => app().SearchCoverOnWeb($("cover-query").value);
  $("cover-dialog").addEventListener("close", () => { cover.round++; });
  document.addEventListener("paste", pasteIcon);
  // 2: a drop answers before it lands: the whole window says how many files it takes
  watchDrops(window, window.runtime, $("drop-overlay"), () => !takesDrops(), (show, count) => {
    if (show) $("drop-text").textContent = t("dropOverlay")(count);
    $("drop-overlay").hidden = !show;
    if (show) replay("enter", $("drop-overlay").firstElementChild);
  }, () => (state.setup.platform || "").startsWith("linux/"));
  // 7: the keys of the window
  // the card over a game and the menu of a file go with Escape and with a scroll; the menu also
  // with a click out of it, and its arrows move between its items
  window.addEventListener("scroll", () => { hidePop(); hideRowMenu(); }, true);
  window.addEventListener("blur", hideRowMenu);
  window.addEventListener("mousedown", event => { if (!$("row-menu").contains(event.target)) hideRowMenu(); });
  $("row-menu").addEventListener("keydown", event => {
    const buttons = [...$("row-menu").querySelectorAll("button:not(:disabled)")];
    const at = buttons.indexOf(document.activeElement);
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      buttons[(at + (event.key === "ArrowDown" ? 1 : buttons.length - 1)) % buttons.length]?.focus();
    }
  });
  window.addEventListener("keydown", event => {
    if (event.key === "Escape") { hidePop(); hideRowMenu(); }
    if (!event.ctrlKey || event.altKey) return;
    const key = event.key.toLowerCase();
    const typing = /^(input|textarea|select)$/i.test(document.activeElement.tagName) && document.activeElement.type !== "checkbox";
    if (key === "o" && !state.busy) { event.preventDefault(); (event.shiftKey ? addFolder : addFiles)(); }
    else if (key === "enter") { event.preventDefault(); start(); }
    else if (key === ",") { event.preventDefault(); if (!state.busy) $("open-preferences").click(); }
    else if (key === "z" && !typing && undoLast) { event.preventDefault(); undo(); }
  });
  $("choose-output").onclick = async () => { const path = await app().ChooseOutput(); if (path) state.output = path; save("settings", settings()); render(); previewPacks(); };
  $("reset-output").onclick = () => { state.output = ""; save("settings", settings()); render(); previewPacks(); };
  $("choose-dat").onclick = async () => { const path = await app().ChooseDat(); if (path) state.dat = path; save("settings", settings()); render(); };
  $("reset-dat").onclick = () => { state.dat = ""; save("settings", settings()); render(); };
  for (const radio of [$("pack-games"), $("pack-one"), $("pack-emu")]) radio.onchange = () => { save("settings", settings()); render(); previewPacks(); };
  // the list is made again for the files of the way chosen, as for Optimize for install
  for (const radio of [$("convert-to-nsp"), $("convert-to-card")]) radio.onchange = () => {
    save("settings", settings());
    refill(state.sources.length ? state.sources : state.items.map(item => item.path), true, true);
  };
  $("overwrite").addEventListener("change", previewPacks);
  for (const field of [$("template"), $("pack-template"), $("extract-template")]) {
    field.addEventListener("input", () => fitTemplate(field));
    field.addEventListener("keydown", event => { if (event.key === "Enter") event.preventDefault(); });
  }
  $("pack-template").oninput = () => { state.packTemplate = $("pack-template").value; save("settings", settings()); previewPacks(); };
  $("pack-template-reset").onclick = async () => { state.packTemplate = await app().DefaultPackTemplate(); $("pack-template").value = state.packTemplate; save("settings", settings()); };
  for (const id of ["extract-game", "extract-update", "extract-dlc"]) $(id).onchange = () => { drawPlan(); render(); previewPacks(); };
  for (const button of document.querySelectorAll("[data-extract-merged]")) button.onclick = () => { state.extractMerged = button.dataset.extractMerged === "yes"; save("settings", settings()); render(); };
  $("extract-template").oninput = () => { state.extractTemplate = $("extract-template").value; save("settings", settings()); previewPacks(); };
  $("extract-template-reset").onclick = async () => { state.extractTemplate = await app().DefaultExtractTemplate(); $("extract-template").value = state.extractTemplate; save("settings", settings()); previewPacks(); };
  // the menu of NXPress in the Explorer, in the language of the page (#88), and the program of
  // its files (#87): added when not there or there for another copy, else taken away
  $("explorer-menu").onclick = () => setExplorer(() => app().SetExplorerMenu(state.explorer.menu !== "here", menuTexts()), () => save("menuNames", menuNames()));
  $("explorer-files").onclick = () => setExplorer(() => app().SetExplorerFiles(state.explorer.files !== "here"));
  $("open-start").onchange = () => save("openStart", $("open-start").checked);
  $("send-to").onclick = async () => {
    try {
      await app().SetSendTo(!state.setup.sendToEnabled);
      state.setup.sendToEnabled = !state.setup.sendToEnabled;
    } catch (error) { setStatus(String(error)); }
    render();
  };
  $("check-now").onclick = async () => {
    $("check-now").disabled = true;
    $("check-now-status").classList.remove("ok");
    $("check-now-status").textContent = t("checkNowChecking");
    try {
      await checkUpdate(true);
    } finally {
      $("check-now").disabled = false;
    }
  };
  $("list-find").oninput = applyListFind;
  $("check-filter").onclick = event => {
    const button = event.target.closest("button[data-kind]");
    if (!button) return;
    state.checkShown = button.dataset.kind;
    applyListFind();
    drawCheckFilter();
  };
  $("nup-stay").onclick = () => $("nup-dialog").close();
  $("updates").onchange = () => { save("updates", $("updates").checked); if ($("updates").checked) checkUpdate(); render(); };
  // a new version (#91): its window, which installs it, and what it offers then
  $("update-install").onclick = installUpdate;
  $("update-cancel").onclick = () => app().CancelUpdate();
  $("update-restart").onclick = restartUpdated;
  $("update-later").onclick = () => $("update-dialog").close();
  $("update-dialog-close").onclick = () => $("update-dialog").close();
  $("update-page").onclick = () => { if (state.update) app().OpenURL(state.update.url); };
  // Esc cancels the download, and leaves the window open until it has stopped
  $("update-dialog").addEventListener("cancel", event => {
    if (state.installing) { event.preventDefault(); if (state.installing.step === "download") app().CancelUpdate(); }
  });
  // turned off, the versions published are forgotten, and the copy kept removed
  $("published").onchange = () => {
    save("published", $("published").checked);
    if ($("published").checked) loadVersions();
    else {
      app().ForgetVersions();
      state.versionsDate = null;
      state.published.clear();
      state.dlc.clear();
      state.dlcReady = false;
      paintPublished();
      warnSoon();
    }
  };
  $("sound").onchange = () => { save("sound", $("sound").checked); renderSound(); };
  // Low priority is in Settings, out of the side panel that saves itself (#60); it changes at once
  $("low-priority").onchange = () => setLowPriority($("low-priority").checked);
  $("sound-choose").onclick = async () => { const path = await app().ChooseSound(); if (path) { save("soundFile", path); renderSound(); playSound(); } };
  $("sound-play").onclick = playSound;
  $("sound-default").onclick = () => { save("soundFile", ""); renderSound(); chime(); };
  // a click on a column sorts the list by it (see sortRows); Enter or Space on the button of its
  // header click it too
  for (const th of document.querySelectorAll("#files th[data-sort]")) th.onclick = () => {
    const { key, dir } = state.sort;
    state.sort = key !== th.dataset.sort ? { key: th.dataset.sort, dir: 1 } : dir > 0 ? { key, dir: -1 } : { key: "", dir: 1 };
    save("sort", state.sort);
    sortRows();
  };
  $("start").onclick = start;
  $("estimate").onclick = () => start("estimate");
  $("compare-levels").onclick = () => start("estimate", { levels: true });
  $("measure").onclick = () => start("measure");
  $("measure-close").onclick = () => $("measure-dialog").close();
  // the log: what is looked for, the works with problems only, the most kept, its text file, and
  // clearing it, which Undo takes back
  $("worklog-find").oninput = () => { state.worklogFindClosed = false; paintWorklog(); };
  $("worklog-filter").onclick = event => {
    const button = event.target.closest("button");
    if (!button) return;
    state.worklogProblems = !!button.dataset.problems;
    paintWorklog();
  };
  $("worklog-keep").onchange = async () => {
    const keep = Number($("worklog-keep").value);
    save("worklogKeep", keep);
    try { state.worklog = (await app().KeepLog(keep) || []).filter(isWork); } catch { }
    render();
  };
  $("worklog-open").onclick = () => app().OpenLog().catch(() => { });
  $("worklog-show").onclick = () => app().ShowFile(state.worklogFile);
  $("worklog-clear").onclick = async () => {
    const kept = state.worklog;
    try { await app().ClearLog(); } catch { return; }
    state.worklog = [];
    render();
    showToast(t("worklogCleared"), async () => {
      try { await app().WriteLog(kept); state.worklog = kept; } catch { }
      render();
    });
  };
  $("pause").onclick = () => {
    state.paused = !state.paused;
    app().SetPaused(state.paused);
    // the taskbar says it at once: no progress comes while the work waits to tell it
    const { done, total } = workDone();
    app().SetTaskbar(state.paused ? "paused" : "normal", done, total);
    render();
  };
  $("report").onclick = () => { window.runtime.ClipboardSetText(report()); setStatus({ key: "reportCopied" }); };
  $("when-done").onchange = () => render();
  $("shutdown-cancel").onclick = keepOn;
  $("preset").onchange = applyPreset;
  $("preset-name").oninput = paintPresetName;
  // saved settings of the same name are replaced where they are, and Undo brings them back (#93)
  $("preset-save").onclick = () => {
    const name = $("preset-name").value.trim();
    if (!name) { $("preset-name").focus(); return; }
    const found = presetNameState();
    if (found.kind === "builtin") return;
    const before = savedPresets();
    const presets = before.slice();
    const now = settings();
    const preset = { name, level: now.level, block: now.block, totalThreads: now.totalThreads, multi: now.multi, biggestFirst: now.biggestFirst };
    if (found.kind === "replace") presets[found.index] = preset;
    else presets.push(preset);
    save("presets", presets);
    $("preset-name").value = "";
    render();
    $("preset").value = String(builtinPresets().length + (found.kind === "replace" ? found.index : presets.length - 1));
    render();
    if (found.kind === "replace") showToast(t("presetReplaced")(name), () => { save("presets", before); render(); });
  };
  $("preset-delete").onclick = () => {
    const index = +$("preset").value - builtinPresets().length;
    const presets = savedPresets();
    if (index >= 0) { presets.splice(index, 1); save("presets", presets); }
    $("preset").value = "";
    render();
  };
  $("template").oninput = () => { state.template = $("template").value; save("settings", settings()); previewNames(); };
  $("keep-named").onchange = () => { save("settings", settings()); previewNames(); };
  $("template-reset").onclick = async () => { state.template = await app().DefaultTemplate(); $("template").value = state.template; save("settings", settings()); previewNames(); };
  listen();
  setupHelp();
  // the saves of Eden with the library, as NXPress has them now; the passes run in NXPress
  setupEden();
  eden.status = await app().EdenSaves().catch(() => null);

  // the files left unfinished last time
  const pending = load("pending", null, isPending);
  if (pending && pending.request && pending.request.files && pending.request.files.length) {
    state.pendingCount = pending.request.files.length;
    $("resume-banner").hidden = false;
    $("resume-go").onclick = async () => {
      $("resume-banner").hidden = true;
      state.pendingCount = 0;
      state.mode = pending.mode;
      await refill(pending.request.files, true);
      render();
    };
    $("resume-drop").onclick = () => { save("pending", null); state.pendingCount = 0; $("resume-banner").hidden = true; };
  }
  // the places of NXPress in the Explorer, on Windows (#87, #88)
  if (state.setup.sendTo) state.explorer = await app().ExplorerPlaces().catch(() => state.explorer);
  // the files NXPress was started with: dropped on it, sent to it, or opened from the Explorer
  // with a double click or its menu, in the section asked (#87, #88)
  if (state.setup.files && state.setup.files.length) {
    state.mode = state.setup.mode;
    await refill(state.setup.files, true);
    state.openedAt = Date.now();
    state.openedCount = state.setup.files.length;
    if (state.setup.open && load("openStart", false)) startSoon();
  }
  render();
  // the ones given to other NXPress while this one was opening
  takeOpened();
  checkUpdate();
  loadVersions();
}

main();
