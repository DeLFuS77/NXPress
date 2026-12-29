// Package testgame builds a small synthetic game and its update for the tests, laid out as
// Nintendo lays them out and encrypted with keys made up here, never the keys of the user: the
// NCA headers with AES-XTS and the header key, the key areas with the key area keys, the update
// with a rights ID and a ticket (its title key under the titlekek), each section with AES-CTR;
// the programs with an ExeFS (a PFS0 with main and main.npdm under a SHA-256 hash table) and a
// RomFS (under its IVFC), the RomFS of the update a patch over the one of the game (an indirect
// table and AES-CTR-Ex, as real updates are), a control NCA with a NACP, and a meta NCA with a
// CNMT that lists every content with its hash.
//
// It is written from the formats only, with the standard library: it uses none of the code it
// is there to test, which reads what it writes.
//
// BuildDlc adds a DLC of the game: a data NCA with a RomFS and a meta NCA, under a rights ID and a
// ticket as the DLC of the eShop are.
package testgame

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The title IDs and the versions of the synthetic game and its update.
const (
	TitleID       = 0x0100000000AB0000
	UpdateID      = TitleID | 0x800
	DlcID         = TitleID + 0x1001
	BaseVersion   = 0
	UpdateVersion = 65536
	DlcVersion    = 131072

	// the key generations of the game (key area) and of its update (title key)
	BaseGeneration   = 0
	UpdateGeneration = 2
)

// Keys are the keys of the synthetic games: a prod.keys of their own.
type Keys struct {
	Header   [32]byte
	KeyArea  [3][16]byte // key_area_key_application_00 to 02
	TitleKek [3][16]byte // titlekek_00 to 02
}

// NewKeys makes the keys of the tests, the same every time.
func NewKeys() *Keys {
	r := rand.New(rand.NewPCG(0x6b657973, 1))
	k := &Keys{}
	fill(r, k.Header[:])
	for i := range k.KeyArea {
		fill(r, k.KeyArea[i][:])
		fill(r, k.TitleKek[i][:])
	}
	return k
}

// Text is the keys as prod.keys holds them.
func (k *Keys) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "header_key = %x\n", k.Header)
	for i := range k.KeyArea {
		fmt.Fprintf(&b, "key_area_key_application_%02x = %x\n", i, k.KeyArea[i])
		fmt.Fprintf(&b, "titlekek_%02x = %x\n", i, k.TitleKek[i])
	}
	return b.String()
}

