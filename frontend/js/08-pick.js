"use strict";

const offOf = (mode = state.mode) => state.off[mode] || (state.off[mode] = new Set());
// pickedItems are the files of the list the work will take
const pickedItems = () => hasPicks(state.mode) ? state.items.filter(item => !offOf().has(item.path)) : state.items;
function paintPicks() {
  const on = hasPicks(state.mode);
  $("files").classList.toggle("picking", on);
  const off = offOf();
  let total = 0, chosen = 0;
  for (const row of state.rows.values()) {
    const box = row.tr.querySelector(".pick input");
    const left = on && !!box && off.has(row.item.path);
    row.tr.classList.toggle("unpicked", left);
    if (!box) continue;
    box.checked = !off.has(row.item.path);
    box.disabled = state.busy;
    if (!row.tr.classList.contains("find-out")) { total++; if (box.checked) chosen++; }
  }
  const all = $("pick-all");
  all.checked = total > 0 && chosen === total;
  all.indeterminate = chosen > 0 && chosen < total;
  all.disabled = state.busy || total === 0;
}
// what depends on the files chosen is told again
function pickChanged() {
  paintPicks();
  summary();
  previewPacks();
}

function add(item) {
  if (state.rows.has(item.path)) return;
  if (!item.result) state.items.push(item);
  // a file added again is no longer one taken out
  state.removed.delete(item.path);
  const tr = document.createElement("tr");
  tr.innerHTML = `<td class="name"><div class="game"><label class="pick"><input type="checkbox" checked></label><img class="icon" alt="" hidden><span class="cover" aria-hidden="true"></span><div><div class="title"></div><div class="file"></div></div></div><div class="note"></div></td><td class="size"></td><td class="state"></td><td class="remove"><button class="quiet">✕</button></td>`;
  // until the icon of the game comes, a cover tells the kind of file; a dump folder shows a folder
  const kind = item.dump ? "DUMP" : (item.path.match(/\.(\w+)$/) || ["", ""])[1].toUpperCase();
  tr.querySelector(".cover").textContent = item.dump ? "" : kind;
  if (item.dump) tr.querySelector(".cover").innerHTML = folderIcon;
  tr.querySelector(".cover").dataset.kind = kind;
  tr.querySelector(".title").textContent = item.name;
  tr.querySelector(".title").title = item.path;
  // the new file of a pack is a result, no file to choose
  const pick = tr.querySelector(".pick");
  if (item.result) pick.remove();
  else {
    const box = pick.querySelector("input");
    pick.title = t("pickRow");
    box.setAttribute("aria-label", t("pickRow"));
    box.checked = !offOf().has(item.path);
    tr.classList.toggle("unpicked", hasPicks(state.mode) && !box.checked);
    pick.addEventListener("click", event => event.stopPropagation());
    box.addEventListener("change", () => {
      if (!hasPicks(state.mode)) return;
      if (box.checked) offOf().delete(item.path); else offOf().add(item.path);
      pickChanged();
    });
  }
  const game = tr.querySelector(".game");
  // the card comes over the cover and the name of the game, not over its box, which is ticked
  // down the list without a card in the way
  game.addEventListener("pointerover", event => {
    if (popPinned) return;
    if (event.target.closest(".pick")) { if (popFor === game) hidePop(); return; }
    if (popFor === game) return;
    clearTimeout(popTimer);
    popFor = game;
    popTimer = setTimeout(() => { const row = state.rows.get(item.path); if (row) showPop(row, game); }, 450);
  });
  game.addEventListener("mouseleave", () => { if (!popPinned) hidePop(); });
  // a click on the game, or Enter on it, opens its card and keeps it open
  game.tabIndex = 0;
  const pin = () => { const row = state.rows.get(item.path); if (row && row.game && row.game.titleId) pinPop(row, game); };
  game.addEventListener("click", event => { if (!event.target.closest("button, input, label, a")) pin(); });
  game.addEventListener("keydown", event => { if ((event.key === "Enter" || event.key === " ") && event.target === game) { event.preventDefault(); pin(); } });
  // an empty file shows its 0 B; a file a work told about, whose size is not known, nothing
  tr.querySelector(".size").textContent = item.size === null ? "" : size(item.size || 0);
  const remove = () => {
    if (state.busy) return;
    hidePop();
    const gone = state.rows.get(item.path);
    state.items = state.items.filter(other => other.path !== item.path);
    state.rows.delete(item.path);
    // taken out by hand, it stays out when another section fills the list again from its
    // origins, and a watch is not given it
    const origin = state.sources.includes(item.path);
    state.sources = state.sources.filter(path => path !== item.path);
    state.removed.add(item.path);
    // the row folds away before it goes, and comes back with Undo
    tr.classList.add("row-out");
    setTimeout(() => { tr.remove(); render(); }, calm() ? 0 : 180);
    takenOut([item], shownName(gone || { item, game: null }), () => { if (origin) addOrigins([item.path]); });
  };
  tr.querySelector(".remove button").onclick = remove;
  tr.addEventListener("contextmenu", event => {
    event.preventDefault();
    const row = state.rows.get(item.path);
    if (row) showRowMenu(row, remove, event.clientX, event.clientY);
  });
  $("files").tBodies[0].append(tr);
  // the files added together come in one after the other
  tr.classList.add("row-in");
  tr.style.animationDelay = Math.min(state.items.length - 1, 12) * 25 + "ms";
  const row = { item, tr, status: "", step: "", done: 0, total: 0, note: "", output: "", error: "", after: 0, game: null, preview: "" };
  state.rows.set(item.path, row);
  describe(row);
  paint(row);
}

