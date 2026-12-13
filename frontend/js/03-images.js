"use strict";

// an image pasted in the window goes to the NUP of the window to search, or of the line of the
// icon used last, in Details; text pasted in a field stays text
async function pasteIcon(event) {
  const dialog = $("cover-dialog");
  const target = dialog.open ? cover.target : iconTarget;
  if (!target || state.busy) return;
  if (!dialog.open && (state.mode !== "info" || !document.body.contains(target.row.tr) || !target.row.tr.querySelector(".nup-no-icon"))) return;
  const reading = pastedImage(event);
  if (!reading) return;
  event.preventDefault();
  let data;
  try {
    data = await reading;
  } catch {
    return;
  }
  if (dialog.open) dialog.close();
  if (target.folder) {
    folderCover(target.row, () => app().PastedCoverImage(data));
    return;
  }
  giveNupIcon(target.row, () => app().PasteNupIcon(target.row.item.path, data, target.replace));
}

// the window to search an image in the eShop, for one NUP (#102): the name it searches is the one
// of the game, which can be changed, as file names and title IDs are often wrong
const cover = { target: null, chosen: null, chosenTitle: "", round: 0 };
function openCoverSearch(row, replace, opener, folder = false) {
  cover.target = { row, replace, folder };
  cover.chosen = null;
  cover.chosenTitle = "";
  // the name without the marks of file names: [title ID], [v0], (EU) and the extension
  const shown = shownName(row);
  const name = shown.replace(/\.(nup|nsp|nsz|xci|xcz)$/i, "").replace(/(\s*[\[(][^\])]*[\])])+/g, " ").replace(/\s+/g, " ").trim() || shown;
  $("cover-title").textContent = t("coverTitle")(name);
  $("cover-query").value = name;
  $("cover-grid").replaceChildren();
  $("cover-status").textContent = "";
  $("cover-use").disabled = true;
  openDialog($("cover-dialog"), opener);
  searchCovers();
}

async function searchCovers() {
  const round = ++cover.round;
  const query = $("cover-query").value.trim();
  cover.chosen = null;
  $("cover-use").disabled = true;
  $("cover-grid").replaceChildren();
  $("cover-status").classList.remove("warning");
  if (!query) {
    $("cover-status").textContent = t("coverWriteName");
    return;
  }
  $("cover-status").textContent = t("coverSearching");
  $("cover-search").disabled = true;
  try {
    const covers = await app().SearchCovers(query, $("cover-switch2").checked);
    if (round !== cover.round) return;
    $("cover-status").textContent = covers.length ? "" : t("coverNone");
    for (const found of covers) {
      const tile = document.createElement("button");
      tile.type = "button";
      tile.className = "cover-tile";
      tile.innerHTML = `<img alt=""><span class="cover-name"></span><span class="cover-system"></span>`;
      tile.querySelector("img").src = found.image;
      tile.querySelector(".cover-name").textContent = found.title;
      tile.title = found.title;
      tile.querySelector(".cover-system").textContent = (found.systems || []).join(" · ");
      tile.setAttribute("aria-pressed", "false");
      tile.onclick = () => {
        for (const other of $("cover-grid").children) other.setAttribute("aria-pressed", "false");
        tile.setAttribute("aria-pressed", "true");
        cover.chosen = found.address;
        cover.chosenTitle = found.title;
        $("cover-use").disabled = false;
      };
      tile.ondblclick = () => {
        cover.chosen = found.address;
        cover.chosenTitle = found.title;
        useCover();
      };
      $("cover-grid").append(tile);
    }
  } catch (error) {
    if (round !== cover.round) return;
    $("cover-status").textContent = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
    $("cover-status").classList.add("warning");
  } finally {
    if (round === cover.round) $("cover-search").disabled = false;
  }
}

function useCover() {
  const target = cover.target;
  const address = cover.chosen;
  if (!target || !address) return;
  $("cover-dialog").close();
  if (target.folder) {
    folderCover(target.row, () => app().EshopCoverImage(address, cover.chosenTitle));
    return;
  }
  giveNupIcon(target.row, () => app().UseCover(target.row.item.path, address, target.replace));
}

// a note of NXPress begun with a capital, as a line of its own
function capitalize(text) {
  return text ? text[0].toUpperCase() + text.slice(1) : text;
}

