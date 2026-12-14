package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Elements and bytes per encoded block, indexed by GGML type.
// https://github.com/ggml-org/llama.cpp/blob/master/gguf-py/gguf/constants.py
var blocks = map[uint64]struct{ elements, bytes uint64 }{
	0: {1, 4}, 1: {1, 2}, 2: {32, 18}, 3: {32, 20}, 6: {32, 22}, 7: {32, 24}, 8: {32, 34}, 9: {32, 36},
	10: {256, 84}, 11: {256, 110}, 12: {256, 144}, 13: {256, 176}, 14: {256, 210}, 15: {256, 292},
	16: {256, 66}, 17: {256, 74}, 18: {256, 98}, 19: {256, 50}, 20: {32, 18}, 21: {256, 110},
	22: {256, 82}, 23: {256, 136}, 24: {1, 1}, 25: {1, 2}, 26: {1, 4}, 27: {1, 8}, 28: {1, 8},
	29: {256, 56}, 30: {1, 2}, 34: {256, 54}, 35: {256, 66}, 39: {32, 17}, 40: {64, 36},
	41: {128, 18}, 42: {64, 18}, 43: {1, 1}, 143: {128, 28},
}

func isGGUF(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".gguf") }

// Limit parsing work independently of the size of the weights.
type ggHeader struct {
	r                  *bufio.Reader
	order              binary.ByteOrder
	pos, limit, budget uint64
	err                error
}

func (h *ggHeader) take(n uint64) []byte {
	if h.err != nil || n > h.limit-h.pos {
		h.err = errors.New("GGUF header is incomplete or too large")
		return nil
	}
	b, err := h.r.Peek(int(n))
	if err != nil {
		h.err = err
		return nil
	}
	h.r.Discard(int(n))
	h.pos += n
	return b
}
func (h *ggHeader) num(width uint64) uint64 {
	b := h.take(width)
	if b == nil {
		return 0
	}
	if width == 4 {
		return uint64(h.order.Uint32(b))
	}
	return h.order.Uint64(b)
}
func (h *ggHeader) skip(n uint64) error {
	if n > h.limit-h.pos {
		return errors.New("GGUF metadata exceeds the size limit")
	}
	_, err := h.r.Discard(int(n))
	h.pos += n
	return err
}
func (h *ggHeader) name() string {
	n := h.num(8)
	if n == 0 || n > 65535 {
		h.err = errors.New("Invalid GGUF name")
		return ""
	}
	return string(h.take(n))
}

var widths = [...]uint64{1, 1, 2, 2, 4, 4, 4, 1, 0, 0, 8, 8, 8}

func (h *ggHeader) values(kind, count, depth uint64) error {
	if h.err != nil {
		return h.err
	}
	if depth > 8 || kind >= uint64(len(widths)) {
		return errors.New("Invalid GGUF metadata type")
	}
	if w := widths[kind]; w > 0 {
		if count > (h.limit-h.pos)/w {
			return errors.New("GGUF array is too large")
		}
		return h.skip(count * w)
	}
	if count > h.budget {
		return errors.New("Too many GGUF metadata entries")
	}
	h.budget -= count
	for range count {
		if kind == 8 {
			n := h.num(8)
			if h.err != nil {
				return h.err
			}
			if err := h.skip(n); err != nil {
				return err
			}
		} else {
			elem, n := h.num(4), h.num(8)
			if err := h.values(elem, n, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

type tensorSpan struct{ offset, size uint64 }

func checkGGUF(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := uint64(info.Size())
	h := ggHeader{r: bufio.NewReaderSize(io.NewSectionReader(f, 0, info.Size()), 65536), order: binary.LittleEndian, limit: min(size, 512<<20), budget: 8 << 20}
	if string(h.take(4)) != "GGUF" {
		return errors.New("Missing GGUF signature")
	}
	version := h.num(4)
	if version == 3<<24 {
		h.order = binary.BigEndian
		version = 3
	}
	if version != 2 && version != 3 {
		return errors.New("Only GGUF v2 and v3 are supported")
	}
	count, meta := h.num(8), h.num(8)
	if h.err != nil || count > 1<<20 || meta > 1<<20 || count > size/32 {
		return errors.New("Invalid GGUF tensor or metadata count")
	}
	alignment := uint64(32)
	explicit := false
	for range meta {
		key := h.name()
		kind := h.num(4)
		if key == "general.alignment" {
			alignment = h.num(4)
			if explicit || kind != 4 || alignment < 8 || alignment > 65536 || alignment%8 != 0 {
				return errors.New("Invalid GGUF alignment")
			}
			explicit = true
		} else if err := h.values(kind, 1, 0); err != nil {
			return err
		}
	}
	spans := make([]tensorSpan, 0, int(count))
	for range count {
		name := h.name()
		dims := h.num(4)
		if dims == 0 || dims > 4 {
			return errors.New("Invalid GGUF dimensions")
		}
		row := h.num(8)
		rows := uint64(1)
		for i := uint64(1); i < dims; i++ {
			d := h.num(8)
			if d == 0 || d > size/rows {
				return errors.New("Invalid GGUF tensor size")
			}
			rows *= d
		}
		kind, offset := h.num(4), h.num(8)
		if h.err != nil {
			return h.err
		}
		b, ok := blocks[kind]
		if !ok {
			return fmt.Errorf("Unknown GGML type %d for tensor %s", kind, name)
		}
		if row == 0 || row%b.elements != 0 || row/b.elements > size/b.bytes/rows {
			return fmt.Errorf("Invalid block size for tensor %s", name)
		}
		spans = append(spans, tensorSpan{offset, row / b.elements * b.bytes * rows})
	}
	if h.err != nil {
		return h.err
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].offset < spans[j].offset })
	align := func(n uint64) uint64 { return n + (alignment-n%alignment)%alignment }
	var buf [65536]byte
	padding := func(from, to uint64) error {
		if to > size {
			return errors.New("GGUF file is too short")
		}
		if from == to {
			return nil
		}
		p := buf[:to-from]
		if _, err := f.ReadAt(p, int64(from)); err != nil {
			return err
		}
		if len(bytes.Trim(p, "\x00")) != 0 {
			return fmt.Errorf("GGUF padding contains data starting at byte %d", from)
		}
		return nil
	}
	base := align(h.pos)
	if count == 0 && size == h.pos {
		return nil
	}
	if err := padding(h.pos, base); err != nil {
		return err
	}
	end := base
	for _, span := range spans {
		start := align(end)
		if span.offset != start-base {
			return fmt.Errorf("GGUF gap or overlap at tensor offset %d", span.offset)
		}
		if start > size || span.size > size-start {
			return errors.New("Truncated GGUF tensor data")
		}
		if err := padding(end, start); err != nil {
			return err
		}
		end = start + span.size
	}
	if size == end {
		return nil
	}
	if size != align(end) {
		return fmt.Errorf("GGUF contains %d unexpected bytes after the last tensor", size-end)
	}
	return padding(end, size)
}
