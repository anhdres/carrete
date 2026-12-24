package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Casting: the page draws the projection apart, in the size of the television, and compresses it; here it is
// sent, as Chrome does when it casts a tab. The television runs the receiver it already has for that, so there
// is nothing to install or to register, and nothing leaves the local network.

const (
	mirrorApp    = "0F5096E8" // the television's own receiver of screens
	castDelay    = 300 * time.Millisecond
	minBitrate   = 1_500_000
	startBitrate = 6_000_000
	maxBitrate   = 10_000_000

	nsConnection = "urn:x-cast:com.google.cast.tp.connection"
	nsHeartbeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsReceiver   = "urn:x-cast:com.google.cast.receiver"
	nsStream     = "urn:x-cast:com.google.cast.webrtc"
)

type caster struct {
	mu   sync.Mutex
	tvs  map[string]tv
	show *castSession
}

// castSession is one connection with a television.
type castSession struct {
	tv       tv
	conn     net.Conn
	write    sync.Mutex
	messages chan castMessage
	done     chan bool
	once     sync.Once
	why      string // why it ended
	heard    time.Time
	app      string // the session of the receiver, to close it at the end
	peer     string
	log      *log.Logger
	file     *os.File

	mu           sync.Mutex
	stream       *streamer
	sound, image *stream
	early        time.Duration // from the page's clock to this one's
	timed        bool
	bitrate      int
	most         int
	changed      time.Time
	trouble      time.Time
	noted        time.Time
	asked        time.Time // when the page last said something
	count        [3]int
	bytes        int
}

type castMessage struct{ from, to, space, text string }

// The messages are protocol buffers with these fields: version, source, destination, namespace, kind and text.
func (m castMessage) encode() []byte {
	b := []byte{0x08, 0}
	for i, s := range []string{m.from, m.to, m.space} {
		b = append(binary.AppendUvarint(append(b, byte(i+2)<<3|2), uint64(len(s))), s...)
	}
	b = append(binary.AppendUvarint(append(b, 0x28, 0, 0x32), uint64(len(m.text))), m.text...)
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)
}

func readCastMessage(r io.Reader) (castMessage, error) {
	var m castMessage
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return m, err
	}
	size := binary.BigEndian.Uint32(head[:])
	if size > 1<<20 {
		return m, errors.New("message too long")
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return m, err
	}
	bad := errors.New("broken message")
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return m, bad
		}
		b = b[n:]
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return m, bad
		}
		b = b[n:]
		switch tag & 7 {
		case 0:
		case 2:
			if v > uint64(len(b)) {
				return m, bad
			}
			if to := map[uint64]*string{2: &m.from, 3: &m.to, 4: &m.space, 6: &m.text}[tag>>3]; to != nil {
				*to = string(b[:v])
			}
			b = b[v:]
		default:
			return m, bad
		}
	}
	return m, nil
}

func (s *castSession) say(from, to, space string, v any) {
	text, _ := json.Marshal(v)
	s.write.Lock()
	defer s.write.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, _ = s.conn.Write(castMessage{from, to, space, string(text)}.encode())
}

type fields = map[string]any

// connect opens the television's receiver and agrees on the codecs. offers are the page's video codecs, the best first.
func connect(t tv, video string) (*castSession, error) {
	s := &castSession{tv: t, messages: make(chan castMessage, 16), done: make(chan bool), heard: time.Now(), bitrate: startBitrate, most: maxBitrate}
	s.openLog()
	s.log.Printf("Carrete %s, %q (%s), video %s", version, t.Name, t.Model, video)
	conn, err := dialTV(t.addr.String(), s.log)
	if err != nil {
		s.end(err.Error())
		return nil, err
	}
	s.conn = conn
	go s.read()
	go s.beat()
	if err := s.negotiate(video); err != nil {
		s.end(err.Error())
		return nil, err
	}
	return s, nil
}

