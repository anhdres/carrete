package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/gen2brain/h265/heic"
)

// phonePhoto makes a HEIC 64 wide and 32 high, red at its left and blue at its right, held as a phone would say:
// with a turn to the left and the same in its Exif data.
func phonePhoto(t *testing.T, left byte, exif uint16) []byte {
	m := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for x := range 64 {
		for y := range 32 {
			m.Set(x, y, map[bool]color.RGBA{true: {200, 0, 0, 255}, false: {0, 0, 200, 255}}[x < 32])
		}
	}
	x := withExif([]byte{0xFF, 0xD8}, binary.BigEndian, "", [4]uint32{orientationTag, 3, 1, uint32(exif)})
	var b bytes.Buffer
	if err := heic.Encode(&b, m, heic.EncodeOptions{Quality: 90, Exif: x[12:], ICC: []byte("a profile")}); err != nil {
		t.Fatal(err)
	}
	// The turn takes the place of a property that is not needed.
	at := bytes.Index(b.Bytes(), []byte("pixi"))
	if at < 0 {
		t.Fatal("no place for the turn")
	}
	copy(b.Bytes()[at:], "irot")
	b.Bytes()[at+4] = left
	return b.Bytes()
}

// redSide tells the size of a JPEG held upright, and whether the red half is at the left, top, right or bottom.
func redSide(t *testing.T, b []byte) (w, h int, side string) {
	m, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	o := uint16(1)
	if from, to, _ := findExif(b); from != to {
		o = orientation(t, b)
	}
	w, h = m.Bounds().Dx(), m.Bounds().Dy()
	if o > 4 {
		w, h = h, w
	}
	return w, h, map[uint16]string{1: "left", 6: "top", 3: "right", 8: "bottom"}[o]
}

func TestHEIC(t *testing.T) {
	for _, c := range []struct {
		left byte
		exif uint16
		w, h int
		side string
	}{{0, 1, 64, 32, "left"}, {3, 6, 32, 64, "top"}, {2, 3, 64, 32, "right"}, {1, 8, 32, 64, "bottom"}} {
		b := phonePhoto(t, c.left, c.exif)
		var k heics
		for _, small := range []bool{true, false, false} {
			out, _, _, err := k.jpeg(b, small)
			if err != nil {
				t.Fatal(err)
			}
			if w, h, side := redSide(t, out); w != c.w || h != c.h || side != c.side {
				t.Errorf("turned %d: %d x %d, red at the %s", c.left, w, h, side)
			}
			if !bytes.Contains(out, []byte("ICC_PROFILE\x00\x01\x01a profile")) {
				t.Error("the colors were lost")
			}
		}
		if len(k.last) != 1 {
			t.Error("kept", len(k.last))
		}
	}
}

func TestTurnHEIC(t *testing.T) {
	p := filepath.Join(t.TempDir(), "IMG_1.HEIC")
	first := phonePhoto(t, 3, 6)
	_ = os.WriteFile(p, first, 0o644)
	st, _ := os.Stat(p)
	for i, want := range []struct {
		side string
		exif uint16
	}{{"right", 3}, {"bottom", 8}, {"left", 1}, {"top", 6}} {
		if err := turnFile(p, 1); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		out, err := heicToJPEG(b)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, side := redSide(t, out); side != want.side {
			t.Errorf("turn %d: red at the %s", i+1, side)
		}
		raw, err := heic.RawExif(bytes.NewReader(b))
		if x, e := readExif(raw); err != nil || e != nil || x.value != want.exif {
			t.Errorf("turn %d: exif says %d", i+1, x.value)
		}
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, first) {
		t.Error("a whole turn does not bring the file back")
	}
	if now, _ := os.Stat(p); !now.ModTime().Equal(st.ModTime()) {
		t.Error("the date changed")
	}
	// Without a turn of its own there is no place for one, and nothing is written.
	b := bytes.Replace(first, []byte("irot"), []byte("pixi"), 1)
	_ = os.WriteFile(p, b, 0o644)
	if turnFile(p, 1) == nil {
		t.Error("turned where there is no place")
	}
	if now, _ := os.ReadFile(p); !bytes.Equal(now, b) {
		t.Error("the file changed")
	}
}

func TestIsHEIC(t *testing.T) {
	for brands, want := range map[string]bool{"heic\x00\x00\x00\x00mif1": true, "mif1\x00\x00\x00\x00heic": true, "mif1\x00\x00\x00\x00avif": false, "avif\x00\x00\x00\x00mif1": false, "qt  \x00\x00\x00\x00qt  ": false} {
		b := append(binary.BigEndian.AppendUint32(nil, uint32(8+len(brands))), "ftyp"+brands...)
		if isHEIC(append(b, "heic"...)) != want {
			t.Errorf("%q", brands)
		}
	}
	if isHEIC(picture(t)) {
		t.Error("a JPEG")
	}
}
