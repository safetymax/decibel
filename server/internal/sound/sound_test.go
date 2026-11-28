package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

// wav builds a mono 16-bit WAV with a sine of the given amplitude (0..1).
func wav(rate, ms int, amp float64, channels uint16) []byte {
	n := rate * ms / 1000
	b := make([]byte, 44+2*n)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], channels)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i := 0; i < n; i++ {
		v := amp * math.Sin(2*math.Pi*440*float64(i)/float64(rate))
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(v*32767)))
	}
	return b
}

func TestCheck(t *testing.T) {
	// A sine at amplitude 0.14 has RMS ~ -20 dBFS: the calm target.
	info, err := Check(wav(24000, 1500, 0.14, 1))
	if err != nil || info.DurationMs != 1500 || info.RMSdB > -19 || info.RMSdB < -21 {
		t.Fatalf("calm clip refused: %v %+v", err, info)
	}
	if _, err := Check(wav(24000, 1500, 0.9, 1)); err != ErrLoud {
		t.Fatalf("loud clip: %v", err)
	}
	if _, err := Check(wav(24000, 6000, 0.1, 1)); err != ErrLong {
		t.Fatalf("long clip: %v", err)
	}
	if _, err := Check(wav(24000, 1000, 0.1, 2)); err != ErrFormat {
		t.Fatalf("stereo clip: %v", err)
	}
	if _, err := Check(wav(24000, 1000, 0, 1)); err != ErrEmpty {
		t.Fatalf("silent clip: %v", err)
	}
	if _, err := Check([]byte("OggS not a wav at all, definitely not, nope, padding padding")); err != ErrFormat {
		t.Fatalf("not a wav: %v", err)
	}
}
