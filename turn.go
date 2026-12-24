package main

// Turning a photo or a video. The picture itself is never touched: a JPEG or a TIFF says in one number,
// its orientation, how it is to be held, a HEIC has a turn for the same, and an MP4 or MOV a small matrix. The rest, and
// the files that cannot be written to, stay turned only until the program closes: the page sees to that.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"time"
)

var errNoPlace = errors.New("this photo has no place for its orientation")

// clockwise gives the orientation that follows each one after a quarter turn to the right.
var clockwise = [9]uint16{0, 6, 7, 8, 5, 2, 3, 4, 1}

func turned(o uint16, quarters int) uint16 {
	if o < 1 || o > 8 {
		o = 1
	}
	for range quarters & 3 {
		o = clockwise[o]
	}
	return o
}

// exif is a TIFF header with its first directory, as found in a TIFF file or in a JPEG's Exif segment.
type exif struct {
	order  binary.ByteOrder
	dir, n int    // where the first directory is, and how many entries it has
	at     int    // where the orientation is, or 0
	value  uint16 // the orientation, or 0
}

const orientationTag = 0x112

func readExif(t []byte) (x exif, err error) {
	switch {
	case bytes.HasPrefix(t, []byte("II*\x00")):
		x.order = binary.LittleEndian
	case bytes.HasPrefix(t, []byte("MM\x00*")):
		x.order = binary.BigEndian
	default:
		return x, errNoPlace
	}
	if len(t) < 8 {
		return x, errNoPlace
	}
	dir := int64(x.order.Uint32(t[4:]))
	if dir < 8 || dir+2 > int64(len(t)) {
		return x, errNoPlace
	}
	x.dir, x.n = int(dir), int(x.order.Uint16(t[dir:]))
	if x.dir+2+x.n*12+4 > len(t) {
		return x, errNoPlace
	}
	for i := range x.n {
		e := t[x.dir+2+i*12:]
		if x.order.Uint16(e) != orientationTag {
			continue
		}
		if x.order.Uint16(e[2:]) != 3 || x.order.Uint32(e[4:]) != 1 { // one short number
			return x, errNoPlace
		}
		x.at, x.value = x.dir+2+i*12+8, x.order.Uint16(e[8:])
		break
	}
	return x, nil
}

// findExif returns where the Exif segment of a JPEG is, or, with from == to, where one can be put.
func findExif(b []byte) (from, to int, err error) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0, 0, errNoPlace
	}
	put := 2
	for i := 2; ; {
		for i+1 < len(b) && b[i] == 0xFF && b[i+1] == 0xFF {
			i++
		}
		if i+4 > len(b) || b[i] != 0xFF {
			return 0, 0, errNoPlace
		}
		end := i + 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		if b[i+1] == 0xDA || b[i+1] == 0xD9 { // the picture starts: there was none
			return put, put, nil
		}
		if end > len(b) || end < i+4 {
			return 0, 0, errNoPlace
		}
		if b[i+1] == 0xE1 && bytes.HasPrefix(b[i+4:end], []byte("Exif\x00\x00")) {
			return i, end, nil
		}
		if b[i+1] == 0xE0 && i == 2 {
			put = end // after the JFIF header, which goes first
		}
		i = end
	}
}

// longerDir returns the first directory with an orientation added. What its entries point to does not move.
func longerDir(t []byte, x exif, o uint16) []byte {
	entries, next := t[x.dir+2:x.dir+2+x.n*12], t[x.dir+2+x.n*12:][:4]
	entry := make([]byte, 12)
	x.order.PutUint16(entry, orientationTag)
	x.order.PutUint16(entry[2:], 3)
	x.order.PutUint32(entry[4:], 1)
	x.order.PutUint16(entry[8:], o)
	k := 0
	for k < x.n && x.order.Uint16(entries[k*12:]) < orientationTag {
		k++
	}
	count := make([]byte, 2)
	x.order.PutUint16(count, uint16(x.n+1))
	return bytes.Join([][]byte{count, entries[:k*12], entry, entries[k*12:], next}, nil)
}

