"use strict";

function applyPalette() {
  if (state.palette === "nxpress") document.documentElement.removeAttribute("data-palette");
  else document.documentElement.dataset.palette = state.palette;
}
// ---- Settings: the tools of the side menu (#140) ----
// A box for each tool: one switched off leaves the side menu, and comes back when it is switched
// on. One stays at least; the section shown, switched off, gives way to the first one left.
function paintToolChoices() {
  const box = $("tool-choices");
  box.innerHTML = "";
  for (const [group, members] of groups) {
    const column = document.createElement("div");
    column.className = "tool-group";
    const title = document.createElement("b");
    title.textContent = t(group);
    column.append(title);
    for (const mode of members) {
      const label = document.createElement("label");
      label.className = "tool-choice";
      label.innerHTML = '<input type="checkbox">' + tile(mode, group) + '<span class="tool-name"></span>';
      const input = label.querySelector("input");
      input.checked = !state.hiddenTools.has(mode);
      // the last tool shown cannot go
      input.disabled = input.checked && modes.filter(other => !state.hiddenTools.has(other)).length === 1;
      label.querySelector(".tool-name").textContent = t(mode);
      input.onchange = () => {
        if (input.checked) state.hiddenTools.delete(mode);
        else state.hiddenTools.add(mode);
        save("hiddenTools", [...state.hiddenTools]);
        if (state.hiddenTools.has(state.mode)) setMode(modes.find(other => !state.hiddenTools.has(other)));
        render();
      };
      column.append(label);
    }
    box.append(column);
  }
}

// the swatches of the colors, in the theme shown, the one chosen marked
function paintPalettes() {
  const box = $("palettes");
  const dark = state.theme === "dark" || (state.theme === "auto" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  if (!box.children.length) {
    for (const [key] of palettes) {
      const button = document.createElement("button");
      button.className = "palette";
      button.setAttribute("role", "radio");
      button.dataset.palette = key;
      button.innerHTML = "<i></i><span></span>";
      button.onclick = () => { state.palette = key; save("palette", key); applyPalette(); paintPalettes(); };
      box.append(button);
    }
  }
  for (const button of box.children) {
    const [key, name, darkColors, lightColors] = palettes.find(palette => palette[0] === button.dataset.palette);
    const [ground, accent] = dark ? darkColors : lightColors;
    button.style.setProperty("--sw-bg", ground);
    button.style.setProperty("--sw-accent", accent);
    button.querySelector("span").textContent = name ? t(name) : "NXPress";
    button.classList.toggle("on", key === state.palette);
    button.setAttribute("aria-checked", String(key === state.palette));
  }
}

// the color of a cover: the mean of its pixels, the bright and colorful ones weighing more, so a
// card of the game can wear it; kept with the game once found
function coverTone(game) {
  if (!game || !game.icon) return "";
  if (game.tone !== undefined) return game.tone;
  game.tone = "";
  const image = new Image();
  image.onload = () => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 16;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    context.drawImage(image, 0, 0, 16, 16);
    const pixels = context.getImageData(0, 0, 16, 16).data;
    let r = 0, g = 0, b = 0, sum = 0;
    for (let i = 0; i < pixels.length; i += 4) {
      const max = Math.max(pixels[i], pixels[i + 1], pixels[i + 2]), min = Math.min(pixels[i], pixels[i + 1], pixels[i + 2]);
      const weight = 1 + (max - min) / 32 + max / 255;
      r += pixels[i] * weight; g += pixels[i + 1] * weight; b += pixels[i + 2] * weight; sum += weight;
    }
    // its hue, a little livelier and never too dark or too light, so it shows on both themes
    r /= sum * 255; g /= sum * 255; b /= sum * 255;
    const max = Math.max(r, g, b), min = Math.min(r, g, b), light = (max + min) / 2;
    let hue = 0, saturation = 0;
    if (max > min) {
      saturation = (max - min) / (1 - Math.abs(2 * light - 1));
      hue = max === r ? ((g - b) / (max - min) + 6) % 6 : max === g ? (b - r) / (max - min) + 2 : (r - g) / (max - min) + 4;
    }
    game.tone = saturation < 0.08 ? "" : `hsl(${Math.round(hue * 60)} ${Math.round(Math.max(saturation, 0.55) * 100)}% ${Math.round(Math.min(Math.max(light, 0.42), 0.58) * 100)}%)`;
    document.dispatchEvent(new CustomEvent("nx-tone", { detail: game }));
  };
  image.src = game.icon;
  return "";
}

