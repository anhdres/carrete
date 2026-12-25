package main

// The Mac's window: WebKit on a borderless window that covers a screen, or on one with a frame. It is written against the system's
// own frameworks without cgo, so that it can be built from any computer.

import (
	"encoding/binary"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"structs"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
)

type point struct {
	_    structs.HostLayout
	X, Y float64
}
type size struct {
	_    structs.HostLayout
	W, H float64
}
type rect struct {
	_      structs.HostLayout
	Origin point
	Size   size
}
type insets struct {
	_                        structs.HostLayout
	Top, Left, Bottom, Right float64
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }
func class(name string) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		log.Panicln("no class", name)
	}
	return objc.ID(c)
}
func str(s string) objc.ID { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
func pathOf(url objc.ID) string {
	p := url.Send(sel("path"))
	if p == 0 {
		return ""
	}
	return objc.Send[string](p, sel("UTF8String"))
}

// Everything that touches the window happens on the main thread. Only `todo` is shared.
type macShell struct {
	app      *app
	nsApp    objc.ID
	frame    // the main window
	delegate objc.ID
	wall     frame // the window with the projection, if there is one
	url      string
	full     atomic.Bool

	apart     bool   // the projection's window has a frame, and is not there to cover another screen
	wasWindow bool   // whether the menu was in a window before that
	wallTitle string // of the window with a frame

	mu   sync.Mutex
	todo []func()
}

// onMain runs f on the main thread and waits for it. It is only for other threads.
func (s *macShell) onMain(f func()) {
	done := make(chan struct{})
	s.mu.Lock()
	s.todo = append(s.todo, func() { defer close(done); f() })
	s.mu.Unlock()
	s.delegate.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("carreteRun:"), objc.ID(0), false)
	<-done
}

func (s *macShell) runTodo() {
	for {
		s.mu.Lock()
		if len(s.todo) == 0 {
			s.mu.Unlock()
			return
		}
		f := s.todo[0]
		s.todo = s.todo[1:]
		s.mu.Unlock()
		f()
	}
}

func screens() []objc.ID {
	list := class("NSScreen").Send(sel("screens"))
	all := make([]objc.ID, objc.Send[uint](list, sel("count")))
	for i := range all {
		all[i] = list.Send(sel("objectAtIndex:"), uint(i))
	}
	return all
}

func (s *macShell) Monitors() (n int) {
	s.onMain(func() { n = len(screens()) })
	return n
}

func (s *macShell) Wall(bool) int { return -1 }

func (s *macShell) Full() bool { return s.full.Load() }

func (s *macShell) Arrange(how, title string) {
	s.onMain(func() {
		s.wallTitle = title
		s.arrange(how)
		s.full.Store(!s.windowed)
	})
}

func (s *macShell) arrange(how string) {
	all := screens()
	if len(all) == 0 {
		return
	}
	at := screenOf(s.window, all)
	next := all[(at+1)%len(all)]
	switch how {
	case "window":
		s.frame.open(middle(all[at]), "Carrete")
	case "full":
		s.frame.cover(all[at])
	case "whole":
		if s.wall.window == 0 {
			s.frame.cover(next)
		}
	case "apart":
		s.apart, s.wasWindow = true, s.windowed
		if s.wall.window == 0 {
			menu, _ := sideBySide(all[at])
			s.frame.open(menu, "Carrete")
			break
		}
		s.wall.open(middle(all[screenOf(s.wall.window, all)]), s.wallTitle)
		s.frame.open(middle(all[at]), "Carrete")
	case "together":
		s.apart = false
		if !s.wasWindow {
			s.frame.cover(all[at])
		}
	}
	if s.wall.window != 0 && len(all) > 1 {
		wall := screenOf(s.wall.window, all)
		switch how {
		case "other":
			s.apart = false
			to := all[wall]
			if wall == at {
				to = next
			}
			s.wall.cover(to)
			if !s.wasWindow {
				s.frame.cover(all[at])
			}
		case "swap":
			s.wall.cover(all[at])
			if s.windowed {
				s.window.Send(sel("setFrame:display:"), middle(all[wall]), true)
			} else {
				s.frame.cover(all[wall])
			}
		case "next":
			for wall = (wall + 1) % len(all); wall == at; {
				wall = (wall + 1) % len(all)
			}
			s.wall.cover(all[wall])
		}
	}
	if s.wall.window != 0 && how == "wallfull" {
		if sc := all[screenOf(s.wall.window, all)]; s.wall.windowed {
			s.wall.cover(sc)
		} else {
			s.wall.open(middle(sc), s.wallTitle)
		}
		s.present()
		s.wall.focus() // the keyboard stays there
		return
	}
	s.present()
	s.focus()
}

