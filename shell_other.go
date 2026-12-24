//go:build !windows && !darwin

package main

import (
	"fmt"
	"net/netip"
	"os"
)

// Development only: serves the app so it can be opened in a browser.
type devShell struct{ quit chan struct{} }

func (devShell) PickFolder(string, string) (string, error) {
	if d := os.Getenv("CARRETE_PICK"); d != "" {
		return d, nil
	}
	return "", errUnsupported
}
func (devShell) Monitors() int { return 1 }
func (devShell) NextMonitor()  {}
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
	s := devShell{make(chan struct{})}
	a.shell = s
	url, err := a.serve()
	if err != nil {
		panic(err)
	}
	fmt.Println(url)
	<-s.quit
}

func keepCreationTime(os.FileInfo, string) {}
