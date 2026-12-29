"use strict";

// the kind of package a file is, by what it holds, and what its program may use (main.npdm), each
// with its help on the ⓘ of its name; an incomplete one in orange, with what it is missing
let cardFactHelps = 0;
function cardFacts(card) {
  if (!card.origin && !card.permissions) return null;
  const list = document.createElement("dl");
  list.className = "card-facts";
  const add = (name, value, help, warn) => {
    const term = document.createElement("dt");
    const label = document.createElement("span");
    const hint = document.createElement("span");
    label.textContent = name;
    hint.className = "help-text";
    hint.id = "card-fact-help-" + ++cardFactHelps;
    hint.textContent = help;
    label.classList.add("has-help");
    label.dataset.help = hint.id;
    label.tabIndex = 0;
    label.setAttribute("aria-describedby", hint.id);
    helpOwners.set(label, label);
    term.append(label, hint);
    const detail = document.createElement("dd");
    detail.textContent = value;
    if (warn) detail.className = "warn";
    list.append(term, detail);
  };
  if (card.origin) {
    const origin = card.origin;
    const missing = (origin.missing || []).map(content => t("missingNca")(content.kind, content.title)).concat((origin.missingTickets || []).map(id => t("missingTicket")(id)));
    const value = (t("originKinds")[origin.kind] || origin.kind) + (missing.length ? " · " + t("originMissing")(missing.join(", ")) : "");
    add(t("cardOrigin"), value, t("originHelps")[origin.kind] || "", origin.kind === "incomplete");
  }
  if (card.permissions) {
    const npdm = card.permissions, kernel = npdm.kernel || {};
    const parts = [t("permissionsLine")((npdm.services || []).length, (kernel.systemCalls || []).length, kernel.minCore || 0, kernel.maxCore || 0)];
    if ((npdm.hosts || []).length) parts.push(t("permissionsOffers")(npdm.hosts.length));
    if (kernel.allowDebug || kernel.forceDebug) parts.push(t("permissionsDebug"));
    add(t("cardPermissions"), parts.join(" · "), t("permissionsHelp"), false);
  }
  return list;
}

// Full report, at the end of the card of a file in Details
function reportButton(row) {
  const button = document.createElement("button");
  button.className = "outline card-report";
  button.textContent = t("reportOpen");
  button.onclick = () => openReport(row, button);
  return button;
}

// the part of the note of a NUP that tells what keeps Eglantine and Lichii from opening it, from
// starting its game or from showing it right: always at its end, after "; " (the note before it,
// and that part, as NXPress gives them in English); "" when they read it well
function splitEmulators(note) {
  const found = /(^|; )Eglantine and Lichii (do not open it:|cannot start it:|show its )/.exec(note || "");
  if (!found) return [note || "", ""];
  return [note.slice(0, found.index), note.slice(found.index + found[1].length)];
}
// the note of a game extracted into one folder apart from the DLC that stayed out of it, which goes
// in orange too: it is not where it was asked (#189)
function splitClash(note) {
  const found = /; (\d+ DLC in (?:a folder of its own|folders of their own): [^;]*)/.exec(note || "");
  return found ? [note.replace(found[0], ""), found[1]] : [note || "", ""];
}

