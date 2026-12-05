package nxpack

import (
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/DeLFuS77/NXPress/internal/nup"
)

// FromPackages makes the game a .nx is written of from the packages of a game read from its
// files (the ones a NUP is packed of), as FromDump makes it of the folder such a NUP unpacks to:
// nothing is written to disk first, and the control data of each package comes along.
func FromPackages(packages []nup.PackedPackage) (Game, error) {
	parts := []part{}
	hasBase := false
	for _, pkg := range packages {
		if pkg.Source.Kind == nup.KindBase && len(pkg.Files) > 0 {
			hasBase = true
		}
	}
	for _, pkg := range packages {
		// a package without files is no folder of a dump
		if len(pkg.Files) == 0 {
			continue
		}
		source := pkg.Source
		label := nup.Label(nup.Package{TitleID: source.TitleID, Kind: source.Kind, Version: source.Version})
		tree, dirs, err := packedTree(label, pkg.Files)
		if err != nil {
			return Game{}, err
		}
		if source.Kind == nup.KindBase || source.Kind == nup.KindUpdate {
			// the program and the build ID are read from the ExeFS, as a dump folder gives them
			source.Npdm, source.BuildID = nil, nil
			if f, ok := tree["exefs/main.npdm"]; ok {
				if npdm, err := readAll(f, 1<<20); err == nil {
					source.Npdm = npdm
					if id := npdmProgramID(npdm); id != 0 {
						source.TitleID = id
					}
				}
			}
			if f, ok := tree["exefs/main"]; ok {
				if head, err := readAll(f, 0x60); err == nil && len(head) == 0x60 &&
					(string(head[:4]) == "NSO0" || string(head[0x10:0x14]) == "NRO0") {
					source.BuildID = head[0x40:0x60]
				}
			}
			if source.Kind == nup.KindUpdate && !hasBase {
				source.Flags |= 1
			}
		}
		p := part{source: source, name: label, tree: tree, dirs: dirs}
		if files := pkg.Source.ControlFiles; len(files) > 0 {
			p.control = func(name string) ([]byte, error) {
				if data, ok := files[name]; ok {
					return data, nil
				}
				return nil, fmt.Errorf("no %s in the control data", name)
			}
		}
		parts = append(parts, p)
	}
	// in the order a dump folder is read in: the game, its updates by version, then the DLC by
	// title ID and by the name of the folder of their version
	sort.SliceStable(parts, func(i, j int) bool {
		a, b := parts[i].source, parts[j].source
		addonA, addonB := a.Kind == nup.KindAddon, b.Kind == nup.KindAddon
		switch {
		case addonA != addonB:
			return addonB
		case !addonA:
			return a.Kind < b.Kind || a.Kind == b.Kind && a.Version < b.Version
		case a.TitleID != b.TitleID:
			return a.TitleID < b.TitleID
		}
		return strconv.FormatUint(uint64(a.Version), 10) < strconv.FormatUint(uint64(b.Version), 10)
	})
	if len(parts) == 0 {
		return Game{}, fmt.Errorf("the game holds no files")
	}
	return assemble(parts)
}

// packedTree is the tree of the files of a package as packageTree makes the one of its folder.
func packedTree(label string, files []nup.PackedFile) (map[string]File, []string, error) {
	tree := map[string]File{}
	seen := map[string]bool{}
	dirs := []string{}
	addDir := func(dir string) {
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	for _, f := range files {
		name := strings.Trim(f.Path, "/")
		at := strings.IndexByte(name, '/')
		if at < 0 {
			return nil, nil, fmt.Errorf("%s: the file %s is not in exefs, romfs or data", label, name)
		}
		top, rest := name[:at], name[at+1:]
		logical := top
		switch {
		case top == "exefs" || top == "romfs" || top == "data":
		case dataFolders[top]:
			logical = "data/" + top
			addDir("data")
		case top == "program":
			continue
		default:
			return nil, nil, fmt.Errorf("%s: the folder %s is not exefs, romfs, data or control data", label, top)
		}
		if path.Base(rest) == listing {
			continue
		}
		inside := logical + "/" + rest
		if _, ok := tree[inside]; ok {
			return nil, nil, fmt.Errorf("%s: the file %s is there twice", label, inside)
		}
		// its folders up to the one of its part of the tree, as the walk of a folder finds them
		for dir := path.Dir(inside); ; dir = path.Dir(dir) {
			addDir(dir)
			if dir == logical {
				break
			}
		}
		open := f.Open
		if open == nil {
			return nil, nil, fmt.Errorf("%s: the file %s has no data", label, inside)
		}
		tree[inside] = File{Path: inside, Size: f.Size, Open: func() (io.ReadCloser, error) { return open() }}
	}
	sort.Strings(dirs)
	return tree, dirs, nil
}

// readAll reads the start of a file, up to max bytes.
func readAll(f File, max int64) ([]byte, error) {
	r, err := f.open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, min(max, f.Size)))
}

// npdmProgramID is the program ID of an NPDM, from its ACI0.
func npdmProgramID(npdm []byte) uint64 {
	if len(npdm) >= 0x78 && string(npdm[:4]) == "META" {
		if at := int(le.Uint32(npdm[0x70:])); at >= 0 && at+0x18 <= len(npdm) && string(npdm[at:at+4]) == "ACI0" {
			return le.Uint64(npdm[at+0x10:])
		}
	}
	return 0
}