// gives a NUP its icon, from its card, then reads the NUP again and tells what was done under the
// icon; with no image chosen, nothing. Why it got none stays in the card, not in a notice that goes
// cropImage opens the crop of an image chosen for an icon: a square fixed at the middle and the
// image moved (dragged, by touch too, or with the arrows) and zoomed (the slider, the wheel, + and
// -) under it; Fit whole takes all of it on white. It gives the crop in the pixels of the image,
// or null when cancelled.
function cropImage(cover) {
  const dialog = $("crop-dialog"), stage = $("crop-stage"), image = $("crop-image"), zoomer = $("crop-zoom");
  const preview = $("crop-preview").getContext("2d");
  const STAGE = 340, BOX = 280, OFF = (STAGE - BOX) / 2;
  $("crop-name").textContent = `${cover.name} · ${cover.width}×${cover.height}`;
  return new Promise(resolve => {
    let width = 0, height = 0, base = 1, zoom = 1, x = 0, y = 0, fit = false, drag = null, answered = false;
    const scale = () => base * zoom;
    const draw = () => {
      preview.fillStyle = "#fff";
      preview.fillRect(0, 0, 256, 256);
      if (!width) return;
      if (fit) {
        const k = 256 / Math.max(width, height);
        preview.drawImage(image, 0, 0, width, height, (256 - width * k) / 2, (256 - height * k) / 2, width * k, height * k);
      } else {
        const s = scale();
        preview.drawImage(image, (OFF - x) / s, (OFF - y) / s, BOX / s, BOX / s, 0, 0, 256, 256);
      }
    };
    const update = () => {
      if (fit) {
        const s = BOX / Math.max(width, height);
        image.style.transform = `translate(${OFF + (BOX - width * s) / 2}px, ${OFF + (BOX - height * s) / 2}px) scale(${s})`;
      } else {
        const s = scale();
        // the square never shows outside the image
        x = Math.min(OFF, Math.max(OFF + BOX - width * s, x));
        y = Math.min(OFF, Math.max(OFF + BOX - height * s, y));
        image.style.transform = `translate(${x}px, ${y}px) scale(${s})`;
      }
      draw();
    };
    const reset = () => {
      fit = false; zoom = 1; zoomer.value = 1;
      x = OFF + (BOX - width * base) / 2; y = OFF + (BOX - height * base) / 2;
      update();
    };
    const zoomTo = value => {
      const before = scale(), cx = OFF + BOX / 2, cy = OFF + BOX / 2;
      const ix = (cx - x) / before, iy = (cy - y) / before;
      zoom = Math.min(4, Math.max(1, value)); zoomer.value = zoom; fit = false;
      x = cx - ix * scale(); y = cy - iy * scale();
      update();
    };
    const finish = crop => {
      if (answered) return;
      answered = true;
      dialog.close();
      resolve(crop);
    };
    stage.onpointerdown = event => { if (!fit) { drag = { px: event.clientX, py: event.clientY, x, y }; stage.setPointerCapture(event.pointerId); } };
    stage.onpointermove = event => { if (drag) { x = drag.x + event.clientX - drag.px; y = drag.y + event.clientY - drag.py; update(); } };
    stage.onpointerup = stage.onpointercancel = () => { drag = null; };
    stage.onwheel = event => { event.preventDefault(); zoomTo(zoom * (event.deltaY < 0 ? 1.1 : 1 / 1.1)); };
    stage.onkeydown = event => {
      const step = { ArrowLeft: [10, 0], ArrowRight: [-10, 0], ArrowUp: [0, 10], ArrowDown: [0, -10] }[event.key];
      if (step && !fit) { x += step[0]; y += step[1]; update(); event.preventDefault(); }
      else if (event.key === "+" || event.key === "=") { zoomTo(zoom * 1.1); event.preventDefault(); }
      else if (event.key === "-") { zoomTo(zoom / 1.1); event.preventDefault(); }
    };
    zoomer.oninput = () => zoomTo(+zoomer.value);
    $("crop-fit").onclick = () => { fit = true; update(); };
    $("crop-reset").onclick = reset;
    $("crop-cancel").onclick = () => finish(null);
    $("crop-use").onclick = () => {
      if (fit) return finish({ x: 0, y: 0, size: 0, fit: true });
      // the crop of the image shown, told in the pixels of the image chosen
      const s = scale(), k = cover.width / width;
      finish({ x: (OFF - x) / s * k, y: (OFF - y) / s * k, size: BOX / s * k, fit: false });
    };
    dialog.addEventListener("close", () => finish(null), { once: true });
    image.onload = () => {
      width = image.naturalWidth; height = image.naturalHeight;
      base = BOX / Math.min(width, height);
      reset();
    };
    // the same image again loads again, so it is shown as it is
    image.removeAttribute("src");
    image.src = cover.source;
    openDialog(dialog);
    stage.focus();
  });
}

