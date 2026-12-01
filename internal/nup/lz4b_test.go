package nup

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testnup"
)

// lz4Compress makes a raw LZ4 block of src, greedy, with the rules of the format for its end: the
// last 5 bytes are literals and no match starts in the last 12.
func lz4Compress(src []byte) []byte {
	var out []byte
	extra := func(n int) {
		for ; n >= 255; n -= 255 {
			out = append(out, 255)
		}
		out = append(out, byte(n))
	}
	emit := func(literals []byte, offset int, match int) {
		token := byte(min(len(literals), 15)) << 4
		if offset > 0 {
			token |= byte(min(match-4, 15))
		}
		out = append(out, token)
		if len(literals) >= 15 {
			extra(len(literals) - 15)
		}
		out = append(out, literals...)
		if offset > 0 {
			out = append(out, byte(offset), byte(offset>>8))
			if match-4 >= 15 {
				extra(match - 4 - 15)
			}
		}
	}
	seen := map[uint32]int{}
	anchor, i := 0, 0
	for i+12 < len(src) {
		key := binary.LittleEndian.Uint32(src[i:])
		candidate, ok := seen[key]
		seen[key] = i
		if !ok || i-candidate > 65535 {
			i++
			continue
		}
		match := 4
		for i+match < len(src)-5 && src[candidate+match] == src[i+match] {
			match++
		}
		emit(src[anchor:i], i-candidate, match)
		i += match
		anchor = i
	}
	emit(src[anchor:], 0, 0)
	return out
}

// lz4bExtent stores data as LZ4B with blocks of 1<<shift bytes: each block compressed, or as it
// is when LZ4 does not make it smaller.
func lz4bExtent(data []byte, shift uint) []byte {
	le := binary.LittleEndian
	block := 1 << shift
	blocks := (len(data) + block - 1) / block
	tableEnd := lz4bHeadSize + (blocks+1)*8
	out := make([]byte, tableEnd)
	copy(out, lz4bMagic)
	le.PutUint32(out[0x04:], uint32(shift))
	le.PutUint32(out[0x08:], uint32(blocks))
	for i := 0; i < blocks; i++ {
		le.PutUint64(out[lz4bHeadSize+i*8:], uint64(len(out)))
		raw := data[i*block : min(len(data), (i+1)*block)]
		if packed := lz4Compress(raw); len(packed) < len(raw) {
			out = append(out, packed...)
		} else {
			out = append(out, raw...)
		}
	}
	le.PutUint64(out[lz4bHeadSize+blocks*8:], uint64(len(out)))
	return out
}

// lz4bData is a file of three blocks of 4 KiB and a short one: LZ4, as it is (noise), LZ4, and
// a short LZ4 one.
func lz4bData() []byte {
	text := bytes.Repeat([]byte("LZ4 blocks of a made-up game "), 200)
	var data []byte
	data = append(data, text[:4096]...)
	data = append(data, noise(4096, 9)...)
	data = append(data, text[7:7+4096]...)
	data = append(data, text[:1000]...)
	return data
}

func lz4bPackages(data []byte) []testnup.Package {
	return []testnup.Package{{TitleId: 0x0100000000010000, Files: []testnup.File{
		{Path: "exefs/main.npdm", Data: []byte("NPDM made up")},
		{Path: "romfs/blocks.bin", Data: data, Stored: lz4bExtent(data, 12), Codec: CodecLZ4B},
		{Path: "romfs/zstd.bin", Data: bytes.Repeat([]byte("zstd"), 3000), Zstd: true},
	}}}
}