// the list in the order a click on a column asks for: by name, size or state, the other way round
// on a second click, and back to the order the files came in on a third (#17). The work goes in
// the order shown; while it runs, sorting by state waits for its end, so rows do not jump about.
const stateOrder = { work: 0, waiting: 1, failed: 2, modified: 3, skipped: 4, ok: 5 };
function sortValue(row, key) {
  if (key === "size") return row.item.size;
  if (key === "state") return stateOrder[row.status] ?? 6;
  return (row.game && row.game.name) || row.item.name;
}
function sortRows() {
  const { key, dir } = state.sort;
  for (const th of document.querySelectorAll("#files th[data-sort]")) {
    th.classList.toggle("sorted", th.dataset.sort === key);
    th.classList.toggle("desc", th.dataset.sort === key && dir < 0);
    th.setAttribute("aria-sort", th.dataset.sort !== key ? "none" : dir < 0 ? "descending" : "ascending");
  }
  if (state.busy && key === "state") return;
  const rows = [...state.rows.values()];
  if (key) rows.sort((a, b) => {
    const x = sortValue(a, key), y = sortValue(b, key);
    return dir * (typeof x === "string" ? x.localeCompare(y, undefined, { numeric: true, sensitivity: "base" }) : x - y);
  });
  const body = $("files").tBodies[0];
  if (rows.some((row, i) => body.rows[i] !== row.tr)) for (const row of rows) body.append(row.tr);
  if (!state.busy) state.items = rows.filter(row => !row.item.result).map(row => row.item);
}
// the names of the games come in a few at a time: the list is sorted again once they settle
let sortTimer = 0;
function sortSoon() {
  clearTimeout(sortTimer);
  sortTimer = setTimeout(sortRows, 400);
}

// the name and the icon of the game of a file, with the cover chosen in Settings › Appearance
function describeFile(path) {
  return app().Describe(path, state.cover === "update");
}

// the name and the icon of the game of each row, read a few at a time
const describeQueue = [];
let describing = 0;
function describe(row) {
  if (!state.keys && !isNup(row.item.path) && !row.item.dump) return;
  if (describeQueue.includes(row)) return;
  describeQueue.push(row);
  pumpDescribe();
}
function pumpDescribe() {
  while (describing < 2 && describeQueue.length) {
    const row = describeQueue.shift();
    if (!state.rows.has(row.item.path)) continue;
    describing++;
    describeFile(row.item.path).then(game => {
      row.game = game;
      // a dump folder has its size once its files are added up
      if (row.item.dump && game && game.size) { row.item.size = game.size; summary(); }
      if (state.sort.key === "name") sortSoon();
    }).catch(() => { }).finally(() => { row.described = true; paint(row); warnSoon(); describing--; pumpDescribe(); });
  }
}

