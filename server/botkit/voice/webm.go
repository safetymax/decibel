package voice

import (
	"bufio"
	"errors"
	"io"
	"time"
)

// A small streaming WebM reader for Opus audio (what YouTube serves as format 251 and yt-dlp can pipe
// out): it walks the EBML elements and returns each Opus packet from SimpleBlocks / Blocks, so a bot can
// pass YouTube audio straight into voice without decoding or ffmpeg.

const (
	idSegment     = 0x18538067
	idCluster     = 0x1F43B675
	idSimpleBlock = 0xA3
	idBlockGroup  = 0xA0
	idBlock       = 0xA1
	idTracks      = 0x1654AE6B
	idTrackEntry  = 0xAE
	idCodecID     = 0x86
	idTrackNumber = 0xD7
)

// WebM reads Opus packets from a WebM stream.
type WebM struct {
	r       *bufio.Reader
	pending [][]byte
	track   uint64 // the Opus track (0 = not known yet: take the first track's blocks)
	opus    bool
	curNum  uint64
	curOpus bool
}

func NewWebM(r io.Reader) *WebM { return &WebM{r: bufio.NewReaderSize(r, 64<<10)} }

var ErrNotOpus = errors.New("webm: no Opus audio track")

// readVint reads an EBML variable-length integer; mask=true strips the length marker (sizes), false keeps
// it (element ids). unknown reports an all-ones size ("unknown length", used for live streams).
func (w *WebM) readVint(mask bool) (v uint64, n int, unknown bool, err error) {
	b, err := w.r.ReadByte()
	if err != nil {
		return 0, 0, false, err
	}
	l := 1
	for m := byte(0x80); l <= 8 && b&m == 0; m >>= 1 {
		l++
	}
	if l > 8 {
		return 0, 0, false, errors.New("webm: bad vint")
	}
	v = uint64(b)
	if mask {
		v &= uint64(0xFF >> l)
	}
	ones := v == uint64(0xFF>>l)
	for i := 1; i < l; i++ {
		c, err := w.r.ReadByte()
		if err != nil {
			return 0, 0, false, err
		}
		v = v<<8 | uint64(c)
		ones = ones && c == 0xFF
	}
	return v, l, mask && ones, nil
}

func (w *WebM) skip(n uint64) error {
	_, err := io.CopyN(io.Discard, w.r, int64(n))
	return err
}

// Next returns the next Opus packet (io.EOF at the end).
func (w *WebM) Next() ([]byte, error) {
	for {
		if len(w.pending) > 0 {
			p := w.pending[0]
			w.pending = w.pending[1:]
			return p, nil
		}
		id, _, _, err := w.readVint(false)
		if err != nil {
			return nil, err
		}
		size, _, unknown, err := w.readVint(true)
		if err != nil {
			return nil, err
		}
		switch id {
		case idSegment, idCluster, idBlockGroup, idTracks:
			continue // descend into master elements (sizes may be unknown)
		case idTrackEntry:
			w.curNum, w.curOpus = 0, false
			continue
		case idTrackNumber, idCodecID:
			if unknown || size > 64 {
				return nil, errors.New("webm: bad track header")
			}
			b := make([]byte, size)
			if _, err := io.ReadFull(w.r, b); err != nil {
				return nil, err
			}
			if id == idTrackNumber {
				var n uint64
				for _, c := range b {
					n = n<<8 | uint64(c)
				}
				w.curNum = n
			} else {
				w.curOpus = string(b) == "A_OPUS"
			}
			if w.curNum != 0 && w.curOpus {
				w.track, w.opus = w.curNum, true
			}
			continue
		case idSimpleBlock, idBlock:
			if unknown || size > 1<<20 {
				return nil, errors.New("webm: bad block")
			}
			b := make([]byte, size)
			if _, err := io.ReadFull(w.r, b); err != nil {
				return nil, err
			}
			w.block(b)
			continue
		}
		if unknown {
			return nil, errors.New("webm: unknown size on a leaf element")
		}
		if err := w.skip(size); err != nil {
			return nil, err
		}
	}
}

// block splits a (Simple)Block into frames of the Opus track (no lacing or fixed-size lacing).
func (w *WebM) block(b []byte) {
	if len(b) < 4 {
		return
	}
	l := 1
	for m := byte(0x80); l <= 8 && b[0]&m == 0; m >>= 1 {
		l++
	}
	if l > 4 || len(b) < l+3 {
		return
	}
	track := uint64(b[0]) & uint64(0xFF>>l)
	for i := 1; i < l; i++ {
		track = track<<8 | uint64(b[i])
	}
	if w.track != 0 && track != w.track {
		return
	}
	flags := b[l+2]
	data := b[l+3:]
	switch flags & 0x06 {
	case 0: // no lacing
		w.pending = append(w.pending, data)
	case 0x04: // fixed-size lacing
		if len(data) < 1 {
			return
		}
		n := int(data[0]) + 1
		data = data[1:]
		if len(data)%n != 0 {
			return
		}
		sz := len(data) / n
		for i := 0; i < n; i++ {
			w.pending = append(w.pending, data[i*sz:(i+1)*sz])
		}
	}
	// Xiph / EBML lacing: not used for Opus by YouTube or ffmpeg; such blocks are dropped.
}

// HasOpus reports whether the stream declared an Opus track (known once the first packet was read).
func (w *WebM) HasOpus() bool { return w.opus }

// OpusDuration is how much audio one Opus packet holds (RFC 6716 TOC byte); 20 ms when unreadable.
func OpusDuration(p []byte) time.Duration {
	if len(p) == 0 {
		return 20 * time.Millisecond
	}
	cfg := p[0] >> 3
	var frame time.Duration
	switch {
	case cfg < 12: // SILK: 10, 20, 40, 60 ms
		frame = []time.Duration{10, 20, 40, 60}[cfg%4] * time.Millisecond
	case cfg < 16: // hybrid: 10, 20 ms
		frame = []time.Duration{10, 20}[cfg%2] * time.Millisecond
	default: // CELT: 2.5, 5, 10, 20 ms
		frame = []time.Duration{2500, 5000, 10000, 20000}[cfg%4] * time.Microsecond
	}
	count := 1
	switch p[0] & 3 {
	case 1, 2:
		count = 2
	case 3:
		if len(p) > 1 {
			count = int(p[1] & 0x3F)
		}
	}
	if d := frame * time.Duration(count); d > 0 && d <= 120*time.Millisecond {
		return d
	}
	return 20 * time.Millisecond
}
