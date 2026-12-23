package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/image/tiff"
)

func picture(t *testing.T) []byte {
	m := image.NewRGBA(image.Rect(0, 0, 40, 24))
	for i := range m.Pix {
		m.Pix[i] = byte(i * 7)
	}
	m.Set(0, 0, color.White)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withExif adds a segment with these entries (tag, type, count, value) and some data after the directory.
func withExif(b []byte, o binary.AppendByteOrder, extra string, entries ...[4]uint32) []byte {
	t := []byte("II*\x00")
	if o.String() == "BigEndian" {
		t = []byte("MM\x00*")
	}
	t = o.AppendUint16(o.AppendUint32(t, 8), uint16(len(entries)))
	for _, e := range entries {
		t = o.AppendUint32(o.AppendUint16(o.AppendUint16(t, uint16(e[0])), uint16(e[1])), e[2])
		if e[1] == 3 {
			t = append(o.AppendUint16(t, uint16(e[3])), 0, 0)
		} else {
			t = o.AppendUint32(t, e[3])
		}
	}
	t = append(o.AppendUint32(t, 0), extra...)
	head := binary.BigEndian.AppendUint16([]byte{0xFF, 0xD8, 0xFF, 0xE1}, uint16(len(t)+8))
	return bytes.Join([][]byte{head, []byte("Exif\x00\x00"), t, b[2:]}, nil)
}

func orientation(t *testing.T, b []byte) uint16 {
	from, to, err := findExif(b)
	if err != nil || from == to {
		t.Fatal("no exif", err)
	}
	x, err := readExif(b[from+10 : to])
	if err != nil {
		t.Fatal(err)
	}
	return x.value
}

func TestTurned(t *testing.T) {
	for o := uint16(1); o <= 8; o++ {
		if turned(turned(o, 1), -1) != o || turned(o, 4) != o || turned(turned(o, 1), 1) != turned(o, 2) {
			t.Fatal(o)
		}
	}
	if turned(1, 1) != 6 || turned(1, -1) != 8 || turned(1, 2) != 3 || turned(0, 1) != 6 {
		t.Fatal("wrong way")
	}
}

func TestTurnFile(t *testing.T) {
	plain := picture(t)
	day := time.Date(1987, 1, 15, 10, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		file    []byte
		inPlace bool
	}{
		"no exif":          {plain, false},
		"little endian":    {withExif(plain, binary.LittleEndian, "abc", [4]uint32{0x10F, 2, 9, 38}, [4]uint32{0x112, 3, 1, 1}), true},
		"big endian":       {withExif(plain, binary.BigEndian, "abcd", [4]uint32{0x112, 3, 1, 1}, [4]uint32{0x11A, 5, 1, 38}), true},
		"exif without one": {withExif(plain, binary.BigEndian, "Rolleiflex", [4]uint32{0x10F, 2, 10, 38}, [4]uint32{0x131, 2, 10, 38}), false},
	} {
		p := filepath.Join(t.TempDir(), "foto.jpg")
		os.WriteFile(p, c.file, 0o644)
		os.Chtimes(p, day, day)
		for i, want := range []uint16{6, 3, 8, 1, 6} {
			before, _ := os.ReadFile(p)
			if err := turnFile(p, 1); err != nil {
				t.Fatal(name, err)
			}
			after, _ := os.ReadFile(p)
			if got := orientation(t, after); got != want {
				t.Fatal(name, i, got, want)
			}
			if c.inPlace || i > 0 {
				n := 0
				for k := range after {
					if after[k] != before[k] {
						n++
					}
				}
				if len(after) != len(before) || n != 1 {
					t.Fatal(name, "bytes changed", n)
				}
			}
			at, end := bytes.Index(after, []byte{0xFF, 0xDB}), bytes.Index(plain, []byte{0xFF, 0xDB})
			if !bytes.Equal(after[at:], plain[end:]) {
				t.Fatal(name, "the picture changed")
			}
		}
		if st, _ := os.Stat(p); !st.ModTime().Equal(day) {
			t.Fatal(name, "date", st.ModTime())
		}
		if name == "exif without one" {
			b, _ := os.ReadFile(p)
			from, to, _ := findExif(b)
			x, _ := readExif(b[from+10 : to])
			e := b[from+10:][x.dir+2:]
			if at := binary.BigEndian.Uint32(e[8:]); x.n != 3 || string(b[from+10:][at:at+10]) != "Rolleiflex" {
				t.Fatal("lost an entry")
			}
		}
		if l, _ := filepath.Glob(filepath.Join(filepath.Dir(p), "*")); len(l) != 1 {
			t.Fatal(l)
		}
	}
}

// Broken files and other formats are left exactly as they are.
func TestTurnLeavesAlone(t *testing.T) {
	plain := picture(t)
	good := withExif(plain, binary.LittleEndian, "", [4]uint32{0x112, 3, 1, 1})
	lost := bytes.Clone(good)
	binary.LittleEndian.PutUint32(lost[16:], 0xFFFFFFF0) // the directory is nowhere
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 2)))
	for name, file := range map[string][]byte{"cut": good[:20], "empty": {}, "lost": lost, "odd type": withExif(plain, binary.LittleEndian, "", [4]uint32{0x112, 4, 1, 1}), "png": b.Bytes(), "soi": {0xFF, 0xD8}, "no picture": good[:40]} {
		p := filepath.Join(t.TempDir(), "x")
		os.WriteFile(p, file, 0o644)
		err := turnFile(p, 1)
		after, _ := os.ReadFile(p)
		if name == "no picture" { // its Exif is whole
			continue
		}
		if err == nil || !bytes.Equal(after, file) {
			t.Fatal(name, err)
		}
	}
	for i := range len(good) { // no cut may crash it
		_, _, _ = findExif(good[:i])
		_, _ = withOrientation(good[:i], 6)
		if i > 12 {
			_, _ = readExif(good[12:i])
		}
	}
}

