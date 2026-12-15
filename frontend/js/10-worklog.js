"use strict";

// the log as NXPress keeps it, and the last report of an older NXPress put in it the first time
async function loadWorklog() {
  try {
    state.worklog = (await app().Log() || []).filter(isWork);
    state.worklogFile = await app().LogFile() || "";
  } catch { state.worklog = []; }
  const older = load("lastReport", null, isReport);
  if (older && Number.isFinite(older.when) && older.rows.length && !state.worklog.length) {
    const work = { when: older.when, mode: typeof older.mode === "string" ? older.mode : "", cancelled: !!older.cancelled, status: typeof older.status === "string" ? older.status : "", detail: "", seconds: 0, saved: 0, rows: older.rows, text: "" };
    work.text = workText(work);
    try { state.worklog = (await app().AddToLog(work, worklogKeep()) || []).filter(isWork); } catch { }
  }
  try { localStorage.removeItem("nxpress.lastReport"); } catch { }
}
// the log takes the place of the list, and its settings the one of the options; the newest work
// is open, to read it at once
function openWorklog() {
  if (state.busy || state.starting || state.view === "worklog") return;
  state.view = "worklog";
  const newest = state.worklog[state.worklog.length - 1];
  state.worklogOpen = new Set(newest ? [newest.when] : []);
  render();
  replay("enter", document.querySelector("#work .page-head"), $("worklog-list"), $("settings"));
}
// the day of a work, as the log groups them: today, yesterday, then the day of the week
function workDay(when) {
  const day = new Date(when), today = new Date();
  const days = Math.round((new Date(today.getFullYear(), today.getMonth(), today.getDate()) - new Date(day.getFullYear(), day.getMonth(), day.getDate())) / 86400000);
  const year = day.getFullYear() === today.getFullYear() ? {} : { year: "numeric" };
  const date = day.toLocaleDateString(state.language, { day: "numeric", month: "long", ...year });
  if (days === 0) return `${t("worklogToday")} · ${date}`;
  if (days === 1) return `${t("worklogYesterday")} · ${date}`;
  return day.toLocaleDateString(state.language, { weekday: "long", day: "numeric", month: "long", ...year });
}
// the works and the files the log shows: the ones with problems only, when asked, and the ones
// with what is looked for
function worklogFilter() {
  const find = $("worklog-find").value.trim().toLowerCase();
  const problems = !!state.worklogProblems;
  const matches = row => !find || row.name.toLowerCase().includes(find) || (row.note || "").toLowerCase().includes(find);
  return { find, problems, workShown: work => (!problems || work.rows.some(row => row.status !== "ok")) && work.rows.some(matches), rowShown: row => (!problems || row.status !== "ok") && matches(row) };
}
function paintWorklog() {
  const { find, problems, workShown, rowShown } = worklogFilter();
  for (const button of $("worklog-filter").querySelectorAll("button")) {
    const on = !!button.dataset.problems === problems;
    button.classList.toggle("on", on);
    button.setAttribute("aria-checked", on);
  }
  const works = state.worklog.slice().reverse();
  $("worklog-count").textContent = works.length ? t("worklogCount")(works.length, works.reduce((sum, work) => sum + work.rows.length, 0)) : "";
  for (const option of $("worklog-keep").options) if (option.value !== "0") option.textContent = t("worklogKeepN")(Number(option.value));
  $("worklog-keep").value = String(worklogKeep());
  $("worklog-file").textContent = state.worklogFile;
  $("worklog-file").title = state.worklogFile;
  $("worklog-open").disabled = $("worklog-clear").disabled = !works.length;
  $("worklog-show").hidden = !works.length;
  const list = $("worklog-list");
  list.innerHTML = "";
  const shown = works.filter(workShown);
  $("worklog-export").disabled = !shown.length;
  // Expand all and Collapse all act on the works shown, each off when it has nothing to do
  $("worklog-expand").hidden = !shown.length;
  $("worklog-expand-all").onclick = () => {
    for (const work of shown) state.worklogOpen.add(work.when);
    state.worklogFindClosed = false;
    paintWorklog();
  };
  $("worklog-collapse-all").onclick = () => {
    for (const work of shown) state.worklogOpen.delete(work.when);
    state.worklogFindClosed = !!find;
    paintWorklog();
  };
  if (!shown.length) {
    list.innerHTML = `<div class="worklog-empty"><svg class="empty-icon" viewBox="0 0 24 24" aria-hidden="true">${icons.worklog}</svg><div class="big"></div><div class="muted"></div></div>`;
    list.querySelector(".big").textContent = t(works.length ? "worklogNone" : "worklogEmpty");
    list.querySelector(".muted").textContent = t(works.length ? "worklogNoneHint" : "worklogEmptyHint");
    return;
  }
  const order = { failed: 0, cancelled: 1, modified: 2, skipped: 3, ok: 4 };
  let day = "";
  for (const work of shown) {
    const label = workDay(work.when);
    if (label !== day) {
      day = label;
      const head = document.createElement("div");
      head.className = "worklog-day";
      head.textContent = label;
      list.append(head);
    }
    const open = state.worklogOpen.has(work.when) || (!!find && !state.worklogFindClosed);
    const item = document.createElement("div");
    item.className = "worklog-work" + (open ? " open" : "");
    item.innerHTML = `<button class="worklog-row" aria-expanded="${open}"><span class="worklog-time"></span>${workTile(work.mode)}<span class="worklog-what"><b></b><small></small></span><span class="worklog-counts"></span><span class="worklog-saved"></span><svg class="worklog-chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg></button><div class="worklog-files"><table><tbody></tbody></table><button class="link small-link worklog-copy"></button></div>`;
    const clock = new Date(work.when).toLocaleTimeString(state.language, { hour: "2-digit", minute: "2-digit" });
    item.querySelector(".worklog-time").textContent = clock;
    item.querySelector(".worklog-what b").textContent = workName(work.mode);
    // on a narrow window the hour goes before the rest, where the column of the hours is gone
    item.querySelector(".worklog-what small").textContent = [t("worklogFiles")(work.rows.length), work.detail, work.seconds ? time(work.seconds) : "", work.cancelled ? t("worklogCancelled") : ""].filter(Boolean).join(" · ");
    item.querySelector(".worklog-what small").dataset.clock = clock;
    // how its files ended: a check counts its damaged files apart, as Corrupted
    const counts = {};
    for (const row of work.rows) { const key = work.mode === "verify" && row.damaged ? "corrupted" : row.status; counts[key] = (counts[key] || 0) + 1; }
    for (const status of ["ok", "modified", "skipped", "corrupted", "failed", "cancelled"]) {
      if (!counts[status]) continue;
      const badge = document.createElement("span");
      badge.className = "badge " + (status === "cancelled" ? "waiting" : status === "corrupted" ? "failed" : status);
      badge.textContent = `${status === "corrupted" ? stateWord("failed", work.mode, true) : stateWord(status, work.mode)} ${counts[status]}`;
      item.querySelector(".worklog-counts").append(badge);
    }
    item.querySelector(".worklog-saved").textContent = work.saved > 0 ? "−" + size(work.saved) : "";
    // its files, the problems first, and only the ones looked for
    const rows = work.rows.filter(rowShown).sort((a, b) => order[a.status] - order[b.status]);
    for (const row of rows) {
      const tr = document.createElement("tr");
      tr.innerHTML = `<td><div class="report-name"></div><div class="report-note"></div></td><td class="state"><span class="badge"></span></td>`;
      tr.querySelector(".report-name").textContent = row.name;
      tr.querySelector(".report-note").textContent = row.note || "";
      const badge = tr.querySelector(".badge");
      badge.classList.add(row.status === "cancelled" ? "waiting" : row.status);
      badge.textContent = stateWord(row.status, work.mode, row.damaged);
      item.querySelector("tbody").append(tr);
    }
    const copy = item.querySelector(".worklog-copy");
    copy.textContent = t("worklogCopy");
    copy.onclick = () => { window.runtime.ClipboardSetText(work.text); showToast(t("worklogCopied")); };
    const button = item.querySelector(".worklog-row");
    button.onclick = () => {
      if (state.worklogOpen.has(work.when)) state.worklogOpen.delete(work.when); else state.worklogOpen.add(work.when);
      const now = state.worklogOpen.has(work.when);
      item.classList.toggle("open", now);
      button.setAttribute("aria-expanded", now);
      syncWorklogExpand();
    };
    list.append(item);
  }
  syncWorklogExpand();
}
// Expand all is off when every work shown is open, Collapse all when none is
function syncWorklogExpand() {
  const works = [...$("worklog-list").querySelectorAll(".worklog-work")];
  $("worklog-expand-all").disabled = !works.some(work => !work.classList.contains("open"));
  $("worklog-collapse-all").disabled = !works.some(work => work.classList.contains("open"));
}