// the card of a NUP: its size beside the one of its files uncompressed, then a line for each of
// its packages (the game, an update, a DLC) with who it is and its files; the size as stored is
// told only where it differs, for the files stored with zstd. Under them, whether Eglantine and
// Lichii read it well, as the cards of the other files tell what reads them, and in orange what
// keeps them from it, with a button to write its metadata again when it is counted from 0.
// the name of the game of a NUP in its card, which can be changed where it is: Edit name opens a
// field with it, and Save writes it in the NUP (#144, brought from the edition of QuickWick, PR #151)
function nupNameLine(row, label = "editName") {
  const line = document.createElement("div");
  line.className = "nup-name-edit";
  if (!row.nameEditing) {
    const edit = document.createElement("button");
    edit.className = "outline";
    edit.textContent = t(label);
    edit.disabled = state.busy;
    edit.onclick = () => { row.nameEditing = true; refreshNup(row); row.tr.querySelector(".nup-name-edit input")?.focus(); };
    line.append(edit);
    if (row.nameNote) {
      const said = document.createElement("span");
      said.className = "say";
      said.textContent = row.nameNote;
      line.append(said);
    }
    return line;
  }
  line.innerHTML = `<input type="text" maxlength="200" spellcheck="false"><button class="primary small"></button><button class="quiet"></button>`;
  const [input] = line.querySelectorAll("input");
  const [save, cancel] = line.querySelectorAll("button");
  input.value = row.nameDraft ?? shownName(row);
  input.oninput = () => { row.nameDraft = input.value; };
  input.setAttribute("aria-label", t("editName"));
  save.textContent = t("saveName");
  cancel.textContent = t("cancel");
  // why the last try failed, in orange, until another try
  if (row.nameFailed) {
    const said = document.createElement("p");
    said.className = "say warning";
    said.textContent = row.nameFailed;
    line.append(said);
  }
  const close = () => { row.nameEditing = false; row.nameFailed = ""; row.nameDraft = undefined; refreshNup(row); };
  cancel.onclick = close;
  input.onkeydown = event => { if (event.key === "Enter") save.click(); if (event.key === "Escape") close(); };
  save.onclick = async () => {
    const name = input.value.trim();
    if (!name || name === shownName(row)) { close(); return; }
    save.disabled = cancel.disabled = input.disabled = true;
    try {
      await app().EditNupTitle(row.item.path, name);
      row.nameEditing = false;
      row.nameFailed = "";
      row.nameDraft = undefined;
      row.nameNote = t("nameChanged");
      row.card = await app().Card(row.item.path);
      row.game = await describeFile(row.item.path);
      paint(row);
      // in Rename, the new name of the file comes from the new title
      if (state.mode === "rename") previewNames();
    } catch (error) {
      row.nameFailed = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
    }
    refreshNup(row);
  };
  return line;
}

// the card of a NUP in Details, or its row in Rename, drawn again once its title or image changed
function refreshNup(row) {
  if (state.mode === "info") renderCard(row);
  else paint(row);
}

// a NUP in Rename: its title and its image changed where its name is made, as the new name of the
// file comes from them (#144); the same as in its card in Details. The icons a game carries itself,
// in each language, are kept.
function nupEditLine(row) {
  const box = document.createElement("div");
  box.className = "nup-edit";
  const names = nupNameLine(row, "editTitle");
  box.append(names);
  const card = row.card;
  if (!row.nameEditing && !(card && card.gameIcons)) {
    const image = document.createElement("button");
    image.className = "outline";
    image.textContent = t("changeImage");
    image.disabled = state.busy;
    image.setAttribute("aria-expanded", row.iconChanging ? "true" : "false");
    image.onclick = async () => {
      image.disabled = true;
      if (!row.card) row.card = await app().Card(row.item.path).catch(() => null);
      const own = !!(row.card && row.card.gameIcons);
      row.iconChanging = !row.iconChanging && !own;
      row.iconFailed = "";
      row.iconNote = own ? t("nupGameIcons") : "";
      paint(row);
      row.tr.querySelector(".nup-edit .nup-no-icon button")?.focus();
    };
    names.querySelector("button").after(image);
  }
  if (row.iconNote && !row.iconChanging) {
    const said = document.createElement("p");
    said.className = "say";
    said.textContent = row.iconNote;
    box.append(said);
  }
  if (row.iconChanging) box.append(iconLine(row, !!(card ? card.icon : row.game.icon)));
  return box;
}

