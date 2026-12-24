package main

// The Mac's window: WebKit on a borderless window that covers a screen. It is written against the system's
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
	window   objc.ID
	web      objc.ID
	delegate objc.ID
	wall     objc.ID // the window with the projection on another screen, if there is one, and its page
	wallWeb  objc.ID
	url      string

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

func (s *macShell) Arrange(how string) { s.onMain(func() { s.arrange(how) }) }

func (s *macShell) arrange(how string) {
	all := screens()
	if len(all) < 2 {
		return
	}
	at := screenOf(s.window, all)
	if s.wall == 0 {
		if how == "whole" {
			cover(s.window, s.web, all[(at+1)%len(all)])
		}
		return
	}
	wall := screenOf(s.wall, all)
	switch how {
	case "swap":
		cover(s.wall, s.wallWeb, all[at])
		cover(s.window, s.web, all[wall])
	case "next":
		for wall = (wall + 1) % len(all); wall == at; {
			wall = (wall + 1) % len(all)
		}
		cover(s.wall, s.wallWeb, all[wall])
	}
	s.focus()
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

// cover makes a window and its page fill a screen.
func cover(window, web, screen objc.ID) {
	r := objc.Send[rect](screen, sel("frame"))
	window.Send(sel("setFrame:display:"), r, true)
	// On a laptop with a notch the page starts below it.
	top := objc.Send[insets](screen, sel("safeAreaInsets")).Top
	web.Send(sel("setFrame:"), rect{Size: size{W: r.Size.W, H: r.Size.H - top}})
}

// stay makes the windows fill the screens they are on, when these change.
func (s *macShell) stay() {
	all := screens()
	if len(all) == 0 || s.window == 0 {
		return
	}
	cover(s.window, s.web, all[screenOf(s.window, all)])
	if s.wall != 0 && len(all) > 1 {
		cover(s.wall, s.wallWeb, all[screenOf(s.wall, all)])
	}
}

// openWall answers the page that opens a window (web/wall.js): it gets one that covers another screen.
func (s *macShell) openWall(conf objc.ID) objc.ID {
	all := screens()
	if len(all) < 2 || s.wall != 0 {
		return 0
	}
	sc := all[(screenOf(s.window, all)+1)%len(all)]
	r := objc.Send[rect](sc, sel("frame"))
	s.wall = s.newWindow(r)
	s.wallWeb = s.newPage(rect{Size: r.Size}, conf)
	s.wall.Send(sel("contentView")).Send(sel("addSubview:"), s.wallWeb)
	cover(s.wall, s.wallWeb, sc)
	s.wall.Send(sel("orderFront:"), objc.ID(0))
	s.focus()
	return s.wallWeb
}

func (s *macShell) closeWall() {
	if s.wall == 0 {
		return
	}
	window, web := s.wall, s.wallWeb
	s.wall, s.wallWeb = 0, 0
	web.Send(sel("removeFromSuperview"))
	web.Send(sel("release"))
	window.Send(sel("close"))
	window.Send(sel("release"))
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

func (s *macShell) focus() {
	s.window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	s.window.Send(sel("makeFirstResponder:"), s.web)
}

func (s *macShell) load() {
	s.closeWall()
	u := class("NSURL").Send(sel("URLWithString:"), str(s.url))
	s.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), u))
}

var windowClass objc.Class

func (s *macShell) newWindow(r rect) objc.ID {
	w := objc.ID(windowClass).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), r, uint(0), uint(2), false) // borderless, buffered
	w.Send(sel("setReleasedWhenClosed:"), false)
	w.Send(sel("setTitle:"), str("Carrete"))
	w.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("blackColor")))
	return w
}

func (s *macShell) newPage(r rect, conf objc.ID) objc.ID {
	web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), r, conf)
	if objc.Send[bool](web, sel("respondsToSelector:"), sel("_setDrawsBackground:")) { // black, not white, until the page is there
		web.Send(sel("setValue:forKey:"), class("NSNumber").Send(sel("numberWithBool:"), false), str("drawsBackground"))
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
	s.nsApp.Send(sel("setPresentationOptions:"), uint(1<<1|1<<3)) // no Dock, no menu bar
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
			if web == s.wallWeb {
				s.closeWall()
			}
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