// the turning off, with 60 seconds to keep the computer on
// the sound when the work is done (#32): a chime of NXPress, or a sound file chosen in the menu,
// which NXPress reads since the page cannot open the files of the computer
let soundKept = { path: "", url: "" };
async function playSound() {
  const path = load("soundFile", "");
  if (path) {
    try {
      if (soundKept.path !== path) soundKept = { path, url: await app().Sound(path) };
      await new Audio(soundKept.url).play();
      return;
    } catch {
      addStatus({ key: "soundFailed" });
    }
  }
  chime();
}
// two short notes, made here rather than kept as a file
function chime() {
  const audio = new AudioContext();
  for (const [frequency, at] of [[880, 0], [1318.5, 0.16]]) {
    const note = audio.createOscillator(), volume = audio.createGain();
    note.frequency.value = frequency;
    volume.gain.setValueAtTime(0.0001, audio.currentTime + at);
    volume.gain.exponentialRampToValueAtTime(0.25, audio.currentTime + at + 0.02);
    volume.gain.exponentialRampToValueAtTime(0.0001, audio.currentTime + at + 0.6);
    note.connect(volume).connect(audio.destination);
    note.start(audio.currentTime + at);
    note.stop(audio.currentTime + at + 0.65);
  }
  setTimeout(() => audio.close(), 1500);
}
function renderSound() {
  const path = load("soundFile", "");
  $("sound-row").hidden = !$("sound").checked;
  $("sound-name").textContent = path ? path.split(/[\\/]/).pop() : t("soundChime");
  $("sound-name").title = path;
  $("sound-default").hidden = !path;
}

let shutdownTimer = 0;
function startShutdown() {
  // the log shows by itself the next time NXPress opens
  save("showReport", true);
  state.powerAction = $("when-done").value;
  if (state.powerAction === "hibernate") app().HibernateIn(60);
  else app().ShutDownIn(60, $("shutdown-force").checked);
  state.shutdownAt = Date.now() + 60000;
  $("shutdown-banner").hidden = false;
  const tick = () => {
    const left = Math.max(0, Math.round((state.shutdownAt - Date.now()) / 1000));
    $("shutdown-text").textContent = t(state.powerAction === "hibernate" ? "hibernateIn" : "shutdownIn")(left);
    if (left > 0) shutdownTimer = setTimeout(tick, 1000);
  };
  tick();
}
// the count of the turning off goes away: it was called off here or by NXPress, or it failed
function hideShutdown() {
  clearTimeout(shutdownTimer);
  state.shutdownAt = 0;
  $("shutdown-banner").hidden = true;
  // the computer stays on: a restart that waited for the count happens now (#91)
  if (state.restartAfterWork) setTimeout(restartUpdated, 0);
}
// the computer stays on: with the button, or with a new work started during the count
function keepOn() {
  save("showReport", false);
  app().CancelShutDown();
  hideShutdown();
}