// lz4bFile is the record of the LZ4B file of a NUP of lz4bPackages.
func lz4bFile(t *testing.T, nup []byte) File {
	t.Helper()
	container, err := Read(bytes.NewReader(nup), int64(len(nup)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range container.Files {
		if f.Codec == CodecLZ4B {
			return f
		}
	}
	t.Fatal("no LZ4B file")
	return File{}
}

func TestLZ4BExtentHasEveryKindOfBlock(t *testing.T) {
	data := lz4bData()
	extent := lz4bExtent(data, 12)
	shift, offsets, err := lz4bTable(bytes.NewReader(extent), uint64(len(data)), uint64(len(extent)))
	if err != nil || shift != 12 || len(offsets) != 5 {
		t.Fatalf("%d %v %v", shift, offsets, err)
	}
	raws := []uint64{4096, 4096, 4096, 1000}
	for i, raw := range raws {
		stored := offsets[i+1] - offsets[i]
		if (i == 1) != (stored == raw) || stored > raw {
			t.Errorf("block %d: %d bytes for %d", i, stored, raw)
		}
		// the two decoders agree on the blocks LZ4 made
		if stored < raw {
			block := extent[offsets[i]:offsets[i+1]]
			out := make([]byte, raw)
			if err := lz4DecodeBlock(block, out); err != nil {
				t.Fatal(err)
			}
			other, err := lz4Decompress(block, int(raw))
			if err != nil || !bytes.Equal(out, other) || !bytes.Equal(out, data[i*4096:uint64(i*4096)+raw]) {
				t.Errorf("block %d decodes otherwise: %v", i, err)
			}
		}
	}
	got, err := io.ReadAll(newLZ4BReader(bytes.NewReader(extent), uint64(len(data)), uint64(len(extent))))
	if err != nil || !bytes.Equal(got, data) {
		t.Errorf("read %d bytes of %d: %v", len(got), len(data), err)
	}
}

func TestLZ4BVerifiesAndUnpacks(t *testing.T) {
	data := lz4bData()
	nup := testnup.Build(lz4bPackages(data))
	path := write(t, nup)
	container, check, err := Verify(context.Background(), path, 2, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Damaged) != 0 || check.Files != 3 {
		t.Errorf("%+v", check)
	}
	if refused := container.Emulators().Refused; len(refused) != 1 || !strings.Contains(refused[0], "LZ4 blocks (codec 2)") {
		t.Errorf("emulators: %q", refused)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	head, err := fileHead(file, lz4bFile(t, nup), 0x60)
	file.Close()
	if err != nil || !bytes.Equal(head, data[:0x60]) {
		t.Errorf("head %q: %v", head, err)
	}

	dest := filepath.Join(t.TempDir(), "out")
	if _, err := Unpack(context.Background(), path, dest, 2, 2, nil); err != nil {
		t.Fatal(err)
	}
	found := false
	filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "blocks.bin" {
			got, _ := os.ReadFile(p)
			found = bytes.Equal(got, data)
		}
		return nil
	})
	if !found {
		t.Error("blocks.bin is not unpacked as it was")
	}
}

// A NUP whose LZ4B data breaks one of the rules of the format is damaged in that file.
func TestLZ4BRefusesBrokenData(t *testing.T) {
	le := binary.LittleEndian
	data := lz4bData()
	base := testnup.Build(lz4bPackages(data))
	f := lz4bFile(t, base)
	at := int(f.ExtentOffset)
	offset := func(i int) int { return at + lz4bHeadSize + i*8 }
	for name, change := range map[string]func(nup []byte){
		"magic":         func(nup []byte) { nup[at] = 'X' },
		"shift 11":      func(nup []byte) { le.PutUint32(nup[at+4:], 11) },
		"shift 17":      func(nup []byte) { le.PutUint32(nup[at+4:], 17) },
		"flags":         func(nup []byte) { le.PutUint32(nup[at+12:], 1) },
		"blocks":        func(nup []byte) { le.PutUint32(nup[at+8:], 3) },
		"first offset":  func(nup []byte) { le.PutUint64(nup[offset(0):], le.Uint64(nup[offset(0):])+1) },
		"last offset":   func(nup []byte) { le.PutUint64(nup[offset(4):], le.Uint64(nup[offset(4):])-1) },
		"backwards":     func(nup []byte) { le.PutUint64(nup[offset(2):], le.Uint64(nup[offset(1):])-1) },
		"empty block":   func(nup []byte) { le.PutUint64(nup[offset(2):], le.Uint64(nup[offset(1):])) },
		"block too big": func(nup []byte) { le.PutUint64(nup[offset(3):], le.Uint64(nup[offset(2):])+4097) },
		// the block of noise one byte shorter: now LZ4 that does not decompress
		"bad lz4": func(nup []byte) { le.PutUint64(nup[offset(2):], le.Uint64(nup[offset(2):])-1) },
		// a match that reaches before the block
		"bad match": func(nup []byte) {
			block := nup[at+int(le.Uint64(nup[offset(0):])):]
			block[0], block[1], block[2] = 0x00, 0xFF, 0xFF
		},
	} {
		nup := bytes.Clone(base)
		change(nup)
		_, check, err := Verify(context.Background(), write(t, nup), 1, 1, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(check.Damaged) != 1 || check.Damaged[0].Path != "romfs/blocks.bin" ||
			!strings.Contains(check.Damaged[0].Reason, "LZ4B") && !strings.Contains(check.Damaged[0].Reason, "SHA-256") {
			t.Errorf("%s: %+v", name, check.Damaged)
		}
	}
}

// codecs past LZ4B are still refused, and LZ4B needs a file with data and room for its table.
func TestLZ4BCodecRules(t *testing.T) {
	le := binary.LittleEndian
	base := testnup.Build(lz4bPackages(lz4bData()))
	container, err := Read(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, f := range container.Files {
		if f.Codec == CodecLZ4B {
			index = i
		}
	}
	for name, change := range map[string]func(nup []byte){
		"codec 3": func(nup []byte) {
			setFile(nup, 1, index, func(record []byte) { record[0x40] = 3 })
		},
		"empty": func(nup []byte) {
			setFile(nup, 1, index, func(record []byte) { le.PutUint64(record[0x08:], 0) })
		},
		"no table": func(nup []byte) {
			setFile(nup, 1, index, func(record []byte) { le.PutUint64(record[0x18:], 31) })
		},
	} {
		nup := bytes.Clone(base)
		change(nup)
		if _, err := Read(bytes.NewReader(nup), int64(len(nup))); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// metadata written again on a NUP with LZ4B data keeps its data as it is
func TestLZ4BKeptByMetadataEdits(t *testing.T) {
	data := lz4bData()
	packages := lz4bPackages(data)
	packages[0].Meta = []testnup.Record{{Type: testnup.TitleName, Payload: []byte("Made-up Quest")}}
	path := write(t, testnup.Build(packages))
	if err := EditMeta(path, "Another Quest", nil); err != nil {
		t.Fatal(err)
	}
	container, check, err := Verify(context.Background(), path, 1, 1, nil)
	if err != nil || len(check.Damaged) != 0 || container.Packages[0].Name() != "Another Quest" {
		t.Errorf("%v %+v %q", err, check.Damaged, container.Packages[0].Name())
	}
}