// withOrientation returns a JPEG that has no orientation yet with one added. All else stays as it was.
func withOrientation(b []byte, o uint16) ([]byte, error) {
	from, to, err := findExif(b)
	if err != nil {
		return nil, err
	}
	t := []byte("II*\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00") // an empty directory
	if from != to {
		t = bytes.Clone(b[from+10 : to])
	}
	x, err := readExif(t)
	if err != nil || x.at != 0 {
		return nil, errNoPlace
	}
	dir := longerDir(t, x, o)
	if x.n == 0 {
		t = t[:8]
	}
	if len(t)%2 == 1 {
		t = append(t, 0)
	}
	x.order.PutUint32(t[4:], uint32(len(t)))
	t = append(t, dir...)
	if len(t)+8 > 0xFFFF {
		return nil, errNoPlace
	}
	head := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(t)+8))
	return bytes.Join([][]byte{b[:from], head, []byte("Exif\x00\x00"), t, b[to:]}, nil), nil
}

// turnFile turns a photo or a video for good, to the right. On any error the file is as it was.
func turnFile(p string, quarters int) error {
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		return err
	}
	st, err := os.Stat(p)
	if err != nil {
		return err
	}
	if isVideo(p) {
		return turnVideo(p, st, quarters)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if isHEIC(b) {
		return turnHEIC(p, st, b, quarters)
	}
	start, t := 0, b
	if bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
		from, to, err := findExif(b)
		if err != nil {
			return err
		}
		if from == to {
			return addOrientation(p, st, b, turned(1, quarters))
		}
		start, t = from+10, b[from+10:to]
	}
	x, err := readExif(t)
	if err != nil {
		return err
	}
	if x.at == 0 {
		if start == 0 { // a TIFF: the longer directory goes at the end, and then the header points to it
			dir, at := longerDir(t, x, turned(1, quarters)), len(b)+len(b)%2
			if int64(at)+int64(len(dir)) > 1<<32-1 {
				return errNoPlace
			}
			if err := extend(p, st, append(make([]byte, len(b)%2), dir...)); err != nil {
				return err
			}
			head := make([]byte, 4)
			x.order.PutUint32(head, uint32(at))
			err := patch(p, st, []change{{4, b[4:8], head}})
			if err != nil {
				_ = os.Truncate(p, st.Size())
			}
			return err
		}
		return addOrientation(p, st, b, turned(1, quarters))
	}
	// The usual case: the number is there, and a single byte of the file changes.
	v := make([]byte, 2)
	x.order.PutUint16(v, turned(x.value, quarters))
	return patch(p, st, []change{{int64(start + x.at), t[x.at : x.at+2], v}})
}

type change struct {
	at       int64
	old, new []byte
}

// patch changes a few bytes of a file, only those that differ, and puts them back if anything fails.
func patch(p string, st os.FileInfo, list []change) error {
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	for _, c := range list {
		from, to := 0, len(c.new)
		for from < to && c.old[from] == c.new[from] {
			from++
		}
		for from < to && c.old[to-1] == c.new[to-1] {
			to--
		}
		if from < to {
			_, e := f.WriteAt(c.new[from:to], c.at+int64(from))
			err = errors.Join(err, e)
		}
	}
	if err = errors.Join(err, f.Sync()); err != nil {
		for _, c := range list {
			_, _ = f.WriteAt(c.old, c.at)
		}
	}
	err = errors.Join(err, f.Close())
	_ = os.Chtimes(p, time.Time{}, st.ModTime())
	return err
}

// extend adds to the end of a file, or leaves it as it was.
func extend(p string, st os.FileInfo, more []byte) error {
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(more, st.Size())
	if err = errors.Join(err, f.Sync()); err != nil {
		_ = f.Truncate(st.Size())
	}
	return errors.Join(err, f.Close())
}

