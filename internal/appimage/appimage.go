// Package appimage tells whether NXPress runs from its AppImage of Linux, and the file of that
// AppImage: what NXPress names as itself there, to update, to restart, and to find what sits
// next to it (prod.keys, the folder of a portable NXPress).
package appimage

import (
	"os"
	"path/filepath"
	"strings"
)

// Path is the file of the AppImage NXPress runs from, "" when it does not run from one. The
// runtime of AppImage gives it in APPIMAGE, and the folder it mounted the AppImage in, in APPDIR.
// They are taken only when the program running is inside that folder: a program started from
// another AppImage gets these variables too.
func Path() string {
	file, dir := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if file == "" || dir == "" || !filepath.IsAbs(file) {
		return ""
	}
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	return check(file, dir, executable)
}

func check(file, dir, executable string) string {
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	inside, err := filepath.Rel(dir, executable)
	if err != nil || inside == "." || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return ""
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return file
}

// Executable is NXPress as a file: its AppImage when it runs from one, else the program running.
func Executable() (string, error) {
	if file := Path(); file != "" {
		return file, nil
	}
	return os.Executable()
}

// WindowFolder makes usr/ of the AppImage the folder NXPress works in, before the window opens:
// its WebKitGTK starts the processes that draw the page from a folder relative to it
// (.github/scripts/linux_appimage.sh). The files given, relative to the folder NXPress was
// started in, are given back absolute. Not from an AppImage, nothing changes.
func WindowFolder(files []string) []string {
	if Path() == "" {
		return files
	}
	absolute := make([]string, len(files))
	for i, file := range files {
		absolute[i] = file
		if path, err := filepath.Abs(file); err == nil {
			absolute[i] = path
		}
	}
	os.Chdir(filepath.Join(os.Getenv("APPDIR"), "usr"))
	return absolute
}