// present takes the Dock and the menu bar away from the windows that cover a screen.
func (s *macShell) present() {
	options, level := uint(0), 0
	switch {
	case !s.windowed:
		options = 1<<1 | 1<<3 // no Dock, no menu bar
	case s.wall.window != 0 && !s.wall.windowed: // the person may be using other programs beside the menu
		options, level = 1<<0|1<<2, 25 // both come when the mouse looks for them; over the menu bar
	}
	s.nsApp.Send(sel("setPresentationOptions:"), options)
	if s.wall.window != 0 {
		s.wall.window.Send(sel("setLevel:"), level)
	}
}

// frame is a window and its page. It covers a screen or, if windowed, has a title bar and a border.
type frame struct {
	window, web objc.ID
	windowed    bool
	last        rect // where it was when it last had a border
}

// cover makes it fill a screen.
func (f *frame) cover(screen objc.ID) {
	if f.windowed {
		f.last, f.windowed = objc.Send[rect](f.window, sel("frame")), false
		f.window.Send(sel("setStyleMask:"), uint(0))
	}
	r := objc.Send[rect](screen, sel("frame"))
	f.window.Send(sel("setFrame:display:"), r, true)
	// On a laptop with a notch the page starts below it.
	top := objc.Send[insets](screen, sel("safeAreaInsets")).Top
	f.web.Send(sel("setFrame:"), rect{Size: size{W: r.Size.W, H: r.Size.H - top}})
}

// open gives it a border, and takes it to where it was the last time or else to r.
func (f *frame) open(r rect, title string) {
	if f.windowed {
		return
	}
	f.windowed = true
	f.window.Send(sel("setStyleMask:"), uint(1|2|4|8)) // titled, closable, miniaturizable, resizable
	f.window.Send(sel("setTitle:"), str(title))
	if f.last.Size.W > 0 {
		r = f.last
	}
	f.window.Send(sel("setFrame:display:"), r, true)
	f.web.Send(sel("setFrame:"), objc.Send[rect](f.window.Send(sel("contentView")), sel("bounds")))
}

func (f *frame) focus() {
	f.window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	f.window.Send(sel("makeFirstResponder:"), f.web)
}

func (b spot) in(r rect) rect { // it is as far from the top as from the bottom, so it does not matter that y goes up here
	return rect{Origin: point{X: r.Origin.X + b.x, Y: r.Origin.Y + b.y}, Size: size{W: b.w, H: b.h}}
}
func middle(screen objc.ID) rect {
	r := objc.Send[rect](screen, sel("visibleFrame"))
	return middleSpot(r.Size.W, r.Size.H).in(r)
}
func sideBySide(screen objc.ID) (menu, wall rect) {
	r := objc.Send[rect](screen, sel("visibleFrame"))
	a, b := apartSpots(r.Size.W, r.Size.H)
	return a.in(r), b.in(r)
}

// screenOf returns the place in the list of the screen a window is on.
func screenOf(window objc.ID, all []objc.ID) int {
	if cur := window.Send(sel("screen")); cur != 0 {
		for i, sc := range all {
			if objc.Send[bool](sc, sel("isEqual:"), cur) {
				return i
			}
		}
	}
	return 0
}

// stay makes the windows that cover a screen fill the one they are on, when the screens change.
func (s *macShell) stay() {
	all := screens()
	if len(all) == 0 || s.window == 0 {
		return
	}
	if !s.windowed {
		s.frame.cover(all[screenOf(s.window, all)])
	}
	if s.wall.window != 0 && !s.wall.windowed && len(all) > 1 {
		s.wall.cover(all[screenOf(s.wall.window, all)])
	}
}

