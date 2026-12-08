# NXPress on Android

The Android app is the page of the window (`frontend/`) in a WebView, served by this same program
running as a local web server, so every section of the desktop window is there.

## How it works

- `web_server.go` (builds for Android, and with `-tags nxweb` on a computer, to try it in a browser):
  serves `frontend/`, calls the methods of `App` as Wails does (`POST /__nx/rpc/<Method>`, a JSON list of
  arguments), and tells the page the events of Go (`/__nx/events`, server-sent events). It listens on
  127.0.0.1 only and answers who has the token it was started with (`--android-server PORT TOKEN`).
- `webshim/shim.js` gives the page `window.go.main.App` and `window.runtime`, as Wails does, and hands
  what only the system can do (pickers of files, notices, the clipboard) to the app.
- `platform_desktop.go` and `web_platform.go` are the one place where the calls to the Wails runtime
  (dialogs, events, notices) are made, so `gui.go` and the others stay the same for both.
- `webshim/mobile.css` is added after `style.css` and changes the layout only below 760 px wide.
- `android/` is the app: a WebView, the pickers of the system, and a service in the foreground that keeps
  the program running while the app is away.

## Build

```
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o android/app/src/main/jniLibs/arm64-v8a/libnxpress.so .
cd android && gradle assembleDebug
```

The workflow `Android APK (manual)` does the same. Files are read and written by path, so the app asks
for access to all files; with it, the pickers of the system give back the paths the program opens.
