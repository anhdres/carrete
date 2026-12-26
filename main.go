//go:debug x509negativeserial=1

// Carrete: a Rollei P35A slide projector simulator.
package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/tiff"
)

// version is also in winres/winres.json and tools/macapp/main.go. A release is tagged with it: v1.5.0.
var version = "1.5.0"

//go:embed web
var webFS embed.FS

// settings are defined, with their defaults, in web/menu.js.
type settings map[string]int

type config struct {
	Folder   string   `json:"folder"`
	Settings settings `json:"settings"`
}

// Implemented per platform.
type shell interface {
	PickFolder(start, title string) (string, error)
	Monitors() int // 0 if the windows are those of a browser
	// Arrange moves the program among the screens, and in and out of windows with a frame:
	//   "whole" takes all of it to the next screen
	//   "swap" trades the places of the menu and the projection, and "next" takes the projection to one more screen
	//   "window" puts the menu in a window, and "full" makes it fill its screen
	//   "apart" puts the menu and the projection in two windows; it can come before the projection opens its own
	//   "other" takes the projection from its window to another screen, to fill it
	//   "wallfull" makes the projection fill the screen it is on, or puts it back in its window
	//   "together" ends "apart": the menu goes back to how it was
	// title is what the projection's window is called.
	Arrange(how, title string)
	Full() bool // whether the menu fills its screen
	// Wall looks at the other screen from outside: how bright it is, from 0 to 255, or -1 if that cannot be told.
	// With wake it first makes the window there show itself again.
	Wall(wake bool) int
	OpenPage(url string) error // in the default browser
	Quit()
}

type app struct {
	mu        sync.Mutex
	files     sync.RWMutex // a photo is not read while it is being turned
	cfg       config
	home      string // the open folder: the one in cfg, unless that one is not there now
	folders   []folder
	autostart bool
	shell     shell
	cast      caster
	heics     heics
	lastSeen  time.Time
}

var shown = map[string]bool{".jpg": true, ".jpeg": true, ".jpe": true, ".jfif": true, ".png": true, ".webp": true, ".bmp": true, ".gif": true, ".avif": true, ".heic": true, ".heif": true, ".hif": true, ".tif": true, ".tiff": true}
var videos = map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/mp4", ".webm": "video/webm", ".mkv": "video/x-matroska"}
var unsupported = map[string]bool{".dng": true, ".cr2": true, ".cr3": true, ".nef": true, ".arw": true, ".orf": true, ".rw2": true, ".avi": true, ".wmv": true, ".mpg": true, ".mpeg": true, ".mts": true, ".m2ts": true, ".3gp": true, ".vob": true}

func configPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Carrete", "config.json")
}

func (a *app) save() {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	p := configPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, b, 0o644)
}

// folder is one directory that holds photos or videos.
type folder struct {
	Name    string   `json:"name"`
	Photos  []string `json:"photos"` // file names
	Skipped int      `json:"skipped"`
	Start   int      `json:"start"` // index of its first photo in the whole library
	dir     string
}

func ext(p string) string   { return strings.ToLower(filepath.Ext(p)) }
func isVideo(p string) bool { return videos[ext(p)] != "" }

// isPackage tells the folders that a Mac shows as one file, such as the library of its Photos app.
func isPackage(p string) bool {
	switch ext(p) {
	case ".photoslibrary", ".photolibrary", ".aplibrary", ".migratedphotolibrary", ".imovielibrary", ".fcpbundle", ".app":
		return runtime.GOOS == "darwin"
	}
	return false
}

// scan finds every folder with photos or videos, from the home folder down.
func scan(home string) []folder {
	list := []folder{}
	_ = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if n := d.Name(); p != home && (strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || strings.HasPrefix(n, "@")) {
			return fs.SkipDir
		}
		if p != home && isPackage(p) {
			return fs.SkipDir
		}
		f := readFolder(p)
		if len(f.Photos) == 0 && f.Skipped == 0 {
			return nil
		}
		if rel, err := filepath.Rel(home, p); err == nil && rel != "." {
			f.Name = strings.ReplaceAll(rel, string(filepath.Separator), " / ")
		}
		list = append(list, f)
		return nil
	})
	sort.SliceStable(list, func(i, j int) bool {
		if (list[i].dir == home) != (list[j].dir == home) {
			return list[i].dir == home
		}
		return naturalLess(list[i].Name, list[j].Name)
	})
	n := 0
	for i := range list {
		list[i].Start = n
		n += len(list[i].Photos)
	}
	return list
}

