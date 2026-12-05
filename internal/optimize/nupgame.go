//go:build cgo

package optimize

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/DeLFuS77/NXPress/internal/nup"
	"github.com/DeLFuS77/NXPress/internal/optimize/native"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// NupGame is a game read from its NSP, NSZ, XCI or XCZ files as the packages of a NUP: the game,
// its newest update and its DLC, each with its ExeFS and its RomFS as the game reads them (the one
// of the update over the game's, whole), decrypted with prod.keys. Its files are read as the NUP
// is packed, nothing written but the NSP an NSZ, XCI or XCZ is read through (see asNsp).
type NupGame struct {
	Packages []nup.PackedPackage
	TitleID  uint64
	// the version of the newest update, the one of the game without one
	Version uint32
	// the older updates given, left out: a NUP plays the newest
	OlderUpdates int
	Dlcs         int
	// the game is in sparse storage: its package holds its control data only, its update the
	// whole game
	Sparse bool

	pkgs   []*pkgFile
	temps  []string
	romfss []*lockedRomfs
}

// Close closes the files read and removes the NSP made of an NSZ, XCI or XCZ.
func (g *NupGame) Close() {
	for _, r := range g.romfss {
		r.close()
	}
	for _, p := range g.pkgs {
		p.Close()
	}
	for _, t := range g.temps {
		os.Remove(t)
	}
}

// lockedRomfs is a RomFS read by one reader at a time: the packing of a NUP reads its files on
// several threads.
type lockedRomfs struct {
	mu sync.Mutex
	r  *native.Romfs
}

func (l *lockedRomfs) ReadAt(p []byte, off int64) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.ReadAt(p, off)
}

func (l *lockedRomfs) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.r != nil {
		l.r.Close()
		l.r = nil
	}
}

// sectionReader reads a section of an NCA decrypted, from its start.
type sectionReader struct {
	n          *nca
	start, end uint64
	fsh        []byte
}

func (s *sectionReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || uint64(off) >= s.end-s.start {
		return 0, io.EOF
	}
	want := len(p)
	if left := s.end - s.start - uint64(off); uint64(want) > left {
		want = int(left)
	}
	at := s.start + uint64(off)
	aligned := at &^ 15
	buf := make([]byte, (at-aligned+uint64(want)+15)&^15)
	if k, err := s.n.ReadAt(buf, int64(aligned)); k < len(buf) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return 0, err
	}
	if s.fsh[4] == 3 { // AES-CTR
		if err := ctrCrypt(s.n.key, s.fsh, aligned, buf); err != nil {
			return 0, err
		}
	} else if s.fsh[4] != 1 { // none
		return 0, fmt.Errorf("%s: a section encrypted in a way this does not read (%d)", s.n.name, s.fsh[4])
	}
	copy(p, buf[at-aligned:])
	if want < len(p) {
		return want, io.EOF
	}
	return want, nil
}

// readerFile is the data of a file of a package, opened for the packing of a NUP.
type readerFile struct{ *io.SectionReader }

func (readerFile) Close() error { return nil }

func opener(r io.ReaderAt, off, size int64) func() (io.ReadSeekCloser, error) {
	return func() (io.ReadSeekCloser, error) { return readerFile{io.NewSectionReader(r, off, size)}, nil }
}

// sparse tells whether an NCA keeps a section in sparse storage: only what its update reads is
// there, the rest left out, and the section cannot be read without the update.
func (n *nca) sparse() bool {
	for i := range 4 {
		if _, _, ok := n.section(i); ok && !bytes.Equal(n.fsHeader(i)[0x148:0x178], make([]byte, 0x30)) {
			return true
		}
	}
	return false
}

