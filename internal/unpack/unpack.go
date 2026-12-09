// Package unpack takes the contents out of an NSP: for each title its ExeFS (the code), its RomFS
// (the data), and the control and legal parts, as the tools nstool and hactool do. It reads the
// package where it is and decrypts what it needs with the keys of prod.keys, so it needs no other
// program, and it works on every system NXPress does.
//
// What it does not do: apply an update to its base game (the RomFS of an update holds only what
// changed, and is left out with a note), read the old NCA2 format, or read a RomFS stored sparse.
package unpack

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/_crypto"
)

// Keys are the keys of prod.keys and the title keys of title.keys the unpacking reads.
type Keys interface {
	GetKey(name string) string
	TitleKey(rightsID string) (string, bool)
}

// Progress is told how many bytes of the contents are written of how many, and the file being
// written.
type Progress func(done, total int64, name string)

// Result tells what was written.
type Result struct {
	Folder string
	Files  int
	Bytes  int64
	// what was left out, and why
	Notes []string
}

// the types of content of an NCA
const (
	contentProgram    = 0
	contentMeta       = 1
	contentControl    = 2
	contentManual     = 3
	contentData       = 4
	contentPublicData = 5
)

// ErrNoKeys is told when prod.keys is not loaded.
var ErrNoKeys = errors.New("prod.keys is needed to unpack")

// ErrEmpty is told when the package holds nothing that can be unpacked.
var ErrEmpty = errors.New("nothing in this file can be unpacked")

type ncaHeader struct {
	raw           []byte
	contentType   byte
	titleID       uint64
	rightsID      []byte
	keyGeneration byte
	keyAreaIndex  byte
	encryptedKeys []byte
}

type section struct {
	start, size uint64
	fsType      byte
	hashType    byte
	encType     byte
	fs          []byte // the FS header
}

func (h *ncaHeader) hasRights() bool {
	for _, b := range h.rightsID {
		if b != 0 {
			return true
		}
	}
	return false
}

func (h *ncaHeader) revision() int {
	g := h.keyGeneration
	if g == 0 {
		return 0
	}
	return int(g) - 1
}

// readHeader decrypts the header of an NCA (NCA3, in sectors of 0x200 with the tweak of Nintendo).
func readHeader(headerKey []byte, enc []byte) (*ncaHeader, error) {
	if len(enc) < 0xC00 {
		return nil, errors.New("the NCA header is cut short")
	}
	c, err := _crypto.NewCipher(aes.NewCipher, headerKey)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, 0xC00)
	for sector := 0; sector < 0xC00/0x200; sector++ {
		var tweak [16]byte
		n := sector
		for i := 15; i >= 0; i-- {
			tweak[i] = byte(n)
			n >>= 8
		}
		c.Decrypt(plain[sector*0x200:(sector+1)*0x200], enc[sector*0x200:(sector+1)*0x200], &tweak)
	}
	if string(plain[0x200:0x204]) != "NCA3" {
		return nil, errors.New("not an NCA3 (a very old or damaged NCA)")
	}
	le := binary.LittleEndian
	h := &ncaHeader{raw: plain, contentType: plain[0x205], titleID: le.Uint64(plain[0x210:]),
		rightsID: plain[0x230:0x240], encryptedKeys: plain[0x300:0x340], keyAreaIndex: plain[0x207]}
	h.keyGeneration = plain[0x206]
	if g := plain[0x220]; g > h.keyGeneration {
		h.keyGeneration = g
	}
	return h, nil
}

func (h *ncaHeader) sections() []section {
	var out []section
	le := binary.LittleEndian
	for i := 0; i < 4; i++ {
		entry := h.raw[0x240+0x10*i:]
		start, end := uint64(le.Uint32(entry))*0x200, uint64(le.Uint32(entry[4:]))*0x200
		if end <= start {
			continue
		}
		fs := h.raw[0x400+0x200*i : 0x400+0x200*(i+1)]
		out = append(out, section{start: start, size: end - start, fsType: fs[2], hashType: fs[3], encType: fs[4], fs: fs})
	}
	return out
}

func decodeKey(keys Keys, name string) ([]byte, error) {
	key, err := hex.DecodeString(keys.GetKey(name))
	if err != nil || len(key) != 16 {
		return nil, fmt.Errorf("the key %s is not in prod.keys", name)
	}
	return key, nil
}

func ecb(data, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	for i := 0; i+16 <= len(data); i += 16 {
		block.Decrypt(out[i:], data[i:i+16])
	}
	return out, nil
}

