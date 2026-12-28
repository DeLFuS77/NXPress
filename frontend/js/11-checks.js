"use strict";

// ---- NUP files given to a work that leaves them as they are (#139) ----
// A NUP dropped or added where the work does not take it is said in a window, with the works that
// take it: one click goes there, with the same files.
const nupWorks = ["decompress", "split", "info", "verify", "rename"];
async function tellNupElsewhere(paths) {
  if (nupWorks.includes(state.mode) || !paths.length) return;
  const nups = await app().NupFiles(paths) || [];
  if (!nups.length || state.busy) return;
  const dialog = $("nup-dialog");
  $("nup-title").textContent = t("nupTitle")(nups.length);
  $("nup-text").textContent = t("nupText")(t(state.mode));
  const list = $("nup-works");
  list.innerHTML = "";
  for (const mode of nupWorks) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "nup-work";
    button.innerHTML = workTile(mode) + "<span><b></b><small></small></span>";
    button.querySelector("b").textContent = t(mode);
    button.querySelector("small").textContent = t("nupWhat")[mode];
    button.onclick = () => { dialog.close(); setMode(mode); };
    list.append(button);
  }
  if (!dialog.open) dialog.showModal();
}

// ---- Verify: the files of the list by how their check ended (#134) ----
// Once files are checked, a choice beside the search leaves in sight the ones verified, corrupted,
// failed, repaired, skipped or cancelled, with how many there are; All shows them all again. A
// choice with no file any more goes back to All.
const checkKinds = ["ok", "corrupted", "failed", "modified", "skipped", "cancelled"];
function checkKind(row) {
  if (!["ok", "failed", "modified", "skipped"].includes(row.status)) return "";
  if (row.status === "failed" && row.error === "cancelled") return "cancelled";
  if (damaged(row.status, row.error)) return "corrupted";
  return row.status;
}
const checkShown = () => state.mode === "verify" && !!state.checkShown;
let checkFilterTimer = 0;
// paintCheckFilter is asked for often while a check runs: it is drawn once in a while
function paintCheckFilter() {
  if (!checkFilterTimer) checkFilterTimer = setTimeout(drawCheckFilter, 150);
}
function drawCheckFilter() {
  checkFilterTimer = 0;
  const box = $("check-filter");
  const counts = {};
  let ended = 0;
  if (state.mode === "verify") {
    for (const row of state.rows.values()) {
      const kind = checkKind(row);
      if (kind) { counts[kind] = (counts[kind] || 0) + 1; ended++; }
    }
  }
  const was = state.checkShown || "";
  if (!ended || (state.checkShown && !counts[state.checkShown])) state.checkShown = "";
  box.hidden = !ended;
  box.innerHTML = "";
  if (ended) {
    const add = (kind, label, count) => {
      const button = document.createElement("button");
      button.type = "button";
      button.setAttribute("role", "radio");
      button.setAttribute("aria-checked", String((state.checkShown || "") === kind));
      button.dataset.kind = kind;
      if (kind) button.className = "check-" + kind;
      button.classList.toggle("on", (state.checkShown || "") === kind);
      button.innerHTML = '<span class="check-dot" aria-hidden="true"></span><span></span><b></b>';
      button.children[1].textContent = label;
      button.children[2].textContent = count;
      box.append(button);
    };
    add("", t("worklogAll"), state.rows.size);
    for (const kind of checkKinds) {
      if (!counts[kind]) continue;
      add(kind, kind === "corrupted" ? t("corrupted") : kind === "cancelled" ? t("cancelled") : stateWord(kind, "verify"), counts[kind]);
    }
  }
  if (was !== (state.checkShown || "") || checkShown()) applyListFind();
}

// the files of the list that have what is looked for in their name, the name of their game, their
// title ID, their folder or their note (#105); the others are left out of sight, not of the work
function applyListFind() {
  const find = $("list-find").value.trim().toLowerCase();
  let shown = 0;
  for (const row of state.rows.values()) {
    const game = row.game || {};
    const text = [shownName(row), row.item.name, row.item.path, game.titleId || "", game.gameId || "", row.tr.querySelector(".note")?.textContent || ""].join(" ").toLowerCase();
    const found = (!find || text.includes(find)) && (!checkShown() || checkKind(row) === state.checkShown);
    row.tr.classList.toggle("find-out", !found);
    if (found) shown++;
  }
  $("list-found").textContent = find || checkShown() ? t("listFound")(shown, state.rows.size) : "";
  paintPicks();
}

// a program that is not an official version tells it in the side menu (see TRADEMARKS.md), as
// GitHub answers when the window asks for updates; one built from the code without the workflow
// of the repository tells it at once
function paintOfficial() {
  const unofficial = state.official === "unofficial" || !state.setup.officialBuild;
  $("unofficial").hidden = !unofficial;
  $("unofficial").textContent = t("unofficialBuild");
  $("unofficial").title = t("unofficialBuildHint");
}

