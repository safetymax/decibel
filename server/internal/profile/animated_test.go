package profile

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

// makeGIF: frames as gray levels per quarter ([4]uint8: TL, TR, BL, BR), each shown delayCS centiseconds.
func makeGIF(t *testing.T, delayCS int, frames ...[4]uint8) []byte {
	t.Helper()
	pal := color.Palette{}
	for i := 0; i < 256; i++ {
		pal = append(pal, color.Gray{uint8(i)})
	}
	g := &gif.GIF{}
	for _, f := range frames {
		img := image.NewPaletted(image.Rect(0, 0, 64, 64), pal)
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				q := 0
				if x >= 32 {
					q++
				}
				if y >= 32 {
					q += 2
				}
				img.SetColorIndex(x, y, f[q])
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delayCS)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func all(v uint8) [4]uint8 { return [4]uint8{v, v, v, v} }

func TestAnimatedPictures(t *testing.T) {
	black, white := all(0), all(255)
	cases := []struct {
		name  string
		data  []byte
		flash bool
	}{
		{"fast black/white", makeGIF(t, 10, black, white, black, white), true},
		{"slow black/white (1 s per frame)", makeGIF(t, 100, black, white), false},
		{"subtle change", makeGIF(t, 5, all(120), all(128), all(120), all(128)), false},
		{"one corner flashes", makeGIF(t, 10, [4]uint8{0, 60, 60, 60}, [4]uint8{255, 60, 60, 60}), true},
		{"still", makeGIF(t, 10, black), false},
	}
	for _, c := range cases {
		err := CheckAnimation(c.data)
		if (err != nil) != c.flash {
			t.Errorf("%s: err = %v, want flash=%v", c.name, err, c.flash)
		}
	}
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00"), []byte("ANIM")...)
	if code(CheckAnimation(webp)) != "animated_format" {
		t.Error("animated webp accepted")
	}
	if CheckAnimation([]byte("\xff\xd8\xff jpeg")) != nil {
		t.Error("jpeg refused")
	}
}
