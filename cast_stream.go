package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"net"
	"sync"
	"time"
)

// This is the sending half of Cast Streaming, the protocol that Chrome uses to show a screen on a television:
// RTP packets with a header of their own, and RTCP answers that say which ones arrived. The names and
// numbers are those of Chromium's Open Screen library (cast/streaming/rtp_defines.h), where it is described.

const (
	maxPacket    = 1500 - 20 - 8 // what fits in an Ethernet frame
	rtpHeader    = 19
	maxPayload   = maxPacket - rtpHeader
	maxUnacked   = 120 // the television's answers carry 8 bits of the number of a frame
	burstEvery   = 10 * time.Millisecond
	burstPackets = 20
	reportEvery  = 500 * time.Millisecond
)

// sentFrame is one picture, or a hundredth of a second of sound, until the television says it has it.
type sentFrame struct {
	data   []byte // encrypted
	key    bool
	rtp    uint32
	at     time.Time // when it was captured
	added  time.Time
	needed []bool // packets still to be sent, or to be sent again
	sent   []time.Time
}

// stream is the picture or the sound.
type stream struct {
	ssrc, theirs uint32
	payload      byte
	rate         int64 // RTP ticks per second
	block        cipher.Block
	mask         [16]byte
	sequence     uint16
	frames       map[int64]*sentFrame
	next         int64 // number of the next frame
	checkpoint   int64 // the television has everything up to here
	known        int64 // the last frame it has shown to know about
	lastKey      int64
	lost         bool // it cannot go on without a whole picture
	last         *sentFrame
	nextReport   time.Time
	roundTrip    time.Duration
	packets      uint32
	octets       uint32
	resent       int
}

func newStream(ssrc uint32, payload byte, rate int64, key, mask [16]byte) *stream {
	b, _ := aes.NewCipher(key[:])
	var seq [2]byte
	_, _ = rand.Read(seq[:])
	return &stream{ssrc: ssrc, payload: payload, rate: rate, block: b, mask: mask, sequence: binary.BigEndian.Uint16(seq[:]),
		frames: map[int64]*sentFrame{}, checkpoint: -1, known: -1, lastKey: -1, lost: true}
}

// crypt encrypts or decrypts a frame.
func (s *stream) crypt(id int64, data []byte) []byte {
	iv := [16]byte{}
	binary.BigEndian.PutUint32(iv[8:], uint32(id))
	for i := range iv {
		iv[i] ^= s.mask[i]
	}
	out := make([]byte, len(data))
	cipher.NewCTR(s.block, iv[:]).XORKeyStream(out, data)
	return out
}

// add takes a frame in. It says no when the television is too far behind, or when the frame depends on one that was left out.
func (s *stream) add(data []byte, key bool, at time.Time, rtp uint32) bool {
	if s.next-s.checkpoint > maxUnacked {
		s.lost = true
		return false
	}
	if s.lost && !key {
		return false
	}
	if s.last != nil && (int32(rtp-s.last.rtp) <= 0 || !at.After(s.last.at)) {
		return true // two at the same moment: the television would not take the second one
	}
	n := max(1, (len(data)+maxPayload-1)/maxPayload)
	f := &sentFrame{data: s.crypt(s.next, data), key: key, rtp: rtp, at: at, added: time.Now(), needed: make([]bool, n), sent: make([]time.Time, n)}
	for i := range f.needed {
		f.needed[i] = true
	}
	if key {
		s.lastKey, s.lost = s.next, false
	}
	s.frames[s.next], s.last = f, f
	s.next++
	if s.roundTrip == 0 {
		s.nextReport = time.Time{} // it needs the clock before the first frame
	}
	return true
}

func (s *stream) packet(id int64, f *sentFrame, n int) []byte {
	from := n * maxPayload
	part := f.data[from:min(from+maxPayload, len(f.data))]
	b := make([]byte, 0, rtpHeader+len(part))
	last, flags, refers := byte(0), byte(0x40), id-1
	if n == len(f.sent)-1 {
		last = 0x80
	}
	if f.key {
		flags, refers = 0xC0, id
	}
	b = append(b, 0x80, last|s.payload)
	b = binary.BigEndian.AppendUint16(b, s.sequence)
	b = binary.BigEndian.AppendUint32(b, f.rtp)
	b = binary.BigEndian.AppendUint32(b, s.ssrc)
	b = append(b, flags, byte(id))
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	b = binary.BigEndian.AppendUint16(b, uint16(len(f.sent)-1))
	b = append(b, byte(refers))
	s.sequence++
	s.packets++
	s.octets += uint32(len(part))
	return append(b, part...)
}