// over the cover and the name of a game read, a card with what it is: its publisher, title ID,
// version, the titles of each kind, the game of an update or a DLC, the version of its game a
// DLC needs, the firmware it needs and its languages
let popTimer = 0;
// the card opened by a click or the keyboard stays, with Copy, Full report and Close, until it is
// closed, Escape is pressed or the click goes elsewhere; the card of the mouse only shows
let popPinned = false, popRow = null;
// the game the card of the mouse is coming or shown for, so moving over its cover and its name
// does not start it again
let popFor = null;
function pinPop(row, anchor) {
  clearTimeout(popTimer);
  if (popPinned && popRow === row) { hidePop(); return; }
  showPop(row, anchor);
  if ($("game-pop").hidden) return;
  popPinned = true;
  popRow = row;
  const pop = $("game-pop");
  pop.classList.add("pinned");
  pop.setAttribute("role", "dialog");
  pop.setAttribute("aria-label", shownName(row));
  pop.removeAttribute("aria-hidden");
  $("pop-close").focus({ preventScroll: true });
}
function showPop(row, anchor) {
  const game = row.game;
  if (!game || !game.titleId || !anchor.isConnected) return;
  const pop = $("game-pop");
  const image = pop.querySelector("img");
  image.hidden = !game.icon;
  if (game.icon) image.src = game.icon;
  pop.querySelector(".pop-name").textContent = shownName(row);
  pop.querySelector(".pop-publisher").textContent = game.publisher || "";
  const facts = [
    ["Title ID", game.titleId],
    [t("popKind"), t("gameKind")(game.type) + (game.demo ? " · " + t("popDemo") : "")],
    [t("popVersion"), (game.versionTxt ? game.versionTxt + " · " : "") + "v" + game.latest],
  ];
  if (game.titles > 1) facts.push([t("popHolds"), t("popTitles")(game.bases, game.updates, game.dlcs)]);
  if (game.gameId && game.gameId !== game.titleId) facts.push([t("popGame"), game.gameId]);
  if (game.needsGame) facts.push([t("popNeedsGame"), "v" + game.needsGame]);
  if (game.firmware) facts.push([t("popFirmware"), game.firmware]);
  // the newest version published, in blue when the list does not have it
  const online = row.online;
  if (online) {
    const newer = online.version > online.reach;
    facts.push([t("popNewest"), `v${online.version}` + (newer ? (online.date ? " · " + day(online.date) : "") : " · " + t("popNewestHave")), newer ? "pop-newer" : ""]);
  }
  // the DLC of the game the list holds, in blue when some are not in it (#160)
  const dlc = row.dlc;
  if (dlc && dlc.total) facts.push([t("popDlc"), t("popDlcCount")(dlc.have, dlc.total), dlc.missing.length ? "pop-newer" : ""]);
  const list = pop.querySelector("dl");
  list.innerHTML = "";
  for (const [name, value, tone] of facts) {
    const term = document.createElement("dt");
    const detail = document.createElement("dd");
    term.textContent = name;
    detail.textContent = value;
    if (tone) detail.className = tone;
    list.append(term, detail);
  }
  paintPopDlc(pop.querySelector(".pop-dlc"), row);
  // the languages by their first tag: EN for en-US and en-GB
  const languages = pop.querySelector(".pop-languages");
  languages.innerHTML = "";
  languages.hidden = !(game.languages || []).length;
  for (const code of new Set((game.languages || []).map(tag => tag.split("-")[0].toUpperCase()))) {
    const chip = document.createElement("i");
    chip.textContent = code;
    languages.append(chip);
  }
  // beside a cover of the grid, else under the name; above or to the left when there is no room
  pop.hidden = false;
  const box = anchor.getBoundingClientRect();
  const width = pop.offsetWidth, height = pop.offsetHeight, margin = 8;
  let left, top;
  if ($("files").classList.contains("grid")) {
    left = box.right + margin + width < innerWidth ? box.right + margin : box.left - margin - width;
    top = box.top;
  } else {
    left = box.left + 44;
    top = box.bottom + 4 + height < innerHeight - margin ? box.bottom + 4 : box.top - 4 - height;
  }
  pop.style.left = Math.max(margin, Math.min(left, innerWidth - width - margin)) + "px";
  pop.style.top = Math.max(margin, Math.min(top, innerHeight - height - margin)) + "px";
  // the card wears the color of the cover, as soon as it is known
  const tone = coverTone(game);
  pop.style.setProperty("--pop-tone", tone || "var(--accent)");
  popGame = game;
  // the cover of the row grows into the one of the card
  const small = row.tr.querySelector("img.icon:not([hidden])");
  if (game.icon && small && !calm()) {
    const from = small.getBoundingClientRect(), to = image.getBoundingClientRect();
    pop.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 180, easing: "ease-out" });
    image.animate([
      { transform: `translate(${from.left - to.left}px, ${from.top - to.top}px) scale(${from.width / to.width})`, transformOrigin: "0 0", borderRadius: "16px" },
      { transform: "none", transformOrigin: "0 0" },
    ], { duration: 260, easing: "cubic-bezier(.2, .8, .2, 1)" });
  } else replay("enter", pop);
}
// under the facts of the card, the DLC of the game not in the list, the oldest first (six, and
// how many more: Copy gives them all), with a bar of the ones it holds; and the ones that come out
// later (#160)
function paintPopDlc(box, row) {
  const dlc = row.dlc;
  box.innerHTML = "";
  box.hidden = !dlc || !dlc.missing.length && !dlc.soon.length;
  if (box.hidden) return;
  if (dlc.missing.length) {
    const head = document.createElement("div");
    head.className = "pop-dlc-head";
    head.innerHTML = `<b></b><span class="pop-dlc-bar"><i></i></span>`;
    head.querySelector("b").textContent = t("popDlcMissing");
    head.querySelector("i").style.width = (dlc.have / dlc.total * 100).toFixed(1) + "%";
    const list = document.createElement("ul");
    for (const item of dlc.missing.slice(0, 6)) {
      const line = document.createElement("li");
      line.innerHTML = "<span></span><small></small>";
      line.querySelector("span").textContent = dlcName(item, row.game);
      line.querySelector("span").classList.toggle("noname", !item.name);
      line.querySelector("small").textContent = day(item.date);
      list.append(line);
    }
    box.append(head, list);
    if (dlc.missing.length > 6) {
      const more = document.createElement("p");
      more.className = "pop-dlc-more";
      more.textContent = t("popDlcMore")(dlc.missing.length - 6);
      box.append(more);
    }
  }
  for (const item of dlc.soon) {
    const soon = document.createElement("p");
    soon.className = "pop-dlc-soon";
    soon.textContent = t("popDlcSoon")(day(item.date), dlcName(item, row.game));
    box.append(soon);
  }
}
// a color found while the card is open
let popGame = null;
document.addEventListener("nx-tone", event => {
  if (event.detail === popGame && !$("game-pop").hidden) $("game-pop").style.setProperty("--pop-tone", event.detail.tone || "var(--accent)");
});
function hidePop() {
  clearTimeout(popTimer);
  popFor = null;
  const pop = $("game-pop");
  const wasPinned = popPinned;
  pop.hidden = true;
  pop.classList.remove("pinned");
  pop.removeAttribute("role");
  pop.setAttribute("aria-hidden", "true");
  popPinned = false;
  // the keyboard goes back to the game the card was of
  if (wasPinned && popRow && popRow.tr.isConnected && pop.contains(document.activeElement)) popRow.tr.querySelector(".game")?.focus({ preventScroll: true });
  popRow = null;
}
// what the card tells, as text to paste
function popText() {
  const pop = $("game-pop");
  const lines = [pop.querySelector(".pop-name").textContent, pop.querySelector(".pop-publisher").textContent].filter(Boolean);
  const terms = pop.querySelectorAll("dl dt");
  for (const term of terms) lines.push(term.textContent + ": " + term.nextElementSibling.textContent);
  const languages = [...pop.querySelectorAll(".pop-languages i")].map(chip => chip.textContent).join(" ");
  if (languages) lines.push(languages);
  // and every DLC of its game not in the list, with its title ID and day (#160)
  const dlc = popRow && popRow.dlc;
  if (dlc && dlc.missing.length) {
    lines.push(t("popDlcMissing") + ":");
    for (const item of dlc.missing) lines.push("  " + dlcName(item, popRow.game) + (item.name ? ` [${item.id}]` : "") + (item.date ? ` (${day(item.date)})` : ""));
  }
  return lines.join("\n");
}

