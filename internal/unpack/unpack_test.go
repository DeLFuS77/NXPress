package unpack

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testKeys map[string]string

func (k testKeys) GetKey(name string) string      { return k[name] }
func (k testKeys) TitleKey(string) (string, bool) { return "", false }
func bytesOf(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i*7)
	}
	return b
}

// xtsEncrypt is XTS-AES-128 with the tweak of Nintendo (the sector number big endian).
func xtsEncrypt(key, data []byte, firstSector int) []byte {
	k1, _ := aes.NewCipher(key[:16])
	k2, _ := aes.NewCipher(key[16:])
	out := make([]byte, len(data))
	for s := 0; s < len(data)/0x200; s++ {
		var tweak [16]byte
		n := firstSector + s
		for i := 15; i >= 0; i-- {
			tweak[i] = byte(n)
			n >>= 8
		}
		k2.Encrypt(tweak[:], tweak[:])
		for b := 0; b < 0x200; b += 16 {
			var block [16]byte
			for i := 0; i < 16; i++ {
				block[i] = data[s*0x200+b+i] ^ tweak[i]
			}
			k1.Encrypt(block[:], block[:])
			for i := 0; i < 16; i++ {
				out[s*0x200+b+i] = block[i] ^ tweak[i]
			}
			carry := byte(0)
			for i := 0; i < 16; i++ {
				next := tweak[i] >> 7
				tweak[i] = tweak[i]<<1 | carry
				carry = next
			}
			if carry != 0 {
				tweak[0] ^= 0x87
			}
		}
	}
	return out
}

func pfs0(files map[string][]byte, order []string) []byte {
	names := []byte{}
	table := []byte{}
	data := []byte{}
	for _, name := range order {
		entry := make([]byte, 0x18)
		binary.LittleEndian.PutUint64(entry, uint64(len(data)))
		binary.LittleEndian.PutUint64(entry[8:], uint64(len(files[name])))
		binary.LittleEndian.PutUint32(entry[16:], uint32(len(names)))
		table = append(table, entry...)
		names = append(names, name...)
		names = append(names, 0)
		data = append(data, files[name]...)
	}
	head := make([]byte, 0x10)
	copy(head, "PFS0")
	binary.LittleEndian.PutUint32(head[4:], uint32(len(order)))
	binary.LittleEndian.PutUint32(head[8:], uint32(len(names)))
	return append(append(append(head, table...), names...), data...)
}

// romfs makes a RomFS of a root with one file and one folder with one file
func romfs(rootFile, folder, nested string, a, b []byte) []byte {
	le := binary.LittleEndian
	const none = 0xFFFFFFFF
	pad := func(n int) int { return (n + 3) &^ 3 }
	dirs := make([]byte, 0x18+0x18+pad(len(folder)))
	// root: child is the folder at 0x18, file is the first file entry
	le.PutUint32(dirs[0:], 0)
	le.PutUint32(dirs[4:], none)
	le.PutUint32(dirs[8:], 0x18)
	le.PutUint32(dirs[0xC:], 0)
	le.PutUint32(dirs[0x10:], none)
	le.PutUint32(dirs[0x14:], 0)
	le.PutUint32(dirs[0x18:], 0)
	le.PutUint32(dirs[0x1C:], none)
	le.PutUint32(dirs[0x20:], none)
	le.PutUint32(dirs[0x24:], uint32(0x20+pad(len(rootFile))))
	le.PutUint32(dirs[0x28:], none)
	le.PutUint32(dirs[0x2C:], uint32(len(folder)))
	copy(dirs[0x30:], folder)
	files := make([]byte, 0x20+pad(len(rootFile))+0x20+pad(len(nested)))
	second := 0x20 + pad(len(rootFile))
	le.PutUint32(files[4:], none)
	le.PutUint64(files[8:], 0)
	le.PutUint64(files[0x10:], uint64(len(a)))
	le.PutUint32(files[0x18:], none)
	le.PutUint32(files[0x1C:], uint32(len(rootFile)))
	copy(files[0x20:], rootFile)
	le.PutUint32(files[second:], 0x18)
	le.PutUint32(files[second+4:], none)
	le.PutUint64(files[second+8:], uint64((len(a)+15)&^15))
	le.PutUint64(files[second+0x10:], uint64(len(b)))
	le.PutUint32(files[second+0x18:], none)
	le.PutUint32(files[second+0x1C:], uint32(len(nested)))
	copy(files[second+0x20:], nested)
	header := make([]byte, 0x50)
	le.PutUint64(header, 0x50)
	le.PutUint64(header[0x18:], 0x50)
	le.PutUint64(header[0x20:], uint64(len(dirs)))
	le.PutUint64(header[0x38:], uint64(0x50+len(dirs)))
	le.PutUint64(header[0x40:], uint64(len(files)))
	data := 0x50 + len(dirs) + len(files)
	data = (data + 15) &^ 15
	le.PutUint64(header[0x48:], uint64(data))
	out := append(append(header, dirs...), files...)
	for len(out) < data {
		out = append(out, 0)
	}
	out = append(out, a...)
	for len(out)%16 != 0 {
		out = append(out, 0)
	}
	return append(out, b...)
}

