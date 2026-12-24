package main

// The second window, with the projection on another screen. The page opens it as any page opens a window
// (web/wall.js), and here it gets one that covers a screen, instead of the browser's own.

import (
	"log"
	"reflect"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	callWindowProc   = user32.NewProc("CallWindowProcW")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	registerClass    = user32.NewProc("RegisterClassExW")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	showWindow       = user32.NewProc("ShowWindow")
	getClientRect    = user32.NewProc("GetClientRect")
	getStockObject   = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject")
)

type wall struct {
	hwnd       uintptr
	controller *comObject
}

// Places in the tables of functions of WebView2.h.
const (
	comAddRef  = 1
	comRelease = 2

	webGetSettings       = 3 // ICoreWebView2
	webOnNewWindow       = 44
	webOnCloseRequested  = 59
	settingsStatusBar    = 10 // ICoreWebView2Settings
	settingsDevTools     = 12
	settingsContextMenus = 14
	envCreateController  = 3 // ICoreWebView2Environment
	controllerBounds     = 6 // ICoreWebView2Controller
	controllerMoved      = 23
	controllerClose      = 24
	controllerGetWebView = 25
	requestPutNewWindow  = 4 // ICoreWebView2NewWindowRequestedEventArgs
	requestPutHandled    = 6
	requestGetDeferral   = 9
	deferralComplete     = 3 // ICoreWebView2Deferral
	wmSize               = 0x05
	wmMove               = 0x03
	wmClose              = 0x10
	wmMouseActivate      = 0x21
	wmDisplayChange      = 0x7E
	maNoActivate         = 3
)

// comHandler is an object of ours that WebView2 calls: the two arguments depend on the event.
type comHandler struct {
	table *[4]uintptr
	f     func(a, b uintptr)
}

var (
	handlerTable = [4]uintptr{
		windows.NewCallback(func(this *comHandler, id *windows.GUID, out *uintptr) uintptr {
			if id.Data1 == 0 && id.Data2 == 0 && id.Data3 == 0 && id.Data4 == [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46} { // IUnknown
				*out = uintptr(unsafe.Pointer(this))
				return 0
			}
			*out = 0
			return 0x80004002 // E_NOINTERFACE
		}),
		windows.NewCallback(func(*comHandler) uintptr { return 1 }),
		windows.NewCallback(func(*comHandler) uintptr { return 1 }),
		windows.NewCallback(func(this *comHandler, a, b uintptr) uintptr { this.f(a, b); return 0 }),
	}
	handlers = map[*comHandler]bool{} // WebView2 holds them, but Go does not know
)

func newHandler(f func(a, b uintptr)) *comHandler {
	h := &comHandler{&handlerTable, f}
	handlers[h] = true
	return h
}
func (h *comHandler) ptr() uintptr { return uintptr(unsafe.Pointer(h)) }

// object turns an argument of a callback into something to call.
func object(p uintptr) *comObject { return *(**comObject)(unsafe.Pointer(&p)) }

// chromium is what the window's library keeps to itself.
func (s *winShell) chromium() *edge.Chromium {
	f := reflect.ValueOf(s.w).Elem().FieldByName("browser")
	return (*edge.Chromium)(f.Elem().UnsafePointer())
}

// listen takes care of what the library does not: the second window, and the keys that close the program.
func (s *winShell) listen() {
	var web *comObject
	inner := s.chromium()
	s.env = (*comObject)(unsafe.Pointer(inner.Environment()))
	c := (*comObject)(unsafe.Pointer(inner.GetController()))
	if failed(c.call(controllerGetWebView, uintptr(unsafe.Pointer(&web)))) || web == nil {
		log.Println("no page to listen to")
		return
	}
	var token int64
	web.call(webOnNewWindow, newHandler(func(_, args uintptr) { s.openWall(object(args)) }).ptr(), uintptr(unsafe.Pointer(&token)))

	var before uintptr
	proc := int32(-4) // GWLP_WNDPROC
	before, _, _ = setWindowLongPtr.Call(s.hwnd, uintptr(proc), windows.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmClose: // Alt and F4: the page fades to black and then quits, unless it is stuck
			s.w.Eval("quit()")
			time.AfterFunc(2*time.Second, s.Quit)
			return 0
		case wmDisplayChange:
			s.w.Dispatch(s.fullscreen)
		}
		r, _, _ := callWindowProc.Call(before, hwnd, msg, wp, lp)
		return r
	}))
}

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	extraClass, extraWindow            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	iconSmall                          uintptr
}

