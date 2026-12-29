package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/DeLFuS77/NXPress/internal/jobs"
	"github.com/DeLFuS77/NXPress/internal/space"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// SpaceCheck tells the drives where the new files of a request may not fit, before it starts.
func (a *App) SpaceCheck(request Request) []space.Short {
	return spaceShort(request, space.FreeSpace)
}

// spaceShort weighs each new file by the most it can take: as big as its original (all its
// parts, for a file in parts), and an NSZ or XCZ decompressed as big as its content.
func spaceShort(request Request, free func(string) (int64, error)) []space.Short {
	switch request.Mode {
	case "compress", "decompress", "recompress", "trim", "convert", "fat32", "split", "pack", "extract":
	default:
		return nil
	}
	// the games go one at a time, each in a folder of its own
	if request.Mode == "extract" {
		return space.Needed(extractSpace(request), 1, free)
	}
	replaces := request.RemoveSource || request.Output == "" && (request.Mode == "recompress" || request.Mode == "trim" || request.Mode == "fat32")
	files := []space.File{}
	for _, path := range request.Files {
		size, ok := space.OriginalSize(path)
		// a dump folder packed into a NUP takes at most the size of its files
		if !ok && request.Mode == "pack" && jobs.IsDumpFolder(path) {
			size, ok = jobs.DumpSize(path), true
		}
		if !ok {
			continue
		}
		most := size
		if request.Mode == "decompress" {
			if facts, err := switchfs.DescribeFile(path); err == nil && facts.DecompressedSize > most {
				most = facts.DecompressedSize
			}
			// a NUP unpacked takes the size of its files, each written once per path
			if strings.EqualFold(filepath.Ext(path), ".nup") {
				most = max(most, jobs.NupUncompressed(path))
			}
		}
		folder := filepath.Dir(path)
		switch {
		case request.Mode == "pack" && !request.PackGames && request.Pack != "":
			folder = filepath.Dir(request.Pack)
		case request.Output != "":
			folder = request.Output
		}
		drive := space.VolumeOf(folder)
		files = append(files, space.File{
			Folder: folder, Drive: drive, Size: size, Most: most,
			Replaces: replaces && request.Mode != "pack" && drive == space.VolumeOf(filepath.Dir(path)),
		})
	}
	// the files made at once are the most the work starts at once: with a total of threads and
	// no files at once asked, one for every 3 threads
	return space.Needed(files, jobs.FilesAtOnce(jobs.Options{Multi: request.Multi, TotalThreads: request.TotalThreads}), free)
}

// extractSpace weighs what the games of Extract take: the content of their files, and the RomFS of
// the game once more with an update, whose RomFS is written whole (see jobs.ExtractWeight, which
// follows what was chosen). An NSZ or XCZ is read through the NSP or XCI it holds, written beside
// the new folder, which goes once its game is done.
func extractSpace(request Request) []space.File {
	left := map[string]bool{}
	for _, id := range request.SkipGames {
		left[strings.ToUpper(id)] = true
	}
	sources, _ := jobs.Inputs(request.Files, jobs.Takes["extract"])
	order, groups, _ := jobs.GameGroups(sources)
	files := []space.File{}
	for _, id := range order {
		if left[fmt.Sprintf("%016X", id)] {
			continue
		}
		folder := filepath.Dir(groups[id][0])
		if request.Output != "" {
			folder = request.Output
		}
		times := jobs.ExtractWeight(groups[id], request.ExtractParts)
		written, through := int64(0), int64(0)
		for i, path := range groups[id] {
			// nothing chosen of the game; or of the file, which is not read then, unless it is the
			// one of the game, the first
			if times == nil || times[i] == 0 && i > 0 {
				continue
			}
			size, ok := space.OriginalSize(path)
			if !ok {
				continue
			}
			if facts, err := switchfs.DescribeFile(path); err == nil {
				size = max(size, facts.DecompressedSize)
			}
			written += size * int64(times[i])
			if ext := strings.ToLower(filepath.Ext(path)); ext == ".nsz" || ext == ".xcz" {
				through += size
			}
		}
		if times == nil {
			continue
		}
		drive := space.VolumeOf(folder)
		files = append(files, space.File{Folder: folder, Drive: drive, Size: written, Most: written})
		if through > 0 {
			files = append(files, space.File{Folder: folder, Drive: drive, Size: through, Most: through, Replaces: true})
		}
	}
	return files
}
