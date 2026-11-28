package profile

import (
	"strings"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"decibel/internal/proto"
)

func code(err error) any {
	if err == nil {
		return nil
	}
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return err.Error()
}

func TestDEFVectors(t *testing.T) {
	b, err := os.ReadFile("../../../shared/vectors/def.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name  string
			Error *string
			Def   json.RawMessage
		}
	}
	json.Unmarshal(b, &f)
	for _, c := range f.Cases {
		_, err := ParseDEF(c.Def)
		var want any
		if c.Error != nil {
			want = *c.Error
		}
		if got := code(err); got != want {
			t.Errorf("%s: got %v want %v", c.Name, got, want)
		}
	}
}

func TestProfileVectors(t *testing.T) {
	b, _ := os.ReadFile("../../../shared/vectors/profiles.json")
	var f struct {
		ServerFP string `json:"server_fp"`
		Pub      string
		Cases    []struct {
			Name, Doc, Sig string
			Error          *string
		}
	}
	json.Unmarshal(b, &f)
	pub, _ := base64.RawURLEncoding.DecodeString(f.Pub)
	for _, c := range f.Cases {
		sig, _ := base64.RawURLEncoding.DecodeString(c.Sig)
		p, err := Verify([]byte(c.Doc), sig, ed25519.PublicKey(pub), f.ServerFP)
		var want any
		if c.Error != nil {
			want = *c.Error
		}
		if got := code(err); got != want {
			t.Errorf("%s: got %v want %v", c.Name, got, want)
		}
		if err == nil && (p.Name != "Max éè 🔥" || p.Effect == nil || p.UpdatedAt != 1763800000000) {
			t.Errorf("parsed wrong: %+v", p)
		}
	}
}

func TestProfileFieldLimits(t *testing.T) {
	k := ed25519.NewKeyFromSeed(make([]byte, 32))
	fp := "56475AA75463474C0285DF5DBF2BCAB7"
	sign := func(doc string) error {
		_, err := Verify([]byte(doc), ed25519.Sign(k, append([]byte(SigContext), doc...)), k.Public().(ed25519.PublicKey), fp)
		return err
	}
	base := `{"accent":"#ff8800","name":%s,"server_fp":"` + fp + `","updated_at":1,"v":1}`
	for _, bad := range []string{`""`, `"` + string(make([]byte, 0)) + `"`, `"12345678901234567890123456789012x"`} {
		if code(sign(sprintf(base, bad))) != "bad_profile" {
			t.Errorf("name %s accepted", bad)
		}
	}
	if code(sign(`{"accent":"red","name":"a","server_fp":"`+fp+`","updated_at":1,"v":1}`)) != "bad_profile" {
		t.Error("bad accent accepted")
	}
	if code(sign(`{"accent":"#ff8800","name":"a","server_fp":"`+fp+`","updated_at":1,"v":1,"extra":1}`)) != "bad_profile" {
		t.Error("unknown field accepted")
	}
}

func TestSelfExpressionFields(t *testing.T) {
	k := ed25519.NewKeyFromSeed(make([]byte, 32))
	fp := "56475AA75463474C0285DF5DBF2BCAB7"
	try := func(extra string) error {
		doc := `{"accent":"#ff8800","name":"Max","server_fp":"` + fp + `","updated_at":1,"v":1` + extra + `}`
		_, err := Verify([]byte(doc), ed25519.Sign(k, append([]byte(SigContext), doc...)), k.Public().(ed25519.PublicKey), fp)
		return err
	}
	h := strings.Repeat("a", 64)
	good := `,"pronouns":"he/him","theme":{"top":"#15131c","bottom":"#ff8f7e"},"name_style":{"font":"pixel","colors":["#ff8f7e","#f3d67a"],"glow":300},"tz":"Europe/Berlin",` +
		`"widgets":[{"kind":"games","title":"Playing","items":[{"title":"Valheim","note":"Viking builder","image":"` + h + `"}]},{"kind":"links","items":[{"label":"GitHub","url":"https://github.com/x"}]},{"kind":"text","title":"About","body":"hi"}]`
	if err := try(good); err != nil {
		t.Fatalf("good profile rejected: %v", err)
	}
	for name, extra := range map[string]string{
		"long pronouns":   `,"pronouns":"` + strings.Repeat("x", 41) + `"`,
		"bad theme":       `,"theme":{"top":"red","bottom":"#000000"}`,
		"unknown font":    `,"name_style":{"font":"comic"}`,
		"too many colors": `,"name_style":{"colors":["#000000","#000000","#000000","#000000","#000000"]}`,
		"glow":            `,"name_style":{"glow":5000}`,
		"tz":              `,"tz":"../etc/passwd"`,
		"widget kind":     `,"widgets":[{"kind":"iframe"}]`,
		"js link":         `,"widgets":[{"kind":"links","items":[{"label":"x","url":"javascript:alert(1)"}]}]`,
		"game image":      `,"widgets":[{"kind":"games","items":[{"title":"x","image":"https://evil/x.png"}]}]`,
		"9 widgets":       `,"widgets":[` + strings.TrimSuffix(strings.Repeat(`{"kind":"text","body":"a"},`, 9), ",") + `]`,
	} {
		if code(try(extra)) != "bad_profile" {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestNameplateAndDecoration(t *testing.T) {
	k := ed25519.NewKeyFromSeed(make([]byte, 32))
	fp := "56475AA75463474C0285DF5DBF2BCAB7"
	try := func(extra string) error {
		doc := `{"accent":"#ff8800","name":"Max","server_fp":"` + fp + `","updated_at":1,"v":1` + extra + `}`
		_, err := Verify([]byte(doc), ed25519.Sign(k, append([]byte(SigContext), doc...)), k.Public().(ed25519.PublicKey), fp)
		return err
	}
	h := strings.Repeat("b", 64)
	for _, ok := range []string{
		`,"nameplate":{"colors":["#15131c","#ff8f7e"],"angle":90}`,
		`,"nameplate":{"image":"` + h + `","opacity":500}`,
		`,"decoration":{"style":"glow","colors":["#ff8f7e"],"spin":true}`,
		`,"decoration":{"overlay":"` + h + `"}`,
		`,"decoration":{"moth":"rosie"}`,
		`,"decoration":{"style":"ring","moth":"dusk"}`,
	} {
		if err := try(ok); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"nameplate":{"colors":["#000000"]}`,
		`,"nameplate":{}`,
		`,"nameplate":{"colors":["#000000","#ffffff"],"image":"` + h + `"}`,
		`,"nameplate":{"image":"http://x/y.png"}`,
		`,"decoration":{"style":"blink"}`,
		`,"decoration":{"moth":"butterfly"}`,
		`,"decoration":{}`,
		`,"decoration":{"style":"ring","colors":["#000000","#000000","#000000"]}`,
	} {
		if code(try(bad)) != "bad_profile" {
			t.Errorf("%s accepted", bad)
		}
	}
}