// choose returns the next packet to send, the oldest first. When there is none, it repeats the end of the last
// frame until the television shows that it knows about it, since it cannot ask for a frame it never heard of.
func (s *stream) choose(now time.Time, delay time.Duration) (packet []byte, again time.Time) {
	for id := s.checkpoint + 1; id < s.next; id++ {
		f := s.frames[id]
		if f == nil {
			continue
		}
		for n, need := range f.needed {
			if need {
				if !f.sent[n].IsZero() {
					s.resent++
				}
				f.needed[n], f.sent[n] = false, now
				return s.packet(id, f, n), now
			}
		}
	}
	id := s.next - 1
	f := s.frames[id]
	if s.known >= id || f == nil {
		return nil, time.Time{}
	}
	n := len(f.sent) - 1
	at := f.sent[n].Add(max(delay/20, 2*s.roundTrip))
	if at.After(now) {
		return nil, at
	}
	f.sent[n] = now
	return s.packet(id, f, n), now
}

var ntpEpoch = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

func ntp(t time.Time) uint64 {
	d := t.Unix() - ntpEpoch.Unix()
	return uint64(d)<<32 | uint64(t.Nanosecond())<<32/1e9
}

// report tells the television which moment of the clock each moment of the stream is, so that it shows
// picture and sound together.
func (s *stream) report(now time.Time, wall func(time.Time) time.Time) []byte {
	b := []byte{0x80, 200, 0, 6}
	b = binary.BigEndian.AppendUint32(b, s.ssrc)
	b = binary.BigEndian.AppendUint64(b, ntp(wall(now)))
	b = binary.BigEndian.AppendUint32(b, s.last.rtp+uint32(int64(now.Sub(s.last.at))*s.rate/int64(time.Second)))
	b = binary.BigEndian.AppendUint32(b, s.packets)
	return binary.BigEndian.AppendUint32(b, s.octets)
}

// expand completes the number of a frame from its last 8 bits: the greatest one up to `most`.
func expand(low byte, most int64) int64 { return most - int64(byte(most)-low) }

// hear reads the television's answer, a chain of RTCP packets.
func (s *stream) hear(b []byte, now time.Time, wall func(time.Time) time.Time) {
	for len(b) >= 4 {
		size := 4 + 4*int(binary.BigEndian.Uint16(b[2:]))
		if b[0]>>6 != 2 || size > len(b) {
			return
		}
		sub, kind, body := b[0]&31, b[1], b[4:size]
		b = b[size:]
		switch {
		case kind == 201: // receiver report
			for p := body; len(p) >= 28 && sub > 0; p, sub = p[24:], sub-1 {
				block := p[4:]
				if binary.BigEndian.Uint32(block) != s.ssrc {
					continue
				}
				if about := binary.BigEndian.Uint32(block[16:]); about != 0 {
					ticks := uint32(ntp(wall(now))>>16) - about - binary.BigEndian.Uint32(block[20:])
					trip := max(time.Duration(int32(ticks))*time.Second/65536, 75*time.Microsecond)
					if trip < time.Second {
						if s.roundTrip == 0 {
							s.roundTrip = trip
						}
						s.roundTrip = (7*s.roundTrip + trip) / 8
					}
				}
			}
		case kind == 206 && sub == 1 && len(body) >= 8: // the picture is broken
			if binary.BigEndian.Uint32(body[4:]) == s.ssrc && s.checkpoint >= s.lastKey {
				s.lost = true
			}
		case kind == 206 && sub == 15 && len(body) >= 16: // what has arrived and what has not
			if binary.BigEndian.Uint32(body[4:]) == s.ssrc && string(body[8:12]) == "CAST" {
				s.feedback(body[12:], now)
			}
		}
	}
}

