package profile

import (
	"math"
	"strconv"
)

// Flash check (photosensitivity). Each animated layer gets a luminance proxy
// L(t) = opacity(t) * relLum(hueRotate(baseColor, hue(t))) * alpha, sampled at
// 60 Hz over 2 loops. A transition is a change of >= 0.1 against the last
// extreme in the opposite direction of the previous transition. More than 2
// transitions inside any 1000 ms window (more than 1 flash/s) is rejected.
// Stricter than WCAG 2.3.1 (3 flashes/s) on purpose. Ported 1:1 in validate.ts.

const flashDelta = 0.1

type rgb struct{ r, g, b float64 }

func parseHex(s string) (rgb, float64) {
	p := func(i int) float64 { v, _ := strconv.ParseUint(s[i:i+2], 16, 8); return float64(v) / 255 }
	c := rgb{p(1), p(3), p(5)}
	a := 1.0
	if len(s) == 9 {
		a = p(7)
	}
	return c, a
}

func lin(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func relLum(c rgb) float64 { return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b) }

// hueRotate rotates in HSL space by deg.
func hueRotate(c rgb, deg float64) rgb {
	if deg == 0 {
		return c
	}
	mx, mn := math.Max(c.r, math.Max(c.g, c.b)), math.Min(c.r, math.Min(c.g, c.b))
	l := (mx + mn) / 2
	if mx == mn {
		return c
	}
	d := mx - mn
	s := d / (1 - math.Abs(2*l-1))
	var h float64
	switch mx {
	case c.r:
		h = math.Mod((c.g-c.b)/d, 6)
	case c.g:
		h = (c.b-c.r)/d + 2
	default:
		h = (c.r-c.g)/d + 4
	}
	h = math.Mod(h*60+deg+720, 360)
	C := (1 - math.Abs(2*l-1)) * s
	X := C * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - C/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = C, X, 0
	case h < 120:
		r, g, b = X, C, 0
	case h < 180:
		r, g, b = 0, C, X
	case h < 240:
		r, g, b = 0, X, C
	case h < 300:
		r, g, b = X, 0, C
	default:
		r, g, b = C, 0, X
	}
	return rgb{r + m, g + m, b + m}
}

func baseColor(l map[string]any) (rgb, float64, float64) {
	switch l["kind"] {
	case "gradient":
		var sum rgb
		var a float64
		stops := l["stops"].([]any)
		for _, s := range stops {
			c, al := parseHex(s.(map[string]any)["color"].(string))
			sum.r, sum.g, sum.b, a = sum.r+c.r, sum.g+c.g, sum.b+c.b, a+al
		}
		n := float64(len(stops))
		return rgb{sum.r / n, sum.g / n, sum.b / n}, a / n, 1
	case "image":
		op, _ := asInt(l["opacity"])
		return rgb{1, 1, 1}, 1, float64(op) / 1000 // unknown content: assume white (worst case)
	case "name":
		var sum rgb
		cs := l["colors"].([]any)
		for _, s := range cs {
			c, _ := parseHex(s.(string))
			sum.r, sum.g, sum.b = sum.r+c.r, sum.g+c.g, sum.b+c.b
		}
		n := float64(len(cs))
		return rgb{sum.r / n, sum.g / n, sum.b / n}, 1, 1
	default:
		c, a := parseHex(l["color"].(string))
		return c, a, 1
	}
}

type key struct {
	at float64
	v  map[string]float64
}

func keysOf(l map[string]any) []key {
	raw, _ := l["keys"].([]any)
	out := make([]key, 0, len(raw))
	for _, kv := range raw {
		m := kv.(map[string]any)
		k := key{v: map[string]float64{}}
		for name, v := range m {
			i, _ := asInt(v)
			if name == "at" {
				k.at = float64(i)
			} else {
				k.v[name] = float64(i)
			}
		}
		out = append(out, k)
	}
	return out
}

// interp returns the value of prop at phase (0..1000), or (0,false) if no key sets it.
func interp(keys []key, prop string, phase float64, ease bool) (float64, bool) {
	var pts []key
	for _, k := range keys {
		if _, ok := k.v[prop]; ok {
			pts = append(pts, k)
		}
	}
	if len(pts) == 0 {
		return 0, false
	}
	if phase <= pts[0].at {
		return pts[0].v[prop], true
	}
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		if phase <= b.at {
			if b.at == a.at {
				return b.v[prop], true
			}
			f := (phase - a.at) / (b.at - a.at)
			if ease {
				f = f * f * (3 - 2*f)
			}
			return a.v[prop] + (b.v[prop]-a.v[prop])*f, true
		}
	}
	return pts[len(pts)-1].v[prop], true
}

// coverage approximates how much of the card the layer still covers after its
// x/y translation and scale keys, so sliding or scaling a bright layer on and
// off the card counts as a brightness change.
func coverage(keys []key, phase float64, ease bool) float64 {
	x, _ := interp(keys, "x", phase, ease)
	y, _ := interp(keys, "y", phase, ease)
	sc, ok := interp(keys, "scale", phase, ease)
	if !ok {
		sc = 1000
	}
	s := sc / 1000
	span := func(c float64) float64 { return math.Max(0, math.Min(1, c+s/2)-math.Max(0, c-s/2)) }
	return span(0.5+x/1000) * span(0.5+y/1000)
}

func flashes(d *DEF) bool {
	dur := float64(d.DurationMs)
	total := dur
	if d.Loop {
		total = 2 * dur
	}
	dt := 1000.0 / 60
	for _, l := range d.Layers {
		if _, ok := l["keys"]; !ok {
			continue
		}
		keys := keysOf(l)
		ease := l["easing"] == "ease"
		c, alpha, baseOp := baseColor(l)
		var times []float64
		ref, dir := math.NaN(), 0
		for i := 0; float64(i)*dt <= total; i++ {
			t := float64(i) * dt
			phase := math.Min(t/dur, 1) * 1000
			if d.Loop {
				phase = math.Mod(t, dur) / dur * 1000
			}
			op := baseOp
			if v, ok := interp(keys, "opacity", phase, ease); ok {
				op = v / 1000
			}
			hue, _ := interp(keys, "hue", phase, ease)
			L := op * alpha * relLum(hueRotate(c, hue)) * coverage(keys, phase, ease)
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
	}
	return false
}