// dialTV opens the encrypted connection. Go's usual greeting carries a key for quantum computers and does not fit in
// one packet, and there are televisions that hang up on it. So the first one is short, and then come other ways.
func dialTV(addr string, l *log.Logger) (net.Conn, error) {
	// A television's certificate is signed by Google for the device, not for an address, so it proves nothing here.
	short := &tls.Config{InsecureSkipVerify: true, CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256}}
	old := short.Clone()
	old.MinVersion, old.MaxVersion = tls.VersionTLS10, tls.VersionTLS12
	for _, c := range append(tls.CipherSuites(), tls.InsecureCipherSuites()...) {
		old.CipherSuites = append(old.CipherSuites, c.ID)
	}
	ways := []struct {
		name string
		conf *tls.Config
	}{{"short greeting", short}, {"TLS 1.2", old}, {"usual greeting", &tls.Config{InsecureSkipVerify: true}}}
	var first error
	for round := range 2 {
		if round > 0 {
			time.Sleep(1500 * time.Millisecond) // its receiver may be waking up
		}
		for _, w := range ways {
			began := time.Now()
			c, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", addr, w.conf)
			took := time.Since(began).Round(time.Millisecond)
			if err == nil {
				l.Printf("connected, %s, %s, %v", w.name, tls.VersionName(c.ConnectionState().Version), took)
				return c, nil
			}
			l.Printf("no connection, %s, %v: %v", w.name, took, err)
			if first == nil {
				first = err
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil, first // it is not there at all
			}
		}
	}
	examine(addr, l)
	return nil, first
}

// examine writes down what may explain a television that refuses to talk: whether it hangs up on its own, and
// what it tells about itself.
func examine(addr string, l *log.Logger) {
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		l.Println("plain connection:", err)
	} else {
		_ = c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		_, err = c.Read(make([]byte, 1))
		l.Println("plain connection, saying nothing:", err)
		c.Close()
	}
	host, _, _ := net.SplitHostPort(addr)
	r, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://" + net.JoinHostPort(host, "8008") + "/setup/eureka_info?params=version,name,device_info")
	if err != nil {
		l.Println("about itself:", err)
		return
	}
	defer r.Body.Close()
	var about struct {
		Version struct {
			Release string `json:"cast_build_revision"`
		}
		Device struct {
			Maker string `json:"manufacturer"`
			Model string `json:"model_name"`
		} `json:"device_info"`
	}
	err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&about)
	l.Printf("about itself: %s, %+v, %v", r.Status, about, err)
}

const logSize = 200_000 // the connections before are kept up to here

func (s *castSession) openLog() {
	p := filepath.Join(filepath.Dir(configPath()), "cast.log")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	s.log = log.New(io.Discard, "", log.Ldate|log.Ltime|log.Lmicroseconds)
	how := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(p); err == nil && i.Size() > logSize {
		how |= os.O_TRUNC
	}
	if f, err := os.OpenFile(p, how, 0o644); err == nil {
		s.file = f
		s.log.SetOutput(f)
	}
}

func (s *castSession) read() {
	r := bufio.NewReader(s.conn)
	for {
		m, err := readCastMessage(r)
		if err != nil {
			s.end("connection: " + err.Error())
			return
		}
		s.mu.Lock()
		s.heard = time.Now()
		peer := s.peer
		s.mu.Unlock()
		var what struct{ Type string }
		_ = json.Unmarshal([]byte(m.text), &what)
		switch {
		case what.Type == "PING":
			s.say(m.to, m.from, nsHeartbeat, fields{"type": "PONG"})
			continue
		case what.Type == "PONG":
			continue
		case what.Type == "CLOSE" && m.from == peer && peer != "":
			s.end("the television closed it")
			return
		}
		s.log.Printf("< %s %s", m.space, m.text)
		if m.space == nsReceiver && what.Type == "RECEIVER_STATUS" && s.left(m.text) {
			s.end("the television left the receiver")
			return
		}
		select {
		case s.messages <- m:
		default: // nobody is waiting for it
		}
	}
}

type receiverStatus struct {
	Type, Reason, Status string
	State                struct {
		Applications []struct{ AppID, SessionID, TransportID string }
	} `json:"-"`
}

func readStatus(text string) receiverStatus {
	var r receiverStatus
	var raw struct {
		Type, Reason string
		Status       json.RawMessage
	}
	_ = json.Unmarshal([]byte(text), &raw)
	r.Type, r.Reason = raw.Type, raw.Reason
	if json.Unmarshal(raw.Status, &r.Status) != nil {
		_ = json.Unmarshal(raw.Status, &r.State)
	}
	return r
}

// left tells whether the television has gone on to something else, by its remote or from a phone.
func (s *castSession) left(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.app == "" {
		return false
	}
	for _, a := range readStatus(text).State.Applications {
		if a.SessionID == s.app {
			return false
		}
	}
	return true
}