// the help of the options (#67): the text that tells what an option does is out of the way, and
// shows in a card while the mouse is on the name of the option, or the option has the focus of
// the keyboard; a small ⓘ after the name tells there is one. The texts stay in the page, filled
// by render as before, and describe their option to screen readers.
const helpOwners = new WeakMap();
let helpTimer = 0, helpHideTimer = 0, helpOpen = null, helpControl = null, helpWarm = 0;
// the name a text of help goes with: the box or the button before it, else the title or the
// label of its field
function helpName(hint) {
  if (hint.id === "about") return $("title");
  const item = hint.closest("label.choice, .pref-text");
  if (item) return item.querySelector("b");
  for (let element = hint.previousElementSibling; element; element = element.previousElementSibling) {
    if (element.matches("label.check, .level-head")) return element.querySelector("span");
    if (element.matches("button:not(.small-link), h2, .label, label[for]")) return element;
  }
  return null;
}
function setupHelp() {
  // the options of the row under the buttons while a work goes on too
  const hints = document.querySelectorAll("#about, #settings .hint:not(.always), #settings label.choice small, #live .hint, #preferences .pref-text > small:not(.pref-keys):not(.pref-status):not(.credit-role):not(.pref-legal)");
  hints.forEach((hint, i) => {
    const name = helpName(hint);
    if (!name) return;
    hint.id ||= "help-" + i;
    hint.classList.add("help-text");
    name.classList.add("has-help");
    name.dataset.help = hint.id;
    // the control the name goes with is the one described, and its focus shows the help; a name
    // with no control (a title) takes the focus itself
    const control = name.closest("label")?.control || (name.id && document.querySelector(`[aria-labelledby~="${name.id}"]`)) || name.closest(".pref-item")?.querySelector(":scope > :is(input, select, button)") || name;
    const described = (control.getAttribute("aria-describedby") || "").split(" ").filter(Boolean);
    if (!described.includes(hint.id)) control.setAttribute("aria-describedby", [...described, hint.id].join(" "));
    helpOwners.set(control, name);
    if (control === name && !name.matches("button")) name.tabIndex = 0;
  });
  document.addEventListener("pointerover", event => {
    if ($("help-pop").contains(event.target)) { clearTimeout(helpHideTimer); return; }
    const name = event.target.closest(".has-help");
    if (!name || event.buttons) return;
    clearTimeout(helpHideTimer);
    if (name === helpOpen) return;
    clearTimeout(helpTimer);
    // a moment on the name first, so the cards do not flash while the mouse goes by; one after
    // another comes at once
    helpTimer = setTimeout(() => showHelp(name, null), helpOpen || Date.now() < helpWarm ? 40 : 300);
  });
  document.addEventListener("pointerout", event => {
    const name = event.target.closest(".has-help");
    if (!name && !$("help-pop").contains(event.target)) return;
    const to = event.relatedTarget;
    if (to && ((name && name.contains(to)) || $("help-pop").contains(to) || (helpOpen && helpOpen.contains(to)))) return;
    // brought by the keyboard, it stays while its field has the focus
    if (helpControl && document.activeElement === helpControl) return;
    clearTimeout(helpTimer);
    helpHideTimer = setTimeout(hideHelp, 180);
  });
  document.addEventListener("focusin", event => {
    // a button of a group of buttons (− and +) shows the help of the group
    const name = helpOwners.get(event.target) || helpOwners.get(event.target.closest?.("[role=group]"));
    if (name && event.target.matches(":focus-visible")) showHelp(name, event.target);
  });
  document.addEventListener("focusout", event => { if (helpOpen && event.target === helpControl) hideHelp(); });
  document.addEventListener("keydown", event => { if (event.key === "Escape") hideHelp(); });
  // a click elsewhere closes it; one in the field being filled in leaves it open
  document.addEventListener("pointerdown", event => { if (!$("help-pop").contains(event.target) && !(helpControl && helpControl.contains(event.target))) hideHelp(); });
  document.addEventListener("scroll", hideHelp, true);
  window.addEventListener("blur", hideHelp);
}
function showHelp(name, control) {
  const hint = $(name.dataset.help);
  const text = hint ? hint.textContent.trim() : "";
  if (!text || !name.getClientRects().length) return;
  clearTimeout(helpTimer);
  clearTimeout(helpHideTimer);
  if (helpOpen && helpOpen !== name) helpOpen.classList.remove("help-open");
  helpOpen = name;
  helpControl = control;
  name.classList.add("help-open");
  const pop = $("help-pop");
  pop.classList.remove("in", "above");
  pop.classList.toggle("wide", hint.id === "about" || text.length > 240);
  // in the color of the group of the section; in Settings, in the blue of NXPress
  const tone = name.closest("#preferences") ? "" : getComputedStyle($("title-tile")).getPropertyValue("--tone").trim();
  pop.style.setProperty("--help-tone", tone || "var(--accent)");
  pop.querySelector(".help-title span").textContent = name.textContent.trim();
  pop.querySelector(".help-body").textContent = text;
  pop.hidden = false;
  // under the ⓘ, which follows the last word of the name, or above it when there is no room
  // under; never out of the window; when the keyboard brought it, it leaves the field being
  // filled in sight
  const range = document.createRange();
  range.selectNodeContents(name);
  const words = range.getClientRects();
  const box = name.getBoundingClientRect();
  const last = words.length ? words[words.length - 1] : box;
  const x = Math.min(last.right + (name.id === "title" ? 17 : 13), box.right);
  let top = box.top, bottom = box.bottom;
  if (control && control !== name) {
    const field = control.getBoundingClientRect();
    top = Math.min(top, field.top);
    bottom = Math.max(bottom, field.bottom);
  }
  const width = pop.offsetWidth, height = pop.offsetHeight, gap = 10;
  const above = bottom + gap + height > innerHeight - 8 && top - gap - height > 8;
  const left = Math.max(8, Math.min(x - width / 2, innerWidth - width - 8));
  pop.style.left = left + "px";
  pop.style.top = Math.max(8, above ? top - gap - height : bottom + gap) + "px";
  pop.classList.toggle("above", above);
  pop.querySelector(".help-arrow").style.left = Math.max(10, Math.min(x - left - 6, width - 22)) + "px";
  requestAnimationFrame(() => pop.classList.add("in"));
}
function hideHelp() {
  clearTimeout(helpTimer);
  if (!helpOpen) return;
  helpOpen.classList.remove("help-open");
  helpOpen = null;
  helpControl = null;
  helpWarm = Date.now() + 600;
  $("help-pop").classList.remove("in");
  setTimeout(() => { if (!helpOpen) $("help-pop").hidden = true; }, 160);
}
// the window drawn again: the card follows the text of its option (the level, the check chosen),
// and goes with an option no longer shown
function refreshHelp() {
  if (!helpOpen) return;
  const hint = $(helpOpen.dataset.help);
  if (!helpOpen.getClientRects().length || !hint || !hint.textContent.trim()) hideHelp();
  else $("help-pop").querySelector(".help-body").textContent = hint.textContent.trim();
}