// exefsFiles are the files of the ExeFS of a program NCA (its first section that is a PFS0), with
// its main.npdm and the build ID of its main.
func exefsFiles(n *nca) ([]nup.PackedFile, []byte, []byte, error) {
	index := -1
	for i := range 4 {
		if _, _, ok := n.section(i); ok && n.fsHeader(i)[2] == 1 && n.fsHeader(i)[3] == 2 {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, nil, nil, nil
	}
	start, end, _ := n.section(index)
	fsh := n.fsHeader(index)
	// HierarchicalSha256: the hash table, then the PFS0, at their places in the section
	at, size := binary.LittleEndian.Uint64(fsh[0x40:]), binary.LittleEndian.Uint64(fsh[0x48:])
	if at+size > end-start || size < 0x10 {
		return nil, nil, nil, fmt.Errorf("%s: its ExeFS is outside its section", n.name)
	}
	pfs := io.NewSectionReader(&sectionReader{n: n, start: start, end: end, fsh: fsh}, int64(at), int64(size))
	head := make([]byte, 0x10)
	if _, err := pfs.ReadAt(head, 0); err != nil || string(head[:4]) != "PFS0" {
		return nil, nil, nil, fmt.Errorf("%s: its ExeFS cannot be read (wrong key, or damaged)", n.name)
	}
	count, strSize := binary.LittleEndian.Uint32(head[4:]), binary.LittleEndian.Uint32(head[8:])
	if count > 64 || strSize > 0x10000 {
		return nil, nil, nil, fmt.Errorf("%s: its ExeFS is damaged", n.name)
	}
	table := make([]byte, int(count)*0x18+int(strSize))
	if _, err := pfs.ReadAt(table, 0x10); err != nil {
		return nil, nil, nil, err
	}
	data := int64(0x10 + len(table))
	files := []nup.PackedFile{}
	var npdm, build []byte
	for i := range int(count) {
		e := table[i*0x18:]
		off, length := int64(binary.LittleEndian.Uint64(e)), int64(binary.LittleEndian.Uint64(e[8:]))
		name := table[int(count)*0x18:]
		if nameAt := binary.LittleEndian.Uint32(e[16:]); nameAt < strSize {
			name = name[nameAt:]
		} else {
			return nil, nil, nil, fmt.Errorf("%s: its ExeFS is damaged", n.name)
		}
		if z := bytes.IndexByte(name, 0); z >= 0 {
			name = name[:z]
		}
		if off < 0 || length < 0 || data+off+length > int64(size) || len(name) == 0 || bytes.ContainsAny(name, "/\\") {
			return nil, nil, nil, fmt.Errorf("%s: its ExeFS is damaged", n.name)
		}
		files = append(files, nup.PackedFile{Path: "exefs/" + string(name), Size: length, Open: opener(pfs, data+off, length)})
		switch string(name) {
		case "main.npdm":
			if length <= 1<<20 {
				npdm = make([]byte, length)
				if _, err := pfs.ReadAt(npdm, data+off); err != nil {
					return nil, nil, nil, err
				}
			}
		case "main":
			if length >= 0x60 {
				head := make([]byte, 0x60)
				if _, err := pfs.ReadAt(head, data+off); err == nil && string(head[:4]) == "NSO0" {
					build = head[0x40:0x60]
				}
			}
		}
	}
	return files, npdm, build, nil
}

// OpenNupGame reads the files of one game (the game, its updates and its DLC, in any of NSP, NSZ,
// XCI and XCZ) as the packages of its NUP. The NSP an NSZ, XCI or XCZ is read through is written
// in work. Close it when its NUP is packed.
func OpenNupGame(ctx context.Context, files []string, work string, progress func(step string, done int64, total int64)) (g *NupGame, err error) {
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	k, err := loadKeys()
	if err != nil {
		return nil, err
	}
	g = &NupGame{}
	defer func() {
		if err != nil {
			g.Close()
			g = nil
		}
	}()
	for _, file := range files {
		folder := work
		if folder == "" {
			folder = filepath.Dir(file)
		}
		nsp, temp, err := asNsp(ctx, file, folder, func(done, total int64) { progress("Decompressing", done, total) })
		g.temps = append(g.temps, temp...)
		if err != nil {
			return g, fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		p, err := openNsp(nsp)
		if err != nil {
			return g, err
		}
		g.pkgs = append(g.pkgs, p)
	}
	game, err := readGame(k, g.pkgs, readCnmt)
	if err != nil {
		return g, err
	}
	base, update, err := game.pair()
	if err != nil {
		return g, err
	}
	for _, m := range game.metas {
		if m.typ == metaPatch && m != update && m.titleID == base.titleID|0x800 {
			g.OlderUpdates++
		}
	}
	dlcs, err := game.dlcs(base)
	if err != nil {
		return g, err
	}
	titleKeys := map[string][]byte{}
	for r, t := range game.tickets {
		titleKeys[r] = t.titleKey
	}
	job := &native.Job{}
	job.EncryptHeader = func(h []byte) {
		if err := xts(k.header, h, true); err != nil {
			panic(err)
		}
	}
	// a section of an NCA, unlocked and among the NCAs the job reads
	added := map[*nca]int{}
	section := func(n *nca, i int) (native.Section, error) {
		if _, ok := added[n]; !ok {
			if err := n.unlock(k, titleKeys); err != nil {
				return native.Section{}, err
			}
			added[n] = len(job.NCAs)
			job.NCAs = append(job.NCAs, n)
		}
		return sectionOf(added[n], n, i), nil
	}
	// the files of the RomFS of a section (over the one of base, for an update), under prefix
	romfs := func(n *nca, over *nca, prefix string) ([]nup.PackedFile, *switchfs.GameRomfs, error) {
		index := n.romfsIndex()
		if index < 0 {
			return nil, nil, nil
		}
		sec, err := section(n, index)
		if err != nil {
			return nil, nil, err
		}
		var r *native.Romfs
		if over != nil && over.romfsIndex() >= 0 {
			under, err := section(over, over.romfsIndex())
			if err != nil {
				return nil, nil, err
			}
			r, err = native.OpenRomfs(job, under, &sec)
			if err != nil {
				return nil, nil, fmt.Errorf("%s over %s: %w", n.name, over.name, err)
			}
		} else if r, err = native.OpenRomfs(job, sec, nil); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", n.name, err)
		}
		locked := &lockedRomfs{r: r}
		g.romfss = append(g.romfss, locked)
		listed, err := switchfs.NewGameRomfs(locked, r.Size(), nil)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", n.name, err)
		}
		out := []nup.PackedFile{}
		for _, f := range listed.Files() {
			out = append(out, nup.PackedFile{Path: prefix + strings.TrimPrefix(f.Path, "/"), Size: int64(f.Size), Open: opener(locked, int64(f.Offset), int64(f.Size))})
		}
		return out, listed, nil
	}
	// the files of the control data of a title: control.nacp and its icons
	control := func(m *meta) (map[string][]byte, error) {
		for _, c := range m.contents {
			if c.typ != 3 {
				continue
			}
			n := game.ncas[c.id]
			if n == nil {
				return nil, fmt.Errorf("the control %s.nca of %016X v%d is not among the files given", c.id, m.titleID, m.version)
			}
			files, listed, err := romfs(n, nil, "")
			if err != nil || listed == nil {
				return nil, err
			}
			out := map[string][]byte{}
			for _, f := range files {
				if f.Size > 1<<20 || strings.Contains(f.Path, "/") {
					continue
				}
				data := make([]byte, f.Size)
				r, _ := f.Open()
				if _, err := io.ReadFull(r, data); err != nil {
					return nil, err
				}
				out[f.Path] = data
			}
			return out, nil
		}
		return nil, nil
	}
	// a game in sparse storage holds only what its update reads: its package keeps its control
	// data, and the update the whole game
	sparse := false
	program := func(m *meta, over *nca) (nup.PackedPackage, *nca, error) {
		pkg := nup.PackedPackage{Source: nup.Source{TitleID: base.titleID, Version: m.version}}
		n, programs, err := game.program(m, 0)
		if err != nil {
			return pkg, nil, err
		}
		if programs > 1 {
			return pkg, nil, errors.New("a game of more than one program: NUP version 1 holds one")
		}
		if _, err := section(n, 0); err != nil {
			return pkg, nil, err
		}
		if over == nil && n.sparse() {
			sparse = true
			pkg.Source.ControlFiles, err = control(m)
			return pkg, n, err
		}
		exefs, npdm, build, err := exefsFiles(n)
		if err != nil {
			return pkg, nil, err
		}
		files, _, err := romfs(n, over, "romfs/")
		if err != nil {
			return pkg, nil, err
		}
		pkg.Files = append(exefs, files...)
		pkg.Source.Npdm, pkg.Source.BuildID = npdm, build
		if pkg.Source.ControlFiles, err = control(m); err != nil {
			return pkg, nil, err
		}
		return pkg, n, nil
	}
	progress("Reading", 0, 1)
	game_, baseProgram, err := program(base, nil)
	if err != nil {
		return g, err
	}
	game_.Source.Kind = nup.KindBase
	if sparse && update == nil {
		return g, errors.New("this game uses sparse storage: it holds only what its update reads, so its NUP needs the update too")
	}
	g.Sparse = sparse
	g.Packages = append(g.Packages, game_)
	g.TitleID, g.Version = base.titleID, base.version
	if update != nil {
		pkg, _, err := program(update, baseProgram)
		if err != nil {
			return g, err
		}
		pkg.Source.Kind = nup.KindUpdate
		g.Packages = append(g.Packages, pkg)
		g.Version = update.version
	}
	for _, d := range dlcs {
		pkg := nup.PackedPackage{Source: nup.Source{Kind: nup.KindAddon, TitleID: d.titleID, Version: d.version}}
		for _, c := range d.contents {
			if c.typ != 2 { // the data of a DLC; its meta is not in a NUP
				continue
			}
			files, _, err := romfs(game.ncas[c.id], nil, "romfs/")
			if err != nil {
				return g, err
			}
			pkg.Files = append(pkg.Files, files...)
		}
		g.Packages = append(g.Packages, pkg)
		g.Dlcs++
	}
	progress("Reading", 1, 1)
	return g, ctx.Err()
}
