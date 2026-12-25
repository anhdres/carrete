package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	enumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	monitorFromWindow   = user32.NewProc("MonitorFromWindow")
	setWindowLong       = user32.NewProc("SetWindowLongW")
	setWindowPos        = user32.NewProc("SetWindowPos")
	setForeground       = user32.NewProc("SetForegroundWindow")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	getWindowPlacement  = user32.NewProc("GetWindowPlacement")
	setWindowPlacement  = user32.NewProc("SetWindowPlacement")
	messageBox          = user32.NewProc("MessageBoxW")
	coCreateInstance    = ole32.NewProc("CoCreateInstance")
	coInitializeEx      = ole32.NewProc("CoInitializeEx")
	coUninitialize      = ole32.NewProc("CoUninitialize")
	coTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	createItem          = shell32.NewProc("SHCreateItemFromParsingName")
	setExecutionState   = kernel32.NewProc("SetThreadExecutionState")
)

type rect struct{ L, T, R, B int32 }
type monitor struct {
	h uintptr
	r rect
}

var (
	monMu   sync.Mutex
	monList []monitor
	monCB   = windows.NewCallback(func(h, dc uintptr, r *rect, p uintptr) uintptr {
		monList = append(monList, monitor{h, *r})
		return 1
	})
)

func monitors() []monitor {
	monMu.Lock()
	defer monMu.Unlock()
	monList = nil
	enumDisplayMonitors.Call(0, 0, monCB, 0)
	return append([]monitor{}, monList...)
}

type winShell struct {
	w    webview2.WebView // nil when running in the browser
	hwnd uintptr
	env  *comObject // what makes pages for windows
	menu frame      // the main window
	wall *wall      // the projection in a window of its own, if there is one (wall_windows.go)
	full atomic.Bool

	apart     bool      // the projection's window has a frame, and is not there to cover another screen
	wasWindow bool      // whether the menu was in a window before that
	wallTitle string    // of the window with a frame
	wallLast  placement // where that window was the last time
	quit      chan struct{}
	once      sync.Once
}

func (s *winShell) Monitors() int {
	if s.w == nil {
		return 0
	}
	return len(monitors())
}

// logTo sends what goes wrong to a file: %AppData%\Carrete\carrete.log.
func logTo() {
	p := filepath.Join(filepath.Dir(configPath()), "carrete.log")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	how := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(p); err == nil && i.Size() > logSize {
		how |= os.O_TRUNC
	}
	if f, err := os.OpenFile(p, how, 0o644); err == nil {
		log.SetOutput(f)
		log.Println("Carrete", version)
	}
}

func (s *winShell) Full() bool { return s.full.Load() }

func (s *winShell) Arrange(how, title string) {
	if s.w == nil {
		return
	}
	done := make(chan struct{})
	s.w.Dispatch(func() {
		defer close(done)
		s.wallTitle = title
		s.arrange(how)
		s.full.Store(!s.menu.windowed)
	})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func (s *winShell) arrange(how string) {
	ms := monitors()
	if len(ms) == 0 {
		return
	}
	at := monitorOf(s.hwnd, ms)
	next := ms[(at+1)%len(ms)]
	switch how {
	case "window":
		s.menu.window(middle(ms[at]))
	case "full":
		s.menu.cover(ms[at].r)
	case "whole":
		if s.wall == nil {
			s.menu.cover(next.r)
		}
	case "apart":
		s.apart, s.wasWindow = true, s.menu.windowed
		if s.wall == nil {
			menu, _ := sideBySide(ms[at])
			s.menu.window(menu)
			break
		}
		s.wall.show(true, s.wallTitle)
		s.wall.window(middle(ms[monitorOf(s.wall.hwnd, ms)]))
		s.menu.window(middle(ms[at]))
	case "together":
		s.apart = false
		if !s.wasWindow {
			s.menu.cover(ms[at].r)
		}
	}
	if s.wall != nil && len(ms) > 1 {
		wall := monitorOf(s.wall.hwnd, ms)
		switch how {
		case "other":
			s.apart = false
			to := ms[wall]
			if wall == at {
				to = next
			}
			s.wall.cover(to.r)
			if !s.wasWindow {
				s.menu.cover(ms[at].r)
			}
		case "swap":
			s.wall.cover(ms[at].r)
			if s.menu.windowed {
				s.menu.move(middle(ms[wall]))
			} else {
				s.menu.cover(ms[wall].r)
			}
		case "next":
			for wall = (wall + 1) % len(ms); wall == at; {
				wall = (wall + 1) % len(ms)
			}
			s.wall.cover(ms[wall].r)
		}
	}
	if s.wall != nil && how == "wallfull" {
		if s.wall.windowed {
			s.wall.cover(ms[monitorOf(s.wall.hwnd, ms)].r)
		} else {
			s.wall.window(middle(ms[monitorOf(s.wall.hwnd, ms)]))
		}
		return // the keyboard stays there
	}
	setForeground.Call(s.hwnd)
}

// monitorOf returns the place in the list of the monitor a window is on.
func monitorOf(hwnd uintptr, ms []monitor) int {
	cur, _, _ := monitorFromWindow.Call(hwnd, 2)
	for i, m := range ms {
		if m.h == cur {
			return i
		}
	}
	return 0
}

// cover makes a window fill a monitor, without a border and without taking the keyboard.
func cover(hwnd uintptr, r rect) {
	style := int32(-16)
	setWindowLong.Call(hwnd, uintptr(style), 0x92000000) // WS_POPUP | WS_VISIBLE | WS_CLIPCHILDREN
	setWindowPos.Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x0020|0x0010|0x0004)
}

