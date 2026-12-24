package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// tv is a Chromecast, or a television or projector with one inside.
type tv struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"`
	addr  netip.AddrPort
}

const castService = "_googlecast._tcp.local."

// findTVs asks the local network which televisions there are. Some networks and firewalls lose the
// question, so if nobody answers it knocks on the door of each neighbour.
func findTVs() []tv {
	list := askTVs(2200 * time.Millisecond)
	if len(list) == 0 {
		list = knockTVs()
	}
	sort.Slice(list, func(i, j int) bool { return naturalLess(list[i].Name, list[j].Name) })
	return list
}

type network struct {
	card net.Interface
	addr netip.Addr
}

// atHome tells the addresses of a home or an office from those of the Internet.
var atHome = netip.Addr.IsPrivate

// networks are the ones this computer is in, by cable or Wi-Fi.
func networks() []network {
	var list []network
	cards, _ := net.Interfaces()
	for _, c := range cards {
		if c.Flags&net.FlagUp == 0 || c.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := c.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && atHome(p.Addr()) {
				list = append(list, network{c, p.Addr()})
			}
		}
	}
	return list
}

// askTVs sends a multicast DNS question from an ordinary port. The answers come back to that port, so
// the firewall sees them as replies and has nothing to ask the person.
func askTVs(wait time.Duration) []tv {
	name := dnsmessage.MustNewName(castService)
	q := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | 1<<15}}}
	question, err := q.Pack()
	if err != nil {
		return nil
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		found = map[string]tv{}
	)
	until := time.Now().Add(wait)
	for _, n := range networks() {
		wg.Go(func() {
			c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.addr.AsSlice()})
			if err != nil {
				return
			}
			defer c.Close()
			_ = ipv4.NewPacketConn(c).SetMulticastInterface(&n.card)
			_ = c.SetReadDeadline(until)
			ask := func() { _, _ = c.WriteToUDP(question, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}) }
			ask()
			for _, d := range []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond} {
				defer time.AfterFunc(d, ask).Stop()
			}
			b := make([]byte, 9000)
			for {
				size, from, err := c.ReadFromUDPAddrPort(b)
				if err != nil {
					if ne, ok := err.(net.Error); ok && ne.Timeout() {
						return
					}
					if time.Now().After(until) {
						return
					}
					time.Sleep(20 * time.Millisecond) // Windows reports here that a neighbour refused a packet
					continue
				}
				for _, t := range readAnswer(b[:size], from.Addr().Unmap()) {
					mu.Lock()
					found[t.ID] = t
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return values(found)
}

func values(m map[string]tv) []tv {
	list := []tv{}
	for _, t := range m {
		list = append(list, t)
	}
	return list
}

// readAnswer finds the televisions in a DNS answer. Speakers, which have no picture, are left out.
func readAnswer(b []byte, from netip.Addr) []tv {
	var m dnsmessage.Message
	if m.Unpack(b) != nil || !m.Response {
		return nil
	}
	type entry struct {
		text   map[string]string
		port   uint16
		target string
	}
	entries, hosts := map[string]*entry{}, map[string]netip.Addr{}
	at := func(n dnsmessage.Name) *entry {
		k := strings.ToLower(n.String())
		if !strings.HasSuffix(k, "."+castService) {
			return &entry{}
		}
		if entries[k] == nil {
			entries[k] = &entry{}
		}
		return entries[k]
	}
	for _, r := range append(append(m.Answers, m.Authorities...), m.Additionals...) {
		switch body := r.Body.(type) {
		case *dnsmessage.SRVResource:
			e := at(r.Header.Name)
			e.port, e.target = body.Port, strings.ToLower(body.Target.String())
		case *dnsmessage.TXTResource:
			e := at(r.Header.Name)
			e.text = map[string]string{}
			for _, s := range body.TXT {
				if k, v, ok := strings.Cut(s, "="); ok {
					e.text[strings.ToLower(k)] = v
				}
			}
		case *dnsmessage.AResource:
			hosts[strings.ToLower(r.Header.Name.String())] = netip.AddrFrom4(body.A)
		}
	}
	var list []tv
	for k, e := range entries {
		if e.port == 0 || e.text == nil {
			continue
		}
		if ca, err := strconv.Atoi(e.text["ca"]); err == nil && ca&1 == 0 { // the first bit is "has a picture"
			continue
		}
		ip, ok := hosts[e.target]
		if !ok {
			ip = from
		}
		t := tv{ID: e.text["id"], Name: e.text["fn"], Model: e.text["md"], addr: netip.AddrPortFrom(ip, e.port)}
		if t.ID == "" {
			t.ID = k
		}
		if t.Name == "" {
			t.Name = strings.TrimSuffix(k, "."+castService)
		}
		list = append(list, t)
	}
	return list
}

const castPort = 8009

// knockTVs tries the address of each possible neighbour, in the 254 nearest ones.
func knockTVs() []tv {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		found = map[string]tv{}
		seen  = map[netip.Addr]bool{}
		turns = make(chan bool, 128)
	)
	for _, n := range networks() {
		b := n.addr.As4()
		for last := 1; last < 255; last++ {
			b[3] = byte(last)
			ip := netip.AddrFrom4(b)
			if ip == n.addr || seen[ip] {
				continue
			}
			seen[ip] = true
			wg.Go(func() {
				turns <- true
				defer func() { <-turns }()
				d := net.Dialer{Timeout: 900 * time.Millisecond}
				at := netip.AddrPortFrom(ip, castPort)
				c, err := d.DialContext(ctx, "tcp4", at.String())
				if err != nil {
					return
				}
				c.Close()
				t, ok := introduce(ctx, "http://"+netip.AddrPortFrom(ip, 8008).String(), at)
				if ok {
					mu.Lock()
					found[t.ID] = t
					mu.Unlock()
				}
			})
		}
	}
	wg.Wait()
	return values(found)
}

// introduce asks a device for its name. One that will not say goes by its address.
func introduce(ctx context.Context, url string, at netip.AddrPort) (tv, bool) {
	t := tv{ID: at.Addr().String(), Name: fmt.Sprintf("Chromecast (%s)", at.Addr()), addr: at}
	r, err := http.NewRequestWithContext(ctx, "GET", url+"/setup/eureka_info?params=name,device_info,ssdp_udn", nil)
	if err != nil {
		return t, true
	}
	res, err := (&http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(r)
	if err != nil {
		return t, true
	}
	defer res.Body.Close()
	var info struct {
		Name   string
		Device struct {
			Model string `json:"model_name"`
			Can   struct {
				Display *bool `json:"display_supported"`
			} `json:"capabilities"`
		} `json:"device_info"`
	}
	if json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&info) != nil {
		return t, true
	}
	if info.Name != "" {
		t.Name = info.Name
	}
	t.Model = info.Device.Model
	return t, info.Device.Can.Display == nil || *info.Device.Can.Display
}