type testSection struct {
	plain []byte
	fs    []byte
}

// nca makes an encrypted NCA3 of the type, with the sections, with the keys.
func nca(headerKey, areaKey []byte, contentType byte, titleID uint64, sections []testSection, ctrKey []byte) []byte {
	le := binary.LittleEndian
	header := make([]byte, 0xC00)
	copy(header[0x200:], "NCA3")
	header[0x205] = contentType
	header[0x206] = 1 // generation 1: revision 0
	le.PutUint64(header[0x210:], titleID)
	area, _ := aes.NewCipher(areaKey)
	area.Encrypt(header[0x320:0x330], ctrKey)
	body := []byte{}
	for i, s := range sections {
		start := 0xC00 + len(body)
		plain := append([]byte(nil), s.plain...)
		for len(plain)%0x200 != 0 {
			plain = append(plain, 0)
		}
		fs := make([]byte, 0x200)
		copy(fs, s.fs)
		upper := make([]byte, 8)
		for j := 0; j < 8; j++ {
			upper[j] = fs[0x147-j]
		}
		counter := make([]byte, 16)
		copy(counter, upper)
		binary.BigEndian.PutUint64(counter[8:], uint64(start)>>4)
		block, _ := aes.NewCipher(ctrKey)
		cipher.NewCTR(block, counter).XORKeyStream(plain, plain)
		body = append(body, plain...)
		entry := header[0x240+0x10*i:]
		le.PutUint32(entry, uint32(start/0x200))
		le.PutUint32(entry[4:], uint32((start+len(plain))/0x200))
		copy(header[0x400+0x200*i:], fs)
	}
	return append(xtsEncrypt(headerKey, header, 0), body...)
}

func exefsSection(files map[string][]byte, order []string) testSection {
	data := pfs0(files, order)
	fs := make([]byte, 0x200)
	fs[2], fs[3], fs[4] = 1, 2, 3
	binary.LittleEndian.PutUint64(fs[0x40:], 0)
	binary.LittleEndian.PutUint64(fs[0x48:], uint64(len(data)))
	fs[0x144] = 9
	return testSection{plain: data, fs: fs}
}

func romfsSection(data []byte) testSection {
	fs := make([]byte, 0x200)
	fs[2], fs[3], fs[4] = 0, 3, 3
	copy(fs[8:], "IVFC")
	binary.LittleEndian.PutUint32(fs[0x8+0xC:], 2)
	binary.LittleEndian.PutUint64(fs[0x8+0x10:], 0)
	binary.LittleEndian.PutUint64(fs[0x8+0x18:], uint64(len(data)))
	fs[0x144] = 5
	return testSection{plain: data, fs: fs}
}