// fullscreen covers the monitor the main window is on.
func (s *winShell) fullscreen() {
	if ms := monitors(); len(ms) > 0 {
		s.menu.cover(ms[monitorOf(s.hwnd, ms)].r)
	}
}

// frame is a window that covers a monitor or, if windowed, has a title bar and a border.
type frame struct {
	hwnd     uintptr
	windowed bool
	last     placement // where it was when it last had a border
}

// placement is a WINDOWPLACEMENT.
type placement struct {
	size, flags, show      uint32
	minX, minY, maxX, maxY int32
	normal                 rect
}

func (f *frame) placed() placement {
	p := placement{size: uint32(unsafe.Sizeof(placement{}))}
	if ok, _, _ := getWindowPlacement.Call(f.hwnd, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return placement{}
	}
	if p.show == 2 { // minimized
		p.show = 1
	}
	return p
}

func (f *frame) cover(r rect) {
	if f.windowed {
		f.last, f.windowed = f.placed(), false
	}
	cover(f.hwnd, r)
}

// window gives it a border, and takes it to where it was the last time or else to r.
func (f *frame) window(r rect) {
	if f.windowed {
		return
	}
	f.windowed = true
	style, look := int32(-16), uintptr(0x02CF0000) // WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN
	if visible, _, _ := isWindowVisible.Call(f.hwnd); visible != 0 {
		look |= 0x10000000
	}
	setWindowLong.Call(f.hwnd, uintptr(style), look)
	flags := uintptr(0x0020 | 0x0010 | 0x0004) // SWP_FRAMECHANGED | SWP_NOACTIVATE | SWP_NOZORDER
	if f.last.size != 0 {
		setWindowPlacement.Call(f.hwnd, uintptr(unsafe.Pointer(&f.last)))
		flags |= 0x0001 | 0x0002 // SWP_NOSIZE | SWP_NOMOVE
	}
	setWindowPos.Call(f.hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), flags)
}

// move takes a window with a border somewhere else.
func (f *frame) move(r rect) {
	f.windowed, f.last = false, placement{}
	f.window(r)
}

// scaled answers WM_DPICHANGED: the window came to a monitor of another scale, and is told its new size.
func (f *frame) scaled(lp uintptr) {
	if f.windowed {
		r := *(**rect)(unsafe.Pointer(&lp))
		setWindowPos.Call(f.hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x0010|0x0004)
	}
}

// workArea is what the taskbar leaves free.
func (m monitor) workArea() rect {
	info := struct {
		size       uint32
		full, work rect
		flags      uint32
	}{work: m.r}
	info.size = uint32(unsafe.Sizeof(info))
	getMonitorInfo.Call(m.h, uintptr(unsafe.Pointer(&info)))
	return info.work
}
func (b spot) in(r rect) rect {
	return rect{r.L + int32(b.x), r.T + int32(b.y), r.L + int32(b.x+b.w), r.T + int32(b.y+b.h)}
}
func middle(m monitor) rect {
	r := m.workArea()
	return middleSpot(float64(r.R-r.L), float64(r.B-r.T)).in(r)
}
func sideBySide(m monitor) (menu, wall rect) {
	r := m.workArea()
	a, b := apartSpots(float64(r.R-r.L), float64(r.B-r.T))
	return a.in(r), b.in(r)
}