// openWall answers the page that opens a window (web/wall.js): it gets one that covers another screen, or one with a frame.
func (s *macShell) openWall(conf objc.ID) objc.ID {
	all := screens()
	if len(all) == 0 || (len(all) < 2 && !s.apart) || s.wall.window != 0 {
		return 0
	}
	at := screenOf(s.window, all)
	sc := all[(at+1)%len(all)]
	r := objc.Send[rect](sc, sel("frame"))
	s.wall.window = s.newWindow(r)
	s.wall.web = s.newPage(rect{Size: r.Size}, conf)
	s.wall.window.Send(sel("contentView")).Send(sel("addSubview:"), s.wall.web)
	if s.apart {
		_, r = sideBySide(all[at])
		s.wall.open(r, s.wallTitle)
	} else {
		s.wall.cover(sc)
	}
	s.wall.window.Send(sel("orderFront:"), objc.ID(0))
	s.present()
	s.focus()
	return s.wall.web
}

func (s *macShell) closeWall() {
	if s.wall.window == 0 {
		return
	}
	old := s.wall
	if old.windowed {
		old.last = objc.Send[rect](old.window, sel("frame"))
	}
	s.wall = frame{last: old.last}
	old.web.Send(sel("removeFromSuperview"))
	old.web.Send(sel("release"))
	old.window.Send(sel("setDelegate:"), objc.ID(0))
	old.window.Send(sel("close"))
	old.window.Send(sel("release"))
	s.present()
	s.focus()
}

func (s *macShell) OpenPage(url string) (err error) {
	s.onMain(func() {
		u := class("NSURL").Send(sel("URLWithString:"), str(url))
		if !objc.Send[bool](class("NSWorkspace").Send(sel("sharedWorkspace")), sel("openURL:"), u) {
			err = errors.New("no browser")
		}
	})
	return err
}

// fadeOut asks the page to go to black and then quit. If it is stuck, the program closes anyway.
func (s *macShell) fadeOut() {
	if s.web == 0 {
		s.nsApp.Send(sel("terminate:"), objc.ID(0))
		return
	}
	s.web.Send(sel("evaluateJavaScript:completionHandler:"), str("quit(); 0"), objc.ID(0))
	time.AfterFunc(2*time.Second, s.Quit)
}

func (s *macShell) Quit() { s.onMain(func() { s.nsApp.Send(sel("terminate:"), objc.ID(0)) }) }

// PickFolder shows the standard folder dialog.
func (s *macShell) PickFolder(start, title string) (dir string, err error) {
	s.onMain(func() {
		p := class("NSOpenPanel").Send(sel("openPanel"))
		p.Send(sel("setCanChooseDirectories:"), true)
		p.Send(sel("setCanChooseFiles:"), false)
		p.Send(sel("setAllowsMultipleSelection:"), false)
		p.Send(sel("setMessage:"), str(title))
		if start != "" {
			p.Send(sel("setDirectoryURL:"), class("NSURL").Send(sel("fileURLWithPath:isDirectory:"), str(start), true))
		}
		if objc.Send[int](p, sel("runModal")) == 1 { // NSModalResponseOK
			if u := p.Send(sel("URL")); u != 0 {
				dir = pathOf(u)
			}
		}
		s.focus()
	})
	return dir, nil
}

func (s *macShell) load() {
	s.closeWall()
	s.apart = false
	u := class("NSURL").Send(sel("URLWithString:"), str(s.url))
	s.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), u))
}

var windowClass objc.Class

func (s *macShell) newWindow(r rect) objc.ID {
	w := objc.ID(windowClass).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), r, uint(0), uint(2), false) // borderless, buffered
	w.Send(sel("setReleasedWhenClosed:"), false)
	w.Send(sel("setTitle:"), str("Carrete"))
	w.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("blackColor")))
	w.Send(sel("setCollectionBehavior:"), uint(1<<9)) // the program fills the screen in its own way, not in the Mac's
	w.Send(sel("setTabbingMode:"), 2)                 // never as a tab of the other window
	w.Send(sel("setDelegate:"), s.delegate)
	return w
}

func (s *macShell) newPage(r rect, conf objc.ID) objc.ID {
	web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), r, conf)
	if objc.Send[bool](web, sel("respondsToSelector:"), sel("_setDrawsBackground:")) { // black, not white, until the page is there
		web.Send(sel("setValue:forKey:"), class("NSNumber").Send(sel("numberWithBool:"), false), str("drawsBackground"))
	}
	web.Send(sel("setAutoresizingMask:"), uint(2|16)) // as wide and as high as its window
	// The slides go on when another window is in front, as in a video call.
	if objc.Send[bool](web, sel("respondsToSelector:"), sel("_setWindowOcclusionDetectionEnabled:")) {
		web.Send(sel("_setWindowOcclusionDetectionEnabled:"), false)
	}
	web.Send(sel("setNavigationDelegate:"), s.delegate)
	web.Send(sel("setUIDelegate:"), s.delegate)
	return web
}

