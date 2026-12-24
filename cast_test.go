package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestCastMessage(t *testing.T) {
	m := castMessage{"sender-1", "receiver-0", nsReceiver, `{"name":"` + string(bytes.Repeat([]byte("ñ"), 300)) + `"}`}
	got, err := readCastMessage(bytes.NewReader(m.encode()))
	if err != nil || got != m {
		t.Fatalf("got %v, %v", got, err)
	}
	b := m.encode()
	binary.BigEndian.PutUint32(b, uint32(len(b)-14))
	if _, err := readCastMessage(bytes.NewReader(b)); err == nil {
		t.Error("a message cut short was taken")
	}
}

// Packets that are lost go again, and those that arrived do not.
func TestCastStream(t *testing.T) {
	s := newStream(1, 96, 90000, [16]byte{1}, [16]byte{2})
	s.theirs = 2
	now := time.Now()
	if s.add([]byte("part"), false, now, 1) {
		t.Fatal("it began without a whole picture")
	}
	picture := bytes.Repeat([]byte("slide"), 700)
	if !s.add(picture, true, now, 1) {
		t.Fatal("the picture was refused")
	}
	var got []byte
	var sent int
	for {
		p, _ := s.choose(now, castDelay)
		if p == nil {
			break
		}
		got = append(got, p[rtpHeader:]...)
		sent++
	}
	if sent != 3 || !bytes.Equal(s.crypt(0, got), picture) {
		t.Fatalf("%d packets, and the picture is not the same", sent)
	}

	feedback := func(done byte, losses ...byte) []byte {
		b := []byte{0x80 | 15, 206, 0, 0, 0, 0, 0, 2, 0, 0, 0, 1, 'C', 'A', 'S', 'T', done, byte(len(losses) / 4), 1, 44}
		b = append(b, losses...)
		binary.BigEndian.PutUint16(b[2:], uint16(len(b)/4-1))
		return b
	}
	now = now.Add(20 * time.Millisecond)
	s.hear(feedback(255, 0, 0, 1, 0), now, func(t time.Time) time.Time { return t }) // frame 0 lacks its packet 1
	p, _ := s.choose(now, castDelay)
	if p == nil || binary.BigEndian.Uint16(p[14:]) != 1 {
		t.Fatalf("the lost packet did not go again: %x", p)
	}
	if p, _ := s.choose(now, castDelay); p != nil {
		t.Error("another packet went again")
	}
	s.hear(feedback(0), now, func(t time.Time) time.Time { return t })
	if len(s.frames) != 0 || s.checkpoint != 0 {
		t.Error("the picture arrived and is still kept")
	}
}

func TestFindTVs(t *testing.T) {
	name := dnsmessage.MustNewName
	device := func(id, called, can string) []dnsmessage.Resource {
		n := name(id + "." + castService)
		h := func(n dnsmessage.Name) dnsmessage.ResourceHeader {
			return dnsmessage.ResourceHeader{Name: n, Class: dnsmessage.ClassINET}
		}
		return []dnsmessage.Resource{
			{Header: h(n), Body: &dnsmessage.SRVResource{Port: 8009, Target: name(id + ".local.")}},
			{Header: h(n), Body: &dnsmessage.TXTResource{TXT: []string{"id=" + id, "fn=" + called, "ca=" + can}}},
			{Header: h(name(id + ".local.")), Body: &dnsmessage.AResource{A: [4]byte{192, 168, 0, 7}}},
		}
	}
	m := dnsmessage.Message{Header: dnsmessage.Header{Response: true}, Answers: append(device("a", "Televisor del living", "201221"), device("b", "Parlante", "199172")...)}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	list := readAnswer(b, netip.MustParseAddr("192.168.0.9"))
	if len(list) != 1 || list[0].Name != "Televisor del living" || list[0].addr.String() != "192.168.0.7:8009" {
		t.Errorf("found %+v", list)
	}
}

func TestIntroduce(t *testing.T) {
	answer := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(answer)) }))
	defer s.Close()
	at := netip.MustParseAddrPort("192.168.0.7:8009")
	for _, c := range []struct {
		answer, name string
		ok           bool
	}{
		{`{"name":"Living","device_info":{"model_name":"Chromecast","capabilities":{"display_supported":true}}}`, "Living", true},
		{`{"name":"Parlante","device_info":{"capabilities":{"display_supported":false}}}`, "Parlante", false},
		{`nothing`, "Chromecast (192.168.0.7)", true},
	} {
		answer = c.answer
		if got, ok := introduce(context.Background(), s.URL, at); got.Name != c.name || ok != c.ok {
			t.Errorf("%s: got %q, %v", c.answer, got.Name, ok)
		}
	}
}
