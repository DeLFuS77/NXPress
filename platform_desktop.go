//go:build !android && !nxweb

package main

import wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

// What the window of Wails does for the page, behind names that web_platform.go answers too, for
// Android, where the page is a WebView served by this program.
var (
	emitEvent                        = wailsruntime.EventsEmit
	openFileDialog                   = wailsruntime.OpenFileDialog
	openMultipleFilesDialog          = wailsruntime.OpenMultipleFilesDialog
	openDirectoryDialog              = wailsruntime.OpenDirectoryDialog
	saveFileDialog                   = wailsruntime.SaveFileDialog
	messageDialog                    = wailsruntime.MessageDialog
	quitApp                          = wailsruntime.Quit
	sendNotification                 = wailsruntime.SendNotification
	initializeNotifications          = wailsruntime.InitializeNotifications
	isNotificationAvailable          = wailsruntime.IsNotificationAvailable
	checkNotificationAuthorization   = wailsruntime.CheckNotificationAuthorization
	requestNotificationAuthorization = wailsruntime.RequestNotificationAuthorization
	browserOpenURL                   = wailsruntime.BrowserOpenURL
)

// runWindow opens the window of Wails.
func runWindow(start launch) int { return runWailsWindow(start) }

// webEntry is for Android only: the desktop has no web server.
func webEntry([]string) (int, bool) { return 0, false }
