package profile

import (
	"io"
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	"math"

	"decibel/internal/proto"
)

// Animated pictures (avatars, banners, emoji, effect assets) get the same flash rule as effects:
// more than 2 brightness swings of 10% inside any second rejects the file. Brightness is measured
// for the whole picture and for each quarter (a flash in one corner counts too). GIF frames are
// decoded; animated WebP and PNG can't be checked here, so they are refused with a clear message.

// LumFlashes reports whether a brightness series (t in ms, L 0..1) flashes too often.
func LumFlashes(ts, ls []float64) bool {
	var times []float64
	ref, dir := math.NaN(), 0
	for i, L := range ls {
		t := ts[i]
		if math.IsNaN(ref) {
			ref = L
			continue
		}
		delta := L - ref
		switch {
		case dir >= 0 && delta <= -flashDelta:
			dir, ref = -1, L
			times = append(times, t)
		case dir <= 0 && delta >= flashDelta:
			dir, ref = 1, L
			times = append(times, t)
		case (dir > 0 && L > ref) || (dir < 0 && L < ref):
			ref = L
		}
	}
	for i := range times {
		n := 0
		for j := i; j < len(times) && times[j]-times[i] < 1000; j++ {
			n++
		}
		if n > 2 {
			return true
		}
	}
	return false
}

// srgb8 -> linear lookup (relative luminance needs linear light).
var lin8 [256]float64

func init() {
	for i := range lin8 {
		lin8[i] = lin(float64(i) / 255)
	}
}

// regionLum returns the mean luminance of the whole image and its four quarters.
func regionLum(img *image.RGBA) [5]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	step := max(1, min(w, h)/64)
	var sum, n [5]float64
	for y := 0; y < h; y += step {
		for x := 0; x < w; x += step {
			o := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			p := img.Pix[o : o+4]
			a := float64(p[3]) / 255
			// Over a dark background (the app's), premultiplied: transparent counts as dark.
			L := (0.2126*lin8[p[0]]+0.7152*lin8[p[1]]+0.0722*lin8[p[2]])*a + 0.01*(1-a)
			q := 1
			if x >= w/2 {
				q++
			}
			if y >= h/2 {
				q += 2
			}
			sum[0] += L
			n[0]++
			sum[q] += L
			n[q]++
		}
	}
	var out [5]float64
	for i := range out {
		if n[i] > 0 {
			out[i] = sum[i] / n[i]
		}
	}
	return out
}

// CheckAnimation refuses animated pictures that flash. Still pictures and non-images pass.
func CheckAnimation(data []byte) error {
	switch {
	case bytes.HasPrefix(data, []byte("GIF8")):
		return checkGIF(data)
	case len(data) > 16 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) && bytes.Contains(data[12:min(len(data), 4096)], []byte("ANIM")):
		return proto.Err("animated_format", "animated WebP can't be checked for flashing: please use a GIF")
	case bytes.HasPrefix(data, []byte("\x89PNG")) && bytes.Contains(data[:min(len(data), 4096)], []byte("acTL")):
		return proto.Err("animated_format", "animated PNG can't be checked for flashing: please use a GIF")
	}
	return nil
}

// MaxGIFPixels: a GIF's canvas may hold at most this many pixels before the server decodes it (a
// few bytes can claim 65535x65535 and make decoding allocate gigabytes).
const MaxGIFPixels = 4096 * 4096

// GIFTooBig reports whether a GIF claims a canvas too large to decode safely.
func GIFTooBig(r io.Reader) bool {
	c, err := gif.DecodeConfig(r)
	return err == nil && c.Width*c.Height > MaxGIFPixels
}

func checkGIF(data []byte) error {
	if GIFTooBig(bytes.NewReader(data)) {
		return proto.Err("too_large", "this GIF is too large (at most 4096×4096 pixels)")
	}
	// many frames of a big canvas add up too
	if c, err := gif.DecodeConfig(bytes.NewReader(data)); err == nil && c.Width*c.Height*bytes.Count(data, []byte{0x21, 0xF9, 0x04}) > 400_000_000 {
		return proto.Err("too_large", "this GIF has too many large frames")
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) <= 1 {
		return nil // broken or still: nothing animates
	}
	if len(g.Image) > 2000 {
		return proto.Err("too_large", "too many frames")
	}
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Dx(), b.Dy()
	}
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	var series [5][]float64
	var ts []float64
	t := 0.0
	// Two loops, like effects: the jump from the last frame back to the first counts too.
	for loop := 0; loop < 2; loop++ {
		for i, fr := range g.Image {
			var prev *image.RGBA
			if g.Disposal != nil && g.Disposal[i] == gif.DisposalPrevious {
				prev = image.NewRGBA(canvas.Bounds())
				copy(prev.Pix, canvas.Pix)
			}
			draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
			l := regionLum(canvas)
			ts = append(ts, t)
			for k := range series {
				series[k] = append(series[k], l[k])
			}
			d := 10.0
			if i < len(g.Delay) && g.Delay[i] > 1 {
				d = float64(g.Delay[i]) // browsers show 0/1 as 10 (100 ms)
			}
			t += d * 10
			if g.Disposal != nil {
				switch g.Disposal[i] {
				case gif.DisposalBackground:
					draw.Draw(canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
				case gif.DisposalPrevious:
					copy(canvas.Pix, prev.Pix)
				}
			}
		}
	}
	for k := range series {
		if LumFlashes(ts, series[k]) {
			return proto.Err("def_flash", "this animation flashes (more than one bright-dark change per second). Slow it down or make the change smaller.")
		}
	}
	return nil
}