var wallClass *uint16

func (s *winShell) newWallWindow(r rect) uintptr {
	if wallClass == nil {
		wallClass, _ = windows.UTF16PtrFromString("CarreteWall")
		black, _, _ := getStockObject.Call(4)
		c := windowClass{name: wallClass, background: black, proc: windows.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
			if w := s.wall; w != nil && w.hwnd == hwnd && w.controller != nil {
				switch msg {
				case wmSize:
					w.fill()
				case wmMove:
					w.controller.call(controllerMoved)
				case wmDisplayChange:
					s.w.Dispatch(func() {
						if ms := monitors(); s.wall == w && len(ms) > 1 {
							cover(hwnd, ms[monitorOf(hwnd, ms)].r)
						}
					})
				case wmClose:
					s.w.Dispatch(func() { s.closeWall(w) })
					return 0
				}
			}
			if msg == wmMouseActivate { // the keyboard stays with the menu
				return maNoActivate
			}
			v, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
			return v
		})}
		c.size = uint32(unsafe.Sizeof(c))
		registerClass.Call(uintptr(unsafe.Pointer(&c)))
	}
	title, _ := windows.UTF16PtrFromString("Carrete")
	hwnd, _, _ := createWindow.Call(0x08000000, // WS_EX_NOACTIVATE
		uintptr(unsafe.Pointer(wallClass)), uintptr(unsafe.Pointer(title)), 0x82000000, // WS_POPUP | WS_CLIPCHILDREN
		uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, 0, 0)
	return hwnd
}

func (w *wall) fill() {
	var r rect
	getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	w.controller.call(controllerBounds, uintptr(unsafe.Pointer(&r)))
}

// openWall answers the page that opens a window. The page waits until the window is ready.
func (s *winShell) openWall(args *comObject) {
	args.call(requestPutHandled, 1)
	ms := monitors()
	if len(ms) < 2 || s.wall != nil {
		return
	}
	w := &wall{hwnd: s.newWallWindow(ms[(monitorOf(s.hwnd, ms)+1)%len(ms)].r)}
	if w.hwnd == 0 {
		log.Println("no window for the other screen")
		return
	}
	s.wall = w
	var deferral *comObject
	args.call(comAddRef)
	args.call(requestGetDeferral, uintptr(unsafe.Pointer(&deferral)))
	done := func() {
		if deferral != nil {
			deferral.call(deferralComplete)
			deferral.call(comRelease)
		}
		args.call(comRelease)
	}
	hr := s.env.call(envCreateController, w.hwnd, newHandler(func(hr, controller uintptr) {
		defer done()
		if failed(hr) || controller == 0 {
			log.Printf("no page for the other screen: %x", uint32(hr))
			s.closeWall(w)
			return
		}
		w.controller = object(controller)
		w.controller.call(comAddRef)
		w.fill()
		var web, settings *comObject
		w.controller.call(controllerGetWebView, uintptr(unsafe.Pointer(&web)))
		if web.call(webGetSettings, uintptr(unsafe.Pointer(&settings))); settings != nil {
			for _, what := range []int{settingsStatusBar, settingsDevTools, settingsContextMenus} {
				settings.call(what, 0)
			}
			settings.call(comRelease)
		}
		var token int64
		web.call(webOnCloseRequested, newHandler(func(_, _ uintptr) {
			s.w.Dispatch(func() { s.closeWall(w) }) // not from inside its own event
		}).ptr(), uintptr(unsafe.Pointer(&token)))
		args.call(requestPutNewWindow, uintptr(unsafe.Pointer(web)))
		web.call(comRelease)
		showWindow.Call(w.hwnd, 4) // without taking the keyboard
		setForeground.Call(s.hwnd)
	}).ptr())
	if failed(hr) {
		log.Printf("no page for the other screen: %x", uint32(hr))
		s.closeWall(w)
		done()
	}
}

func (s *winShell) closeWall(w *wall) {
	if s.wall != w {
		return
	}
	s.wall = nil
	if w.controller != nil {
		w.controller.call(controllerClose)
		w.controller.call(comRelease)
	}
	destroyWindow.Call(w.hwnd)
	setForeground.Call(s.hwnd)
}
