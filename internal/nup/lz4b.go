package nup

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// A file stored with codec 2 (LZ4B, the slot NUP version 1 keeps for LZ4, as nx2-flow writes it,
// docs/nup-lz4b.md) is cut in blocks of the same size, each an LZ4 block of its own, or its bytes
// as they are when LZ4 did not make it smaller. Its data starts with a header and a table of where
// each block starts, so a reader reaches any part of a large file without the rest:
//
//	0x00  "LZ4B"
//	0x04  block shift, the log2 of the size of a block, 12 to 16
//	0x08  the number of blocks
//	0x0C  flags, 0
//	0x10  the offset of each block from the start of the data, and the end of the data (u64)
//
// A block whose stored size is the size it has uncompressed is stored as it is.
const (
	lz4bMagic    = "LZ4B"
	lz4bHeadSize = 16
	lz4bMinShift = 12
	lz4bMaxShift = 16
)

// lz4bTable checks the header of the data of a file stored with LZ4B and the table that follows
// it, read from data, against the size of the file and of its data. It gives the shift and the
// offsets of the blocks.
func lz4bTable(data io.Reader, size, stored uint64) (uint, []uint64, error) {
	if size == 0 {
		return 0, nil, errors.New("a file of 0 bytes cannot be stored with LZ4B")
	}
	if stored < lz4bHeadSize {
		return 0, nil, fmt.Errorf("its LZ4B data has %d bytes, less than its header", stored)
	}
	head := make([]byte, lz4bHeadSize)
	if _, err := io.ReadFull(data, head); err != nil {
		return 0, nil, err
	}
	le := binary.LittleEndian
	if string(head[:4]) != lz4bMagic {
		return 0, nil, errors.New("its LZ4B data does not start with LZ4B")
	}
	shift, blocks, flags := le.Uint32(head[0x04:]), le.Uint32(head[0x08:]), le.Uint32(head[0x0C:])
	if shift < lz4bMinShift || shift > lz4bMaxShift {
		return 0, nil, fmt.Errorf("its LZ4B blocks have a shift of %d, not 12 to 16", shift)
	}
	if flags != 0 {
		return 0, nil, fmt.Errorf("its LZ4B header has flags %#x, which must be 0", flags)
	}
	if want := (size + 1<<shift - 1) >> shift; uint64(blocks) != want {
		return 0, nil, fmt.Errorf("its LZ4B header says %d blocks instead of %d", blocks, want)
	}
	tableEnd := lz4bHeadSize + (uint64(blocks)+1)*8
	if tableEnd > stored {
		return 0, nil, errors.New("its LZ4B table of blocks runs past its data")
	}
	table := make([]byte, tableEnd-lz4bHeadSize)
	if _, err := io.ReadFull(data, table); err != nil {
		return 0, nil, err
	}
	offsets := make([]uint64, blocks+1)
	for i := range offsets {
		offsets[i] = le.Uint64(table[i*8:])
	}
	if offsets[0] != tableEnd {
		return 0, nil, errors.New("its first LZ4B block does not start right after the table")
	}
	if offsets[blocks] != stored {
		return 0, nil, errors.New("its LZ4B blocks do not end where its data ends")
	}
	for i := uint64(0); i < uint64(blocks); i++ {
		start, end := offsets[i], offsets[i+1]
		raw := min(uint64(1)<<shift, size-i<<shift)
		if start < tableEnd || end <= start || end > stored || end-start > raw {
			return 0, nil, fmt.Errorf("its LZ4B block %d is stored at %d to %d, out of place for its %d bytes", i, start, end, raw)
		}
	}
	return uint(shift), offsets, nil
}

// lz4bReader decompresses the data of a file stored with LZ4B as it is read in order, a block
// at a time: the memory it takes is its table and two blocks, whatever the size of the file.
type lz4bReader struct {
	data          io.Reader
	size, stored  uint64
	shift         uint
	offsets       []uint64
	block         int
	in, out, rest []byte
	err           error
}

func newLZ4BReader(data io.Reader, size, stored uint64) *lz4bReader {
	return &lz4bReader{data: data, size: size, stored: stored, block: -1}
}

func (r *lz4bReader) Read(p []byte) (int, error) {
	for len(r.rest) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		r.err = r.next()
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

// next reads the table on the first call, then decompresses the next block into rest; it gives
// io.EOF after the last one.
func (r *lz4bReader) next() error {
	if r.block < 0 {
		shift, offsets, err := lz4bTable(r.data, r.size, r.stored)
		if err != nil {
			return err
		}
		r.shift, r.offsets, r.block = shift, offsets, 0
		r.in, r.out = make([]byte, 1<<shift), make([]byte, 1<<shift)
	}
	if r.block >= len(r.offsets)-1 {
		return io.EOF
	}
	i := uint64(r.block)
	raw := int(min(uint64(1)<<r.shift, r.size-i<<r.shift))
	in := r.in[:r.offsets[i+1]-r.offsets[i]]
	if _, err := io.ReadFull(r.data, in); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return err
	}
	if len(in) == raw {
		r.rest = in
	} else {
		if err := lz4DecodeBlock(in, r.out[:raw]); err != nil {
			return fmt.Errorf("its LZ4B block %d: %w", i, err)
		}
		r.rest = r.out[:raw]
	}
	r.block++
	return nil
}

// lz4DecodeBlock decompresses a raw LZ4 block that must fill out exactly: a block of LZ4B fits
// in memory whole, so it is decoded straight into its place, without the window of
// lz4DecompressTo, which streams the segments of hundreds of megabytes of a code module.
func lz4DecodeBlock(block, out []byte) error {
	const minMatch = 4
	bad := errors.New("damaged LZ4 block")
	length := func(i int, n int) (int, int, bool) {
		if n != 15 {
			return i, n, true
		}
		for {
			if i >= len(block) {
				return i, n, false
			}
			b := block[i]
			i++
			n += int(b)
			if b != 255 {
				return i, n, true
			}
		}
	}
	i, o := 0, 0
	for i < len(block) {
		token := block[i]
		i++
		var literals int
		var ok bool
		if i, literals, ok = length(i, int(token>>4)); !ok || literals > len(block)-i || literals > len(out)-o {
			return bad
		}
		o += copy(out[o:], block[i:i+literals])
		i += literals
		if i == len(block) {
			break
		}
		if i+2 > len(block) {
			return bad
		}
		offset := int(block[i]) | int(block[i+1])<<8
		i += 2
		var match int
		if i, match, ok = length(i, int(token&15)); !ok {
			return bad
		}
		match += minMatch
		if offset == 0 || offset > o || match > len(out)-o {
			return bad
		}
		// byte by byte: a match may overlap the bytes it makes
		for k := 0; k < match; k++ {
			out[o+k] = out[o+k-offset]
		}
		o += match
	}
	if o != len(out) {
		return bad
	}
	return nil
}