// launched is called once, when the program has finished opening.
func (s *macShell) launched() {
	var err error
	windowClass, err = objc.RegisterClass("CarreteWindow", objc.GetClass("NSWindow"), nil, nil, []objc.MethodDef{
		// A window without a border has to ask for the keyboard.
		{Cmd: sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("canBecomeMainWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		// Without this, a key that the page has no use for makes the Mac beep.
		{Cmd: sel("noResponderFor:"), Fn: func(objc.ID, objc.SEL, objc.SEL) {}},
	})
	if err != nil {
		log.Panicln(err)
	}
	r := rect{Size: size{W: 960, H: 600}}
	if m := class("NSScreen").Send(sel("mainScreen")); m != 0 {
		r = objc.Send[rect](m, sel("frame"))
	}
	s.window = s.newWindow(r)

	conf := class("WKWebViewConfiguration").Send(sel("new"))
	conf.Send(sel("setMediaTypesRequiringUserActionForPlayback:"), uint(0)) // sound starts by itself
	if p := conf.Send(sel("defaultWebpagePreferences")); p != 0 && objc.Send[bool](p, sel("respondsToSelector:"), sel("_setAutoplayPolicy:")) {
		p.Send(sel("_setAutoplayPolicy:"), 1) // _WKWebsiteAutoplayPolicyAllow
	}
	conf.Send(sel("setWebsiteDataStore:"), class("WKWebsiteDataStore").Send(sel("nonPersistentDataStore")))
	// The second window opens a moment after the click, once the page has got ready.
	conf.Send(sel("preferences")).Send(sel("setJavaScriptCanOpenWindowsAutomatically:"), true)
	s.web = s.newPage(rect{Size: r.Size}, conf)
	s.window.Send(sel("contentView")).Send(sel("addSubview:"), s.web)
	s.load()

	s.nsApp.Send(sel("activateIgnoringOtherApps:"), true)
	s.present()
	s.focus()
	s.stay()
}

// opened takes the folders or photos that were dropped on the program's icon.
func (s *macShell) opened(urls objc.ID) {
	if objc.Send[uint](urls, sel("count")) == 0 {
		return
	}
	if s.app.take(pathOf(urls.Send(sel("objectAtIndex:"), uint(0)))) && s.web != 0 {
		s.load()
	}
}

func (s *macShell) newDelegate() objc.ID {
	c, err := objc.RegisterClass("CarreteDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("carreteRun:"), Fn: func(objc.ID, objc.SEL, objc.ID) { s.runTodo() }},
		{Cmd: sel("applicationDidFinishLaunching:"), Fn: func(objc.ID, objc.SEL, objc.ID) { s.launched() }},
		{Cmd: sel("application:openURLs:"), Fn: func(_ objc.ID, _ objc.SEL, _, urls objc.ID) { s.opened(urls) }},
		{Cmd: sel("applicationDidChangeScreenParameters:"), Fn: func(objc.ID, objc.SEL, objc.ID) { s.stay() }},
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ objc.ID, _ objc.SEL, _, conf, _, _ objc.ID) objc.ID { return s.openWall(conf) }},
		{Cmd: sel("webViewDidClose:"), Fn: func(_ objc.ID, _ objc.SEL, web objc.ID) {
			if web == s.wall.web {
				s.closeWall()
			}
		}},
		// The red button. The page puts out the lamp first, unless it is stuck.
		{Cmd: sel("windowShouldClose:"), Fn: func(_ objc.ID, _ objc.SEL, window objc.ID) bool {
			if window != s.wall.window {
				s.fadeOut()
				return false
			}
			s.web.Send(sel("evaluateJavaScript:completionHandler:"), str("endWall(); 0"), objc.ID(0))
			time.AfterFunc(3*time.Second, func() {
				s.onMain(func() {
					if window == s.wall.window {
						s.closeWall()
					}
				})
			})
			return false
		}},
		{Cmd: sel("carreteQuit:"), Fn: func(objc.ID, objc.SEL, objc.ID) { s.fadeOut() }},
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint {
			s.app.files.Lock() // never in the middle of turning a photo
			return 1
		}},
		{Cmd: sel("webViewWebContentProcessDidTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			log.Println("the page stopped; loading it again")
			s.load()
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, e objc.ID) {
			log.Println("the page did not load:", objc.Send[string](e.Send(sel("localizedDescription")), sel("UTF8String")))
		}},
	})
	if err != nil {
		log.Panicln(err)
	}
	return objc.ID(c).Send(sel("new"))
}