func TestExtractNsp(t *testing.T) {
	headerKey := bytesOf(32, 1)
	areaKey := bytesOf(16, 50)
	ctrKey := bytesOf(16, 90)
	keys := testKeys{"header_key": hex.EncodeToString(headerKey), "key_area_key_application_00": hex.EncodeToString(areaKey)}

	main := bytesOf(5000, 3)
	npdm := bytesOf(300, 4)
	a := bytesOf(70000, 5)
	b := bytesOf(1234, 6)
	program := nca(headerKey, areaKey, contentProgram, 0x0100000000001000, []testSection{
		exefsSection(map[string][]byte{"main": main, "main.npdm": npdm}, []string{"main", "main.npdm"}),
		romfsSection(romfs("big.bin", "Sound", "small.bin", a, b)),
	}, ctrKey)
	control := nca(headerKey, areaKey, contentControl, 0x0100000000001000, []testSection{
		romfsSection(romfs("control.nacp", "x", "icon_AmericanEnglish.dat", bytesOf(100, 8), bytesOf(50, 9))),
	}, ctrKey)
	meta := nca(headerKey, areaKey, contentMeta, 0x0100000000001000, nil, ctrKey)

	nspFiles := map[string][]byte{"aaaa.nca": program, "bbbb.nca": control, "cccc.cnmt.nca": meta}
	nsp := pfs0(nspFiles, []string{"aaaa.nca", "bbbb.nca", "cccc.cnmt.nca"})
	dir := t.TempDir()
	path := filepath.Join(dir, "My Game.nsp")
	if err := os.WriteFile(path, nsp, 0o644); err != nil {
		t.Fatal(err)
	}

	var last int64
	result, err := Extract(context.Background(), path, filepath.Join(dir, "out"), keys, func(done, total int64, _ string) {
		if done < last || done > total {
			t.Errorf("progress went %d of %d after %d", done, total, last)
		}
		last = done
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(result.Folder) != "My Game" {
		t.Fatalf("folder %q", result.Folder)
	}
	want := map[string][]byte{
		"exefs/main":                               main,
		"exefs/main.npdm":                          npdm,
		"romfs/big.bin":                            a,
		"romfs/Sound/small.bin":                    b,
		"control/romfs/control.nacp":               bytesOf(100, 8),
		"control/romfs/x/icon_AmericanEnglish.dat": bytesOf(50, 9),
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(result.Folder, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !bytes.Equal(got, content) {
			t.Errorf("%s is not as it was packed", name)
		}
	}
	if result.Files != len(want) {
		t.Errorf("%d files, wanted %d (%v)", result.Files, len(want), result.Notes)
	}
	if last == 0 {
		t.Error("no progress was told")
	}

	// a second time into the same folder makes another folder
	again, err := Extract(context.Background(), path, filepath.Join(dir, "out"), keys, nil)
	if err != nil || !strings.HasSuffix(again.Folder, "My Game (2)") {
		t.Fatalf("second: %q %v", again.Folder, err)
	}
}

func TestExtractNeedsKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.nsp")
	os.WriteFile(path, pfs0(map[string][]byte{}, nil), 0o644)
	if _, err := Extract(context.Background(), path, t.TempDir(), testKeys{}, nil); err != ErrNoKeys {
		t.Fatalf("got %v", err)
	}
}

func TestUnsafePathsAreRefused(t *testing.T) {
	for _, p := range []string{"romfs/../../x", "romfs/a\\b", "romfs/c:x"} {
		if _, err := safeJoin("/out", p); err == nil {
			t.Errorf("%q was accepted", p)
		}
	}
	if got, err := safeJoin("/out", "romfs/a/b"); err != nil || filepath.ToSlash(got) != "/out/romfs/a/b" {
		t.Errorf("got %q %v", got, err)
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	headerKey := bytesOf(32, 1)
	areaKey := bytesOf(16, 50)
	program := nca(headerKey, areaKey, contentProgram, 1, []testSection{exefsSection(map[string][]byte{"main": bytesOf(10, 1)}, []string{"main"})}, bytesOf(16, 90))
	path := filepath.Join(t.TempDir(), "a.nsp")
	os.WriteFile(path, pfs0(map[string][]byte{"a.nca": program}, []string{"a.nca"}), 0o644)
	keys := testKeys{"header_key": hex.EncodeToString(headerKey), "key_area_key_application_00": hex.EncodeToString(areaKey)}
	if _, err := Extract(ctx, path, t.TempDir(), keys, nil); err == nil {
		t.Fatal("a cancelled work finished")
	}
}

// TestWriteSample writes an NSP and its prod.keys in the folder of NX_SAMPLE_DIR, to try the
// command line by hand; it does nothing without it.
func TestWriteSample(t *testing.T) {
	dir := os.Getenv("NX_SAMPLE_DIR")
	if dir == "" {
		t.Skip("NX_SAMPLE_DIR is not set")
	}
	headerKey, areaKey, ctrKey := bytesOf(32, 1), bytesOf(16, 50), bytesOf(16, 90)
	program := nca(headerKey, areaKey, contentProgram, 0x0100000000001000, []testSection{
		exefsSection(map[string][]byte{"main": bytesOf(5000, 3)}, []string{"main"}),
		romfsSection(romfs("big.bin", "Sound", "small.bin", bytesOf(70000, 5), bytesOf(1234, 6))),
	}, ctrKey)
	os.WriteFile(filepath.Join(dir, "Sample Game.nsp"), pfs0(map[string][]byte{"a.nca": program}, []string{"a.nca"}), 0o644)
	keys := "header_key = " + hex.EncodeToString(headerKey) + "\nkey_area_key_application_00 = " + hex.EncodeToString(areaKey) + "\n"
	os.WriteFile(filepath.Join(dir, "prod.keys"), []byte(keys), 0o644)
}