function renderNupCard(element, card, row) {
  element.innerHTML = `<div class="card-sizes"><span class="kind"></span><div class="card-bar"><div></div></div><small></small></div><ul class="nup-packages"></ul><div class="tags"></div>`;
  // a .nx is only read: its name is not changed, and what reads it is not told yet
  const nx = card.kind === "NX";
  if (!nx) element.querySelector(".nup-packages").before(nupNameLine(row));
  for (const name of nx ? [] : ["Eglantine", "Lichii"]) {
    const tag = document.createElement("i");
    tag.className = card.emulatorsOk ? "yes" : "warn";
    tag.textContent = name;
    element.querySelector(".tags").append(tag);
  }
  if (!nx && !card.emulatorsOk && card.emulators) {
    const fix = document.createElement("div");
    fix.className = "card-fix";
    fix.innerHTML = `<p class="warning"></p>`;
    fix.querySelector("p").textContent = noteText(card.emulators);
    if (card.zeroBased) {
      const button = document.createElement("button");
      button.className = "outline";
      button.textContent = t("fixForEmulators");
      button.disabled = state.busy;
      button.onclick = () => fixNupMeta(row, button);
      fix.append(button);
    }
    element.querySelector(".tags").after(fix);
  }
  element.querySelector(".kind").textContent = card.kind;
  const whole = Math.max(card.decompressed, card.size);
  element.querySelector(".card-bar div").style.width = (whole ? card.size / whole * 100 : 100).toFixed(1) + "%";
  element.querySelector("small").textContent = t("cardNup")(size(card.size), size(card.decompressed));
  for (const pkg of card.packages) {
    const line = document.createElement("li");
    // its kind, who it is (its name, then its title ID and versions), then its files,
    // its size uncompressed and as stored, each a figure with its name under it (#145)
    line.innerHTML = `<span class="k"></span><span class="who"><b></b><small></small></span><span class="stats">` + `<span class="stat"><b></b><small></small></span>`.repeat(3) + `</span>`;
    line.querySelector(".k").textContent = t("gameKind")(pkg.type);
    line.querySelector(".who b").textContent = pkg.name || "";
    line.querySelector(".who b").hidden = !pkg.name;
    // the publisher is in the full report: the line stays one line (#145)
    line.querySelector(".who small").textContent = [pkg.titleId, `v${pkg.version}`, pkg.shown].filter(Boolean).join(" · ");
    line.querySelector(".who").title = [pkg.name, pkg.publisher].filter(Boolean).join(" · ");
    const stats = [[pkg.files.toLocaleString(state.language), t("nupColFiles")], [size(pkg.size), t("nupColUncompressed")], [size(pkg.stored), t("nupColCompressed")]];
    line.querySelectorAll(".stat").forEach((stat, i) => {
      stat.querySelector("b").textContent = stats[i][0];
      stat.querySelector("small").textContent = stats[i][1];
    });
    element.querySelector(".nup-packages").append(line);
  }
  // a package whose NACP keeps its names compressed and they cannot be read: its name may show broken
  const unreadable = card.packages.filter(pkg => pkg.namesUnreadable);
  if (unreadable.length) {
    const note = document.createElement("p");
    note.className = "warning";
    note.textContent = t("nupNamesUnreadable")(unreadable.map(pkg => `${t("gameKind")(pkg.type)} v${pkg.version}`).join(", "));
    element.querySelector(".nup-packages").after(note);
  }
  renderNupIcon(element, card, row);
}

