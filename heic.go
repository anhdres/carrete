package main

// The photos of an iPhone, HEIC. The page's browser cannot open them, or only if the computer has the right
// extension, so here they are made into JPEG in memory. On the disk they stay as they are.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/jpeg"
	"os"
	"slices"
	"sync"

	"github.com/gen2brain/h265/heic"
)

// isHEIC looks at the content: phones and mail programs often get the name wrong, both ways.
func isHEIC(b []byte) bool {
	if len(b) < 16 || string(b[4:8]) != "ftyp" {
		return false
	}
	end := min(int64(binary.BigEndian.Uint32(b)), int64(len(b)))
	generic, avif := false, false
	for i := int64(8); i+4 <= end; i += 4 {
		switch string(b[i : i+4]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx":
			return true
		case "mif1", "msf1":
			generic = true
		case "avif", "avis":
			avif = true
		}
	}
	return generic && !avif
}

// heics keeps the last photos made, since the menu, the projection and the next look at a photo ask for the same.
type heics struct {
	mu   sync.Mutex // one at a time: each one already takes all the processors
	last []madeHEIC // the newest at the end
}

type madeHEIC struct {
	of   [32]byte
	jpeg []byte
}

const keptHEICs = 6

// jpeg makes a HEIC into a JPEG. A small one, for the carretes, may be the thumbnail that phones keep in the file;
// then w and h are the size of the whole photo, and otherwise they are 0.
func (k *heics) jpeg(b []byte, small bool) (out []byte, w, h int, err error) {
	if small {
		if out, w, h = heicThumbnail(b); out != nil {
			return out, w, h, nil
		}
	}
	of := sha256.Sum256(b)
	k.mu.Lock()
	defer k.mu.Unlock()
	if i := slices.IndexFunc(k.last, func(m madeHEIC) bool { return m.of == of }); i >= 0 {
		m := k.last[i]
		if !small {
			k.last = append(slices.Delete(k.last, i, i+1), m)
		}
		return m.jpeg, 0, 0, nil
	}
	if out, err = heicToJPEG(b); err != nil {
		return nil, 0, 0, err
	}
	if !small { // a whole carrete would push out the ones in use
		if len(k.last) >= keptHEICs {
			k.last = slices.Delete(k.last, 0, 1)
		}
		k.last = append(k.last, madeHEIC{of, out})
	}
	return out, 0, 0, nil
}

func heicToJPEG(b []byte) ([]byte, error) {
	// The usual photo has in it the very numbers that a JPEG has. They pass as they are, and the JPEG says how it is held.
	if box, err := readHeif(b); err == nil && box.plain() {
		img, c, err := heic.DecodeColor(bytes.NewReader(b), heic.Options{ToYCbCr: true})
		if y, ok := img.(*image.YCbCr); err == nil && ok && c.FullRange && (c.Matrix == 2 || c.Matrix == 5 || c.Matrix == 6) {
			out, err := encodeJPEG(y, c.ICCP)
			if o := box.orientation(box.primary); err == nil && o > 1 {
				return withOrientation(out, o)
			}
			return out, err
		}
	}
	img, c, err := heic.DecodeColor(bytes.NewReader(b), heic.Options{AutoRotate: true})
	if err != nil {
		return nil, err
	}
	return encodeJPEG(img, c.ICCP)
}

// heicThumbnail returns the photo's own thumbnail, if it has one that shows all of the photo.
func heicThumbnail(b []byte) (out []byte, w, h int) {
	box, err := readHeif(b)
	if err != nil || !box.plain() {
		return nil, 0, 0
	}
	whole, err := heic.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, 0, 0
	}
	if w, h = whole.Width, whole.Height; box.orientation(box.primary) > 4 {
		w, h = h, w
	}
	img, err := heic.DecodeThumbnail(bytes.NewReader(b), heic.Options{AutoRotate: true})
	if err != nil {
		return nil, 0, 0
	}
	a, c := img.Bounds().Dx(), img.Bounds().Dy()
	if off := float64(a*h) / float64(c*w); max(a, c) < 170 || off < .98 || off > 1.02 {
		return nil, 0, 0
	}
	if out, err = encodeJPEG(img, heicProfile(b)); err != nil {
		return nil, 0, 0
	}
	return out, w, h
}

// heicProfile finds the color profile without opening the picture. The iPhone's colors are wider than the usual ones.
func heicProfile(b []byte) []byte {
	box, err := readHeif(b)
	if err != nil {
		return nil
	}
	for _, p := range box.props {
		if v := b[p.from:p.to]; p.kind == "colr" && len(v) > 4 && (string(v[:4]) == "prof" || string(v[:4]) == "rICC") {
			return v[4:]
		}
	}
	return nil
}