function paint(row) {
  const cell = row.tr.querySelector(".state");
  if (row.painted !== undefined && row.painted !== row.status && ["ok", "failed", "modified", "skipped"].includes(row.status)) {
    replay("ended-" + row.status, row.tr);
    row.endedAt = performance.now();
  }
  row.painted = row.status;
  const note = row.tr.querySelector(".note");
  const title = row.tr.querySelector(".title");
  const file = row.tr.querySelector(".file");
  const icon = row.tr.querySelector(".icon");
  if (row.game && row.game.container === "DUMP") {
    // a dump folder: its game, its newest version, and that it is a folder
    title.textContent = row.game.name;
    file.textContent = `${row.game.titleId} · v${row.game.latest} · ${t("dumpFolder")}`;
    if (row.game.size) row.tr.querySelector(".size").textContent = size(row.game.size);
  } else if (row.game && row.game.name) {
    title.textContent = row.game.name;
    file.textContent = `${row.game.titleId} · v${row.game.version} · ${t("gameKind")(row.game.type)} · ${row.item.name}`;
  } else {
    // the name of the file without its [title ID][version] tags, which go under it
    const tags = row.item.name.match(/(\s*\[[^\]]*\])+\s*$/);
    title.textContent = tags ? row.item.name.slice(0, tags.index).trim() || row.item.name : row.item.name;
    file.textContent = row.game ? `${row.game.titleId} · v${row.game.version} · ${t("gameKind")(row.game.type)}` : tags ? tags[0].trim() : "";
  }
  // a file in an experimental format of NXPress says so beside its name, "Experimental" and the
  // format, so it is found again before a program that reads plain NSZ only gets it (#58)
  if (row.game && row.game.format) {
    const why = t("experimentalWhy")(row.game.format.replace("+", ", "));
    const mark = document.createElement("span");
    mark.className = "exp-mark";
    mark.textContent = t("experimentalMark");
    mark.title = why;
    const format = document.createElement("span");
    format.className = "exp-format";
    format.textContent = row.game.format.replace("+", " + ");
    format.title = why;
    title.append(mark, format);
  }
  // what a dump folder holds, and the name of its NUP, until it is worked on
  row.tr.querySelector(".dump-plan")?.remove();
  if (row.game && row.game.container === "DUMP" && !row.status && state.mode === "pack") {
    const plan = document.createElement("div");
    plan.className = "dump-plan";
    plan.innerHTML = `<div class="dump-pieces"></div><div class="dump-arrow">→ <b></b></div>`;
    for (const piece of row.game.pieces || []) {
      const chip = document.createElement("i");
      chip.textContent = t("gameKind")(piece.type) + (piece.type === "UPD" ? ` v${piece.version}` : piece.type === "DLC" ? ` ${piece.titleId}` : "");
      plan.querySelector(".dump-pieces").append(chip);
    }
    plan.querySelector("b").textContent = (row.game.nupName || "").replace(/\.nup$/i, packNx() ? ".nx" : ".nup");
    plan.querySelector(".dump-arrow").hidden = !row.game.nupName;
    // an image can be chosen for its NUP: instead of titledb's, or of the icon of its game data
    if (!row.game.icon) plan.append(coverLine(row));
    file.after(plan);
  }
  // a NUP or a .nx in Combine: the file it becomes in the format chosen, or that it stays
  row.tr.querySelector(".emu-plan")?.remove();
  if (state.mode === "pack" && !row.status && isNup(row.item.path)) {
    const plan = document.createElement("div");
    plan.className = "dump-plan emu-plan";
    const target = emuTarget(row.item.path);
    const name = row.item.path.split(/[\\/]/).pop();
    plan.innerHTML = `<div class="dump-arrow"></div>`;
    if (target) {
      plan.querySelector(".dump-arrow").innerHTML = "→ <b></b>";
      plan.querySelector("b").textContent = name.replace(/\.(nup|nx)$/i, target);
    } else plan.querySelector(".dump-arrow").textContent = t("emuStays");
    file.after(plan);
  }
  // a NUP in Split: what to take out of it, its game, its updates, its DLC and its icon (#138)
  row.tr.querySelector(".split-parts")?.remove();
  // a NUP in Rename: its title and its image (#144)
  // kept as it is while its title is written
  const nupEdit = row.tr.querySelector(".nup-edit");
  if (!(nupEdit && row.nameEditing && nupEdit.contains(document.activeElement))) {
    nupEdit?.remove();
    if (row.game && row.game.container === "NUP" && !row.status && state.mode === "rename") file.after(nupEditLine(row));
  }
  if (row.game && row.game.container === "NUP" && !row.status && state.mode === "split") file.after(splitPartsLine(row));
  // a warning of the list shows until the file is worked on; in Verify and Details, which leave
  // the file as it is, it stays after the work too, where it is looked at most (#136)
  let warn = row.tr.querySelector(".list-warn");
  if (row.warn && (!row.status || ["verify", "info"].includes(state.mode))) {
    if (!warn) {
      warn = document.createElement("div");
      warn.className = "list-warn";
      file.after(warn);
    }
    warn.textContent = row.warn;
  } else warn?.remove();
  if (row.game && row.game.icon) {
    icon.src = row.game.icon;
    icon.hidden = false;
    coverTone(row.game);
    row.tr.querySelector(".cover").hidden = true;
  } else if (row.item.dump && state.mode === "pack") {
    // the image chosen in Combine is the cover of its row until the NUP is made, and goes when removed
    const chosen = row.item.cover && !row.status;
    if (chosen) icon.src = row.item.cover.preview;
    icon.hidden = !chosen;
    row.tr.querySelector(".cover").hidden = !!chosen;
  }
  // the cover shimmers while the game is read
  row.tr.querySelector(".cover").classList.toggle("loading", (!!state.keys || isNup(row.item.path) || !!row.item.dump) && !row.described);
  // in the grid, the cover fills up with the progress of its file
  const game = row.tr.querySelector(".game");
  game.classList.toggle("working", row.status === "work");
  row.tr.classList.toggle("waiting", row.status === "waiting");
  paintThreads(row);
  if (row.status === "work") {
    const share = row.total ? row.done / row.total : 0;
    // a file in steps (the work, then the check) has its bar split in them, each in its colour:
    // the ones done stay full and only the one being done fills up
    const steps = stepsOf(row);
    const index = steps.indexOf((row.step || "").split(" ")[0]);
    const split = steps.length > 1 && index >= 0;
    // the bar and the cover are kept from one update to the next, so they fill up smoothly
    // instead of jumping; a new step (or file) starts them again at once
    const shape = split ? `segs|${steps.join(",")}|${index}` : `bar|${row.step || ""}`;
    const fresh = cell.firstElementChild?.dataset.shape !== shape;
    if (fresh) {
      cell.innerHTML = split
        ? `<div class="step"><i class="dot"></i><span></span></div><div class="segs">` +
          steps.map((step, i) => `<span class="seg tone-${stepTone(step)}${i < index ? " done" : ""}">${i === index ? "<div></div>" : ""}</span>`).join("") + `</div>`
        : `<div class="step"></div><div class="bar"><div></div></div>`;
      cell.firstElementChild.dataset.shape = shape;
      game.classList.add("refill");
    }
    game.style.setProperty("--share", (share * 100).toFixed(1) + "%");
    game.dataset.share = Math.floor(share * 100) + "%";
    if (fresh) {
      // the start of a step is taken at once, and the cover fills from there on
      void getComputedStyle(game).getPropertyValue("--share");
      game.classList.remove("refill");
    }
    if (split) {
      cell.querySelector(".step .dot").className = "dot tone-" + stepTone(steps[index]);
      cell.querySelector(".step span").textContent = `${state.paused ? t("paused") : stepText(row.step)} · ${index + 1}/${steps.length} · ${Math.floor(share * 100)}%`;
      cell.querySelector(".segs div").style.width = (share * 100).toFixed(1) + "%";
    } else {
      cell.querySelector(".step").textContent = `${state.paused ? t("paused") : stepText(row.step)} · ${Math.floor(share * 100)}%`;
      cell.querySelector(".bar div").style.width = (share * 100).toFixed(1) + "%";
    }
  } else if (row.status === "waiting") {
    cell.innerHTML = `<span class="badge waiting"></span>`;
    cell.firstChild.textContent = t("waiting");
  } else if (row.status === "ok") {
    cell.innerHTML = `<span class="badge ok"></span>`;
    cell.firstChild.textContent = stateWord("ok", row.mode);
    // the space saved: the bar of the original shrinks to the new file, once, as the file ends
    if (row.after > 0 && row.item.size > row.after) {
      const share = row.after / row.item.size;
      const since = performance.now() - (row.endedAt || -1e9);
      const bar = document.createElement("div");
      bar.className = "saving" + (since < 1200 ? " shrink" : "");
      bar.style.setProperty("--to", (share * 100).toFixed(1) + "%");
      bar.style.setProperty("--since", -Math.min(since, 1200) + "ms");
      bar.innerHTML = `<div></div><small></small>`;
      bar.querySelector("small").textContent = "−" + Math.round((1 - share) * 100) + "%";
      bar.title = `${size(row.item.size)} → ${size(row.after)}`;
      cell.append(bar);
    }
  } else if (row.status === "skipped") {
    // left as it is, with why: neither done nor failed
    cell.innerHTML = `<span class="badge skipped"></span>`;
    cell.firstChild.textContent = t("skipped");
  } else if (row.status === "modified") {
    // checked, with NCA files a tool rewrote but nothing damaged: orange, as red is for errors (#42)
    cell.innerHTML = `<span class="badge modified"></span>`;
    cell.firstChild.textContent = t("modified");
  } else if (row.status === "failed") {
    cell.innerHTML = `<span class="badge ${row.error === "cancelled" ? "waiting" : "failed"}"></span>`;
    cell.firstChild.textContent = row.error === "cancelled" ? t("cancelled") : stateWord("failed", row.mode, damaged(row.status, row.error));
  } else {
    cell.innerHTML = "";
  }
  note.className = "note" + (row.status === "failed" ? " bad" : row.status === "skipped" || row.status === "modified" ? " warn" : "");
  note.textContent = noteText(row.status === "failed" ? (row.error === "cancelled" ? "" : row.error) : row.note);
  // an error of a kind known is told in the words of the window; what NXPress said, under What to do
  const kind = row.status === "failed" && row.error && row.error !== "cancelled" ? adviceFor(row.error) : "";
  if (kind && kind !== "adviceGeneric" && t(kind + "Short")) note.textContent = t(kind + "Short");
  // what keeps Eglantine and Lichii from opening a NUP checked whole, from starting its game or
  // from showing it right goes on a line of its own, in orange: the note stays grey, as the file
  // is whole
  row.tr.querySelector(".emu-warn")?.remove();
  if (row.status === "ok" && (isNup(row.item.path) || row.mode === "extract")) {
    const [kept, warn] = (isNup(row.item.path) ? splitEmulators : splitClash)(row.note);
    if (warn) {
      note.textContent = noteText(kept);
      const line = document.createElement("div");
      line.className = "emu-warn";
      line.textContent = noteText(warn);
      note.after(line);
    }
  }
  // an error, or a file modified, opens to say what to do, with its detail to copy; it stays
  // open while drawn again
  row.tr.querySelector(".error-more")?.remove();
  const detail = row.status === "modified" ? row.note : row.status === "failed" && row.error !== "cancelled" ? row.error : "";
  if (detail) {
    const more = document.createElement("details");
    more.className = "error-more";
    more.open = !!row.open;
    more.ontoggle = () => { row.open = more.open; };
    more.innerHTML = `<summary></summary><p></p><code class="error-raw"></code><button class="link small-link"></button>`;
    more.querySelector("summary").textContent = t("errorWhat");
    more.querySelector("p").textContent = t(adviceFor(detail));
    more.querySelector(".error-raw").textContent = noteText(detail);
    more.querySelector("button").textContent = t("copyDetail");
    more.querySelector("button").onclick = () => { window.runtime.ClipboardSetText(`${row.item.path}\n${detail}`); showToast(t("detailCopied")); };
    // a file a tool changed, compressed: Rebuild makes a clean package of its original, which
    // is still there (#171)
    const run = state.lastRun;
    if (row.status === "modified" && adviceFor(detail) === "adviceChanged" && !/--skip-modified/.test(detail) && run && !run.request.removeSource) {
      const rebuild = document.createElement("button");
      rebuild.className = "outline";
      rebuild.textContent = t("rebuildClean");
      rebuild.onclick = () => start("compress", { files: [row.item.path], rebuild: true, removeSource: false, watch: false, optimize: false, sparse: false, archive: false, skipModified: false });
      more.querySelector(".error-raw").before(rebuild);
    }
    note.after(more);
  }
  if (!row.status && state.mode === "rename" && row.preview && row.preview !== row.item.name) {
    note.textContent = "→ " + row.preview;
  }
  renderCard(row);
  // the new file shows in its folder from a button beside the name of its game: it says which game
  // it is for, and adds no line to the row (#61)
  if (row.output) {
    const open = document.createElement("button");
    open.className = "folder-btn";
    open.title = `${t("showFolder")}: ${row.output}`;
    open.setAttribute("aria-label", t("showFolder"));
    open.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7.5V18a1.5 1.5 0 0 0 1.5 1.5h15A1.5 1.5 0 0 0 21 18V9a1.5 1.5 0 0 0-1.5-1.5h-7.2L10.6 5.5H4.5A1.5 1.5 0 0 0 3 7.5z"/></svg>`;
    open.onclick = event => { event.stopPropagation(); app().ShowFile(row.output); };
    title.append(open);
  }
  // the button that takes the file out of the list says so, in the language chosen
  const remove = row.tr.querySelector(".remove button");
  remove.title = t("menuRemove");
  remove.setAttribute("aria-label", t("menuRemove"));
}