// the line of a NUP in Split with what to take out of it: a box for its game, its updates, its DLC
// and its icon, the ones it has; all are taken until one is left out (#138, brought from the
// edition of QuickWick, PR #151)
function splitPartsLine(row) {
  const game = row.game;
  const pick = row.item.splitParts || { base: true, update: true, dlc: true, icon: true };
  const line = document.createElement("div");
  line.className = "split-parts";
  const label = document.createElement("span");
  label.textContent = t("splitTake");
  line.append(label);
  const parts = [["base", game.bases, t("gameKind")("BASE")], ["update", game.updates, t("gameKind")("UPD")], ["dlc", game.dlcs, t("gameKind")("DLC")], ["icon", game.icon ? 1 : 0, t("splitIcon")]];
  for (const [key, count, name] of parts) {
    if (!count) continue;
    const chip = document.createElement("label");
    chip.className = "split-part";
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = pick[key] !== false;
    box.disabled = state.busy;
    box.onchange = () => { row.item.splitParts = { ...pick, [key]: box.checked }; paint(row); };
    const text = document.createElement("span");
    text.textContent = name + (count > 1 ? ` ×${count}` : "");
    chip.append(box, text);
    line.append(chip);
  }
  return line;
}

// the line of a dump folder in Combine where an image is chosen for its NUP: its icon as it will
// be, the button, and the formats taken; once chosen, Change and Remove, and its name and size
function coverLine(row) {
  const cover = row.item.cover;
  const line = document.createElement("div");
  line.className = "cover-line";
  line.innerHTML = `<div class="cover-thumb"></div><div class="cover-text"><div class="cover-buttons"></div><span class="cover-hint"></span></div>`;
  const thumb = line.querySelector(".cover-thumb");
  const buttons = line.querySelector(".cover-buttons");
  const hint = line.querySelector(".cover-hint");
  const choose = document.createElement("button");
  choose.className = "outline";
  choose.disabled = state.busy;
  choose.onclick = event => { event.stopPropagation(); chooseCover(row, choose); };
  buttons.append(choose);
  // or an image of the eShop, found by the name of the game, as a NUP is given one (#102)
  const search = document.createElement("button");
  search.className = "outline";
  search.textContent = t("searchImage");
  search.disabled = state.busy;
  search.onclick = event => { event.stopPropagation(); openCoverSearch(row, false, search, true); };
  buttons.append(search);
  if (cover) {
    const image = document.createElement("img");
    image.alt = "";
    image.src = cover.preview;
    thumb.append(image);
    thumb.classList.add("chosen");
    choose.textContent = t("coverChange");
    const crop = document.createElement("button");
    crop.className = "quiet";
    crop.textContent = t("coverCrop");
    crop.disabled = state.busy;
    crop.onclick = event => { event.stopPropagation(); cropCover(row, cover, crop); };
    buttons.append(crop);
    const remove = document.createElement("button");
    remove.className = "quiet";
    remove.textContent = t("coverRemove");
    remove.disabled = state.busy;
    remove.onclick = event => { event.stopPropagation(); row.item.cover = null; row.coverFailed = ""; paint(row); };
    buttons.append(remove);
    hint.textContent = t("coverChosen")(cover.name, cover.width, cover.height);
  } else if (row.game && row.game.controlIcon) {
    // the icon its game data carries, which the NUP keeps unless another is chosen (brought from
    // the edition of QuickWick, PR #151)
    const image = document.createElement("img");
    image.alt = "";
    image.src = row.game.controlIcon;
    thumb.append(image);
    thumb.classList.add("chosen");
    choose.textContent = t("coverReplace");
    hint.textContent = row.coverFailed || t("coverOwn");
    hint.classList.toggle("warning", !!row.coverFailed);
  } else {
    thumb.textContent = "+";
    choose.textContent = t("coverAdd");
    hint.textContent = row.coverFailed || t("coverFormats");
    hint.classList.toggle("warning", !!row.coverFailed);
  }
  return line;
}