func (s *stream) feedback(b []byte, now time.Time) {
	done, losses := expand(b[0], s.next-1), int(b[1])
	b = b[4:]
	if done < s.checkpoint || len(b) < 4*losses {
		return
	}
	for s.checkpoint < done {
		s.checkpoint++
		delete(s.frames, s.checkpoint)
	}
	s.known = max(s.known, done)
	for ; losses > 0; losses, b = losses-1, b[4:] {
		id := done + 1 + int64(b[0]-byte(done+1))
		f, first, more := s.frames[id], int(binary.BigEndian.Uint16(b[1:])), b[3]
		if f == nil {
			continue
		}
		s.known = max(s.known, id)
		// One sent less than a round trip ago is on its way.
		again := func(n int) {
			if n < len(f.sent) && !f.sent[n].IsZero() && now.Sub(f.sent[n]) >= s.roundTrip {
				f.needed[n] = true
			}
		}
		if first == 0xffff {
			for n := range f.sent {
				again(n)
			}
			continue
		}
		again(first)
		for n := first + 1; more != 0; n, more = n+1, more>>1 {
			if more&1 != 0 {
				again(n)
			}
		}
	}
	// Then, optionally, whole frames that arrived ahead of the others.
	if len(b) < 6 || string(b[:4]) != "CST2" || len(b) < 6+int(b[5]) {
		return
	}
	for i, bits := range b[6 : 6+int(b[5])] {
		for k := range 8 {
			if id := done + 2 + int64(8*i+k); bits>>k&1 != 0 && id < s.next {
				delete(s.frames, id)
				s.known = max(s.known, id)
			}
		}
	}
}

// waiting is how long the oldest picture that has not arrived has been on its way.
func (s *stream) waiting(now time.Time) time.Duration {
	if f := s.frames[s.checkpoint+1]; f != nil {
		return now.Sub(f.added)
	}
	return 0
}

// streamer sends both streams through one UDP connection.
type streamer struct {
	mu        sync.Mutex
	conn      net.Conn
	streams   []*stream
	delay     time.Duration
	began     time.Time // the moment that the wall clock is read, once: later corrections of it must not be noticed
	lastBurst time.Time
	lastHeard time.Time
	wake      chan bool
	done      chan bool
	once      sync.Once
}

func newStreamer(conn net.Conn, delay time.Duration, streams ...*stream) *streamer {
	now := time.Now()
	t := &streamer{conn: conn, streams: streams, delay: delay, began: now, lastHeard: now, wake: make(chan bool, 1), done: make(chan bool)}
	go t.listen()
	go t.run()
	return t
}

func (t *streamer) wall(at time.Time) time.Time { return t.began.Round(0).Add(at.Sub(t.began)) }

func (t *streamer) close() {
	t.once.Do(func() { close(t.done); t.conn.Close() })
}

func (t *streamer) nudge() {
	select {
	case t.wake <- true:
	default:
	}
}

func (t *streamer) add(s *stream, data []byte, key bool, at time.Time, rtp uint32) bool {
	t.mu.Lock()
	ok := s.add(data, key, at, rtp)
	t.mu.Unlock()
	t.nudge()
	return ok
}

func (t *streamer) listen() {
	b := make([]byte, 2048)
	for {
		n, err := t.conn.Read(b)
		select {
		case <-t.done:
			return
		default:
		}
		if err != nil { // the television is not listening yet
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if n < 8 || b[1] < 200 || b[1] > 207 {
			continue
		}
		from, now := binary.BigEndian.Uint32(b[4:]), time.Now()
		t.mu.Lock()
		for _, s := range t.streams {
			if s.theirs == from {
				t.lastHeard = now
				s.hear(b[:n], now, t.wall)
			}
		}
		t.mu.Unlock()
		t.nudge()
	}
}

// run sends a few packets every hundredth of a second: all at once, they would get lost on the Wi-Fi.
func (t *streamer) run() {
	timer := time.NewTimer(time.Hour)
	for {
		select {
		case <-t.done:
			return
		case <-t.wake:
		case <-timer.C:
		}
		t.mu.Lock()
		wait := t.burst(time.Now())
		t.mu.Unlock()
		timer.Reset(wait)
	}
}

func (t *streamer) burst(now time.Time) time.Duration {
	if early := burstEvery - now.Sub(t.lastBurst); early > 0 {
		return early
	}
	left, next := burstPackets, now.Add(time.Hour)
	for _, s := range t.streams {
		if s.last == nil {
			continue
		}
		if !s.nextReport.After(now) {
			_, _ = t.conn.Write(s.report(now, t.wall))
			s.nextReport = now.Add(reportEvery)
			left--
		}
		if s.nextReport.Before(next) {
			next = s.nextReport
		}
	}
	for _, s := range t.streams { // the sound goes first
		for {
			if left <= 0 {
				next = now
				break
			}
			p, again := s.choose(now, t.delay)
			if p == nil {
				if !again.IsZero() && again.Before(next) {
					next = again
				}
				break
			}
			_, _ = t.conn.Write(p)
			left--
		}
	}
	if left < burstPackets {
		t.lastBurst = now
	}
	return max(next.Sub(now), time.Millisecond)
}