// rowOf is the row of a file the work tells about, added when the list has none: a file a watch
// found, or the new file of a pack of one file, which is a result and not a file to work on
function rowOf(file) {
  if (!state.rows.has(file)) {
    const run = state.lastRun;
    add({ path: file, name: file.split(/[\\/]/).pop(), size: null, result: onePack(run) && file === run.request.pack });
  }
  return state.rows.get(file);
}

// the games left out by hand in the section shown: Combine and Extract keep their own choice
const skipOf = (mode = state.mode) => state.skipGames[mode] || (state.skipGames[mode] = new Set());

// what Extract takes of the games (#189): the boxes of its section, the DLC left out one by one, and
// whether it all goes in one folder, which needs the game or its update to put the DLC with
function extractParts() {
  const [noGame, noUpdate, noDlc] = ["extract-game", "extract-update", "extract-dlc"].map(id => !$(id).checked);
  return { noGame, noUpdate, noDlc, leftDlc: [...state.leftDlc], merged: state.extractMerged && !(noGame && noUpdate) };
}
// the section says what the choice makes: which folders, and what Combine then makes of them
function paintExtract() {
  const parts = extractParts();
  const alone = parts.noGame && parts.noUpdate, none = alone && parts.noDlc;
  $("extract-none").hidden = !none;
  for (const button of document.querySelectorAll("[data-extract-merged]")) {
    const merged = button.dataset.extractMerged === "yes";
    button.classList.toggle("on", merged === parts.merged);
    button.setAttribute("aria-checked", merged === parts.merged);
    button.disabled = merged && alone;
  }
  $("extract-folders-hint").textContent = t(alone ? "extractMergedNeeds" : parts.merged ? "extractMergedHint" : "extractSeparateHint");
  const left = parts.noGame || parts.noUpdate || parts.noDlc || state.extractGames.some(game => (game.dlcIds || []).some(id => state.leftDlc.has(id)));
  $("extract-combine-warning").hidden = none || !parts.merged && !left;
  $("extract-combine-warning").textContent = t(parts.merged ? "extractMergedWarning" : "extractPartsWarning");
}
// what is taken of a game of Extract, in its row: the game, its update and its DLC, crossed out
// when they are left out. The one of its DLC opens a box for each of them. False when nothing of
// the game is taken
function extractPills(game, item, pill) {
  const parts = extractParts();
  const left = (game.dlcIds || []).filter(id => state.leftDlc.has(id)).length, taken = parts.noDlc ? 0 : game.dlcs - left;
  pill(t("planGame"), "game").classList.toggle("out", parts.noGame);
  if (game.update) pill(t("planUpdate")(game.update), "update").classList.toggle("out", parts.noUpdate);
  if (!game.dlcs) return !(parts.noGame && (parts.noUpdate || !game.update));
  const tell = left && !parts.noDlc ? t("planDlcOf")(taken, game.dlcs) : t("planDlc")(game.dlcs);
  const dlc = pill(tell, "dlc", parts.noDlc ? "span" : "button");
  dlc.classList.toggle("out", !taken);
  if (!parts.noDlc) {
    const open = state.dlcOpen === game.id;
    dlc.type = "button";
    dlc.dataset.key = game.id;
    dlc.setAttribute("aria-expanded", open);
    dlc.onclick = event => { event.preventDefault(); state.dlcOpen = open ? "" : game.id; drawPlan(); };
    if (open) item.append(dlcBoxes(game));
  }
  return !(parts.noGame && (parts.noUpdate || !game.update) && !taken);
}
// a box for each DLC of a game, by its name when it is known; with many, one for all of them first
function dlcBoxes(game) {
  const list = document.createElement("div");
  list.className = "plan-dlc";
  const known = state.dlc.get(game.id);
  const names = new Map(known ? [...known.out, ...(known.soon || [])].map(dlc => [dlc.id, dlc]) : []);
  const box = (key, text, checked, change) => {
    const label = document.createElement("label");
    label.className = "check";
    label.innerHTML = `<input type="checkbox"><span></span>`;
    label.lastChild.textContent = text;
    Object.assign(label.firstChild, { checked, onchange: event => { change(event.target.checked); drawPlan(); render(); previewPacks(); } });
    label.firstChild.dataset.key = key;
    list.append(label);
    return label.firstChild;
  };
  const choose = (ids, on) => { for (const id of ids) if (on) state.leftDlc.delete(id); else state.leftDlc.add(id); };
  if (game.dlcIds.length > 5) {
    const left = game.dlcIds.filter(id => state.leftDlc.has(id)).length;
    box(game.id + "-all", t("extractAllDlc"), !left, on => choose(game.dlcIds, on)).indeterminate = left > 0 && left < game.dlcIds.length;
  }
  for (const id of game.dlcIds) {
    const row = [...state.rows.values()].find(one => one.game && one.game.type === "DLC" && one.game.titles === 1 && one.game.titleId.toUpperCase() === id);
    box(id, dlcName(names.get(id) || { id, name: row && row.game.name }, game), !state.leftDlc.has(id), on => choose([id], on));
  }
  return list;
}

