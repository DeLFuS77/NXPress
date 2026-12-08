// What the page of NXPress asks of Wails (window.go and window.runtime), answered by the program
// that serves it, for Android and for a browser. Calls go to /__nx/rpc, events come on
// /__nx/events, and what the system must do (a picker, a notice) goes to AndroidBridge.
(() => {
  "use strict";
  const bridge = window.AndroidBridge || null;
  const listeners = {};

  const call = (method, args) => fetch("/__nx/rpc/" + method, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(args),
  }).then(async response => {
    const text = await response.text();
    // Wails gives the error of Go as a string
    if (!response.ok) throw text;
    return text ? JSON.parse(text) : null;
  });

  window.go = { main: { App: new Proxy({}, { get: (_, method) => typeof method === "string" ? (...args) => call(method, args) : undefined }) } };

  const base = {
    EventsOn(name, callback) {
      (listeners[name] = listeners[name] || []).push(callback);
      return () => base.EventsOff(name, callback);
    },
    EventsOnMultiple(name, callback) { return base.EventsOn(name, callback); },
    EventsOnce(name, callback) {
      const off = base.EventsOn(name, (...data) => { off(); callback(...data); });
      return off;
    },
    EventsOff(name, callback) {
      if (!listeners[name]) return;
      listeners[name] = callback ? listeners[name].filter(item => item !== callback) : [];
    },
    EventsEmit() {},
    ClipboardSetText(text) {
      if (bridge) bridge.copy(String(text));
      else if (navigator.clipboard) navigator.clipboard.writeText(String(text));
      return Promise.resolve(true);
    },
    ClipboardGetText() { return navigator.clipboard ? navigator.clipboard.readText() : Promise.resolve(""); },
    BrowserOpenURL(url) { if (bridge) bridge.openUrl(String(url)); else window.open(url, "_blank"); },
    Quit() { if (bridge) bridge.quit(); },
    Environment() { return Promise.resolve({ buildType: "production", platform: "android", arch: "arm64" }); },
  };
  window.runtime = new Proxy(base, { get: (target, name) => name in target ? target[name] : () => Promise.resolve() });

  // what the program asks the system for
  const internal = {
    __dialog: options => { if (bridge) bridge.dialog(JSON.stringify(options)); else window.__nxDialogResult(options.id, []); },
    __notify: note => { if (bridge) bridge.notify(note.title || "", note.body || ""); },
    __openurl: url => base.BrowserOpenURL(url),
    __quit: () => base.Quit(),
  };

  window.__nxDialogResult = (id, paths) => fetch("/__nx/dialog", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ id, paths }),
  });

  const source = new EventSource("/__nx/events");
  source.onmessage = message => {
    let event;
    try { event = JSON.parse(message.data); } catch (e) { return; }
    const data = event.data || [];
    if (internal[event.name]) { internal[event.name](...data); return; }
    for (const callback of (listeners[event.name] || []).slice()) callback(...data);
  };

  // the bars of the system take the color of the page
  const bars = () => {
    try { if (bridge && document.body) bridge.barColor(getComputedStyle(document.body).backgroundColor); } catch (e) { /* no bridge */ }
  };
  document.addEventListener("DOMContentLoaded", () => {
    bars();
    const watch = new MutationObserver(bars);
    watch.observe(document.documentElement, { attributes: true });
    watch.observe(document.body, { attributes: true });
  });
})();
