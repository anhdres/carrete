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
	mk("solo heic/x.heic")
	mk("vacia/notas.txt")
	mk(".thumbs/a.jpg")
	mk("suelta.jpg")
	got := scan(d)
	want := []folder{
		{filepath.Base(d), []string{"suelta.jpg"}, 0, 0, d},
		{"solo heic", []string{}, 1, 1, filepath.Join(d, "solo heic")},
		{"Verano 9 / playa", []string{"IMG 9.png", "img 010.tif", "img 011.mp4"}, 0, 1, filepath.Join(d, "Verano 9", "playa")},
		{"Verano 10", []string{"Foto2.jpg", "foto10.JPG"}, 0, 4, filepath.Join(d, "Verano 10")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	a := &app{folders: got}
	if p := a.path(5); p != filepath.Join(d, "Verano 10", "foto10.JPG") || a.path(6) != "" {
		t.Fatal(p)
	}
}
