//go:build android || nxweb

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// What the window of Wails does for the page, answered by the web server (web_server.go): the
// system dialogs and notices are asked of the Android app through the page.

func emitEvent(_ context.Context, name string, data ...interface{}) { web.broadcast(name, data) }

func openFileDialog(_ context.Context, options wailsruntime.OpenDialogOptions) (string, error) {
	paths := web.dialog("open", dialogOptions(options.Title, options.Filters, ""))
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func openMultipleFilesDialog(_ context.Context, options wailsruntime.OpenDialogOptions) ([]string, error) {
	return web.dialog("openMany", dialogOptions(options.Title, options.Filters, "")), nil
}

func openDirectoryDialog(_ context.Context, options wailsruntime.OpenDialogOptions) (string, error) {
	paths := web.dialog("dir", dialogOptions(options.Title, nil, ""))
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func saveFileDialog(_ context.Context, options wailsruntime.SaveDialogOptions) (string, error) {
	paths := web.dialog("save", dialogOptions(options.Title, options.Filters, options.DefaultFilename))
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func dialogOptions(title string, filters []wailsruntime.FileFilter, name string) map[string]any {
	patterns := []string{}
	for _, filter := range filters {
		patterns = append(patterns, filter.Pattern)
	}
	return map[string]any{"title": title, "patterns": patterns, "name": name}
}

// messageDialog is asked as a window closes, which one of Android does not: the default answer.
func messageDialog(_ context.Context, options wailsruntime.MessageDialogOptions) (string, error) {
	return options.DefaultButton, nil
}

func quitApp(context.Context) {
	web.broadcast("__quit", nil)
	go func() {
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	}()
}

func sendNotification(_ context.Context, options wailsruntime.NotificationOptions) error {
	web.broadcast("__notify", []any{map[string]any{"title": options.Title, "body": options.Body}})
	return nil
}

func initializeNotifications(context.Context) error                  { return nil }
func isNotificationAvailable(context.Context) bool                   { return true }
func checkNotificationAuthorization(context.Context) (bool, error)   { return true, nil }
func requestNotificationAuthorization(context.Context) (bool, error) { return true, nil }
func browserOpenURL(_ context.Context, url string)                   { web.broadcast("__openurl", []any{url}) }

// runWindow: there is no window of Wails here.
func runWindow(launch) int {
	fmt.Fprintln(os.Stderr, "nxpress: this build has no window of its own; start it with --android-server PORT TOKEN, or use the command line")
	return 1
}