async function checkUpdate(asked = false) {
  if (!$("updates").checked && !asked) return;
  app().Official().then(official => { state.official = official && official.state; paintOfficial(); }).catch(() => {});
  const update = await app().CheckUpdate();
  if (asked) {
    // Check now (#106): the new version again, though it was closed, or that this is the newest
    if (update && update.version) save("dismissedUpdate", "");
    $("check-now-status").textContent = !update || !update.checked ? t("checkNowFailed") : update.version ? "" : t("checkNowLatest")(state.setup.version);
    $("check-now-status").classList.toggle("ok", !!(update && update.checked && !update.version));
  }
  if (!update || !update.version || load("dismissedUpdate", "") === update.version) return;
  // kept, to tell it again in another language
  state.update = update;
  $("update-get").onclick = () => app().OpenURL(update.url);
  $("update-close").onclick = () => { save("dismissedUpdate", update.version); $("update-banner").hidden = true; };
  $("update-banner").hidden = false;
  paintUpdate();
}

// the notice of a new version (#91): one signed that NXPress can install opens the window of the
// update; another offers Download, as before; one installed already waits to be opened
function paintUpdate() {
  const update = state.update;
  if (!update) return;
  const installed = state.installed === update.version;
  let text = t(installed ? "updateInstalled" : "updateFound")(update.version);
  if (!installed && !update.installable && update.reason === "write") text += " " + t("updateNoWrite");
  $("update-text").textContent = text;
  $("update-install").hidden = !update.installable;
  $("update-install").textContent = t(installed ? "updateRestart" : "updateInstall");
  $("update-get").hidden = update.installable;
  paintUpdateDialog();
}

// the window of the update: what is new, then how far it is, what kept it from it, or Restart now
function paintUpdateDialog() {
  const update = state.update;
  if (!update) return;
  const going = state.installing;
  const failed = !going && state.installError;
  const ready = !going && !failed && state.installed === update.version;
  $("update-version").textContent = update.version;
  let step = "", percent = "";
  if (going && going.step === "download") {
    step = t("updateDownloading")(update.version, going.total > 0 ? `${size(going.done)} / ${size(going.total)}` : size(going.done));
    if (going.total > 0) percent = Math.floor(going.done / going.total * 100) + " %";
  } else if (going) step = t(going.step === "check" ? "updateChecking" : going.step === "restart" ? "updateRestarting" : "updateReplacing");
  else if (ready) step = t("updateReady")(update.version);
  $("update-step").textContent = step;
  $("update-percent").textContent = ready ? "✓" : percent;
  $("update-progress").hidden = !going && !ready;
  $("update-bar").classList.toggle("done", ready);
  $("update-bar").firstElementChild.style.width = going && going.step === "download" && going.total > 0 ? Math.min(100, going.done / going.total * 100).toFixed(1) + "%" : going ? "100%" : "";
  $("update-error").hidden = !failed;
  $("update-error").textContent = failed ? t("updateError")(failed) : "";
  // in Program Files, Windows asks for the administrator to put it in place
  $("update-hint").textContent = ready ? t("updateListBack") : failed ? "" : t("updateSigned") + (state.update.admin ? " " + t("updateAdmin") : "");
  $("update-cancel").hidden = !(going && going.step === "download");
  $("update-dialog-close").hidden = !failed;
  $("update-page").hidden = !failed;
  $("update-later").hidden = !ready;
  $("update-restart").hidden = !ready;
  $("update-restart").disabled = state.restartAfterWork;
  $("update-restart").textContent = t(state.restartAfterWork ? "updateRestartWaiting" : restartWaits(state, !!startTimer) ? "updateRestartLater" : "updateRestart");
}