// the menu of a file, with a right click: show it in its folder, copy its title ID, its name or
// its path, check only it, take it out of the list
// a file of the work at hand can be skipped while the rest goes on, at work or still waiting:
// not in Combine, Measure or Optimize for install, which take the files together
function skippable(row) {
  const run = state.lastRun;
  if (!state.busy || !run || row.run !== run.started || !["work", "waiting"].includes(row.status)) return false;
  return !["pack", "extract", "measure"].includes(run.mode) && !(["compress", "recompress"].includes(run.mode) && run.request.optimize);
}
function showRowMenu(row, remove, x, y) {
  hidePop();
  const menu = $("row-menu");
  const copy = text => { window.runtime.ClipboardSetText(text); showToast(t("copied")(text)); };
  const items = [
    ["menuShow", () => app().ShowFile(row.output || row.item.path)],
    row.game && row.game.titleId && ["menuCopyId", () => copy(row.game.titleId)],
    ["menuCopyName", () => copy(shownName(row))],
    ["menuCopyPath", () => copy(row.item.path)],
    skippable(row) && ["menuSkip", () => { app().Skip(row.item.path); showToast(t("skipAsked")(shownName(row))); }],
    /\.(nsp|nsz|xci|xcz)$/i.test(row.item.path) && ["menuVerify", () => start("verify", { files: [row.item.path], removeSource: false, output: "", watch: false }), true],
    ["menuRemove", remove, true],
  ].filter(Boolean);
  openMenu(items.map(([key, action, needsIdle]) => [t(key), action, !!needsIdle && state.busy]), x, y);
}
// openMenu shows a menu of [text, action, off] at x, y, inside the window
function openMenu(entries, x, y) {
  const menu = $("row-menu");
  menu.innerHTML = "";
  for (const [text, action, off] of entries) {
    const button = document.createElement("button");
    button.setAttribute("role", "menuitem");
    button.textContent = text;
    button.disabled = !!off;
    button.onclick = () => { hideRowMenu(); action(); };
    menu.append(button);
  }
  menu.hidden = false;
  menu.style.left = Math.max(8, Math.min(x, innerWidth - menu.offsetWidth - 8)) + "px";
  menu.style.top = Math.max(8, Math.min(y, innerHeight - menu.offsetHeight - 8)) + "px";
  replay("enter", menu);
  // what had the focus gets it back when the menu closes
  if (!menu.contains(document.activeElement)) menuOpener = document.activeElement;
  menu.querySelector("button:not(:disabled)")?.focus();
}
let menuOpener = null;