func (s *castSession) beat() {
	for {
		select {
		case <-s.done:
			return
		case <-time.After(5 * time.Second):
		}
		s.mu.Lock()
		silence := time.Since(s.heard)
		s.mu.Unlock()
		if silence > 16*time.Second {
			s.end("the television does not answer")
			return
		}
		s.say("sender-0", "receiver-0", nsHeartbeat, fields{"type": "PING"})
	}
}

// expect waits for the message that `is` recognises.
func (s *castSession) expect(wait time.Duration, is func(castMessage) (bool, error)) error {
	limit := time.After(wait)
	for {
		select {
		case m := <-s.messages:
			if ok, err := is(m); ok || err != nil {
				return err
			}
		case <-s.done:
			return errors.New(s.why)
		case <-limit:
			return errors.New("the television did not answer in time")
		}
	}
}

func (s *castSession) negotiate(video string) error {
	hello := fields{"type": "CONNECT", "origin": fields{}, "userAgent": "Carrete", "connType": 0}
	s.say("sender-0", "receiver-0", nsConnection, hello)
	s.say("sender-0", "receiver-0", nsReceiver, fields{"type": "LAUNCH", "requestId": 1, "appId": mirrorApp, "language": "en-US", "supportedAppTypes": []string{"WEB"}})
	// Some televisions first ask the person in front of them for permission.
	err := s.expect(45*time.Second, func(m castMessage) (bool, error) {
		if m.space != nsReceiver {
			return false, nil
		}
		r := readStatus(m.text)
		if r.Type == "LAUNCH_ERROR" || r.Type == "INVALID_REQUEST" {
			return false, fmt.Errorf("the television did not open the receiver: %s", r.Reason)
		}
		for _, a := range r.State.Applications {
			if a.AppID == mirrorApp && a.TransportID != "" {
				s.mu.Lock()
				s.app, s.peer = a.SessionID, a.TransportID
				s.mu.Unlock()
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	me := fmt.Sprintf("sender-carrete-%d", time.Now().UnixNano()%1e9)
	s.say(me, s.peer, nsConnection, hello)

	var secrets [4][16]byte
	for i := range secrets {
		_, _ = rand.Read(secrets[i][:])
	}
	// The number of a source goes by its priority: the sound has the lower one.
	n := binary.BigEndian.Uint32(secrets[0][:]) % 40_000
	// 127 for the sound and 96 for the picture, whatever the codec: televisions with Android insist on it.
	sound, image := newStream(1+n, 127, 48000, secrets[0], secrets[1]), newStream(50_001+n, 96, 90000, secrets[2], secrets[3])
	offer := func(i int, st *stream, key, mask [16]byte, more fields) fields {
		f := fields{"index": i, "ssrc": st.ssrc, "rtpProfile": "cast", "rtpPayloadType": st.payload, "timeBase": fmt.Sprintf("1/%d", st.rate),
			"targetDelay": castDelay.Milliseconds(), "aesKey": hex.EncodeToString(key[:]), "aesIvMask": hex.EncodeToString(mask[:]),
			"receiverRtcpEventLog": false, "codecParameter": ""}
		for k, v := range more {
			f[k] = v
		}
		return f
	}
	s.say(me, s.peer, nsStream, fields{"type": "OFFER", "seqNum": 1, "offer": fields{"castMode": "mirroring", "supportedStreams": []fields{
		offer(0, sound, secrets[0], secrets[1], fields{"type": "audio_source", "codecName": "opus", "channels": 2, "bitRate": 160000}),
		offer(1, image, secrets[2], secrets[3], fields{"type": "video_source", "codecName": video, "channels": 1, "maxFrameRate": "30", "maxBitRate": maxBitrate,
			"protection": "", "profile": "", "level": "", "errorRecoveryMode": "", "resolutions": []fields{{"width": 1920, "height": 1080}}}),
	}}})
	var answer struct {
		Type, Result string
		Error        json.RawMessage
		Answer       struct {
			UDPPort     int
			SendIndexes []int
			Ssrcs       []uint32
			Constraints struct {
				Video struct{ MaxBitRate int }
			}
		}
	}
	err = s.expect(15*time.Second, func(m castMessage) (bool, error) {
		if m.space != nsStream || json.Unmarshal([]byte(m.text), &answer) != nil || answer.Type != "ANSWER" {
			return false, nil
		}
		if answer.Result != "ok" {
			return false, fmt.Errorf("the television refused: %s", answer.Error)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	a := answer.Answer
	if len(a.SendIndexes) != len(a.Ssrcs) || a.UDPPort < 1 || a.UDPPort > 65535 {
		return errors.New("the television's answer makes no sense")
	}
	for i, which := range a.SendIndexes {
		if which == 0 {
			sound.theirs = a.Ssrcs[i]
		} else if which == 1 {
			image.theirs = a.Ssrcs[i]
		}
	}
	if image.theirs == 0 {
		return errors.New("the television does not take " + video)
	}
	if n := a.Constraints.Video.MaxBitRate; n > 0 {
		s.most = max(minBitrate, min(n, maxBitrate))
		s.bitrate = min(s.bitrate, s.most)
	}
	udp, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(s.tv.addr.Addr(), uint16(a.UDPPort))))
	if err != nil {
		return err
	}
	_ = udp.SetWriteBuffer(1 << 20)
	streams := []*stream{image}
	if sound.theirs != 0 {
		streams = []*stream{sound, image}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		udp.Close()
		return errors.New(s.why)
	default:
	}
	s.sound, s.image, s.stream = sound, image, newStreamer(udp, castDelay, streams...)
	s.asked = time.Now()
	go s.hush()
	return nil
}

// quiet is a hundredth of a second of silence, in Opus.
var quiet = []byte{0xf4, 0xff, 0xfe}

// hush keeps the television supplied with silence, since the sound stays in the computer: some do not take a picture
// without a sound track. It also notices that the page is gone.
func (s *castSession) hush() {
	const piece = 10 * time.Millisecond
	began, n := time.Now(), int64(0)
	turn := time.NewTicker(piece)
	defer turn.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-turn.C:
		}
		so := int64(time.Since(began) / piece)
		if so-n > 50 { // the computer was asleep
			n = so
		}
		for ; n <= so && s.sound.theirs != 0; n++ {
			s.stream.add(s.sound, quiet, true, began.Add(time.Duration(n)*piece), uint32(n*480))
		}
		s.mu.Lock()
		gone := time.Since(s.asked) > 30*time.Second
		s.mu.Unlock()
		if gone {
			s.end("the page says nothing")
			return
		}
	}
}

// end closes everything; the television goes back to its own screen.
func (s *castSession) end(why string) {
	s.once.Do(func() {
		s.log.Println("end:", why)
		s.why = why
		close(s.done)
		s.mu.Lock()
		stream, app, peer := s.stream, s.app, s.peer
		s.mu.Unlock()
		if stream != nil {
			stream.close()
		}
		if s.conn != nil {
			if app != "" {
				s.say("sender-0", "receiver-0", nsReceiver, fields{"type": "STOP", "requestId": 2, "sessionId": app})
			}
			if peer != "" {
				s.say("sender-0", peer, nsConnection, fields{"type": "CLOSE"})
			}
			s.say("sender-0", "receiver-0", nsConnection, fields{"type": "CLOSE"})
			s.conn.Close()
		}
		if s.file != nil {
			s.file.Close()
		}
	})
}

// castState is what the page is told each time it sends something.
type castState struct {
	Live    bool   `json:"live"`
	Why     string `json:"why,omitempty"`
	Key     bool   `json:"key"`     // the next picture has to be a whole one
	Hold    bool   `json:"hold"`    // the television is behind: draw nothing for now
	Bitrate int    `json:"bitrate"` // for the picture
	Delay   int64  `json:"delay"`   // from drawing a picture to seeing it, in milliseconds
}

const (
	kindImage = iota + 1
	kindWhole // a picture that needs none of the ones before
)

// take receives from the page a run of pieces, which can be empty: kind, three empty bytes, length, moment in microseconds and content.
func (s *castSession) take(b []byte) (castState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return castState{Why: s.why}, nil
	default:
	}
	now := time.Now()
	s.asked = now
	for len(b) > 0 {
		if len(b) < 16 || uint64(len(b)-16) < uint64(binary.LittleEndian.Uint32(b[4:])) {
			return castState{}, errors.New("incomplete")
		}
		kind, size, at := b[0], int(binary.LittleEndian.Uint32(b[4:])), math.Float64frombits(binary.LittleEndian.Uint64(b[8:]))
		data := b[16 : 16+size]
		b = b[16+size:]
		// The clocks of the page and of this program run alike. The piece that took least to arrive tells how far apart they are.
		moment := time.Duration(at * 1000)
		if early := now.Sub(processStart) - moment; !s.timed || early < s.early {
			s.early, s.timed = early, true
		}
		when := processStart.Add(moment + s.early)
		if kind == kindImage || kind == kindWhole {
			s.stream.add(s.image, data, kind == kindWhole, when, uint32(int64(math.Round(at*90/1000))))
		}
		if int(kind) < len(s.count) {
			s.count[kind]++
		}
		s.bytes += size
	}
	return s.steer(now), nil
}

var processStart = time.Now()

// steer lowers the quality as soon as pictures arrive late, and raises it little by little when they do not.
func (s *castSession) steer(now time.Time) castState {
	t := s.stream
	t.mu.Lock()
	late, lost, silence := s.image.waiting(now), s.image.lost, now.Sub(t.lastHeard)
	trip, again, sent := s.image.roundTrip, s.image.resent, s.image.packets
	t.mu.Unlock()
	if late > castDelay*6/10 {
		s.trouble = now
		if now.Sub(s.changed) > time.Second {
			s.bitrate, s.changed = max(minBitrate, s.bitrate*7/10), now
		}
	} else if now.Sub(s.trouble) > 8*time.Second && now.Sub(s.changed) > 4*time.Second && s.bitrate < s.most {
		s.bitrate, s.changed = min(s.most, s.bitrate*115/100), now
	}
	if passed := now.Sub(s.noted); passed > 5*time.Second {
		if !s.noted.IsZero() {
			s.log.Printf("%.1f pictures/s (%d whole), %.1f of %.1f Mbit/s, round trip %v, %d packets, %d again, waiting %v, silence %v", float64(s.count[1]+s.count[2])/passed.Seconds(), s.count[2],
				float64(s.bytes)*8/1e6/passed.Seconds(), float64(s.bitrate)/1e6, trip.Round(time.Microsecond), sent, again, late.Round(time.Millisecond), silence.Round(time.Millisecond))
		}
		s.noted, s.count, s.bytes = now, [3]int{}, 0
	}
	if silence > 12*time.Second {
		go s.end("the picture does not reach the television")
	}
	return castState{Live: true, Key: lost, Hold: late > castDelay*12/10, Bitrate: s.bitrate}
}

func (c *caster) stop() {
	c.mu.Lock()
	s := c.show
	c.show = nil
	c.mu.Unlock()
	if s != nil {
		s.end("stopped here")
	}
}

func (c *caster) handle(m *http.ServeMux) {
	m.HandleFunc("GET /api/cast/find", func(w http.ResponseWriter, r *http.Request) {
		list := findTVs()
		c.mu.Lock()
		if c.tvs == nil {
			c.tvs = map[string]tv{}
		}
		for _, t := range list {
			c.tvs[t.ID] = t
		}
		c.mu.Unlock()
		reply(w, list)
	})
	m.HandleFunc("POST /api/cast/start", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ ID, Video string }
		_ = json.NewDecoder(r.Body).Decode(&ask)
		c.stop()
		c.mu.Lock()
		t, ok := c.tvs[ask.ID]
		c.mu.Unlock()
		if !ok || (ask.Video != "vp8" && ask.Video != "h264") {
			http.NotFound(w, r)
			return
		}
		s, err := connect(t, ask.Video)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		c.mu.Lock()
		old := c.show
		c.show = s
		c.mu.Unlock()
		if old != nil {
			old.end("replaced")
		}
		if errors.Is(r.Context().Err(), context.Canceled) { // the page is no longer waiting for it
			c.stop()
			return
		}
		reply(w, castState{Live: true, Bitrate: s.bitrate, Delay: castDelay.Milliseconds()})
	})
	m.HandleFunc("POST /api/cast/media", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		s := c.show
		c.mu.Unlock()
		if s == nil {
			reply(w, castState{Why: "stopped"})
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err == nil {
			var state castState
			if state, err = s.take(b); err == nil {
				reply(w, state)
				return
			}
		}
		http.Error(w, err.Error(), 400)
	})
	m.HandleFunc("POST /api/cast/note", func(w http.ResponseWriter, r *http.Request) { // for the log
		b, _ := io.ReadAll(io.LimitReader(r.Body, 2000))
		c.mu.Lock()
		s := c.show
		c.mu.Unlock()
		if s != nil {
			s.log.Println("page:", string(b))
		}
		reply(w, true)
	})
	m.HandleFunc("POST /api/cast/stop", func(w http.ResponseWriter, r *http.Request) { c.stop(); reply(w, true) })
}
