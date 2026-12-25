package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScan(t *testing.T) {
	d := t.TempDir()
	mk := func(p string) {
		os.MkdirAll(filepath.Dir(filepath.Join(d, p)), 0o755)
		os.WriteFile(filepath.Join(d, p), nil, 0o644)
	}
	mk("Verano 10/foto10.JPG")
	mk("Verano 10/Foto2.jpg")
	mk("Verano 9/playa/img 010.tif")
	mk("Verano 9/playa/IMG 9.png")
	mk("Verano 9/playa/IMG 9.MOV") // live photo
	mk("Verano 9/playa/img 011.mp4")
	mk("solo raw/x.dng")
	mk("iphone/IMG_1.HEIC")
	mk("iphone/IMG_1.MOV") // live photo
	mk("vacia/notas.txt")
	mk(".thumbs/a.jpg")
	mk("suelta.jpg")
	got := scan(d)
	want := []folder{
		{filepath.Base(d), []string{"suelta.jpg"}, 0, 0, d},
		{"iphone", []string{"IMG_1.HEIC"}, 0, 1, filepath.Join(d, "iphone")},
		{"solo raw", []string{}, 1, 2, filepath.Join(d, "solo raw")},
		{"Verano 9 / playa", []string{"IMG 9.png", "img 010.tif", "img 011.mp4"}, 0, 2, filepath.Join(d, "Verano 9", "playa")},
		{"Verano 10", []string{"Foto2.jpg", "foto10.JPG"}, 0, 5, filepath.Join(d, "Verano 10")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	a := &app{folders: got}
	if p := a.path(6); p != filepath.Join(d, "Verano 10", "foto10.JPG") || a.path(7) != "" {
		t.Fatal(p)
	}
}

// The windows that stand apart have to fit in any screen, without covering each other.
func TestSpots(t *testing.T) {
	for _, screen := range [][2]float64{{1366, 728}, {1920, 1040}, {3840, 2080}, {1080, 1880}, {3440, 1400}} {
		w, h := screen[0], screen[1]
		menu, wall := apartSpots(w, h)
		for _, s := range []spot{menu, wall, middleSpot(w, h)} {
			if s.x < 0 || s.y < 0 || s.x+s.w > w+.01 || s.y+s.h > h+.01 || s.w < 300 || s.h < 200 {
				t.Errorf("%v does not fit in %v", s, screen)
			}
		}
		if menu.x+menu.w > wall.x+.01 {
			t.Errorf("in %v one covers the other", screen)
		}
	}
}