func box(kind string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	return bytes.Join([][]byte{binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), []byte(kind), body}, nil)
}

func TestTurnVideo(t *testing.T) {
	numbers := func(v ...int32) (b []byte) {
		for _, n := range v {
			b = binary.BigEndian.AppendUint32(b, uint32(n))
		}
		return
	}
	const one = 1 << 16
	straight := numbers(one, 0, 0, 0, one, 0, 0, 0, 1<<30, 640*one, 480*one)
	track := func(kind string, version byte, matrix []byte) []byte {
		head := make([]byte, 40+12*int(version))
		head[0] = version
		return box("trak", box("tkhd", head, matrix), box("mdia", box("mdhd", make([]byte, 24)), box("hdlr", make([]byte, 8), []byte(kind), make([]byte, 12))))
	}
	file := func(matrix []byte, version byte) []byte {
		return bytes.Join([][]byte{box("ftyp", []byte("isom")), box("mdat", []byte("picture and sound")),
			box("moov", box("mvhd", make([]byte, 100)), track("soun", 0, straight), track("vide", version, matrix))}, nil)
	}
	want := [][]byte{straight,
		numbers(0, one, 0, -one, 0, 0, 480*one, 0, 1<<30, 640*one, 480*one),
		numbers(-one, 0, 0, 0, -one, 0, 640*one, 480*one, 1<<30, 640*one, 480*one),
		numbers(0, -one, 0, one, 0, 0, 0, 640*one, 1<<30, 640*one, 480*one)}
	p := filepath.Join(t.TempDir(), "clip.MP4")
	for version := range byte(2) {
		for from := range want {
			for q := range 4 {
				os.WriteFile(p, file(want[from], version), 0o644)
				if err := turnFile(p, q); err != nil {
					t.Fatal(err)
				}
				if got, _ := os.ReadFile(p); !bytes.Equal(got, file(want[(from+q)&3], version)) {
					t.Fatal(version, from, q)
				}
			}
		}
	}
	good := file(straight, 0)
	mirrored := numbers(-one, 0, 0, 0, one, 0, 640*one, 0, 1<<30, 640*one, 480*one)
	for i, bad := range [][]byte{{}, good[:len(good)-5], good[:30], file(mirrored, 0), box("moov", track("soun", 0, straight))} {
		os.WriteFile(p, bad, 0o644)
		err := turnFile(p, 1)
		if after, _ := os.ReadFile(p); err == nil || !bytes.Equal(after, bad) {
			t.Fatal(i, err)
		}
	}
}

func TestTurnTIFF(t *testing.T) {
	var b bytes.Buffer
	if err := tiff.Encode(&b, image.NewGray(image.Rect(0, 0, 5, 3)), nil); err != nil {
		t.Fatal(err)
	}
	for _, file := range [][]byte{b.Bytes(), append(bytes.Clone(b.Bytes()), 0)} {
		p := filepath.Join(t.TempDir(), "foto.tif")
		os.WriteFile(p, file, 0o644)
		for i, want := range []uint16{6, 3} {
			if err := turnFile(p, 1); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(p)
			x, err := readExif(got)
			if err != nil || x.value != want || !bytes.Equal(got[8:len(file)], file[8:]) {
				t.Fatal(i, x, err)
			}
			j, err := tiffToJPEG(got)
			if err != nil || orientation(t, j) != want {
				t.Fatal(err)
			}
		}
	}
}
