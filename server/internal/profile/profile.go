package profile

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"decibel/internal/proto"
)

// SigContext is prepended to the document bytes before signing.
const SigContext = "decibel-profile-v1\x00"

const MaxDocBytes = 64 << 10

var accentRE = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Profile is a verified profile document. The signed text itself is what
// servers store and forward; clients verify it again.
type Profile struct {
	V         int             `json:"v"`
	ServerFP  string          `json:"server_fp"`
	Name      string          `json:"name"`
	Bio       string          `json:"bio,omitempty"`
	Accent    string          `json:"accent"`
	Avatar    string          `json:"avatar,omitempty"`
	Banner    string          `json:"banner,omitempty"`
	Status    string          `json:"status,omitempty"`
	Effect    json.RawMessage `json:"effect,omitempty"`
	UpdatedAt int64           `json:"updated_at"`
	// Self Expression Update (2026-11-25): all optional.
	Pronouns  string     `json:"pronouns,omitempty"`
	Theme     *Theme     `json:"theme,omitempty"`
	NameStyle *NameStyle `json:"name_style,omitempty"`
	// TZ is an IANA time zone ("Europe/Berlin"), shared only if the user turns local time on.
	TZ      string   `json:"tz,omitempty"`
	Widgets []Widget `json:"widgets,omitempty"`
	// Profiles 3: art behind the name in member lists, and a decoration around the avatar.
	Nameplate  *Nameplate  `json:"nameplate,omitempty"`
	Decoration *Decoration `json:"decoration,omitempty"`
	// Bot: this account is run by a program (clients show a "Bot" tag). Self-declared.
	Bot bool `json:"bot,omitempty"`

	DEF *DEF `json:"-"`
}

// Theme colors the profile card from top to bottom.
type Theme struct {
	Top    string `json:"top"`
	Bottom string `json:"bottom"`
}

// NameStyle: how the display name is drawn in chat, member lists and cards.
type NameStyle struct {
	Font   string   `json:"font,omitempty"`
	Colors []string `json:"colors,omitempty"`
	Glow   int      `json:"glow,omitempty"`
}

// NameFonts are the fonts every client bundles (no font is ever fetched from the internet).
var NameFonts = map[string]bool{"default": true, "rounded": true, "serif": true, "mono": true, "hand": true, "pixel": true, "display": true}

// Widget is one block on the profile: games, links or a text section.
type Widget struct {
	Kind  string       `json:"kind"`
	Title string       `json:"title,omitempty"`
	Body  string       `json:"body,omitempty"`
	Items []WidgetItem `json:"items,omitempty"`
}

// Nameplate: a gradient (2..4 colors) or an uploaded picture behind the name in member lists.
type Nameplate struct {
	Colors  []string `json:"colors,omitempty"`
	Angle   int      `json:"angle,omitempty"`
	Image   string   `json:"image,omitempty"`
	Opacity int      `json:"opacity,omitempty"` // 0 = default (600), else 100..1000
}

// Decoration around the avatar: a drawn frame and/or an uploaded transparent overlay.
type Decoration struct {
	Style   string   `json:"style,omitempty"` // ring, double, glow, dashed, dots
	Colors  []string `json:"colors,omitempty"`
	Overlay string   `json:"overlay,omitempty"`
	// Spin turns the frame slowly (one turn in 12 s); never fast.
	Spin bool `json:"spin,omitempty"`
	// Moth: one of the built-in moths sits on the picture's corner (drawn by the app; nothing uploaded).
	Moth string `json:"moth,omitempty"`
}

var decoStyles = map[string]bool{"": true, "ring": true, "double": true, "glow": true, "dashed": true, "dots": true}
var decoMoths = map[string]bool{"": true, "rosie": true, "luna": true, "dusk": true}

type WidgetItem struct {
	Title string `json:"title,omitempty"`
	Note  string `json:"note,omitempty"`
	Image string `json:"image,omitempty"`
	Label string `json:"label,omitempty"`
	URL   string `json:"url,omitempty"`
}

var (
	tzRE   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+\-]*(/[A-Za-z0-9_+\-]+){0,2}$`)
	linkRE = regexp.MustCompile(`^https?://[^\s<>"]{1,290}$`)
)

func runes(s string) int { return utf8.RuneCountInString(s) }

