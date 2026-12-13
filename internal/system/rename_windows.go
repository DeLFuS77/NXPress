//go:build windows

package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// RenameNew gives a file or folder a new name only when nothing has that name yet: it never
// replaces a file, as os.Rename does. Windows moves it without MOVEFILE_REPLACE_EXISTING.
func RenameNew(from string, to string) error {
	source, err := windows.UTF16PtrFromString(LongPath(from))
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	target, err := windows.UTF16PtrFromString(LongPath(to))
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	if err := windows.MoveFileEx(source, target, 0); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// RenameDone is os.Rename for a folder just written: Windows refuses to rename it for a moment
// while something still reads the files in it (an antivirus looking at them), and it is tried
// again then, for two seconds at most.
func RenameDone(from string, to string) error {
	err := os.Rename(from, to)
	for wait := 10 * time.Millisecond; err != nil && wait <= 640*time.Millisecond && refused(err); wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// refused tells a rename Windows refused for now: access denied, or a file in use.
func refused(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}

// LongPath lets Windows take a path longer than its 260 characters, as the os package does: an
// absolute path gets the \\?\ prefix, which also turns off the parsing that would drop the
// spaces and dots at its end.
func LongPath(path string) string {
	if len(path) < 248 || !filepath.IsAbs(path) || strings.HasPrefix(path, `\\?\`) {
		return path
	}
	path = filepath.Clean(path)
	if strings.HasPrefix(path, `\\`) {
		return `\\?\UNC\` + path[2:]
	}
	return `\\?\` + path
}

// OtherDrive tells whether a rename failed because its new name is on another drive, where a
// file is moved by a copy.
func OtherDrive(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE)
}