// the notes of a version, as GitHub keeps them (the section of the CHANGELOG): its headings, its
// lists and its paragraphs, written as text, `code` as code, links by their text only
function renderNotes(notes, element) {
  element.innerHTML = "";
  const fill = (block, text) => {
    for (const part of text.replace(/\[([^\]]+)\]\([^)]*\)/g, "$1").replace(/\*\*/g, "").split(/(`[^`]+`)/)) {
      if (/^`[^`]+`$/.test(part)) {
        const code = document.createElement("code");
        code.textContent = part.slice(1, -1);
        block.append(code);
      } else if (part) block.append(part);
    }
  };
  let list = null;
  for (const raw of (notes || "").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line) { list = null; continue; }
    if (/^[-*] /.test(line)) {
      if (!list) { list = document.createElement("ul"); element.append(list); }
      const item = document.createElement("li");
      fill(item, line.slice(2));
      list.append(item);
      continue;
    }
    list = null;
    const block = document.createElement(/^#{1,6} /.test(line) ? "h3" : "p");
    fill(block, line.replace(/^#{1,6} /, ""));
    element.append(block);
  }
}

// installs the new version in place of this one, in its window: NXPress keeps working meanwhile,
// and the new one opens with Restart now, or the next time NXPress starts
async function installUpdate() {
  const update = state.update;
  if (!update) return;
  renderNotes(update.notes, $("update-notes"));
  if (state.installed === update.version) { paintUpdate(); openDialog($("update-dialog")); return; }
  state.installError = "";
  state.installing = { step: "download", done: 0, total: 0 };
  paintUpdate();
  openDialog($("update-dialog"));
  try {
    await app().InstallUpdate();
    state.installed = update.version;
  } catch (error) {
    const code = String(error).split(":")[0].trim();
    state.installError = code === "cancelled" ? "" : code;
    if (code === "cancelled") $("update-dialog").close();
  }
  state.installing = null;
  paintUpdate();
}

// what the restart into the new version waits for (#91): the work going on (a watch of folders
// too), one about to start, the files of the Explorer still to come in, and a count to turn the
// computer off (which, when it happens, opens the new version the next time)
function restartWaits(state, startPending) {
  return !!(state.busy || state.starting || startPending || state.openedWaiting.length || state.shutdownAt);
}

// opens the version installed with the list as it is; while anything goes on, once it is over
let restartRetry = 0;
async function restartUpdated() {
  clearTimeout(restartRetry);
  if (restartWaits(state, !!startTimer)) { state.restartAfterWork = true; paintUpdate(); return; }
  state.restartAfterWork = false;
  state.installing = { step: "restart", done: 0, total: 0 };
  paintUpdate();
  try {
    await app().RestartUpdated(state.mode, state.sources.length ? state.sources : state.items.map(item => item.path));
  } catch (error) {
    state.installing = null;
    const code = String(error).split(":")[0].trim();
    // NXPress still had something going on: the restart waits for it, and asks again
    if (code === "work") {
      state.restartAfterWork = true;
      paintUpdate();
      if (!restartWaits(state, !!startTimer)) restartRetry = setTimeout(restartUpdated, 2000);
      return;
    }
    state.installError = code;
    paintUpdate();
    if (!$("update-dialog").open) openDialog($("update-dialog"));
  }
}

// watchDrops shows the layer of a drop (show(true, count)) while files are dragged over the
// window (target), and ends it when they are dropped or the drag leaves it. On macOS NXPress takes
// the drop itself and the page gets neither a drop nor a leave: the files the system hands over
// (wails:file-drop of runtime) end it too, and so does the mouse moving on the layer, as no drag
// is going on then; the layer would else stay over the window, and nothing could be clicked (#46).
//
// Whatever is dragged over the window, the browser of the window never takes it for itself: it
// would open the file in a window of Edge and download it (#120). Files reach NXPress by its own
// drop, and nothing else is dropped in it.
//
// The browser of the window on Linux (linux) tells of files as a list of addresses, as it does of
// a link, and not how many they are: a list dragged from outside the page is taken for files.
function watchDrops(target, runtime, layer, busy, show, linux) {
  let dragging = 0, own = false;
  const isFiles = types => types.includes("Files") || (!!linux && linux() && !own && types.includes("text/uri-list"));
  const end = () => { dragging = 0; show(false); };
  const keep = event => { if (event && event.preventDefault) event.preventDefault(); };
  target.addEventListener("dragover", keep, true);
  target.addEventListener("drop", keep, true);
  target.addEventListener("dragenter", event => {
    const types = event.dataTransfer ? [...event.dataTransfer.types] : [];
    if (busy() || !isFiles(types)) return;
    dragging++;
    show(true, types.includes("Files") && event.dataTransfer.items ? event.dataTransfer.items.length : 0);
  });
  target.addEventListener("dragleave", () => { dragging = Math.max(0, dragging - 1); if (!dragging) show(false); });
  target.addEventListener("drop", end);
  target.addEventListener("dragstart", () => { own = true; });
  target.addEventListener("dragend", () => { own = false; });
  runtime.EventsOn("wails:file-drop", end);
  layer.addEventListener("mousemove", end);
}

// takesDrops tells whether what is dropped on the window goes to the list: not while NXPress
// works, nor over a dialog, nor where the list does not show (Settings, the log). The layer of a
// drop shows only then.
const takesDrops = () => !state.busy && !document.querySelector("dialog[open]") && $("drop").offsetParent !== null;

// takeDrops takes the files dropped on the window (take) wherever they fall, as the layer says:
// by the time they come it is gone, and below it there may be the menu or the settings.
function takeDrops(runtime, takes, take) {
  runtime.OnFileDrop((x, y, paths) => { if (takes()) take(paths); }, false);
}