func readFolder(dir string) folder {
	f := folder{Name: filepath.Base(dir), Photos: []string{}, dir: dir}
	entries, _ := os.ReadDir(dir)
	still := map[string]bool{}
	stem := func(p string) string { return strings.ToLower(strings.TrimSuffix(p, filepath.Ext(p))) }
	for _, e := range entries {
		n := e.Name()
		switch {
		case e.IsDir() || strings.HasPrefix(n, "."):
		case shown[ext(n)]:
			still[stem(n)] = true
			f.Photos = append(f.Photos, n)
		case isVideo(n):
			f.Photos = append(f.Photos, n)
		case unsupported[ext(n)]:
			f.Skipped++
		}
	}
	// A video named like a photo is the moving half of a phone's live photo, not a clip.
	f.Photos = slices.DeleteFunc(f.Photos, func(p string) bool { return isVideo(p) && still[stem(p)] })
	sort.SliceStable(f.Photos, func(i, j int) bool { return naturalLess(f.Photos[i], f.Photos[j]) })
	return f
}

// naturalLess orders names the way Explorer does: foto2 before foto10.
func naturalLess(a, b string) bool {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	digit := func(r rune) bool { return r >= '0' && r <= '9' }
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		if digit(x[i]) && digit(y[j]) {
			si, sj := i, j
			for i < len(x) && digit(x[i]) {
				i++
			}
			for j < len(y) && digit(y[j]) {
				j++
			}
			n, m := strings.TrimLeft(string(x[si:i]), "0"), strings.TrimLeft(string(y[sj:j]), "0")
			if len(n) != len(m) {
				return len(n) < len(m)
			}
			if n != m {
				return n < m
			}
			continue
		}
		if x[i] != y[j] {
			return x[i] < y[j]
		}
		i++
		j++
	}
	return len(x)-i < len(y)-j
}

func (a *app) open(dir string) {
	list := scan(dir)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.home, a.cfg.Folder, a.folders = dir, dir, list
}

func (a *app) library() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := a.folders
	if list == nil {
		list = []folder{}
	}
	return map[string]any{"home": a.home, "folders": list}
}

// path returns the file of a photo by its index in the whole library.
func (a *app) path(i int) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range a.folders {
		if i >= f.Start && i < f.Start+len(f.Photos) {
			return filepath.Join(f.dir, f.Photos[i-f.Start])
		}
	}
	return ""
}

// soundDir holds optional recordings (cambio.wav, ventilador.wav...) that replace the built-in sounds.
func soundDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if app := filepath.Join(dir, "..", ".."); ext(app) == ".app" { // on a Mac the program is inside Carrete.app
		dir = filepath.Dir(app)
	}
	return filepath.Join(dir, "sonidos")
}

var customNames = map[string]string{"change": "cambio", "fan": "ventilador", "switch": "interruptor", "film": "cine"}