// encodeJPEG also puts the color profile in the JPEG, in as many pieces as it takes.
func encodeJPEG(img image.Image, profile []byte) ([]byte, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		return nil, err
	}
	const most = 0xFFFF - 16
	pieces := (len(profile) + most - 1) / most
	if pieces == 0 || pieces > 255 {
		return b.Bytes(), nil
	}
	out := append(make([]byte, 0, b.Len()+len(profile)+pieces*18), 0xFF, 0xD8)
	for i := range pieces {
		piece := profile[i*most : min((i+1)*most, len(profile))]
		out = append(out, 0xFF, 0xE2)
		out = binary.BigEndian.AppendUint16(out, uint16(len(piece)+16))
		out = append(out, "ICC_PROFILE\x00"...)
		out = append(append(out, byte(i+1), byte(pieces)), piece...)
	}
	return append(out, b.Bytes()[2:]...), nil
}

/* ---------- how a HEIC is held ---------- */

// heif is what matters here of a HEIC's index: its pictures, also called items, and their properties.
type heif struct {
	primary uint32
	kinds   map[uint32]string // what each item is
	props   []heifProp
	has     map[uint32][]int // the properties of each item, as places in props
	refs    []heifRef
	exifAt  map[uint32]int64 // where each Exif item is in the file
}

type heifProp struct {
	kind     string
	from, to int64
	value    byte // of irot, quarter turns to the left; of imir, which way it is mirrored
}

type heifRef struct {
	kind string
	from uint32
	to   []uint32
}

// numbers reads one number after another, and remembers if it ran out.
type numbers struct {
	b    []byte
	fail bool
}

func (n *numbers) next(size int) (v uint64) {
	if len(n.b) < size {
		n.b, n.fail = nil, true
		return 0
	}
	for _, c := range n.b[:size] {
		v = v<<8 | uint64(c)
	}
	n.b = n.b[size:]
	return v
}

// wide is the size of a number that grew in later versions of a box.
func wide(yes bool) int {
	if yes {
		return 4
	}
	return 2
}

func readHeif(b []byte) (*heif, error) {
	h := &heif{kinds: map[uint32]string{}, has: map[uint32][]int{}, exifAt: map[uint32]int64{}}
	if !isHEIC(b) {
		return nil, errNoPlace
	}
	f, found := bytes.NewReader(b), false
	open := func(from, to int64) (n *numbers, version byte, flags uint64) {
		n = &numbers{b: b[from:to]}
		version = byte(n.next(1))
		return n, version, n.next(3)
	}
	places := map[uint32]int64{}
	err := boxes(f, 0, int64(len(b)), func(kind string, from, to int64) error {
		if kind != "meta" || found {
			return nil
		}
		if to-from < 4 {
			return errNoPlace
		}
		return boxes(f, from+4, to, func(kind string, from, to int64) error {
			switch kind {
			case "pitm":
				n, version, _ := open(from, to)
				h.primary, found = uint32(n.next(wide(version > 0))), !n.fail
			case "iinf":
				n, version, _ := open(from, to)
				n.next(wide(version > 0))
				if n.fail {
					return errNoPlace
				}
				return boxes(f, to-int64(len(n.b)), to, func(kind string, from, to int64) error {
					n, version, _ := open(from, to)
					if kind == "infe" && version >= 2 {
						id := uint32(n.next(wide(version > 2)))
						n.next(2)
						if len(n.b) >= 4 {
							h.kinds[id] = string(n.b[:4])
						}
					}
					return nil
				})
			case "iref":
				_, version, _ := open(from, to)
				return boxes(f, min(from+4, to), to, func(kind string, from, to int64) error {
					n, size := &numbers{b: b[from:to]}, wide(version > 0)
					r := heifRef{kind: kind, from: uint32(n.next(size))}
					for range n.next(2) {
						r.to = append(r.to, uint32(n.next(size)))
						if n.fail {
							return errNoPlace
						}
					}
					h.refs = append(h.refs, r)
					return nil
				})
			case "iloc":
				readPlaces(b[from:to], places)
			case "iprp":
				return boxes(f, from, to, func(kind string, from, to int64) error {
					switch kind {
					case "ipco":
						return boxes(f, from, to, func(kind string, from, to int64) error {
							p := heifProp{kind: kind, from: from, to: to}
							if kind == "irot" || kind == "imir" {
								if to == from {
									return errNoPlace
								}
								p.value = b[from]
							}
							h.props = append(h.props, p)
							return nil
						})
					case "ipma":
						n, version, flags := open(from, to)
						for range n.next(4) {
							id := uint32(n.next(wide(version > 0)))
							for range n.next(1) {
								at := int(n.next(1) & 0x7F) // the first bit says whether it is essential
								if flags&1 == 1 {
									at = at<<8 | int(n.next(1))
								}
								if at > 0 {
									h.has[id] = append(h.has[id], at-1)
								}
							}
							if n.fail {
								return errNoPlace
							}
						}
					}
					return nil
				})
			}
			return nil
		})
	})
	if err != nil || !found {
		return nil, errNoPlace
	}
	for _, list := range h.has {
		for _, at := range list {
			if at >= len(h.props) {
				return nil, errNoPlace
			}
		}
	}
	for id, at := range places {
		if h.kinds[id] == "Exif" {
			h.exifAt[id] = at
		}
	}
	return h, nil
}