// the icon of a NUP in its card, at its left; a NUP without one (made of a dump folder without
// control data) tells it, with a button for the icon of its game in titledb, one to search an
// image in the eShop (#102) and one for an image of one's own (#97), or one pasted. One given an
// icon already can have it changed (#103), unless it carries the icons of the game itself
let nupIconHelps = 0;
function renderNupIcon(element, card, row) {
  if (card.icon) {
    const image = document.createElement("img");
    image.alt = "";
    image.src = card.icon;
    // the icon itself is what changes it, in place of a button under the card (#145); not the
    // icons the game carries itself, which are kept
    const icon = card.gameIcons ? image : document.createElement("button");
    icon.className = "nup-icon";
    if (!card.gameIcons) {
      icon.classList.add("nup-icon-change");
      icon.title = t("changeImage");
      icon.setAttribute("aria-label", t("changeImage"));
      icon.disabled = state.busy;
      icon.append(image);
      icon.onclick = () => {
        row.iconChanging = !row.iconChanging;
        row.iconFailed = "";
        renderCard(row);
        row.tr.querySelector(".nup-no-icon button")?.focus();
      };
    }
    element.classList.add("has-icon");
    element.prepend(icon);
    // what was just done to give it: where the icon comes from, and the size of an image chosen
    let last = element.querySelector(".tags");
    if (row.iconNote) {
      const said = document.createElement("p");
      said.className = "nup-icon-note";
      said.textContent = row.iconNote;
      last.after(said);
      last = said;
    }
    if (card.gameIcons || !row.iconChanging) return;
    last.after(iconLine(row, true));
    return;
  }
  if (!card.noIcon) return;
  element.querySelector(".tags").after(iconLine(row, false));
}

// the line of the ways a NUP gets an icon: titledb, a search in the eShop, an image of one's own,
// or one pasted; with replace, the icon it carries is changed, and the line can be closed
function iconLine(row, replace) {
  const line = document.createElement("div");
  line.className = "card-fix nup-no-icon";
  line.innerHTML = `<p class="say"></p><button class="outline"></button><span class="help-text"></span><button class="outline"></button><button></button><span class="paste-hint"></span>`;
  const [fromTitledb, search, choose] = line.querySelectorAll("button");
  const help = line.querySelector(".help-text");
  const say = line.querySelector(".say");
  // why the last try gave it none stays in the line, in orange, until another try
  say.textContent = row.iconFailed || t(replace ? "changeImageSay" : "nupNoIcon");
  say.classList.toggle("warning", !!row.iconFailed);
  fromTitledb.textContent = t("iconFromTitledb");
  help.id = "nup-icon-help-" + ++nupIconHelps;
  help.textContent = t("iconFromTitledbHelp");
  fromTitledb.classList.add("has-help");
  fromTitledb.dataset.help = help.id;
  fromTitledb.setAttribute("aria-describedby", help.id);
  search.textContent = t("searchImage");
  choose.textContent = t("chooseImage");
  line.querySelector(".paste-hint").textContent = t("pasteHint");
  const buttons = [fromTitledb, search, choose];
  if (replace) {
    const close = document.createElement("button");
    close.className = "quiet";
    close.textContent = t("cancel");
    close.onclick = () => {
      row.iconChanging = false;
      row.iconFailed = "";
      refreshNup(row);
    };
    line.querySelector(".paste-hint").before(close);
    buttons.push(close);
  }
  for (const button of buttons) button.disabled = state.busy;
  fromTitledb.onclick = () => giveNupIcon(row, () => app().FixNupIcon(row.item.path, replace));
  search.onclick = () => openCoverSearch(row, replace, search);
  // an image of one's own, cropped before it is given; a crop cancelled gives nothing
  choose.onclick = () => giveNupIcon(row, async () => {
    const cover = await chooseImage();
    if (!cover) return "";
    const crop = await cropImage(cover);
    if (!crop) return "";
    return app().SetNupIcon(row.item.path, cover.path, crop, replace);
  });
  // an image pasted goes to the NUP whose line was used last
  const aim = () => { iconTarget = { row, replace }; };
  line.addEventListener("pointerdown", aim);
  line.addEventListener("focusin", aim);
  if (!iconTarget || iconTarget.row === row || !document.body.contains(iconTarget.row.tr)) aim();
  return line;
}

// the NUP an image pasted (Ctrl+V) goes to: the one whose line of the icon was used last, or
// the one the window to search is open for
let iconTarget = null;

// reads an image pasted, as an address of data; null when what was pasted is no image
function pastedImage(event) {
  const items = event.clipboardData ? [...event.clipboardData.items] : [];
  const file = items.find(item => item.kind === "file" && item.type.startsWith("image/"))?.getAsFile();
  if (!file) return null;
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}