func customSound(name string) string {
	base := customNames[name]
	if base == "" {
		return ""
	}
	for _, e := range []string{".wav", ".mp3", ".m4a", ".ogg", ".flac"} {
		p := filepath.Join(soundDir(), base+e)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

var builtin = []string{"out1", "out2", "out3", "out4", "out5", "in1", "in2", "in3", "in4", "in5", "switch", "fan", "film", "tap1", "tap2", "tap3", "tap4", "box1", "box2"}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) handler() http.Handler {
	m := http.NewServeMux()
	web, _ := fs.Sub(webFS, "web")
	m.Handle("GET /", http.FileServerFS(web))
	m.HandleFunc("GET /api/init", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.lastSeen = time.Now()
		s, auto := a.cfg.Settings, a.autostart
		a.mu.Unlock()
		reply(w, map[string]any{"settings": s, "autostart": auto, "monitors": a.shell.Monitors(), "full": a.shell.Full(), "library": a.library()})
	})
	m.HandleFunc("POST /api/pick", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Title string }
		_ = json.NewDecoder(r.Body).Decode(&ask)
		a.mu.Lock()
		start := a.home
		a.mu.Unlock()
		dir, err := a.shell.PickFolder(start, ask.Title)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if dir == "" { // cancelled
			reply(w, map[string]any{"home": ""})
			return
		}
		a.open(dir)
		a.mu.Lock()
		a.save()
		a.mu.Unlock()
		reply(w, a.library())
	})
	m.HandleFunc("GET /api/photo", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.URL.Query().Get("i"))
		p := ""
		if err == nil {
			p = a.path(i)
		}
		if p == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if !isVideo(p) {
			a.files.RLock()
			b, err := os.ReadFile(p)
			a.files.RUnlock()
			if e := ext(p); err == nil && (e == ".tif" || e == ".tiff") {
				b, err = tiffToJPEG(b)
			} else if err == nil && isHEIC(b) {
				var wide, high int
				b, wide, high, err = a.heics.jpeg(b, r.URL.Query().Has("small"))
				if wide > 0 {
					w.Header().Set("X-Whole", strconv.Itoa(wide)+" "+strconv.Itoa(high))
				}
				w.Header().Set("Content-Type", "image/jpeg")
			}
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			http.ServeContent(w, r, filepath.Base(p), time.Time{}, bytes.NewReader(b))
			return
		}
		w.Header().Set("Content-Type", videos[ext(p)])
		f, err := os.Open(p)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer f.Close()
		http.ServeContent(w, r, filepath.Base(p), time.Time{}, f)
	})
	m.HandleFunc("POST /api/turn", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Photo, Quarters int }
		if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		p := a.path(ask.Photo)
		if p == "" {
			http.NotFound(w, r)
			return
		}
		a.files.Lock()
		defer a.files.Unlock()
		reply(w, turnFile(p, ask.Quarters) == nil) // whether the file holds it
	})
	m.HandleFunc("GET /api/sounds", func(w http.ResponseWriter, r *http.Request) {
		names := append([]string{}, builtin...)
		if customSound("change") != "" {
			names = append(names, "change")
		}
		reply(w, names)
	})
	m.HandleFunc("GET /api/sound", func(w http.ResponseWriter, r *http.Request) {
		n := r.URL.Query().Get("n")
		if p := customSound(n); p != "" {
			http.ServeFile(w, r, p)
			return
		}
		b, err := webFS.ReadFile("web/" + filepath.Base(n) + ".wav")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(b)
	})
	m.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var s settings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		a.mu.Lock()
		a.cfg.Settings = s
		a.save()
		a.mu.Unlock()
		reply(w, true)
	})
	m.HandleFunc("POST /api/log", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4000))
		log.Println("page:", string(b))
		reply(w, true)
	})
	m.HandleFunc("GET /api/screens", func(w http.ResponseWriter, r *http.Request) { reply(w, a.shell.Monitors()) })
	m.HandleFunc("POST /api/monitor", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Do, Title string }
		if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		a.shell.Arrange(ask.Do, ask.Title)
		reply(w, a.shell.Full())
	})
	m.HandleFunc("POST /api/wall", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Wake bool }
		if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		reply(w, a.shell.Wall(ask.Wake))
	})
	m.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) { reply(w, newVersion(latestRelease)) })
	m.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		if err := a.shell.OpenPage(downloadPage); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		reply(w, true)
	})
	m.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) { reply(w, true); a.cast.stop(); a.shell.Quit() })
	a.cast.handle(m)
	return m
}

func tiffToJPEG(t []byte) ([]byte, error) {
	img, err := tiff.Decode(bytes.NewReader(t))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		return nil, err
	}
	if x, err := readExif(t); err == nil && x.value > 1 {
		return withOrientation(b.Bytes(), x.value)
	}
	return b.Bytes(), nil
}

// serve listens on this computer only, under a random path so that web pages cannot read the photos.
func (a *app) serve() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	prefix := "/" + hex.EncodeToString(k)
	host := l.Addr().String()
	h := http.StripPrefix(prefix, a.handler())
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix+"/") {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
	return "http://" + host + prefix + "/", nil
}

func newApp(args []string) *app {
	a := &app{lastSeen: time.Now()}
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &a.cfg)
	}
	if len(args) > 0 && a.take(args[0]) {
		return a
	}
	if dir := a.cfg.Folder; dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			a.open(dir)
		}
	}
	return a
}

// take opens a folder, or the one of a photo, that was dropped on the program, and starts the show.
func (a *app) take(p string) bool {
	p, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	st, err := os.Stat(p)
	if err != nil {
		return false
	}
	if !st.IsDir() {
		p = filepath.Dir(p)
	}
	a.open(p)
	a.mu.Lock()
	a.autostart = true
	a.mu.Unlock()
	return true
}

// spot is a place for a window inside a screen that is w wide and h high.
type spot struct{ x, y, w, h float64 }

const titleBar = 32 // about what it takes

// spotOf returns a box of the given width with the shape of the menu's sheet, halfway up.
func spotOf(x, width, h float64) spot {
	high := min(h, width*9/16+titleBar)
	return spot{x, (h - high) / 2, width, high}
}

// middleSpot is for one window alone, and apartSpots for the menu and the projection side by side.
func middleSpot(w, h float64) spot {
	width := min(w, (h-titleBar)*16/9) * .85
	return spotOf((w-width)/2, width, h)
}
func apartSpots(w, h float64) (menu, wall spot) {
	menu = spotOf(0, w*.62, h)
	return menu, spotOf(menu.w, w-menu.w, h)
}

var errUnsupported = errors.New("no disponible en este sistema")