// the packs by game the list would make, before they are made: each game with a box to leave it
// out; a game packed before where its pack would go, and a game of one file, are left out. In
// Extract, the folders by game: one there already, and a game that is not in the list, are too
let packTimer = 0;
function previewPacks() {
  clearTimeout(packTimer);
  packTimer = setTimeout(async () => {
    const extracts = state.mode === "extract";
    if (state.mode !== "pack" && !extracts) return;
    // the NUP of each dump folder is named by the same template as the packs of each game, and by
    // it with dump folders only; with one file of the others, by the name of its game
    const dumps = state.items.filter(item => item.dump).map(item => item.path);
    if (dumps.length) {
      const names = await app().NupNames(dumps, packEach() ? state.packTemplate : "") || {};
      for (const path of dumps) {
        const row = state.rows.get(path);
        if (row && row.game && names[path] && row.game.nupName !== names[path]) { row.game.nupName = names[path]; paint(row); }
      }
    }
    if (!extracts && (!($("pack-games").checked || $("pack-emu").checked) || onlyDumps())) return;
    const emu = !extracts && packEmu();
    const paths = pickedItems().map(item => item.path);
    const ask = extracts ? () => app().ExtractPlan(paths, state.sources, state.output, state.extractTemplate, extractParts()) : () => app().PackPlan(paths, state.sources, state.output, state.packTemplate);
    const plan = paths.length && state.keys ? await ask() || [] : [];
    if (extracts) { state.extractGames = plan; paintExtract(); }
    paintPlan(plan, extracts, emu);
  }, 300);
}
// the games of Extract drawn again as soon as something of their choice changes, without asking for them
const drawPlan = () => paintPlan(state.extractGames, true, false);
function paintPlan(plan, extracts, emu) {
  const list = $(extracts ? "extract-plan" : "pack-plan");
  const left = skipOf();
  // the same games drawn again stay still, and the box or the button pressed keeps the focus
  list.classList.toggle("still", extracts && [...list.children].map(item => item.dataset.id).join() === plan.map(game => game.id).join());
  const focus = list.contains(document.activeElement) ? document.activeElement.dataset.key : "";
  const scrolled = list.querySelector(".plan-dlc")?.scrollTop || 0;
  list.innerHTML = "";
  $(extracts ? "extract-plan-empty" : "pack-plan-empty").hidden = plan.length > 0;
  plan.forEach((game, i) => {
    const item = document.createElement("li");
    item.style.animationDelay = Math.min(i, 12) * 25 + "ms";
    item.dataset.id = game.id;
    // a game alone makes its NUP too; a SuperNSP needs two files
    const alone = !emu && !extracts && game.files.length < 2;
    // the update and the DLC are extracted with their game, which has to be in the list
    const gameless = extracts && game.titles === game.dlcs + (game.update ? 1 : 0);
    const blocked = alone || gameless || (!emu && !!game.packed && (extracts || !$("overwrite").checked));
    item.innerHTML = `<label class="check"><input type="checkbox"><span><b></b><small></small></span></label>`;
    const box = item.querySelector("input");
    box.checked = !blocked && !left.has(game.id);
    box.disabled = blocked;
    box.onchange = () => { if (box.checked) left.delete(game.id); else left.add(game.id); item.classList.toggle("off", !box.checked); };
    item.classList.toggle("off", !box.checked);
    item.querySelector("b").textContent = game.name;
    item.querySelector("small").textContent = gameless ? t("warnNoGame") : game.packed ? t(extracts ? "extractThere" : "packPlanPacked")(game.packed) : alone ? t("packPlanOne") : t("packPlanFiles")(game.files.length);
    if (emu || extracts && !blocked) {
      // what its NUP or its folder holds, and when nx2-flow does not open it (more than 64 titles)
      const small = item.querySelector("small");
      small.textContent = "";
      const pills = document.createElement("span");
      pills.className = "pills";
      const pill = (text, kind, tag = "span") => { const p = document.createElement(tag); p.className = "pill " + kind; p.textContent = text; pills.append(p); return p; };
      if (extracts) {
        // a game with nothing ticked is left out, and says so
        if (!extractPills(game, item, pill)) {
          box.checked = false;
          box.disabled = true;
          item.classList.add("off");
          pills.append(Object.assign(document.createElement("span"), { textContent: t("extractNothing") }));
        }
      } else {
        pill(t("planGame"), "game");
        if (game.update) pill(t("planUpdate")(game.update), "update");
        if (game.dlcs) pill(t("planDlc")(game.dlcs), "dlc");
      }
      small.append(pills);
      if (emu && game.titles > 64) {
        const warn = document.createElement("span");
        warn.className = "plan-warn";
        warn.textContent = "⚠ " + t("planNx2flow")(game.titles);
        small.append(warn);
      }
    }
    list.append(item);
  });
  if (scrolled) { const boxes = list.querySelector(".plan-dlc"); if (boxes) boxes.scrollTop = scrolled; }
  if (focus) [...list.querySelectorAll("[data-key]")].find(element => element.dataset.key === focus)?.focus();
}
