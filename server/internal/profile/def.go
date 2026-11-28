// Package profile verifies signed profile documents and validates the
// Decibel Effect Format (DEF): a declarative, executable-free effect spec.
// The same rules are ported to client/src/lib/def/validate.ts; both must
// pass shared/vectors/def.json.
package profile

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"

	"decibel/internal/proto"
)

var (
	rgbRE  = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	rgbaRE = regexp.MustCompile(`^#[0-9a-f]{8}$`)
	hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// field kinds
type fspec struct {
	kind     string // "int" | "enum" | "rgb" | "rgba" | "hash" | "shape" | "stops" | "colors"
	min, max int64
	enum     []string
}

func intf(min, max int64) fspec  { return fspec{kind: "int", min: min, max: max} }
func enumf(v ...string) fspec    { return fspec{kind: "enum", enum: v} }

var kinds = map[string]map[string]fspec{
	"gradient": {"stops": {kind: "stops"}, "angle": intf(0, 359)},
	"image": {"asset": {kind: "hash"}, "x": intf(0, 1000), "y": intf(0, 1000), "w": intf(0, 1000), "h": intf(0, 1000),
		"opacity": intf(0, 1000)},
	"particles": {"shape": {kind: "shape"}, "color": {kind: "rgb"}, "rate": intf(1, 40), "max": intf(1, 60),
		"life_ms": intf(200, 5000), "speed": intf(0, 1000), "gravity": intf(-1000, 1000), "area": enumf("card", "avatar", "name")},
	"frame": {"target": enumf("avatar", "card"), "color": {kind: "rgb"}, "width": intf(1, 12), "style": enumf("solid", "double", "glow")},
	"name":  {"colors": {kind: "colors"}, "glow": intf(0, 1000)},
}

var keyFields = map[string]fspec{"at": intf(0, 1000), "opacity": intf(0, 1000), "x": intf(-1000, 1000), "y": intf(-1000, 1000),
	"scale": intf(0, 4000), "rotate": intf(-3600, 3600), "hue": intf(0, 360)}

// DEF is the parsed effect (kept generic; the client renders it).
type DEF struct {
	V          int              `json:"v"`
	DurationMs int64            `json:"duration_ms"`
	Loop       bool             `json:"loop"`
	Trigger    string           `json:"trigger"`
	Layers     []map[string]any `json:"layers"`
}

func derr(code, msg string) error { return proto.Err(code, msg) }

func asInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	return i, err == nil
}

func checkField(name string, f fspec, v any) error {
	switch f.kind {
	case "int":
		i, ok := asInt(v)
		if !ok || i < f.min || i > f.max {
			return derr("def_field", name+" out of range")
		}
	case "enum":
		s, _ := v.(string)
		for _, e := range f.enum {
			if s == e {
				return nil
			}
		}
		return derr("def_field", name+" invalid")
	case "rgb":
		if s, _ := v.(string); !rgbRE.MatchString(s) {
			return derr("def_color", name+" must be #rrggbb")
		}
	case "hash":
		if s, _ := v.(string); !hashRE.MatchString(s) {
			return derr("def_field", name+" must be an asset hash")
		}
	case "shape":
		s, _ := v.(string)
		if s != "dot" && s != "spark" && s != "star" && !hashRE.MatchString(s) {
			return derr("def_field", "shape invalid")
		}
	case "stops":
		l, ok := v.([]any)
		if !ok || len(l) < 2 || len(l) > 6 {
			return derr("def_field", "gradient needs 2..6 stops")
		}
		for _, x := range l {
			m, ok := x.(map[string]any)
			if !ok || len(m) != 2 {
				return derr("def_field", "stop must have color and at")
			}
			if s, _ := m["color"].(string); !rgbaRE.MatchString(s) {
				return derr("def_color", "stop color must be #rrggbbaa")
			}
			if err := checkField("at", intf(0, 1000), m["at"]); err != nil {
				return err
			}
		}
	case "colors":
		l, ok := v.([]any)
		if !ok || len(l) < 1 || len(l) > 4 {
			return derr("def_field", "name needs 1..4 colors")
		}
		for _, x := range l {
			if s, _ := x.(string); !rgbRE.MatchString(s) {
				return derr("def_color", "colors must be #rrggbb")
			}
		}
	}
	return nil
}

