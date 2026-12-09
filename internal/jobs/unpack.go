package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DeLFuS77/NXPress/internal/unpack"

	"github.com/dtrunk90/switch-library-manager-web/settings"
	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// unpackContents is the work of --unpack: the contents of a game taken out in a folder, its
// ExeFS, RomFS, control and legal parts. A NUP is unpacked as Decompress does it (all its files,
// each checked by its SHA-256); an NSZ, XCI or XCZ is first made an NSP in a temporary folder.
func unpackContents(ctx context.Context, path string, o Options, threads int, out Output) (string, string, error) {
	if isNup(path) {
		return unpackNup(ctx, path, o, threads, out)
	}
	keys, _ := settings.SwitchKeys()
	folder := filepath.Dir(path)
	if o.Output != "" {
		var err error
		if folder, err = outputFolder(o); err != nil {
			return "", "", err
		}
	}
	plain := path
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".nsp" {
		temp, err := os.MkdirTemp("", "nxpress-unpack-*")
		if err != nil {
			return "", "", err
		}
		defer os.RemoveAll(temp)
		// an XCZ is an NSZ first, and an NSZ an NSP
		for step := 0; strings.ToLower(filepath.Ext(plain)) != ".nsp"; step++ {
			if step > 2 {
				return "", "", errors.New("the file could not be made an NSP")
			}
			next := filepath.Join(temp, filepath.Base(switchfs.DecompressedPath(plain)))
			switch strings.ToLower(filepath.Ext(plain)) {
			case ".nsz":
				_, err = switchfs.DecompressAndCheck(ctx, plain, next, out.Progress(path, "Decompressing"))
			case ".xci", ".xcz":
				next = filepath.Join(temp, filepath.Base(switchfs.ConvertedPath(plain)))
				_, err = switchfs.ConvertAndCheck(ctx, plain, next, out.Progress(path, "Converting"))
			default:
				return "", "", Skipped("this file cannot be unpacked")
			}
			if err != nil {
				return "", "", err
			}
			if plain != path {
				os.Remove(plain)
			}
			plain = next
		}
	}
	// the folder is named like the file given, not like the temporary one
	if plain != path {
		named := temporaryName(plain, path)
		if err := os.Rename(plain, named); err == nil {
			plain = named
		}
	}
	progress := out.Progress(path, "Unpacking")
	result, err := unpack.Extract(ctx, plain, folder, keys, func(done, total int64, name string) {
		progress(done, total)
	})
	if err != nil {
		if errors.Is(err, unpack.ErrEmpty) {
			return "", "", Skipped(err.Error())
		}
		return "", "", err
	}
	notes := []string{fmt.Sprintf("%s, %s", count(result.Files, "file", "files"), size(result.Bytes))}
	notes = append(notes, result.Notes...)
	if o.RmSource {
		notes = append(notes, keptOriginal)
	}
	return result.Folder, joinNotes(notes...), nil
}

// temporaryName is where a file made from the original in a temporary folder goes to be unpacked
// under the name of the original (its folder takes the name of the file).
func temporaryName(plain string, original string) string {
	base := strings.TrimSuffix(filepath.Base(original), filepath.Ext(original)) + ".nsp"
	return filepath.Join(filepath.Dir(plain), base)
}