// readPlaces reads where the items are, leaving out those that are not in one piece in the file itself.
func readPlaces(b []byte, places map[uint32]int64) {
	n := &numbers{b: b}
	version := n.next(1)
	n.next(3)
	sizes := n.next(2)
	offset, length, base, index := int(sizes>>12), int(sizes>>8&15), int(sizes>>4&15), int(sizes&15)
	if version == 0 {
		index = 0
	}
	for range n.next(wide(version > 1)) {
		id, inside := uint32(n.next(wide(version > 1))), uint64(0)
		if version > 0 {
			inside = n.next(2) & 15
		}
		other := n.next(2)
		start, count := n.next(base), n.next(2)
		for i := range count {
			n.next(index)
			at := start + n.next(offset)
			n.next(length)
			if n.fail {
				return
			}
			if i == 0 && count == 1 && inside == 0 && other == 0 {
				places[id] = int64(at)
			}
		}
		if n.fail {
			return
		}
	}
}

// find returns where in props an item has its property of a kind, or -1.
func (h *heif) find(item uint32, kind string) int {
	for _, at := range h.has[item] {
		if h.props[at].kind == kind {
			return at
		}
	}
	return -1
}

// plain photos are only turned, neither cropped nor mirrored.
func (h *heif) plain() bool {
	return h.find(h.primary, "clap") < 0 && h.find(h.primary, "imir") < 0
}

// orientation says how an item is held, with the numbers of a JPEG.
func (h *heif) orientation(item uint32) uint16 {
	o, quarters := uint16(1), 0
	if at := h.find(item, "irot"); at >= 0 {
		quarters = 4 - int(h.props[at].value&3)
	}
	if at := h.find(item, "imir"); at >= 0 { // it goes last: a mirror after a turn is the opposite turn after a mirror
		if o = 4; h.props[at].value&1 == 1 {
			o = 2
		}
		quarters = -quarters
	}
	return turned(o, quarters)
}

// turnHEIC changes the turn of the photo, and of the pictures that go with it: its thumbnail and its light map.
// Those with no turn of their own follow the photo's.
func turnHEIC(p string, st os.FileInfo, b []byte, quarters int) error {
	h, err := readHeif(b)
	if err != nil {
		return err
	}
	if h.find(h.primary, "irot") < 0 {
		return errNoPlace
	}
	group := map[uint32]bool{h.primary: true}
	for range 3 { // one leads to another
		for _, r := range h.refs {
			linked := slices.ContainsFunc(r.to, func(id uint32) bool { return group[id] })
			switch {
			case (r.kind == "thmb" || r.kind == "auxl") && linked:
				group[r.from] = true
			case r.kind == "dimg" && h.kinds[r.from] == "tmap" && (linked || group[r.from]): // the photo with its light map
				group[r.from] = true
				for _, id := range r.to {
					group[id] = true
				}
			}
		}
	}
	turns := map[int]byte{}
	for id := range group {
		at := h.find(id, "irot")
		if at < 0 {
			continue
		}
		left := -quarters
		if m := h.find(id, "imir"); m >= 0 {
			if slices.Index(h.has[id], m) < slices.Index(h.has[id], at) {
				return errNoPlace // not the order they should have: programs would not agree
			}
			left = quarters
		}
		v := h.props[at].value
		v = v&^3 | byte((int(v&3)+left)&3)
		if was, ok := turns[at]; ok && was != v {
			return errNoPlace
		}
		turns[at] = v
	}
	for id, list := range h.has { // a turn shared with a picture that is not of this photo
		for _, at := range list {
			if _, ok := turns[at]; ok && !group[id] {
				return errNoPlace
			}
		}
	}
	var list []change
	for at, v := range turns {
		p := h.props[at]
		list = append(list, change{p.from, b[p.from : p.from+1], []byte{v}})
	}
	// The Exif data repeats it. Programs do not go by that, but it should not say something else.
	was := h.orientation(h.primary)
	for _, r := range h.refs {
		at, ok := h.exifAt[r.from]
		if !ok || r.kind != "cdsc" || !slices.Contains(r.to, h.primary) || at < 0 || at+4 > int64(len(b)) {
			continue
		}
		at += 4 + int64(binary.BigEndian.Uint32(b[at:]))
		if at >= int64(len(b)) {
			continue
		}
		if x, err := readExif(b[at:]); err == nil && x.at > 0 && x.value == was {
			at += int64(x.at)
			v := make([]byte, 2)
			x.order.PutUint16(v, turned(was, quarters))
			list = append(list, change{at, b[at : at+2], v})
		}
	}
	return patch(p, st, list)
}