// ParseDEF validates raw JSON. Error codes: def_version, def_duration, def_trigger,
// def_layers, def_kind, def_field, def_color, def_keys, def_flash.
func ParseDEF(raw []byte) (*DEF, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var top map[string]any
	if err := dec.Decode(&top); err != nil {
		return nil, derr("def_field", "effect is not a JSON object")
	}
	if v, ok := asInt(top["v"]); !ok || v != 1 {
		return nil, derr("def_version", "unsupported effect version")
	}
	dur, ok := asInt(top["duration_ms"])
	if !ok || dur < 400 || dur > 20000 {
		return nil, derr("def_duration", "duration must be 400..20000 ms")
	}
	trig, _ := top["trigger"].(string)
	if trig != "always" && trig != "hover" && trig != "open" {
		return nil, derr("def_trigger", "trigger must be always, hover or open")
	}
	loop, ok := top["loop"].(bool)
	if !ok {
		return nil, derr("def_field", "loop must be true or false")
	}
	for k := range top {
		switch k {
		case "v", "duration_ms", "trigger", "loop", "layers":
		default:
			return nil, derr("def_field", "unknown field "+k)
		}
	}
	layers, ok := top["layers"].([]any)
	if !ok || len(layers) < 1 || len(layers) > 8 {
		return nil, derr("def_layers", "an effect has 1..8 layers")
	}
	d := &DEF{V: 1, DurationMs: dur, Loop: loop, Trigger: trig}
	keyed := 0
	for _, lv := range layers {
		l, ok := lv.(map[string]any)
		if !ok {
			return nil, derr("def_kind", "layer must be an object")
		}
		kind, _ := l["kind"].(string)
		spec, ok := kinds[kind]
		if !ok {
			return nil, derr("def_kind", "unknown layer kind")
		}
		for name, f := range spec {
			v, present := l[name]
			if !present {
				return nil, derr("def_field", "missing "+name)
			}
			if err := checkField(name, f, v); err != nil {
				return nil, err
			}
		}
		for name, v := range l {
			if _, ok := spec[name]; ok || name == "kind" {
				continue
			}
			switch name {
			case "easing":
				if s, _ := v.(string); s != "linear" && s != "ease" {
					return nil, derr("def_field", "easing must be linear or ease")
				}
			case "keys":
				if err := checkKeys(v); err != nil {
					return nil, err
				}
				keyed++
			default:
				return nil, derr("def_field", "unknown field "+name)
			}
		}
		d.Layers = append(d.Layers, l)
	}
	if keyed > 3 {
		return nil, derr("def_keys", "at most 3 layers may be animated")
	}
	if flashes(d) {
		return nil, derr("def_flash", "this animation flashes too fast; slow it down")
	}
	return d, nil
}

func checkKeys(v any) error {
	l, ok := v.([]any)
	if !ok || len(l) < 1 || len(l) > 12 {
		return derr("def_keys", "keys must be a list of 1..12")
	}
	last := int64(-1)
	for _, kv := range l {
		k, ok := kv.(map[string]any)
		if !ok {
			return derr("def_keys", "key must be an object")
		}
		if _, ok := k["at"]; !ok {
			return derr("def_keys", "key needs at")
		}
		for name, v := range k {
			f, ok := keyFields[name]
			if !ok {
				return derr("def_field", "unknown key field "+name)
			}
			if err := checkField(name, f, v); err != nil {
				return err
			}
		}
		at, _ := asInt(k["at"])
		if at < last {
			return derr("def_keys", "keys must be in time order")
		}
		last = at
	}
	return nil
}