// sectionKey is the key that decrypts the data (AES-CTR) of an NCA: the title key of its ticket,
// or the one of its key area.
func sectionKey(keys Keys, h *ncaHeader, titleKeys map[string][]byte) ([]byte, error) {
	revision := fmt.Sprintf("%02x", h.revision())
	if h.hasRights() {
		rights := hex.EncodeToString(h.rightsID)
		encrypted, ok := titleKeys[rights]
		if !ok {
			if fromFile, found := keys.TitleKey(rights); found {
				encrypted, _ = hex.DecodeString(fromFile)
			}
		}
		if len(encrypted) != 16 {
			return nil, fmt.Errorf("the title key of rights ID %s is not in the file or in title.keys", rights)
		}
		kek, err := decodeKey(keys, "titlekek_"+revision)
		if err != nil {
			return nil, err
		}
		return ecb(encrypted, kek)
	}
	names := []string{"key_area_key_application_", "key_area_key_ocean_", "key_area_key_system_"}
	if int(h.keyAreaIndex) >= len(names) {
		return nil, errors.New("an NCA with an unknown key area")
	}
	area, err := decodeKey(keys, names[h.keyAreaIndex]+revision)
	if err != nil {
		return nil, err
	}
	return ecb(h.encryptedKeys[0x20:0x30], area)
}

// ctrReader reads a section of an NCA decrypted with AES-CTR.
type ctrReader struct {
	r     io.ReaderAt
	block cipher.Block
	upper []byte // the first half of the counter
	start uint64 // where the section starts in the NCA, the counter counts from there
	size  uint64
}

func (c *ctrReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || uint64(off) >= c.size {
		return 0, io.EOF
	}
	n := len(p)
	var tail error
	if uint64(off)+uint64(n) > c.size {
		n = int(c.size - uint64(off))
		tail = io.EOF
	}
	at := c.start + uint64(off)
	skip := at % 16
	buf := make([]byte, uint64(n)+skip)
	got, err := c.r.ReadAt(buf, int64(at-skip)) // the section is read from its place in the NCA
	if err != nil && !(err == io.EOF && got == len(buf)) {
		if got < len(buf) {
			return 0, err
		}
	}
	counter := make([]byte, 16)
	copy(counter, c.upper)
	binary.BigEndian.PutUint64(counter[8:], (at-skip)>>4)
	cipher.NewCTR(c.block, counter).XORKeyStream(buf, buf)
	copy(p, buf[skip:])
	return n, tail
}

// offsetReader reads from the start of a window of a reader.
type offsetReader struct {
	r    io.ReaderAt
	base int64
	size int64
}

func (o *offsetReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= o.size {
		return 0, io.EOF
	}
	tail := error(nil)
	if off+int64(len(p)) > o.size {
		p = p[:o.size-off]
		tail = io.EOF
	}
	n, err := o.r.ReadAt(p, o.base+off)
	if err == nil {
		err = tail
	}
	return n, err
}

// a file to write
type task struct {
	path string // from the folder of the title, with slashes
	size int64
	open func() io.Reader
}

type packed struct {
	name string
	off  int64
	size int64
}