// the export of Details and of the log to a spreadsheet (#89): a menu of the two formats under
// the button, then where to save it
function exportMenu(button, run, report) {
  const box = button.getBoundingClientRect();
  const entries = [[t("exportXlsx"), () => run("xlsx")], [t("exportCsv"), () => run("csv")]];
  // Details: the full report of every file, as text (brought from the edition of QuickWick, PR #151)
  if (report) entries.push([t("exportReport"), report]);
  openMenu(entries, box.left, box.bottom + 4);
}
const today = () => { const now = new Date(); return [now.getFullYear(), now.getMonth() + 1, now.getDate()].map(n => String(n).padStart(2, "0")).join("-"); };
async function exported(call) {
  try {
    const path = await call();
    if (path) showToast(t("exported")(path.split(/[\\/]/).pop()));
  } catch (error) { setStatus(String(error)); }
}
// Details: a row for each title of each file, in the order of the list
function exportDetails(format) {
  const byRow = new Map([...state.rows].map(([path, row]) => [row.tr, path]));
  const paths = [...$("files").tBodies[0].rows].map(tr => byRow.get(tr)).filter(Boolean);
  const header = [t("file"), t("colFormat"), t("colSize"), t("colTitleId"), t("colType"), t("colVersion"), t("colShown"), t("colName"), t("colPublisher"), t("colNewest"), t("colFolder"), t("colProblem")];
  const kinds = Object.fromEntries(["BASE", "UPD", "DLC"].map(kind => [kind, t("gameKind")(kind)]));
  exported(() => app().ExportDetails(paths, format, { sheet: t("info"), file: `NXPress ${t("info")} ${today()}`, header, kinds }));
}
// Details: the full report of the files of the list, in its order, in a .txt
function exportReport() {
  const byRow = new Map([...state.rows].map(([path, row]) => [row.tr, path]));
  const paths = [...$("files").tBodies[0].rows].map(tr => byRow.get(tr)).filter(Boolean);
  exported(() => app().ExportReport(paths, `NXPress ${t("info")} ${today()}`));
}
// the full report of one file, in a window of its own: copied, or saved as a .txt
async function openReport(row, opener) {
  $("report-title").textContent = t("reportOf")(shownName(row));
  $("report-text").textContent = t("reportReading");
  $("report-save").onclick = () => exported(() => app().ExportReport([row.item.path], shownName(row)));
  openDialog($("report-dialog"), opener);
  try {
    $("report-text").textContent = await app().FileReport(row.item.path);
  } catch (error) {
    $("report-text").textContent = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
  }
}
// the log: a row for each file of the works shown, as they are shown
function exportLog(format) {
  const { workShown, rowShown } = worklogFilter();
  const stamp = when => { const date = new Date(when); return [date.getFullYear(), date.getMonth() + 1, date.getDate()].map(n => String(n).padStart(2, "0")).join("-") + " " + date.toLocaleTimeString(state.language, { hour: "2-digit", minute: "2-digit" }); };
  const rows = state.worklog.slice().reverse().filter(workShown).flatMap(work => work.rows.filter(rowShown).map(row => [stamp(work.when), workName(work.mode), row.name, stateWord(row.status, work.mode, row.damaged), row.note || ""]));
  const header = [t("colDate"), t("colSection"), t("file"), t("colResult"), t("colNote")];
  exported(() => app().ExportLog(format, { sheet: t("worklog"), file: `NXPress ${t("worklog")} ${today()}`, header, kinds: {} }, rows));
}