// addOrientation writes the longer file beside the photo, checks it, and only then puts it in its place.
func addOrientation(p string, st os.FileInfo, b []byte, o uint16) error {
	n, err := withOrientation(b, o)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".carrete-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // nothing left to remove when all went well
	_, err = f.Write(n)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	back, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	if !bytes.Equal(back, n) {
		return errors.New("the copy is not right")
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(back)); err != nil {
		return err
	}
	_ = os.Chmod(tmp, st.Mode().Perm())
	_ = os.Chtimes(tmp, time.Time{}, st.ModTime())
	keepCreationTime(st, tmp)
	for wait := 50 * time.Millisecond; ; wait *= 2 { // another program may be looking at the photo
		if err = os.Rename(tmp, p); err == nil || wait > 400*time.Millisecond {
			return err
		}
		time.Sleep(wait)
	}
}

// boxes calls do for each box of an MP4 or MOV between two places of the file.
func boxes(f io.ReaderAt, from, to int64, do func(kind string, from, to int64) error) error {
	for from < to {
		h := make([]byte, 16)
		if n, _ := f.ReadAt(h, from); n < 8 {
			return errNoPlace
		}
		size, head := int64(binary.BigEndian.Uint32(h)), int64(8)
		switch size {
		case 0: // up to the end
			size = to - from
		case 1:
			size, head = int64(binary.BigEndian.Uint64(h[8:])), 16
		}
		if size < head || size > to-from {
			return errNoPlace
		}
		if err := do(string(h[4:8]), from+head, from+size); err != nil {
			return err
		}
		from += size
	}
	return nil
}

// The matrix of a track, for each number of quarter turns to the right: a, b, c, d.
var matrices = [4][4]int32{{1, 0, 0, 1}, {0, 1, -1, 0}, {-1, 0, 0, -1}, {0, -1, 1, 0}}

// turnMatrix takes a track header from its matrix on: nine numbers, then the width and the height.
func turnMatrix(old []byte, quarters int) ([]byte, error) {
	num := func(i int) int32 { return int32(binary.BigEndian.Uint32(old[i*4:])) }
	for i, m := range matrices {
		if num(0) != m[0]<<16 || num(1) != m[1]<<16 || num(3) != m[2]<<16 || num(4) != m[3]<<16 {
			continue
		}
		b, now, w, h := bytes.Clone(old), (i+quarters)&3, num(9), num(10)
		m = matrices[now]
		at := [4][2]int32{{0, 0}, {h, 0}, {w, h}, {0, w}}[now] // brings the turned picture back to the corner
		for k, v := range map[int]int32{0: m[0] << 16, 1: m[1] << 16, 3: m[2] << 16, 4: m[3] << 16, 6: at[0], 7: at[1]} {
			binary.BigEndian.PutUint32(b[k*4:], uint32(v))
		}
		return b, nil
	}
	return nil, errNoPlace // stretched or mirrored: better left alone
}

func turnVideo(p string, st os.FileInfo, quarters int) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	var list []change
	err = boxes(f, 0, st.Size(), func(kind string, from, to int64) error {
		if kind != "moov" {
			return nil
		}
		return boxes(f, from, to, func(kind string, from, to int64) error {
			if kind != "trak" {
				return nil
			}
			var header, handler int64
			err := boxes(f, from, to, func(kind string, from, to int64) error {
				switch kind {
				case "tkhd":
					header = from
				case "mdia":
					return boxes(f, from, to, func(kind string, from, to int64) error {
						if kind == "hdlr" {
							handler = from
						}
						return nil
					})
				}
				return nil
			})
			if err != nil || header == 0 || handler == 0 {
				return err
			}
			is, version := make([]byte, 4), make([]byte, 1)
			if _, err := f.ReadAt(is, handler+8); err != nil || string(is) != "vide" {
				return err
			}
			if _, err := f.ReadAt(version, header); err != nil {
				return err
			}
			at := header + 40
			if version[0] == 1 { // longer dates
				at = header + 52
			}
			old := make([]byte, 44)
			if _, err := f.ReadAt(old, at); err != nil {
				return err
			}
			turned, err := turnMatrix(old, quarters)
			list = append(list, change{at, old, turned})
			return err
		})
	})
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return errNoPlace
	}
	return patch(p, st, list)
}
