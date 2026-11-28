package profile

import (
	"bytes"
	"testing"
)

func TestGIFBombRefused(t *testing.T) {
	// 13-byte header claiming a 65535 x 65535 canvas, a global color table, one tiny image
	bomb := []byte("GIF89a\xff\xff\xff\xff\x80\x00\x00\x00\x00\x00\xff\xff\xff,\x00\x00\x00\x00\xff\xff\xff\xff\x00\x02\x02D\x01\x00;")
	if !GIFTooBig(bytes.NewReader(bomb)) {
		t.Fatal("bomb not detected")
	}
	if err := checkGIF(bomb); err == nil {
		t.Fatal("bomb accepted")
	}
	small := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	if GIFTooBig(bytes.NewReader(small)) || checkGIF(small) != nil {
		t.Fatal("small GIF refused")
	}
}