func (s *winShell) OpenPage(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func (s *winShell) Quit() {
	s.once.Do(func() {
		if s.w != nil {
			s.w.Dispatch(s.w.Terminate)
		} else {
			time.AfterFunc(300*time.Millisecond, func() { close(s.quit) })
		}
	})
}

type comObject struct{ vtbl *[64]uintptr }

func (o *comObject) call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}
func failed(hr uintptr) bool { return int32(hr) < 0 }

// PickFolder shows the standard Windows folder dialog.
func (s *winShell) PickFolder(start, title string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := coInitializeEx.Call(0, 2|4); !failed(hr) {
		defer coUninitialize.Call()
	}
	clsid := windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iid := windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidItem := windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
	var d *comObject
	if hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&d))); failed(hr) {
		return "", fmt.Errorf("error 0x%X", uint32(hr))
	}
	defer d.call(2) // Release
	var opts uint32
	d.call(10, uintptr(unsafe.Pointer(&opts)))
	d.call(9, uintptr(opts|0x20|0x40)) // FOS_PICKFOLDERS | FOS_FORCEFILESYSTEM
	caption, _ := windows.UTF16PtrFromString(title)
	d.call(17, uintptr(unsafe.Pointer(caption)))
	if start != "" {
		p, _ := windows.UTF16PtrFromString(start)
		var item *comObject
		if hr, _, _ := createItem.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&item))); !failed(hr) && item != nil {
			d.call(12, uintptr(unsafe.Pointer(item))) // SetFolder
			item.call(2)
		}
	}
	if hr := d.call(3, s.hwnd); failed(hr) { // Show
		if uint32(hr) == 0x800704C7 { // cancelled
			return "", nil
		}
		return "", fmt.Errorf("error 0x%X", uint32(hr))
	}
	var item *comObject
	if hr := d.call(20, uintptr(unsafe.Pointer(&item))); failed(hr) {
		return "", fmt.Errorf("error 0x%X", uint32(hr))
	}
	defer item.call(2)
	var name *uint16
	if hr := item.call(5, 0x80058000, uintptr(unsafe.Pointer(&name))); failed(hr) { // SIGDN_FILESYSPATH
		return "", fmt.Errorf("error 0x%X", uint32(hr))
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name), nil
}

func alert(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("Carrete")
	messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x30)
}

func main() {
	runtime.LockOSThread()
	logTo()
	a := newApp(os.Args[1:])
	s := &winShell{quit: make(chan struct{})}
	s.full.Store(true)
	a.shell = s
	url, err := a.serve()
	if err != nil {
		alert("No se pudo iniciar: " + err.Error())
		return
	}
	setExecutionState.Call(0x80000003) // keep the screen awake while open

	if v, err := webviewloader.GetInstalledVersion(); err == nil && v != "" {
		log.Println("WebView2", v, "screens", monitors())
		os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "0xFF000000")
		os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required --disable-backgrounding-occluded-windows --disable-renderer-backgrounding")
		s.w = webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus:     true,
			DataPath:      filepath.Join(filepath.Dir(configPath()), "webview"),
			WindowOptions: webview2.WindowOptions{Title: "Carrete", Width: 960, Height: 600, IconId: 1, Center: true},
		})
	}
	if s.w != nil {
		s.hwnd = uintptr(s.w.Window())
		s.menu.hwnd = s.hwnd
		s.fullscreen()
		setForeground.Call(s.hwnd)
		s.listen()
		s.w.Navigate(url)
		s.w.Run()
		a.cast.stop()
		return
	}

	// No WebView2 on this computer: use Edge or the default browser instead.
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(env), `Microsoft\Edge\Application\msedge.exe`)
		if _, err := os.Stat(edge); err == nil && exec.Command(edge, "--app="+url, "--start-fullscreen").Start() == nil {
			s.wait(a)
			return
		}
	}
	if err := s.OpenPage(url); err != nil {
		alert("No se pudo abrir la ventana: " + err.Error())
		return
	}
	s.wait(a)
}

// wait returns when the user quits, or when the browser window has been closed for a while.
func (s *winShell) wait(a *app) {
	for {
		select {
		case <-s.quit:
			return
		case <-time.After(20 * time.Second):
			a.mu.Lock()
			idle := time.Since(a.lastSeen)
			a.mu.Unlock()
			if idle > 4*time.Minute {
				return
			}
		}
	}
}

// keepCreationTime gives a new file the creation date of the one it will replace.
func keepCreationTime(old os.FileInfo, p string) {
	d, ok := old.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return
	}
	f, err := os.OpenFile(p, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()
	_ = syscall.SetFileTime(syscall.Handle(f.Fd()), &d.CreationTime, nil, &d.LastWriteTime)
}