// an image chosen for the NUP of a folder, cropped at once: cancelling the crop keeps what was
// there before
async function chooseCover(row, button) {
  button.disabled = true;
  try {
    const cover = await chooseImage();
    if (cover) await cropCover(row, cover, button);
  } catch (error) {
    row.coverFailed = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
  }
  paint(row);
}

// an image of the eShop or pasted for the NUP of a folder (#102): kept in a file by NXPress, then
// cropped as one chosen from the disk
async function folderCover(row, get) {
  try {
    const found = await get();
    if (found) await cropCover(row, found, { disabled: false });
  } catch (error) {
    row.coverFailed = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
    paint(row);
  }
}

// an image chosen for an icon: the ones NXPress does not read itself (AVIF, ICO) are read by the
// window and given to it as PNG (brought from the edition of QuickWick, PR #151)
async function chooseImage() {
  const cover = await app().ChooseCoverImage(t("chooseImageTitle"));
  if (!cover || !cover.convert) return cover;
  const made = await app().PastedCoverImage(await asPng(cover.convert));
  if (made) made.name = cover.name;
  return made;
}
function asPng(source) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = image.naturalWidth;
      canvas.height = image.naturalHeight;
      canvas.getContext("2d").drawImage(image, 0, 0);
      resolve(canvas.toDataURL("image/png"));
    };
    image.onerror = () => reject(new Error(t("imageUnreadable")));
    image.src = source;
  });
}

// the crop of the image of a folder chosen again, and the icon it makes shown in its row
async function cropCover(row, cover, button) {
  button.disabled = true;
  try {
    const crop = await cropImage(cover);
    if (!crop) return;
    const preview = await app().CoverPreview(cover.path, crop);
    row.item.cover = { ...cover, crop, preview };
    row.coverFailed = "";
  } catch (error) {
    row.coverFailed = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
  } finally {
    paint(row);
  }
}

async function giveNupIcon(row, give) {
  const buttons = row.tr.querySelectorAll(".nup-no-icon button");
  for (const button of buttons) button.disabled = true;
  try {
    const note = await give();
    if (!note) {
      for (const button of buttons) button.disabled = state.busy;
      return;
    }
    row.iconFailed = "";
    row.iconChanging = false;
    row.iconNote = capitalize(noteText(note));
    row.card = await app().Card(row.item.path);
    refreshNup(row);
    // the cover of its row, in the list and in the grid, is the new icon at once (#107)
    row.game = await describeFile(row.item.path);
    paint(row);
  } catch (error) {
    row.iconFailed = capitalize(noteText(String(error && error.message || error).replace(/^Error: /, "")));
    refreshNup(row);
  }
}

async function fixNupMeta(row, button) {
  button.disabled = true;
  try {
    const note = await app().FixNupMeta(row.item.path);
    showToast(noteText(note));
    row.card = await app().Card(row.item.path);
    renderCard(row);
    row.game = await describeFile(row.item.path);
    paint(row);
  } catch (error) {
    button.disabled = false;
    showToast(noteText(String(error)));
  }
}

// the colors NXPress can wear, chosen in Settings: its own and three more with a scene (RuneStone, Vampire and Huntress), each with its background
// and its main color in dark and in light, for its swatch (the colors themselves are in style.css)
const palettes = [
  ["nxpress", "", ["#101216", "#3db7ea"], ["#eef0f3", "#0a6fb0"]],
  ["relic", "paletteRelic", ["#0b1316", "#4fe3ff"], ["#ebe2cc", "#0c6f86"]],
  ["vampire", "paletteVampire", ["#070a12", "#cdd9ff"], ["#cfd3e2", "#26336e"]],
  ["visor", "paletteVisor", ["#05070c", "#9cff3a"], ["#c9cfcf", "#2f6408"]],
];