// Write writes the keys as a prod.keys in folder and gives its path.
func (k *Keys) Write(t testing.TB, folder string) string {
	t.Helper()
	path := filepath.Join(folder, "prod.keys")
	if err := os.WriteFile(path, []byte(k.Text()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Title is one title of the synthetic game, as written in its NSP.
type Title struct {
	TitleID uint64
	Version uint32
	// the NSP written
	Path string
	// its files, by name, in their order in it
	Files map[string][]byte
	Order []string
	// the names of the program, the control and the meta NCA in it, and the rights ID of the
	// title key ("" for none); a DLC has its data NCA in Data, and no program or control
	Program, Control, Meta string
	Data                   string
	Rights                 string
	// the ExeFS and the RomFS of the program as the game reads them: their files by path ("main",
	// "data/stage1.bin"), and the RomFS whole (the one of the update read over the game's)
	Exefs      map[string][]byte
	Romfs      map[string][]byte
	RomfsImage []byte
	// the name in the NACP
	Name string
	// where the data level of the RomFS of the program is in the NSP: of the game, whose RomFS
	// is stored whole; 0 for the update, whose RomFS is a patch
	RomfsDataAt int64
}

// Game is a game and its update.
type Game struct {
	Keys   *Keys
	Base   *Title
	Update *Title
}

// Build writes the synthetic game (game.nsp) and its update (update.nsp) into folder. The same
// bytes every time.
func Build(t testing.TB, folder string) *Game {
	t.Helper()
	b := &builder{keys: NewKeys(), r: rand.New(rand.NewPCG(0x67616d65, 2))}
	g := &Game{Keys: b.keys}
	baseFiles := []romfsFile{
		{"data/stage1.bin", words(b.r, 0xC000)},
		{"data/stage2.bin", noise(b.r, 0x8000)},
		{"data/stage3.bin", words(b.r, 0x8000)},
		{"sound/theme.bin", noise(b.r, 0x4000)},
	}
	// the update: a file before the others (what follows it moves, read from the game at another
	// place), one changed in its middle, and the others as they were
	stage3 := append([]byte(nil), baseFiles[2].data...)
	copy(stage3[0x2000:], words(b.r, 0x3000))
	updateFiles := []romfsFile{
		{"data/patch.bin", words(b.r, 0x4000)},
		baseFiles[0], baseFiles[1],
		{"data/stage3.bin", stage3},
		baseFiles[3],
	}
	baseRomfs := buildRomfs(baseFiles)
	updateRomfs := buildRomfs(updateFiles)

	baseExefs := map[string][]byte{"main": nso(b.r, words(b.r, 0x3000), noise(b.r, 0x800), words(b.r, 0x400)), "main.npdm": npdm(TitleID)}
	updateExefs := map[string][]byte{"main": nso(b.r, words(b.r, 0x3400), noise(b.r, 0x800), words(b.r, 0x400)), "main.npdm": npdm(TitleID)}

	// the game: its RomFS whole, keys in its key area
	baseIvfc := newIvfc(baseRomfs)
	baseRomfsSection := baseIvfc.section()
	baseProgram, baseStarts := b.nca(ncaSpec{contentType: 0, titleID: TitleID, generation: BaseGeneration, first: 0x4000, sections: []ncaSection{
		b.exefsSection(baseExefs),
		{fsType: 0, hashType: 3, encType: 3, info: baseIvfc.info(), data: baseRomfsSection},
	}})
	base := &Title{TitleID: TitleID, Version: BaseVersion, Exefs: baseExefs, Romfs: filesOf(baseFiles), RomfsImage: baseRomfs, Name: "Synthetic Game"}
	baseControl, _ := b.nca(ncaSpec{contentType: 2, titleID: TitleID, generation: BaseGeneration, first: 0xC00, sections: []ncaSection{
		b.romfsSection(buildRomfs([]romfsFile{{"control.nacp", nacp(base.Name, "1.0.0")}})),
	}})
	b.title(t, base, filepath.Join(folder, "game.nsp"), 0x80, appExtended(), []content{{baseProgram, 1}, {baseControl, 3}}, BaseGeneration, nil)
	base.RomfsDataAt = b.programAt + int64(baseStarts[1]) + int64(baseIvfc.offsets[len(baseIvfc.offsets)-1])

	// the update: a rights ID and a ticket, its RomFS a patch over the game's
	titleKey := make([]byte, 16)
	fill(b.r, titleKey)
	rights := make([]byte, 16)
	binary.BigEndian.PutUint64(rights, UpdateID)
	rights[15] = UpdateGeneration + 1
	update := &Title{TitleID: UpdateID, Version: UpdateVersion, Exefs: updateExefs, Romfs: filesOf(updateFiles), RomfsImage: updateRomfs, Name: "Synthetic Game", Rights: hex.EncodeToString(rights)}
	patch := patchSection(baseRomfsSection, newIvfc(updateRomfs))
	updateProgram, _ := b.nca(ncaSpec{contentType: 0, titleID: TitleID, generation: UpdateGeneration, rights: rights, titleKey: titleKey, first: 0x4000, sections: []ncaSection{
		b.exefsSection(updateExefs),
		patch,
	}})
	updateControl, _ := b.nca(ncaSpec{contentType: 2, titleID: TitleID, generation: UpdateGeneration, rights: rights, titleKey: titleKey, first: 0xC00, sections: []ncaSection{
		b.romfsSection(buildRomfs([]romfsFile{{"control.nacp", nacp(update.Name, "1.1.0")}})),
	}})
	b.title(t, update, filepath.Join(folder, "update.nsp"), 0x81, patchExtended(), []content{{updateProgram, 1}, {updateControl, 3}}, UpdateGeneration, &ticketOf{rights: rights, titleKey: titleKey})
	g.Base, g.Update = base, update
	return g
}

// BuildDlc writes a DLC of the synthetic game (dlc.nsp) into folder, under the keys of Build: the
// data NCA of a RomFS and its meta NCA, no program and no control. The same bytes every time, and
// the ones of Build stay as they are.
func BuildDlc(t testing.TB, folder string) *Title {
	t.Helper()
	b := dlcBuilder()
	return b.dlc(t, folder, []romfsFile{
		{"data/stage4.bin", words(b.r, 0x6000)},
		{"readme.txt", []byte("made up")},
	})
}

// BuildEmptyDlc writes the DLC of BuildDlc with a RomFS that holds no file, as the DLC that only
// unlock something of their game have it.
func BuildEmptyDlc(t testing.TB, folder string) *Title {
	t.Helper()
	return dlcBuilder().dlc(t, folder, nil)
}

// File is a file of a RomFS, by its path in it ("data/stage1.bin").
type File struct {
	Path string
	Data []byte
}

// BuildDlcOf writes another DLC of the synthetic game, with the title ID and the files given, into
// folder, named by its title ID.
func BuildDlcOf(t testing.TB, folder string, id uint64, files ...File) *Title {
	t.Helper()
	held := []romfsFile{}
	for _, file := range files {
		held = append(held, romfsFile{file.Path, file.Data})
	}
	b := &builder{keys: NewKeys(), r: rand.New(rand.NewPCG(id, 4))}
	return b.dlcNamed(t, filepath.Join(folder, fmt.Sprintf("dlc-%016x.nsp", id)), id, held)
}

func dlcBuilder() *builder {
	return &builder{keys: NewKeys(), r: rand.New(rand.NewPCG(0x646c63, 3))}
}

func (b *builder) dlc(t testing.TB, folder string, files []romfsFile) *Title {
	t.Helper()
	return b.dlcNamed(t, filepath.Join(folder, "dlc.nsp"), DlcID, files)
}

func (b *builder) dlcNamed(t testing.TB, path string, id uint64, files []romfsFile) *Title {
	t.Helper()
	romfs := buildRomfs(files)
	titleKey := make([]byte, 16)
	fill(b.r, titleKey)
	rights := make([]byte, 16)
	binary.BigEndian.PutUint64(rights, id)
	rights[15] = UpdateGeneration + 1
	dlc := &Title{TitleID: id, Version: DlcVersion, Romfs: filesOf(files), RomfsImage: romfs, Rights: hex.EncodeToString(rights)}
	data, _ := b.nca(ncaSpec{contentType: 5, titleID: id, generation: UpdateGeneration, rights: rights, titleKey: titleKey, first: 0x4000, sections: []ncaSection{
		b.romfsSection(romfs),
	}})
	b.title(t, dlc, path, 0x82, dlcExtended(), []content{{data, 2}}, UpdateGeneration, &ticketOf{rights: rights, titleKey: titleKey})
	return dlc
}

// WriteNsp writes an NSP of files, by name, in the order given.
func WriteNsp(t testing.TB, path string, order []string, files map[string][]byte) {
	t.Helper()
	payloads := [][]byte{}
	for _, name := range order {
		payloads = append(payloads, files[name])
	}
	if err := os.WriteFile(path, pfs0(order, payloads), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Flip changes one byte of a file, at offset.
func Flip(t testing.TB, path string, offset int64) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := []byte{0}
	if _, err := f.ReadAt(b, offset); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 0x5A
	if _, err := f.WriteAt(b, offset); err != nil {
		t.Fatal(err)
	}
}

type builder struct {
	keys *Keys
	r    *rand.Rand
	// where the first content of the last title written, its program, is in its NSP
	programAt int64
}

type ticketOf struct {
	rights, titleKey []byte
}

// content is an NCA of a title and its type in the CNMT: 1 its program, 2 its data (the one of a
// DLC), 3 its control data.
type content struct {
	nca []byte
	typ byte
}

// title writes the NSP of a title: its contents, its meta NCA, and its ticket and certificate when
// it has a rights ID.
func (b *builder) title(t testing.TB, title *Title, path string, metaType byte, extended []byte, contents []content, generation int, tik *ticketOf) {
	t.Helper()
	records := []byte{}
	for _, c := range contents {
		records = append(records, contentRecord(c.nca, c.typ)...)
	}
	cnmt := make([]byte, 0x20)
	binary.LittleEndian.PutUint64(cnmt, title.TitleID)
	binary.LittleEndian.PutUint32(cnmt[8:], title.Version)
	cnmt[0xC] = metaType
	binary.LittleEndian.PutUint16(cnmt[0xE:], uint16(len(extended)))
	binary.LittleEndian.PutUint16(cnmt[0x10:], uint16(len(contents)))
	cnmt = append(cnmt, extended...)
	cnmt = append(cnmt, records...)
	cnmt = append(cnmt, make([]byte, 0x20)...) // the digest
	kind := map[byte]string{0x80: "Application", 0x81: "Patch", 0x82: "AddOnContent"}[metaType]
	pfs := pfs0([]string{fmt.Sprintf("%s_%016x.cnmt", kind, title.TitleID)}, [][]byte{cnmt})
	section, info := hashedSection(pfs, 0x1000)
	meta, _ := b.nca(ncaSpec{contentType: 1, titleID: title.TitleID, generation: generation, first: 0xC00, sections: []ncaSection{
		{fsType: 1, hashType: 2, encType: 3, info: info, data: section},
	}})
	title.Files = map[string][]byte{}
	for _, c := range contents {
		name := contentName(c.nca, ".nca")
		switch c.typ {
		case 1:
			title.Program = name
		case 2:
			title.Data = name
		case 3:
			title.Control = name
		}
		title.Files[name] = c.nca
		title.Order = append(title.Order, name)
	}
	title.Meta = contentName(meta, ".cnmt.nca")
	title.Files[title.Meta] = meta
	title.Order = append(title.Order, title.Meta)
	if tik != nil {
		name := hex.EncodeToString(tik.rights)
		title.Files[name+".tik"] = b.ticket(tik.rights, tik.titleKey, generation)
		title.Files[name+".cert"] = noise(b.r, 0x700)
		title.Order = append(title.Order, name+".tik", name+".cert")
	}
	payloads := [][]byte{}
	for _, name := range title.Order {
		payloads = append(payloads, title.Files[name])
	}
	nsp := pfs0(title.Order, payloads)
	b.programAt = int64(len(nsp))
	for _, p := range payloads {
		b.programAt -= int64(len(p))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nsp, 0o644); err != nil {
		t.Fatal(err)
	}
	title.Path = path
}

// contentRecord is the record of a content in a CNMT: its SHA-256, its content ID (the first
// half of it), its size and its type.
func contentRecord(nca []byte, typ byte) []byte {
	sum := sha256.Sum256(nca)
	r := make([]byte, 0x38)
	copy(r, sum[:])
	copy(r[0x20:], sum[:16])
	binary.LittleEndian.PutUint32(r[0x30:], uint32(len(nca)))
	binary.LittleEndian.PutUint16(r[0x34:], uint16(uint64(len(nca))>>32))
	r[0x36] = typ
	return r
}

// appExtended is the extended header of an Application: its update, the firmware it needs.
func appExtended() []byte {
	e := make([]byte, 0x10)
	binary.LittleEndian.PutUint64(e, UpdateID)
	return e
}

// patchExtended is the extended header of a Patch: its game, the firmware it needs, no
// extended data.
func patchExtended() []byte {
	e := make([]byte, 0x18)
	binary.LittleEndian.PutUint64(e, TitleID)
	return e
}

// dlcExtended is the extended header of an AddOnContent: its game, the version of it it needs, and
// what it had from firmware 15 on (its accessibilities and its data patch, none).
func dlcExtended() []byte {
	e := make([]byte, 0x18)
	binary.LittleEndian.PutUint64(e, TitleID)
	return e
}

// ticket is a common ticket signed with RSA-2048 and SHA-256 (the signature made up): the title
// key under the titlekek of its generation, and its rights ID.
func (b *builder) ticket(rights, titleKey []byte, generation int) []byte {
	tik := make([]byte, 0x2C0)
	binary.LittleEndian.PutUint32(tik, 0x10004)
	fill(b.r, tik[4:0x104])
	copy(tik[0x140:], "Root-CA00000003-XS00000020")
	encrypted := append([]byte(nil), titleKey...)
	ecb(b.keys.TitleKek[generation][:], encrypted)
	copy(tik[0x180:], encrypted)
	tik[0x280] = 2 // format version
	tik[0x281] = 0 // common
	tik[0x285] = byte(generation)
	copy(tik[0x2A0:], rights)
	return tik
}

func contentName(nca []byte, suffix string) string {
	sum := sha256.Sum256(nca)
	return hex.EncodeToString(sum[:16]) + suffix
}

// ncaSection is a section of an NCA: what its FS header says of it, and its bytes decrypted.
type ncaSection struct {
	fsType, hashType, encType byte
	info                      []byte // the hash info, at 8 of the FS header
	patch                     []byte // the patch info at 0x100 (the RomFS of an update)
	data                      []byte
	// AES-CTR-Ex: the generation each run of the section takes in its counter; past them, the one
	// of the FS header (0)
	runs []ctrRun
}

type ctrRun struct {
	start, end uint64
	generation uint32
}

type ncaSpec struct {
	contentType byte
	titleID     uint64
	generation  int
	// a rights ID: the sections under the title key, the key area left empty
	rights, titleKey []byte
	// where the first section starts; the others follow on a multiple of 0x4000
	first    uint64
	sections []ncaSection
}

// nca makes an NCA and gives where each of its sections starts.
func (b *builder) nca(spec ncaSpec) ([]byte, []uint64) {
	key := make([]byte, 16)
	header := make([]byte, 0xC00)
	fill(b.r, header[:0x200]) // the signatures, made up
	copy(header[0x200:], "NCA3")
	header[0x205] = spec.contentType
	header[0x206] = byte(min(spec.generation, 2))
	if spec.generation > 0 {
		header[0x206] = byte(min(spec.generation+1, 2))
		header[0x220] = byte(spec.generation + 1)
	}
	binary.LittleEndian.PutUint64(header[0x210:], spec.titleID)
	binary.LittleEndian.PutUint32(header[0x21C:], 0x000C1100)
	if spec.rights != nil {
		copy(header[0x230:], spec.rights)
		copy(key, spec.titleKey)
	} else {
		area := make([]byte, 0x40)
		fill(b.r, area)
		copy(key, area[0x20:0x30])
		ecb(b.keys.KeyArea[spec.generation][:], area)
		copy(header[0x300:], area)
	}
	starts := []uint64{}
	at := spec.first
	body := []byte{}
	for i, s := range spec.sections {
		if i > 0 {
			at = align(at, 0x4000)
		}
		size := align(uint64(len(s.data)), 0x200)
		binary.LittleEndian.PutUint32(header[0x240+i*0x10:], uint32(at/0x200))
		binary.LittleEndian.PutUint32(header[0x244+i*0x10:], uint32((at+size)/0x200))
		fsh := header[0x400+i*0x200 : 0x600+i*0x200]
		binary.LittleEndian.PutUint16(fsh, 2)
		fsh[2], fsh[3], fsh[4] = s.fsType, s.hashType, s.encType
		copy(fsh[8:0x100], s.info)
		copy(fsh[0x100:0x140], s.patch)
		binary.LittleEndian.PutUint32(fsh[0x144:], uint32(i+1)) // the secure value
		sum := sha256.Sum256(fsh)
		copy(header[0x280+i*0x20:], sum[:])
		data := make([]byte, size)
		copy(data, s.data)
		encryptSection(key, fsh, at, data, s.runs)
		for uint64(len(body))+0xC00 < at {
			body = append(body, 0)
		}
		body = append(body, data...)
		starts = append(starts, at)
		at += size
	}
	binary.LittleEndian.PutUint64(header[0x208:], at)
	xtsEncrypt(b.keys.Header[:], header)
	return append(header, body...), starts
}

// encryptSection encrypts a section at its place in the NCA with AES-CTR: the counter is the
// secure value and the generation of its FS header, then the place in blocks of 16 bytes; a run
// of AES-CTR-Ex takes its own generation.
func encryptSection(key, fsh []byte, at uint64, data []byte, runs []ctrRun) {
	block, _ := aes.NewCipher(key)
	crypt := func(from, to uint64, generation uint32) {
		ctr := make([]byte, 16)
		for i := range 8 {
			ctr[i] = fsh[0x147-i]
		}
		if runs != nil && generation != 0 {
			binary.BigEndian.PutUint32(ctr[4:], generation)
		}
		binary.BigEndian.PutUint64(ctr[8:], (at+from)>>4)
		cipher.NewCTR(block, ctr).XORKeyStream(data[from:to], data[from:to])
	}
	next := uint64(0)
	for _, r := range runs {
		crypt(r.start, r.end, r.generation)
		next = r.end
	}
	if next < uint64(len(data)) {
		crypt(next, uint64(len(data)), 0)
	}
}

// xtsEncrypt encrypts an NCA header as Nintendo does: AES-XTS in sectors of 0x200 from 0, the
// number of each sector big endian as its tweak.
func xtsEncrypt(key, data []byte) {
	k1, _ := aes.NewCipher(key[:16])
	k2, _ := aes.NewCipher(key[16:])
	for sector := 0; sector*0x200 < len(data); sector++ {
		var tweak [16]byte
		binary.BigEndian.PutUint64(tweak[8:], uint64(sector))
		k2.Encrypt(tweak[:], tweak[:])
		for at := sector * 0x200; at < (sector+1)*0x200; at += 16 {
			p := data[at : at+16]
			for i := range 16 {
				p[i] ^= tweak[i]
			}
			k1.Encrypt(p, p)
			for i := range 16 {
				p[i] ^= tweak[i]
			}
			carry := byte(0)
			for i := range 16 {
				next := tweak[i] >> 7
				tweak[i] = tweak[i]<<1 | carry
				carry = next
			}
			if carry != 0 {
				tweak[0] ^= 0x87
			}
		}
	}
}

func ecb(key, data []byte) {
	block, _ := aes.NewCipher(key)
	for i := 0; i+16 <= len(data); i += 16 {
		block.Encrypt(data[i:i+16], data[i:i+16])
	}
}

// exefsSection is the ExeFS of a program: a PFS0 of its files under a SHA-256 hash table.
func (b *builder) exefsSection(files map[string][]byte) ncaSection {
	names := []string{}
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	payloads := [][]byte{}
	for _, name := range names {
		payloads = append(payloads, files[name])
	}
	data, info := hashedSection(pfs0(names, payloads), 0x1000)
	return ncaSection{fsType: 1, hashType: 2, encType: 3, info: info, data: data}
}

// romfsSection is a RomFS under its IVFC.
func (b *builder) romfsSection(romfs []byte) ncaSection {
	iv := newIvfc(romfs)
	return ncaSection{fsType: 0, hashType: 3, encType: 3, info: iv.info(), data: iv.section()}
}

// hashedSection is data under a HierarchicalSha256: the hash of each block of it in a table
// (the last block hashed as it is), the table hashed in the FS header, the data after it on a
// multiple of 0x200.
func hashedSection(data []byte, block uint32) ([]byte, []byte) {
	table := []byte{}
	for at := 0; at < len(data); at += int(block) {
		sum := sha256.Sum256(data[at:min(at+int(block), len(data))])
		table = append(table, sum[:]...)
	}
	dataAt := align(uint64(len(table)), 0x200)
	section := make([]byte, align(dataAt+uint64(len(data)), 0x200))
	copy(section, table)
	copy(section[dataAt:], data)
	info := make([]byte, 0xF8)
	master := sha256.Sum256(table)
	copy(info, master[:])
	binary.LittleEndian.PutUint32(info[0x20:], block)
	binary.LittleEndian.PutUint32(info[0x24:], 2)
	binary.LittleEndian.PutUint64(info[0x28:], 0)
	binary.LittleEndian.PutUint64(info[0x30:], uint64(len(table)))
	binary.LittleEndian.PutUint64(info[0x38:], dataAt)
	binary.LittleEndian.PutUint64(info[0x40:], uint64(len(data)))
	return section, info
}

// ivfcBlock is the block of every level of an IVFC, as Nintendo's.
const ivfcBlock = 0x4000

// ivfc is a RomFS under its six levels: five of hashes, each of the blocks of the next one
// (padded with zeros), and the data; the master hash is the one of the first level.
type ivfc struct {
	levels  [][]byte
	offsets []uint64
	master  [32]byte
}

func newIvfc(data []byte) *ivfc {
	iv := &ivfc{levels: make([][]byte, 6), offsets: make([]uint64, 6)}
	iv.levels[5] = data
	for i := 4; i >= 0; i-- {
		iv.levels[i] = paddedHashes(iv.levels[i+1])
	}
	if len(iv.levels[0]) > ivfcBlock {
		panic("testgame: an IVFC of more than one block at its top")
	}
	iv.master = sha256.Sum256(append(append([]byte(nil), iv.levels[0]...), make([]byte, ivfcBlock-len(iv.levels[0]))...))
	for i := 1; i < 6; i++ {
		iv.offsets[i] = align(iv.offsets[i-1]+uint64(len(iv.levels[i-1])), ivfcBlock)
	}
	return iv
}

func paddedHashes(data []byte) []byte {
	out := []byte{}
	for at := 0; at < len(data); at += ivfcBlock {
		block := make([]byte, ivfcBlock)
		copy(block, data[at:])
		sum := sha256.Sum256(block)
		out = append(out, sum[:]...)
	}
	return out
}

// size is where the data level ends.
func (iv *ivfc) size() uint64 { return iv.offsets[5] + uint64(len(iv.levels[5])) }

// section is the levels at their places, from 0.
func (iv *ivfc) section() []byte {
	s := make([]byte, align(iv.size(), 0x200))
	for i, level := range iv.levels {
		copy(s[iv.offsets[i]:], level)
	}
	return s
}

// info is the IVFC at 8 of the FS header.
func (iv *ivfc) info() []byte {
	h := make([]byte, 0xF8)
	copy(h, "IVFC")
	binary.LittleEndian.PutUint32(h[4:], 0x20000)
	binary.LittleEndian.PutUint32(h[8:], 0x20)
	binary.LittleEndian.PutUint32(h[0xC:], 7)
	for i, level := range iv.levels {
		e := h[0x10+i*0x18:]
		binary.LittleEndian.PutUint64(e, iv.offsets[i])
		binary.LittleEndian.PutUint64(e[8:], uint64(len(level)))
		binary.LittleEndian.PutUint32(e[0x10:], 14)
	}
	copy(h[0xC0:], iv.master[:])
	return h
}

// patchSection is the RomFS section of an update over the one of its game (baseSection, as
// stored, decrypted): its RomFS (under its IVFC) read in pieces of 0x4000, each one the game
// holds at a place of its data level taken from there (storage 0), the others stored in the
// update (storage 1), as the indirect table says; then the indirect table and the table of
// subsections (AES-CTR-Ex: the generation of each run of what the update stores).
func patchSection(baseSection []byte, iv *ivfc) ncaSection {
	const chunk = ivfcBlock
	patched := make([]byte, align(iv.size(), chunk))
	copy(patched, iv.section())
	held := map[string]uint64{}
	for at := uint64(0); at+chunk <= uint64(len(baseSection)); at += chunk {
		if _, ok := held[string(baseSection[at:at+chunk])]; !ok {
			held[string(baseSection[at:at+chunk])] = at
		}
	}
	type entry struct {
		virt, phys uint64
		storage    uint32
	}
	entries := []entry{}
	stored := []byte{}
	for at := uint64(0); at < uint64(len(patched)); at += chunk {
		piece := patched[at : at+chunk]
		e := entry{virt: at, phys: uint64(len(stored)), storage: 1}
		if from, ok := held[string(piece)]; ok && at >= iv.offsets[5] {
			e = entry{virt: at, phys: from, storage: 0}
		} else {
			stored = append(stored, piece...)
		}
		if n := len(entries); n > 0 && entries[n-1].storage == e.storage && entries[n-1].phys+(at-entries[n-1].virt) == e.phys {
			continue
		}
		entries = append(entries, e)
	}
	indirect := []byte{}
	for _, e := range entries {
		r := make([]byte, 0x14)
		binary.LittleEndian.PutUint64(r, e.virt)
		binary.LittleEndian.PutUint64(r[8:], e.phys)
		binary.LittleEndian.PutUint32(r[0x10:], e.storage)
		indirect = append(indirect, r...)
	}
	// what the update stores in two runs, each of its own generation
	runs := []ctrRun{{0, uint64(len(stored)), 1}}
	if half := align(uint64(len(stored))/2, chunk); half > 0 && half < uint64(len(stored)) {
		runs = []ctrRun{{0, half, 1}, {half, uint64(len(stored)), 2}}
	}
	subsections := []byte{}
	for _, r := range runs {
		s := make([]byte, 0x10)
		binary.LittleEndian.PutUint64(s, r.start)
		binary.LittleEndian.PutUint32(s[0xC:], r.generation)
		subsections = append(subsections, s...)
	}
	indirectAt := uint64(len(stored))
	subsectionsAt := indirectAt + 0x8000
	data := append(stored, bucketTree(uint64(len(patched)), indirect, len(entries))...)
	data = append(data, bucketTree(indirectAt, subsections, len(runs))...)
	patch := make([]byte, 0x40)
	for i, t := range []struct {
		at    uint64
		count int
	}{{indirectAt, len(entries)}, {subsectionsAt, len(runs)}} {
		p := patch[i*0x20:]
		binary.LittleEndian.PutUint64(p, t.at)
		binary.LittleEndian.PutUint64(p[8:], 0x8000)
		copy(p[0x10:], "BKTR")
		binary.LittleEndian.PutUint32(p[0x14:], 1)
		binary.LittleEndian.PutUint32(p[0x18:], uint32(t.count))
	}
	return ncaSection{fsType: 0, hashType: 3, encType: 4, info: iv.info(), patch: patch, data: data, runs: runs}
}

// bucketTree is a table of one bucket of entries: a first node that tells how many buckets and
// where the last entry ends, then the bucket, each node 0x4000 bytes.
func bucketTree(end uint64, entries []byte, count int) []byte {
	if len(entries) > 0x4000-0x10 {
		panic("testgame: a bucket tree of more than one bucket")
	}
	t := make([]byte, 0x8000)
	binary.LittleEndian.PutUint32(t[4:], 1)
	binary.LittleEndian.PutUint64(t[8:], end)
	node := t[0x4000:]
	binary.LittleEndian.PutUint32(node[4:], uint32(count))
	binary.LittleEndian.PutUint64(node[8:], end)
	copy(node[0x10:], entries)
	return t
}

// pfs0 is a PFS0 of the files given, its head a whole number of 0x20 bytes.
func pfs0(names []string, payloads [][]byte) []byte {
	strs := []byte{}
	at := make([]uint32, len(names))
	for i, name := range names {
		at[i] = uint32(len(strs))
		strs = append(strs, name...)
		strs = append(strs, 0)
	}
	for (0x10+0x18*len(names)+len(strs))%0x20 != 0 {
		strs = append(strs, 0)
	}
	head := make([]byte, 0x10+0x18*len(names))
	copy(head, "PFS0")
	binary.LittleEndian.PutUint32(head[4:], uint32(len(names)))
	binary.LittleEndian.PutUint32(head[8:], uint32(len(strs)))
	offset := uint64(0)
	for i, p := range payloads {
		e := head[0x10+0x18*i:]
		binary.LittleEndian.PutUint64(e, offset)
		binary.LittleEndian.PutUint64(e[8:], uint64(len(p)))
		binary.LittleEndian.PutUint32(e[0x10:], at[i])
		offset += uint64(len(p))
	}
	out := append(head, strs...)
	for _, p := range payloads {
		out = append(out, p...)
	}
	return out
}

type romfsFile struct {
	path string
	data []byte
}

func filesOf(files []romfsFile) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range files {
		out[f.path] = f.data
	}
	return out
}

type romfsDir struct {
	name     string
	parent   *romfsDir
	dirs     []*romfsDir
	files    []*romfsEntry
	offset   uint32
	children map[string]*romfsDir
}

type romfsEntry struct {
	name   string
	dir    *romfsDir
	data   []byte
	at     uint64 // in the data
	offset uint32 // in the table of files
}

// buildRomfs is a RomFS of the files given: the header, the data of the files in the order
// given from 0x200, then the tables of the folders and the files with their hash tables, the
// names in UTF-8.
func buildRomfs(files []romfsFile) []byte {
	root := &romfsDir{children: map[string]*romfsDir{}}
	all := []*romfsEntry{}
	for _, f := range files {
		dir := root
		parts := strings.Split(f.path, "/")
		for _, name := range parts[:len(parts)-1] {
			next := dir.children[name]
			if next == nil {
				next = &romfsDir{name: name, parent: dir, children: map[string]*romfsDir{}}
				dir.children[name] = next
				dir.dirs = append(dir.dirs, next)
			}
			dir = next
		}
		e := &romfsEntry{name: parts[len(parts)-1], dir: dir, data: f.data}
		dir.files = append(dir.files, e)
		all = append(all, e)
	}
	// the folders in order, each before the ones in it; their files in the same order
	dirs := []*romfsDir{}
	var walk func(d *romfsDir)
	walk = func(d *romfsDir) {
		sort.Slice(d.dirs, func(i, j int) bool { return d.dirs[i].name < d.dirs[j].name })
		dirs = append(dirs, d)
		for _, c := range d.dirs {
			walk(c)
		}
	}
	walk(root)
	entrySize := func(fixed int, name string) uint32 { return uint32(fixed + int(align(uint64(len(name)), 4))) }
	at := uint32(0)
	for _, d := range dirs {
		d.offset = at
		at += entrySize(0x18, d.name)
	}
	at = 0
	for _, d := range dirs {
		for _, f := range d.files {
			f.offset = at
			at += entrySize(0x20, f.name)
		}
	}
	data := []byte{}
	for _, f := range all {
		f.at = uint64(len(data))
		data = append(data, f.data...)
		data = append(data, make([]byte, align(uint64(len(data)), 0x10)-uint64(len(data)))...)
	}
	const none = 0xFFFFFFFF
	dirBuckets, fileBuckets := bucketTable(len(dirs)), bucketTable(len(all))
	dirTable, fileTable := []byte{}, []byte{}
	for _, d := range dirs {
		e := make([]byte, entrySize(0x18, d.name))
		parent, sibling, child, file := uint32(0), uint32(none), uint32(none), uint32(none)
		if d.parent != nil {
			parent = d.parent.offset
			for i, s := range d.parent.dirs {
				if s == d && i+1 < len(d.parent.dirs) {
					sibling = d.parent.dirs[i+1].offset
				}
			}
		}
		if len(d.dirs) > 0 {
			child = d.dirs[0].offset
		}
		if len(d.files) > 0 {
			file = d.files[0].offset
		}
		h := romfsHash(parent, d.name) % uint32(len(dirBuckets))
		for i, v := range []uint32{parent, sibling, child, file, dirBuckets[h], uint32(len(d.name))} {
			binary.LittleEndian.PutUint32(e[i*4:], v)
		}
		dirBuckets[h] = d.offset
		copy(e[0x18:], d.name)
		dirTable = append(dirTable, e...)
	}
	for _, d := range dirs {
		for i, f := range d.files {
			e := make([]byte, entrySize(0x20, f.name))
			sibling := uint32(none)
			if i+1 < len(d.files) {
				sibling = d.files[i+1].offset
			}
			h := romfsHash(d.offset, f.name) % uint32(len(fileBuckets))
			binary.LittleEndian.PutUint32(e, d.offset)
			binary.LittleEndian.PutUint32(e[4:], sibling)
			binary.LittleEndian.PutUint64(e[8:], f.at)
			binary.LittleEndian.PutUint64(e[0x10:], uint64(len(f.data)))
			binary.LittleEndian.PutUint32(e[0x18:], fileBuckets[h])
			binary.LittleEndian.PutUint32(e[0x1C:], uint32(len(f.name)))
			fileBuckets[h] = f.offset
			copy(e[0x20:], f.name)
			fileTable = append(fileTable, e...)
		}
	}
	table := func(buckets []uint32) []byte {
		out := make([]byte, 4*len(buckets))
		for i, v := range buckets {
			binary.LittleEndian.PutUint32(out[i*4:], v)
		}
		return out
	}
	const dataAt = 0x200
	out := make([]byte, dataAt)
	out = append(out, data...)
	place := func(part []byte) (uint64, uint64) {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		at := uint64(len(out))
		out = append(out, part...)
		return at, uint64(len(part))
	}
	dirHashAt, dirHashSize := place(table(dirBuckets))
	dirAt, dirSize := place(dirTable)
	fileHashAt, fileHashSize := place(table(fileBuckets))
	fileAt, fileSize := place(fileTable)
	for i, v := range []uint64{0x50, dirHashAt, dirHashSize, dirAt, dirSize, fileHashAt, fileHashSize, fileAt, fileSize, dataAt} {
		binary.LittleEndian.PutUint64(out[i*8:], v)
	}
	return out
}

// romfsHash is the hash of an entry of a RomFS by its parent and its name.
func romfsHash(parent uint32, name string) uint32 {
	h := parent ^ 123456789
	for i := 0; i < len(name); i++ {
		h = (h>>5 | h<<27) ^ uint32(name[i])
	}
	return h
}

// bucketTable is an empty hash table for count entries, of the size Nintendo gives it.
func bucketTable(count int) []uint32 {
	n := count
	switch {
	case n < 3:
		n = 3
	case n < 19:
		n |= 1
	default:
		for n%2 == 0 || n%3 == 0 || n%5 == 0 || n%7 == 0 || n%11 == 0 || n%13 == 0 || n%17 == 0 {
			n++
		}
	}
	t := make([]uint32, n)
	for i := range t {
		t[i] = 0xFFFFFFFF
	}
	return t
}

// nso is a code module not compressed, the SHA-256 of each of its segments in its header.
func nso(r *rand.Rand, text, ro, data []byte) []byte {
	h := make([]byte, 0x100)
	copy(h, "NSO0")
	binary.LittleEndian.PutUint32(h[0xC:], 0x38) // each segment hashed, none compressed
	at, memory := uint32(0x100), uint32(0)
	for i, s := range [][]byte{text, ro, data} {
		binary.LittleEndian.PutUint32(h[0x10+i*0x10:], at)
		binary.LittleEndian.PutUint32(h[0x14+i*0x10:], memory)
		binary.LittleEndian.PutUint32(h[0x18+i*0x10:], uint32(len(s)))
		binary.LittleEndian.PutUint32(h[0x60+i*4:], uint32(len(s)))
		sum := sha256.Sum256(s)
		copy(h[0xA0+i*0x20:], sum[:])
		at += uint32(len(s))
		memory += uint32(align(uint64(len(s)), 0x1000))
	}
	fill(r, h[0x40:0x50]) // the build ID
	out := append(h, text...)
	out = append(out, ro...)
	return append(out, data...)
}

// npdm is a main.npdm: its META header and an ACI0 with the program ID.
func npdm(programID uint64) []byte {
	n := make([]byte, 0xC0)
	copy(n, "META")
	copy(n[0x20:], "Application")
	binary.LittleEndian.PutUint32(n[0x70:], 0x80)
	binary.LittleEndian.PutUint32(n[0x74:], 0x40)
	copy(n[0x80:], "ACI0")
	binary.LittleEndian.PutUint64(n[0x90:], programID)
	return n
}

// nacp is the control data of a game: its name and publisher in American English, its version.
func nacp(name, version string) []byte {
	n := make([]byte, 0x4000)
	copy(n, name)
	copy(n[0x200:], "Synthetic Publisher")
	binary.LittleEndian.PutUint32(n[0x302C:], 1) // American English
	copy(n[0x3060:], version)
	return n
}

var vocabulary = strings.Fields("stage enemy door key chest torch bridge water stone castle forest cave boss coin heart sword shield map")

// words is data that compresses as game data does: words of a small vocabulary and numbers.
func words(r *rand.Rand, n int) []byte {
	out := make([]byte, 0, n+32)
	for len(out) < n {
		out = append(out, vocabulary[r.IntN(len(vocabulary))]...)
		out = append(out, ' ')
		if r.IntN(4) == 0 {
			out = fmt.Appendf(out, "%d;", r.IntN(1000))
		}
	}
	return out[:n]
}

// noise is data that does not compress.
func noise(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	fill(r, b)
	return b
}

func fill(r *rand.Rand, b []byte) {
	for i := range b {
		b[i] = byte(r.Uint32())
	}
}

func align(v, a uint64) uint64 { return (v + a - 1) / a * a }