// The menu bar is never seen, but its keys work: Command and Q, and Command and H.
func (s *macShell) menu() {
	item := func(title, action, key string) objc.ID {
		var a objc.SEL
		if action != "" {
			a = sel(action)
		}
		return class("NSMenuItem").Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"), str(title), a, str(key))
	}
	bar, own := class("NSMenu").Send(sel("new")), class("NSMenu").Send(sel("new"))
	quit := item("Quit Carrete", "carreteQuit:", "q")
	quit.Send(sel("setTarget:"), s.delegate)
	own.Send(sel("addItem:"), item("Hide Carrete", "hide:", "h"))
	own.Send(sel("addItem:"), quit)
	first := item("Carrete", "", "")
	first.Send(sel("setSubmenu:"), own)
	bar.Send(sel("addItem:"), first)
	s.nsApp.Send(sel("setMainMenu:"), bar)
}

// logTo sends what goes wrong, a crash included, to a file that Console shows: ~/Library/Logs/Carrete.log.
func logTo() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, "Library", "Logs")
	_ = os.MkdirAll(dir, 0o755)
	f, err := os.Create(filepath.Join(dir, "Carrete.log"))
	if err != nil {
		return
	}
	_ = unix.Dup2(int(f.Fd()), 2)
	v, _ := unix.Sysctl("kern.osproductversion")
	log.Println("Carrete", version, "macOS", v, runtime.GOARCH)
}

func init() { runtime.LockOSThread() } // the window belongs to the main thread

func main() {
	logTo()
	for _, f := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+f+".framework/"+f, purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			log.Panicln(err)
		}
	}
	videos[".mov"] = "video/quicktime" // the name that WebKit knows it by
	class("NSAutoreleasePool").Send(sel("new"))
	s := &macShell{}
	s.full.Store(true)
	s.nsApp = class("NSApplication").Send(sel("sharedApplication"))
	s.nsApp.Send(sel("setActivationPolicy:"), 0)
	s.delegate = s.newDelegate()
	s.app = newApp(os.Args[1:])
	s.app.shell = s
	url, err := s.app.serve()
	if err != nil {
		a := class("NSAlert").Send(sel("new"))
		a.Send(sel("setMessageText:"), str("No se pudo iniciar: "+err.Error()))
		a.Send(sel("runModal"))
		return
	}
	s.url = url
	// Keep the screen awake while open: NSActivityUserInitiated and NSActivityIdleDisplaySleepDisabled.
	class("NSProcessInfo").Send(sel("processInfo")).Send(sel("beginActivityWithOptions:reason:"), uint64(0x00FFFFFF|1<<40), str("Projecting")).Send(sel("retain"))
	s.menu()
	s.nsApp.Send(sel("setDelegate:"), s.delegate)
	s.nsApp.Send(sel("run"))
}

// keepCreationTime gives a new file the creation date of the one beside it that it will replace, and its
// Finder tags and comments.
func keepCreationTime(old os.FileInfo, p string) {
	from := filepath.Join(filepath.Dir(p), old.Name())
	if n, err := unix.Listxattr(from, nil); err == nil && n > 0 {
		names := make([]byte, n)
		n, _ = unix.Listxattr(from, names)
		for _, name := range splitNames(names[:max(n, 0)]) {
			size, err := unix.Getxattr(from, name, nil)
			if err != nil {
				continue
			}
			value := make([]byte, size)
			if size, err = unix.Getxattr(from, name, value); err == nil {
				_ = unix.Setxattr(p, name, value[:size], 0)
			}
		}
	}
	st, ok := old.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	t := binary.NativeEndian.AppendUint64(nil, uint64(st.Birthtimespec.Sec))
	t = binary.NativeEndian.AppendUint64(t, uint64(st.Birthtimespec.Nsec))
	_ = unix.Setattrlist(p, &unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: unix.ATTR_CMN_CRTIME}, t, 0)
}

func splitNames(b []byte) (names []string) {
	for from, i := 0, 0; i < len(b); i++ {
		if b[i] == 0 {
			names = append(names, string(b[from:i]))
			from = i + 1
		}
	}
	return names
}
