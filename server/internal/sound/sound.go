// Package sound checks soundboard clips: short, mono 16-bit PCM WAV files at a calm loudness.
// Clients normalize and trim clips before uploading; the server re-checks so a modified client
// can't put a loud or long sound on the board (no surprise noise for anyone).
package sound

import (
	"encoding/binary"
	"errors"
	"math"
)

const (
	MaxDurationMs = 5200
	MaxBytes      = 600 << 10
	// Loudness ceiling: RMS over the loudest 400 ms window and the sample peak, in dBFS.
	// Clients aim for -20 dB RMS with peaks under -3 dB; this leaves room for rounding.
	MaxWindowRMSdB = -14.0
	MaxPeakdB      = -0.5
)

type Info struct {
	DurationMs int     `json:"duration_ms"`
	RMSdB      float64 `json:"rms_db"`
	PeakdB     float64 `json:"peak_db"`
}

var (
	ErrFormat = errors.New("a sound must be a mono 16-bit WAV file (Decibel converts it for you when you add it in the app)")
	ErrLong   = errors.New("a sound can be at most 5 seconds long")
	ErrLoud   = errors.New("this sound is too loud; add it through the Decibel app, which evens out the volume")
	ErrEmpty  = errors.New("this sound is silent")
)

// Check parses a WAV file and enforces format, length and loudness.
func Check(data []byte) (Info, error) {
	if len(data) < 44 || len(data) > MaxBytes || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return Info{}, ErrFormat
	}
	var rate int
	var pcm []byte
	fmtOK := false
	for p := 12; p+8 <= len(data); {
		id := string(data[p : p+4])
		n := int(binary.LittleEndian.Uint32(data[p+4 : p+8]))
		body := p + 8
		if n < 0 || body+n > len(data) {
			n = len(data) - body // tolerate a truncated last chunk
		}
		switch id {
		case "fmt ":
			if n < 16 {
				return Info{}, ErrFormat
			}
			format := binary.LittleEndian.Uint16(data[body:])
			channels := binary.LittleEndian.Uint16(data[body+2:])
			rate = int(binary.LittleEndian.Uint32(data[body+4:]))
			bits := binary.LittleEndian.Uint16(data[body+14:])
			fmtOK = format == 1 && channels == 1 && bits == 16 && rate >= 8000 && rate <= 48000
		case "data":
			pcm = data[body : body+n]
		}
		p = body + n + n%2
	}
	if !fmtOK || pcm == nil {
		return Info{}, ErrFormat
	}
	samples := len(pcm) / 2
	dur := samples * 1000 / rate
	if dur > MaxDurationMs {
		return Info{}, ErrLong
	}
	if samples == 0 {
		return Info{}, ErrEmpty
	}
	win := rate * 400 / 1000
	if win > samples {
		win = samples
	}
	var peak, sum, maxWin float64
	sq := make([]float64, samples)
	for i := 0; i < samples; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / 32768
		if a := math.Abs(v); a > peak {
			peak = a
		}
		sq[i] = v * v
		sum += sq[i]
		if i >= win {
			sum -= sq[i-win]
		}
		if i >= win-1 && sum > maxWin {
			maxWin = sum
		}
	}
	db := func(x float64) float64 {
		if x <= 1e-9 {
			return -120
		}
		return 20 * math.Log10(x)
	}
	info := Info{DurationMs: dur, RMSdB: db(math.Sqrt(maxWin / float64(win))), PeakdB: db(peak)}
	if peak <= 1e-4 {
		return info, ErrEmpty
	}
	if info.RMSdB > MaxWindowRMSdB || info.PeakdB > MaxPeakdB {
		return info, ErrLoud
	}
	return info, nil
}
