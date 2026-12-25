package main

// The second window, with the projection on another screen or in a window with a frame. The page opens it as any page
// opens a window (web/wall.js), and here it gets one of ours, instead of the browser's own.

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
	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	getPixel         = gdi32.NewProc("GetPixel")
	getDC            = user32.NewProc("GetDC")
	releaseDC        = user32.NewProc("ReleaseDC")
	getWindowRect    = user32.NewProc("GetWindowRect")
	isWindowVisible  = user32.NewProc("IsWindowVisible")
	getStockObject   = gdi32.NewProc("GetStockObject")
	getClassLongPtr  = user32.NewProc("GetClassLongPtrW")
	setWindowText    = user32.NewProc("SetWindowTextW")
	getAncestor      = user32.NewProc("GetAncestor")
	windowFromPoint  = user32.NewProc("WindowFromPoint")
	dwmapi           = windows.NewLazySystemDLL("dwmapi.dll")
	setAttribute     = dwmapi.NewProc("DwmSetWindowAttribute")
)

type wall struct {
	frame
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
	controllerPutVisible = 4 // ICoreWebView2Controller
	controllerBounds     = 6 // ICoreWebView2Controller
	controllerFocus      = 12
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
	wmSetFocus           = 0x07
	wmMouseActivate      = 0x21
	wmDisplayChange      = 0x7E
	wmTitleButtonDown    = 0xA1 // WM_NCLBUTTONDOWN
	wmExitSizeMove       = 0x232
	wmDPIChanged         = 0x2E0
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
			s.w.Dispatch(func() {
				if !s.menu.windowed {
					s.fullscreen()
				}
			})
		case wmDPIChanged:
			s.menu.scaled(lp)
			return 0
		case wmExitSizeMove: // while a window is dragged, what is dispatched has to wait for the next time
			s.w.Dispatch(func() {})
		}
		r, _, _ := callWindowProc.Call(before, hwnd, msg, wp, lp)
		if msg == wmTitleButtonDown { // the library takes the keyboard away from the page
			inner.Focus()
		}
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

func (s *winShell) newWallWindow(r rect) uintptr { // out of sight still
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
						if ms := monitors(); s.wall == w && !w.windowed && len(ms) > 0 {
							cover(hwnd, ms[monitorOf(hwnd, ms)].r)
						}
					})
				case wmSetFocus:
					w.controller.call(controllerFocus, 0)
					return 0
				case wmDPIChanged:
					w.scaled(lp)
					return 0
				case wmExitSizeMove:
					s.w.Dispatch(func() {})
				case wmClose: // the page puts out the lamp first, unless it is stuck
					s.w.Eval("endWall()")
					time.AfterFunc(3*time.Second, func() { s.w.Dispatch(func() { s.closeWall(w) }) })
					return 0
				}
			}
			if msg == wmMouseActivate && !s.apart { // the keyboard stays with the menu
				return maNoActivate
			}
			v, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
			return v
		})}
		c.icon, _, _ = getClassLongPtr.Call(s.hwnd, ^uintptr(13))      // GCLP_HICON
		c.iconSmall, _, _ = getClassLongPtr.Call(s.hwnd, ^uintptr(33)) // GCLP_HICONSM
		c.size = uint32(unsafe.Sizeof(c))
		registerClass.Call(uintptr(unsafe.Pointer(&c)))
	}
	title, _ := windows.UTF16PtrFromString("Carrete")
	hwnd, _, _ := createWindow.Call(0x08000000, // WS_EX_NOACTIVATE
		uintptr(unsafe.Pointer(wallClass)), uintptr(unsafe.Pointer(title)), 0x82000000, // WS_POPUP | WS_CLIPCHILDREN
		uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, 0, 0)
	dark := uint32(1)
	setAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	return hwnd
}

// show brings the window up without giving it the keyboard. With a frame it is listed like any other: in the taskbar,
// and among the ones that can be shared or recorded.
func (w *wall) show(framed bool, title string) {
	if framed {
		showWindow.Call(w.hwnd, 0)
		kind := int32(-20)                                    // GWL_EXSTYLE
		setWindowLong.Call(w.hwnd, uintptr(kind), 0x00040000) // WS_EX_APPWINDOW
		t, _ := windows.UTF16PtrFromString(title)
		setWindowText.Call(w.hwnd, uintptr(unsafe.Pointer(t)))
	}
	showWindow.Call(w.hwnd, 4)
}

func (w *wall) fill() {
	var r rect
	getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	w.controller.call(controllerBounds, uintptr(unsafe.Pointer(&r)))
}

// wake makes the page draw itself again, all over its window.
func (w *wall) wake() {
	if w.controller == nil {
		return
	}
	w.controller.call(controllerPutVisible, 0)
	w.fill()
	w.controller.call(controllerPutVisible, 1)
	w.controller.call(controllerMoved)
}

func (s *winShell) Wall(wake bool) int {
	if s.w == nil {
		return -1
	}
	seen := make(chan int, 1)
	s.w.Dispatch(func() {
		if s.wall == nil {
			seen <- -1
			return
		}
		if wake {
			s.wall.wake()
		}
		seen <- s.wall.brightness()
	})
	select {
	case n := <-seen:
		return n
	case <-time.After(3 * time.Second):
		return -1
	}
}

// brightness is that of the middle of the screen the window is on, as anyone sees it.
func (w *wall) brightness() int {
	var r rect
	getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return -1
	}
	defer releaseDC.Call(0, dc)
	sum, n := 0, 0
	for i := int32(3); i <= 7; i++ {
		for j := int32(3); j <= 7; j++ {
			x, y := r.L+(r.R-r.L)*i/10, r.T+(r.B-r.T)*j/10
			if w.windowed {
				there, _, _ := windowFromPoint.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
				if root, _, _ := getAncestor.Call(there, 2); root != w.hwnd { // another window is in front of it
					return -1
				}
			}
			c, _, _ := getPixel.Call(dc, uintptr(x), uintptr(y))
			if uint32(c) == 0xFFFFFFFF {
				continue
			}
			sum += int(max(c&255, c>>8&255, c>>16&255))
			n++
		}
	}
	visible, _, _ := isWindowVisible.Call(w.hwnd)
	log.Println("other screen", r, "visible", visible, "points", n, "sum", sum)
	if n == 0 {
		return -1
	}
	return sum / n
}

// openWall answers the page that opens a window. The page waits until the window is ready.
func (s *winShell) openWall(args *comObject) {
	args.call(requestPutHandled, 1)
	ms := monitors()
	if len(ms) == 0 || (len(ms) < 2 && !s.apart) || s.wall != nil {
		return
	}
	at := monitorOf(s.hwnd, ms)
	w := &wall{frame: frame{hwnd: s.newWallWindow(ms[(at+1)%len(ms)].r), last: s.wallLast}}
	if w.hwnd == 0 {
		log.Println("no window for the other screen")
		return
	}
	s.wall = w
	if s.apart {
		_, r := sideBySide(ms[at])
		w.window(r)
	}
	w.show(s.apart, s.wallTitle) // a page made in a hidden window may never draw
	var deferral *comObject
	args.call(comAddRef)
	args.call(requestGetDeferral, uintptr(unsafe.Pointer(&deferral)))
	done := func() {
		s.w.Dispatch(func() {
			if s.wall == w {
				w.wake()
			}
		})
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
	if w.windowed {
		s.wallLast = w.placed()
	} else {
		s.wallLast = w.last
	}
	if w.controller != nil {
		w.controller.call(controllerClose)
		w.controller.call(comRelease)
	}
	destroyWindow.Call(w.hwnd)
	setForeground.Call(s.hwnd)
}