// Extract unpacks the NSP at path into a new folder in out, named like the file, and gives
// what it wrote.
func Extract(ctx context.Context, path string, out string, keys Keys, progress Progress) (Result, error) {
	var result Result
	if keys == nil || keys.GetKey("header_key") == "" {
		return result, ErrNoKeys
	}
	headerKey, err := hex.DecodeString(keys.GetKey("header_key"))
	if err != nil || len(headerKey) != 32 {
		return result, ErrNoKeys
	}
	file, err := switchfs.OpenFile(path)
	if err != nil {
		return result, err
	}
	defer file.Close()
	pfs, err := switchfs.ReadPfs0File(path)
	if err != nil {
		return result, err
	}
	var files []packed
	for _, f := range pfs.Files {
		files = append(files, packed{f.Name, int64(f.StartOffset), int64(f.Size)})
	}
	titleKeys := readTickets(file, files)

	type title struct {
		id    uint64
		tasks []task
	}
	titles := map[uint64]*title{}
	add := func(h *ncaHeader, folder string, list []task) {
		t := titles[h.titleID]
		if t == nil {
			t = &title{id: h.titleID}
			titles[h.titleID] = t
		}
		for _, k := range list {
			k.path = folder + "/" + k.path
			t.tasks = append(t.tasks, k)
		}
	}
	for _, f := range files {
		lower := strings.ToLower(f.name)
		if strings.HasSuffix(lower, ".ncz") {
			return result, errors.New("an NSZ is not unpacked as it is: decompress it to an NSP first")
		}
		if !strings.HasSuffix(lower, ".nca") || f.size < 0xC00 {
			continue
		}
		enc := make([]byte, 0xC00)
		if _, err := file.ReadAt(enc, f.off); err != nil {
			return result, fmt.Errorf("%s: %w", f.name, err)
		}
		h, err := readHeader(headerKey, enc)
		if err != nil {
			result.Notes = append(result.Notes, f.name+": "+err.Error())
			continue
		}
		var folder string
		switch h.contentType {
		case contentProgram:
			folder = ""
		case contentControl:
			folder = "control"
		case contentManual:
			folder = "legal"
		case contentData, contentPublicData:
			folder = "data"
		default:
			continue // the metadata
		}
		key, err := sectionKey(keys, h, titleKeys)
		if err != nil {
			return result, fmt.Errorf("%s: %w", f.name, err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return result, err
		}
		nca := &offsetReader{r: file, base: f.off, size: f.size}
		for index, s := range h.sections() {
			list, note, err := readSection(nca, block, s, h.contentType)
			if err != nil {
				return result, fmt.Errorf("%s: %w", f.name, err)
			}
			if note != "" {
				result.Notes = append(result.Notes, fmt.Sprintf("%s section %d: %s", f.name, index, note))
			}
			for _, k := range list {
				sub := folder
				if sub == "" {
					sub = k.path[:strings.IndexByte(k.path, '/')]
					k.path = k.path[strings.IndexByte(k.path, '/')+1:]
				}
				add(h, sub, []task{k})
			}
		}
	}
	if len(titles) == 0 {
		return result, ErrEmpty
	}
	ids := make([]uint64, 0, len(titles))
	var total int64
	for id, t := range titles {
		ids = append(ids, id)
		for _, k := range t.tasks {
			total += k.size
		}
	}
	if total == 0 {
		return result, ErrEmpty
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	folder, err := newFolder(out, base)
	if err != nil {
		return result, err
	}
	result.Folder = folder
	var done int64
	for _, id := range ids {
		root := folder
		if len(ids) > 1 {
			root = filepath.Join(folder, fmt.Sprintf("%016X", id))
		}
		for _, k := range titles[id].tasks {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			target, err := safeJoin(root, k.path)
			if err != nil {
				result.Notes = append(result.Notes, err.Error())
				continue
			}
			if err := writeFile(ctx, target, k, func(n int64) {
				done += n
				if progress != nil {
					progress(done, total, k.path)
				}
			}); err != nil {
				return result, err
			}
			result.Files++
			result.Bytes += k.size
		}
	}
	return result, nil
}

// readSection lists the files of a section: the ExeFS of a program (with "exefs/" first in their
// path), and the RomFS of every NCA (with "romfs/" first in theirs).
func readSection(nca io.ReaderAt, block cipher.Block, s section, content byte) ([]task, string, error) {
	le := binary.LittleEndian
	enc := s.encType
	if enc == 5 {
		enc = 3
	}
	switch enc {
	case 1, 3:
	case 4, 6:
		return nil, "a patch of an update, left out (unpack the base game for its RomFS)", nil
	default:
		return nil, fmt.Sprintf("encryption %d is not read", s.encType), nil
	}
	if le.Uint16(s.fs[0x170:]) != 0 {
		return nil, "a sparse section is not read", nil
	}
	var r io.ReaderAt = &offsetReader{r: nca, base: int64(s.start), size: int64(s.size)}
	if enc == 3 {
		upper := make([]byte, 8)
		for i := 0; i < 8; i++ {
			upper[i] = s.fs[0x147-i]
		}
		r = &ctrReader{r: nca, block: block, upper: upper, start: s.start, size: s.size}
	}
	switch {
	case s.fsType == 1 && s.hashType == 2:
		offset, size := le.Uint64(s.fs[0x40:]), le.Uint64(s.fs[0x48:])
		if size == 0 || offset > s.size || size > s.size-offset {
			return nil, "a damaged table of hashes", nil
		}
		list, err := partition(&offsetReader{r: r, base: int64(offset), size: int64(size)}, "exefs")
		return list, "", err
	case s.fsType == 0 && s.hashType == 3:
		offset, size, ok := ivfcData(s.fs)
		if !ok || offset > s.size || size > s.size-offset {
			return nil, "a damaged IVFC table", nil
		}
		g, err := switchfs.NewGameRomfs(&offsetReader{r: r, base: int64(offset), size: int64(size)}, size, nil)
		if errors.Is(err, switchfs.ErrNoRomfsFiles) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
		var list []task
		for _, f := range g.Files() {
			f := f
			list = append(list, task{path: "romfs" + f.Path, size: int64(f.Size),
				open: func() io.Reader { return g.Open(f) }})
		}
		return list, "", nil
	}
	return nil, "a kind of section that is not read", nil
}

// the data level of the IVFC hash tree of a RomFS section
func ivfcData(fs []byte) (offset, size uint64, ok bool) {
	if len(fs) < 0x8+0x10+6*0x18 || string(fs[0x8:0xC]) != "IVFC" {
		return 0, 0, false
	}
	levels := int(binary.LittleEndian.Uint32(fs[0x8+0xC:])) - 1
	if levels < 1 || levels > 6 {
		return 0, 0, false
	}
	entry := fs[0x8+0x10+(levels-1)*0x18:]
	return binary.LittleEndian.Uint64(entry), binary.LittleEndian.Uint64(entry[8:]), true
}

// partition lists the files of a PFS0 (the ExeFS), under folder.
func partition(r io.ReaderAt, folder string) ([]task, error) {
	head := make([]byte, 0x10)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, err
	}
	if string(head[:4]) != "PFS0" {
		return nil, errors.New("the ExeFS is not a PFS0")
	}
	le := binary.LittleEndian
	count, names := int(le.Uint32(head[4:])), int(le.Uint32(head[8:]))
	if count > 4096 || names > 1<<20 {
		return nil, errors.New("a damaged ExeFS")
	}
	table := make([]byte, 0x18*count+names)
	if _, err := r.ReadAt(table, 0x10); err != nil {
		return nil, err
	}
	data := int64(0x10 + len(table))
	var list []task
	for i := 0; i < count; i++ {
		e := table[0x18*i:]
		offset, size, nameAt := int64(le.Uint64(e)), int64(le.Uint64(e[8:])), int(le.Uint32(e[16:]))
		strs := table[0x18*count:]
		if nameAt >= len(strs) {
			return nil, errors.New("a damaged ExeFS")
		}
		name := string(strs[nameAt:])
		if end := strings.IndexByte(name, 0); end >= 0 {
			name = name[:end]
		}
		offset += data
		list = append(list, task{path: folder + "/" + name, size: size,
			open: func() io.Reader { return io.NewSectionReader(r, offset, size) }})
	}
	return list, nil
}

// readTickets gives the encrypted title keys of the common tickets of the package, by rights ID.
func readTickets(r io.ReaderAt, files []packed) map[string][]byte {
	keys := map[string][]byte{}
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.name), ".tik") || f.size > 0x1000 || f.size < 4 {
			continue
		}
		t := make([]byte, f.size)
		if _, err := r.ReadAt(t, f.off); err != nil {
			continue
		}
		var sig int
		switch binary.LittleEndian.Uint32(t) {
		case 0x010000, 0x010003:
			sig = 0x200 + 0x3C
		case 0x010001, 0x010004:
			sig = 0x100 + 0x3C
		case 0x010002, 0x010005:
			sig = 0x3C + 0x40
		default:
			continue
		}
		data := 4 + sig
		if len(t) < data+0x170 || t[data+0x141] != 0 {
			continue
		}
		keys[hex.EncodeToString(t[data+0x160:data+0x170])] = append([]byte(nil), t[data+0x40:data+0x50]...)
	}
	return keys
}

// newFolder makes the folder of the contents in out: with the name asked, or with (2), (3)…
func newFolder(out, name string) (string, error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		name = "unpacked"
	}
	for n := 1; ; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)", name, n)
		}
		path := filepath.Join(out, candidate)
		if err := os.Mkdir(path, 0o755); err == nil {
			return path, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
}

// safeJoin joins a path of the package to the folder, refusing the ones that go out of it.
func safeJoin(root, rel string) (string, error) {
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == ".." || strings.ContainsAny(p, "\\:") || strings.ContainsRune(p, 0) {
			return "", fmt.Errorf("%q is left out: its path is not safe", rel)
		}
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

type countWriter struct {
	ctx   context.Context
	w     io.Writer
	count func(int64)
}

func (c *countWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.w.Write(p)
	c.count(int64(n))
	return n, err
}

func writeFile(ctx context.Context, target string, k task, count func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(&countWriter{ctx: ctx, w: f, count: count}, k.open())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(target)
		return fmt.Errorf("%s: %w", k.path, err)
	}
	return nil
}