// checkExtras validates the Self Expression fields.
func (p *Profile) checkExtras() error {
	if runes(p.Pronouns) > 40 {
		return bad("pronouns must be at most 40 characters")
	}
	if t := p.Theme; t != nil && (!accentRE.MatchString(t.Top) || !accentRE.MatchString(t.Bottom)) {
		return bad("theme colors must be #rrggbb")
	}
	if n := p.NameStyle; n != nil {
		if n.Font != "" && !NameFonts[n.Font] {
			return bad("unknown name font")
		}
		if len(n.Colors) > 4 || n.Glow < 0 || n.Glow > 1000 {
			return bad("name style: up to 4 colors, glow 0..1000")
		}
		for _, c := range n.Colors {
			if !accentRE.MatchString(c) {
				return bad("name colors must be #rrggbb")
			}
		}
	}
	if n := p.Nameplate; n != nil {
		if (len(n.Colors) == 0) == (n.Image == "") || len(n.Colors) == 1 || len(n.Colors) > 4 || n.Angle < 0 || n.Angle > 359 || (n.Opacity != 0 && (n.Opacity < 100 || n.Opacity > 1000)) || (n.Image != "" && !hashRE.MatchString(n.Image)) {
			return bad("nameplate: 2..4 colors or one uploaded picture, angle 0..359, opacity 100..1000")
		}
		for _, c := range n.Colors {
			if !accentRE.MatchString(c) {
				return bad("nameplate colors must be #rrggbb")
			}
		}
	}
	if d := p.Decoration; d != nil {
		if !decoStyles[d.Style] || !decoMoths[d.Moth] || len(d.Colors) > 2 || (d.Style == "" && d.Overlay == "" && d.Moth == "") || (d.Overlay != "" && !hashRE.MatchString(d.Overlay)) {
			return bad("decoration: a frame style, a moth and/or an uploaded overlay, up to 2 colors")
		}
		for _, c := range d.Colors {
			if !accentRE.MatchString(c) {
				return bad("decoration colors must be #rrggbb")
			}
		}
	}
	if p.TZ != "" && (len(p.TZ) > 64 || !tzRE.MatchString(p.TZ)) {
		return bad("bad time zone")
	}
	if len(p.Widgets) > 8 {
		return bad("at most 8 widgets")
	}
	for _, w := range p.Widgets {
		if runes(w.Title) > 40 {
			return bad("widget titles: at most 40 characters")
		}
		switch w.Kind {
		case "text":
			if runes(w.Body) > 1000 || len(w.Items) > 0 {
				return bad("text widget: body up to 1000 characters, no items")
			}
		case "games":
			if len(w.Items) > 12 || w.Body != "" {
				return bad("games widget: up to 12 games")
			}
			for _, it := range w.Items {
				if t := runes(it.Title); t < 1 || t > 64 || runes(it.Note) > 120 || it.URL != "" || it.Label != "" || (it.Image != "" && !hashRE.MatchString(it.Image)) {
					return bad("game: title 1..64, note up to 120, image = uploaded file")
				}
			}
		case "links":
			if len(w.Items) > 8 || w.Body != "" {
				return bad("links widget: up to 8 links")
			}
			for _, it := range w.Items {
				if l := runes(it.Label); l < 1 || l > 40 || !linkRE.MatchString(it.URL) || it.Title != "" || it.Image != "" || it.Note != "" {
					return bad("link: label 1..40 and an http(s) address")
				}
			}
		default:
			return bad("unknown widget kind")
		}
	}
	return nil
}

func bad(msg string) error { return proto.Err("bad_profile", msg) }

// Verify checks the signature over SigContext||doc, the server binding, and field limits.
func Verify(doc, sig []byte, pub ed25519.PublicKey, serverFP string) (*Profile, error) {
	if len(doc) > MaxDocBytes {
		return nil, bad("profile too large")
	}
	if !ed25519.Verify(pub, append([]byte(SigContext), doc...), sig) {
		return nil, proto.Err("bad_sig", "profile signature does not verify")
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.DisallowUnknownFields()
	var p Profile
	if err := dec.Decode(&p); err != nil {
		return nil, bad(err.Error())
	}
	if p.ServerFP != serverFP {
		return nil, proto.Err("wrong_server", "this profile was signed for another server")
	}
	n := utf8.RuneCountInString(p.Name)
	switch {
	case p.V != 1:
		return nil, bad("unsupported version")
	case n < 1 || n > 32 || strings.TrimSpace(p.Name) == "":
		return nil, bad("name must be 1..32 characters")
	case utf8.RuneCountInString(p.Bio) > 1000:
		return nil, bad("bio must be at most 1000 characters")
	case utf8.RuneCountInString(p.Status) > 64:
		return nil, bad("status must be at most 64 characters")
	case !accentRE.MatchString(p.Accent):
		return nil, bad("accent must be #rrggbb")
	case p.Avatar != "" && !hashRE.MatchString(p.Avatar), p.Banner != "" && !hashRE.MatchString(p.Banner):
		return nil, bad("bad asset hash")
	case p.UpdatedAt <= 0:
		return nil, bad("updated_at required")
	}
	if err := p.checkExtras(); err != nil {
		return nil, err
	}
	if len(p.Effect) > 0 && string(p.Effect) != "null" {
		d, err := ParseDEF(p.Effect)
		if err != nil {
			return nil, err
		}
		p.DEF = d
	}
	return &p, nil
}

// Assets lists every asset hash the profile references.
func (p *Profile) Assets() []string {
	var out []string
	for _, h := range []string{p.Avatar, p.Banner} {
		if h != "" {
			out = append(out, h)
		}
	}
	if p.Nameplate != nil && p.Nameplate.Image != "" {
		out = append(out, p.Nameplate.Image)
	}
	if p.Decoration != nil && p.Decoration.Overlay != "" {
		out = append(out, p.Decoration.Overlay)
	}
	for _, w := range p.Widgets {
		for _, it := range w.Items {
			if it.Image != "" {
				out = append(out, it.Image)
			}
		}
	}
	if p.DEF != nil {
		for _, l := range p.DEF.Layers {
			for _, f := range []string{"asset", "shape"} {
				if s, _ := l[f].(string); hashRE.MatchString(s) {
					out = append(out, s)
				}
			}
		}
	}
	return out
}
