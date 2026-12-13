//go:build !windows

package system

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// RenameDone is os.Rename for a folder just written; only Windows refuses it for a moment.
func RenameDone(from string, to string) error {
	return os.Rename(from, to)
}

// RenameNew gives a file or folder a new name only when nothing has that name yet: it never
// replaces a file, as os.Rename does. A hard link fails when the name is taken, and the old
// name goes once the new one is there; on a file system without hard links (FAT, exFAT, some
// network shares), and for a folder, the name is looked at first.
func RenameNew(from string, to string) error {
	err := os.Link(from, to)
	if err == nil {
		os.Remove(from)
		return nil
	}
	if errors.Is(err, fs.ErrExist) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrExist}
	}
	if _, err := os.Lstat(to); err == nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrExist}
	}
	return os.Rename(from, to)
}

// OtherDrive tells whether a rename failed because its new name is on another file system, where
// a file is moved by a copy.
func OtherDrive(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}
