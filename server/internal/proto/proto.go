// Package proto defines the wire format: JSON text frames over WebSocket and
// the exact byte strings that are signed during the handshake.
package proto

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/bits"
)

const (
	Version       = 1
	MaxFrameBytes = 256 << 10
	ServerAuthCtx = "decibel-server-auth-v1\x00"
	ClientAuthCtx = "decibel-client-auth-v1\x00"
)

// Frame is one protocol message: {"t": type, "id": request id, "d": payload}.
type Frame struct {
	T  string          `json:"t"`
	ID int64           `json:"id,omitempty"`
	D  json.RawMessage `json:"d,omitempty"`
}

// B64 is a byte string encoded as unpadded base64url in JSON.
type B64 []byte

func (b B64) MarshalJSON() ([]byte, error) {
	return json.Marshal(base64.RawURLEncoding.EncodeToString(b))
}

func (b *B64) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	d, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	*b = d
	return nil
}

// Error is both the payload of an "error" frame and a Go error.
type Error struct {
	Code    string `json:"code"`
	Msg     string `json:"msg,omitempty"`
	RetryMs int64  `json:"retry_ms,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Msg) }

func Err(code, msg string) *Error { return &Error{Code: code, Msg: msg} }

type Hello struct {
	V     int `json:"v"`
	Nonce B64 `json:"nonce"`
}

type ServerHello struct {
	V            int    `json:"v"`
	ServerPub    B64    `json:"server_pub"`
	Nonce        B64    `json:"nonce"`
	Sig          B64    `json:"sig"`
	PowChallenge B64    `json:"pow_challenge"`
	PowBits      int    `json:"pow_bits"`
	Name         string `json:"name"`
}

type Join struct {
	Invite      string `json:"invite,omitempty"`
	Password    string `json:"password,omitempty"`
	PowNonce    B64    `json:"pow_nonce,omitempty"`
	AcceptRules bool   `json:"accept_rules,omitempty"`
	SetupCode   string `json:"setup_code,omitempty"`
}

type Auth struct {
	AccountPub B64   `json:"account_pub"`
	Sig        B64   `json:"sig"`
	Join       *Join `json:"join,omitempty"`
	// Courier: not a member, only delivering sealed DM envelopes (the key is a throwaway).
	Courier bool `json:"courier,omitempty"`
}

func ServerAuthMessage(clientNonce, serverNonce []byte) []byte {
	return cat([]byte(ServerAuthCtx), clientNonce, serverNonce)
}

func ClientAuthMessage(serverNonce, clientNonce, serverPub []byte) []byte {
	return cat([]byte(ClientAuthCtx), serverNonce, clientNonce, serverPub)
}

// PowValid: SHA-256(challenge || pub || nonce) has at least bits leading zero bits.
func PowValid(challenge, pub, nonce []byte, need int) bool {
	if len(nonce) != 16 {
		return false
	}
	h := sha256.Sum256(cat(challenge, pub, nonce))
	n := 0
	for _, b := range h {
		if b == 0 {
			n += 8
			continue
		}
		n += bits.LeadingZeros8(b)
		break
	}
	return n >= need
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
