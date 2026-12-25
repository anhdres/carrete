//go:build !windows && !darwin

package main

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
)

// Development only: serves the app so it can be opened in a browser.
type devShell struct {
	quit      chan struct{}
	windowed  *bool
	wasWindow *bool
}

func (devShell) PickFolder(string, string) (string, error) {
	if d := os.Getenv("CARRETE_PICK"); d != "" {
		return d, nil
	}
	return "", errUnsupported
}
func (devShell) Monitors() int {
	n, _ := strconv.Atoi(os.Getenv("CARRETE_SCREENS")) // to try the button for a second screen; the browser opens a window
	return max(n, 1)
}
func (s devShell) Full() bool { return !*s.windowed }
func (s devShell) Arrange(how, title string) { // the browser's window stays as it is
	fmt.Println("arrange", how, title)
	switch how {
	case "window":
		*s.windowed = true
	case "full":
		*s.windowed = false
	case "apart":
		*s.wasWindow, *s.windowed = *s.windowed, true
	case "together", "other":
		*s.windowed = *s.wasWindow
	}
}
func (devShell) Wall(wake bool) int {
	fmt.Println("wall", wake)
	n, err := strconv.Atoi(os.Getenv("CARRETE_WALL"))
	if err != nil {
		return -1
	}
	return n
}
func (devShell) OpenPage(url string) error {
	fmt.Println("open", url)
	return nil
}
func (s devShell) Quit() { close(s.quit) }

func main() {
	if os.Getenv("CARRETE_ANY_NETWORK") != "" { // looks for televisions also where addresses are public, as in a container
		atHome = func(netip.Addr) bool { return true }
	}
	a := newApp(os.Args[1:])
	s := devShell{make(chan struct{}), new(bool), new(bool)}
	a.shell = s
	url, err := a.serve()
	if err != nil {
		panic(err)
	}
	fmt.Println(url)
	<-s.quit
}

func keepCreationTime(os.FileInfo, string) {}
