package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"decibel/internal/hub"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Volunteer DM mailboxes (spec 2026-11-24-decibel-friends-dms-design.md): members keep sealed
// inboxes here; couriers (anyone holding a mailbox token, connecting with a throwaway key) deposit
// envelopes. The server never sees content or the sender's identity.

const (
	maxEnvelope     = 64 << 10
	mailboxPerMin   = 60
	maxMailboxesPer = 500
)

type boxLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *boxLimiter) allow(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	cut := time.Now().Add(-time.Minute)
	h := l.hits[id][:0]
	for _, t := range l.hits[id] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= mailboxPerMin {
		l.hits[id] = h
		return false
	}
	l.hits[id] = append(h, time.Now())
	return true
}

var depositLimit boxLimiter

func (a *App) registerDM() {
	h := a.Hub
	h.Register("mailbox.open", a.mailboxOpen)
	h.Register("mailbox.close", a.mailboxClose)
	h.Register("mailbox.list", a.mailboxList)
	h.Register("mailbox.fetch", a.mailboxFetch)
	h.Register("mailbox.ack", a.mailboxAck)
	h.Register("dm.card.get", a.dmCardGet)
	h.Register("mailbox.device.forget", a.mailboxDeviceForget)
	h.Register("mailbox.keys.put", a.mailboxKeysPut)
	h.Register("dm.card.set", a.dmCardSet)
	h.Register("friend.keys", a.friendKeys)
	h.Register("friend.request", a.friendRequest)
	h.Register("mailbox.blob.delete", a.mailboxBlobDelete)
	h.RegisterCourier("mailbox.deposit", a.mailboxDeposit)
	h.RegisterCourier("mailbox.keys.take", a.mailboxKeysTake)
}

func (a *App) dmOn() error {
	if !a.C().DM.Mailboxes {
		return proto.Err("dm_off", "this server doesn't keep DM mailboxes")
	}
	return nil
}

// AdmitCourier lets anyone connect to deliver sealed envelopes when mailboxes are on.
func (a *App) AdmitCourier(s *hub.Session) error { return a.dmOn() }

func (a *App) quota() int64 { return int64(a.C().DM.QuotaMBPerOwner) << 20 }

func (a *App) mailboxOpen(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Kind      string    `json:"kind"`
		TokenHash proto.B64 `json:"token_hash"`
		ExpiresAt int64     `json:"expires_at"`
		Uses      int       `json:"uses"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	// group: one per group DM, its token shared with the group's members (M3b).
	if req.Kind != "friend" && req.Kind != "request" && req.Kind != "self" && req.Kind != "group" {
		return nil, proto.Err("bad_request", "kind must be friend, request, self or group")
	}
	if len(req.TokenHash) != 32 {
		return nil, proto.Err("bad_request", "token_hash must be 32 bytes")
	}
	if !a.Store.HasMailbox(s.Key()) && a.Store.MailboxOwners() >= a.C().DM.MaxMailboxOwners {
		return nil, proto.Err("dm_full", "this server keeps no more DM mailboxes; use another server")
	}
	if ms, _ := a.Store.Mailboxes(s.Key()); len(ms) >= maxMailboxesPer {
		return nil, proto.Err("too_many", "you have too many mailboxes on this server")
	}
	if req.Uses == 0 {
		req.Uses = -1
	}
	id, err := a.Store.OpenMailbox(s.Key(), req.Kind, req.TokenHash, req.ExpiresAt, req.Uses)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id}, nil
}

func (a *App) mailboxClose(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ ID string `json:"id"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.Store.CloseMailbox(s.Key(), req.ID); err != nil {
		return nil, proto.Err("not_found", "no such mailbox")
	}
	return nil, nil
}

func (a *App) mailboxList(s *hub.Session, d json.RawMessage) (any, error) {
	ms, err := a.Store.Mailboxes(s.Key())
	if err != nil {
		return nil, err
	}
	return map[string]any{"mailboxes": ms, "quota_bytes": a.quota(), "stored_bytes": a.Store.OwnerStored(s.Key()), "enabled": a.C().DM.Mailboxes}, nil
}

type envelopeView struct {
	ID         int64     `json:"id"`
	MailboxID  string    `json:"mailbox_id"`
	MsgID      string    `json:"msg_id"`
	Body       proto.B64 `json:"body"`
	ReceivedAt int64     `json:"received_at"`
}

func view(e store.Envelope) envelopeView {
	return envelopeView{e.ID, e.MailboxID, e.MsgID, e.Body, e.ReceivedAt}
}

func (a *App) mailboxFetch(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		AfterID int64  `json:"after_id"`
		Device  string `json:"device"` // multi-device: only what this device hasn't acked
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if len(req.Device) > 64 {
		return nil, proto.Err("bad_request", "device id too long")
	}
	var es []store.Envelope
	var err error
	if req.Device != "" {
		a.Store.SeenDevice(s.Key(), req.Device)
		es, err = a.Store.FetchFor(s.Key(), req.Device, req.AfterID, 100)
	} else {
		es, err = a.Store.Fetch(s.Key(), req.AfterID, 100)
	}
	if err != nil {
		return nil, err
	}
	out := make([]envelopeView, 0, len(es))
	for _, e := range es {
		out = append(out, view(e))
	}
	return map[string]any{"envelopes": out, "more": len(es) == 100}, nil
}

func (a *App) mailboxAck(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		IDs    []int64 `json:"ids"`
		Device string  `json:"device"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if len(req.IDs) > 500 || len(req.Device) > 64 {
		return nil, proto.Err("bad_request", "too many ids")
	}
	if req.Device != "" {
		a.Store.SeenDevice(s.Key(), req.Device)
		return nil, a.Store.AckFor(s.Key(), req.Device, req.IDs)
	}
	return nil, a.Store.Ack(s.Key(), req.IDs)
}

func (a *App) mailboxKeysPut(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Device string `json:"device"` // to count remaining keys when sending none
		Keys   []struct {
			Device   string    `json:"device"`
			KeyID    string    `json:"key_id"`
			Key      proto.B64 `json:"key"`
			Fallback bool      `json:"fallback"`
		} `json:"keys"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	if len(req.Keys) > 100 {
		return nil, proto.Err("bad_request", "at most 100 keys at once")
	}
	keys := make([]store.PreKey, 0, len(req.Keys))
	dev := req.Device
	for _, k := range req.Keys {
		if len(k.Key) > 256 || len(k.Device) > 64 || len(k.KeyID) > 64 || k.Device == "" {
			return nil, proto.Err("bad_request", "bad key")
		}
		dev = k.Device
		keys = append(keys, store.PreKey{Device: k.Device, KeyID: k.KeyID, Key: k.Key, Fallback: k.Fallback})
	}
	if dev != "" && a.Store.CountPreKeys(s.Key(), dev)+len(keys) > 200 {
		return nil, proto.Err("too_many", "at most 200 keys per device")
	}
	if err := a.Store.PutPreKeys(s.Key(), keys); err != nil {
		return nil, err
	}
	return map[string]any{"left": a.Store.CountPreKeys(s.Key(), dev)}, nil
}

func (a *App) checkDeposit(id string, token []byte) ([]byte, error) {
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	owner, err := a.Store.CheckToken(id, token)
	if err != nil {
		// Same answer for "no such mailbox" and "wrong token": don't confirm which mailboxes exist.
		return nil, proto.Err("refused", "this mailbox doesn't accept your messages")
	}
	return owner, nil
}

func (a *App) mailboxDeposit(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MailboxID string    `json:"mailbox_id"`
		Token     proto.B64 `json:"token"`
		MsgID     string    `json:"msg_id"`
		Body      proto.B64 `json:"body"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if len(req.Body) == 0 || len(req.Body) > maxEnvelope || len(req.MsgID) == 0 || len(req.MsgID) > 64 {
		return nil, proto.Err("bad_request", "envelope must be 1 byte to 64 KB with a message id")
	}
	owner, err := a.checkDeposit(req.MailboxID, req.Token)
	if err != nil {
		return nil, err
	}
	if !depositLimit.allow(req.MailboxID) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many messages to this mailbox, try again soon", RetryMs: 5000}
	}
	e, err := a.Store.Deposit(req.MailboxID, req.MsgID, req.Body, owner, a.quota())
	switch err {
	case nil:
	case store.ErrDuplicate:
		return map[string]any{"duplicate": true}, nil
	case store.ErrMailboxFull:
		return nil, proto.Err("mailbox_full", "this person's mailbox on this server is full")
	default:
		return nil, err
	}
	for _, sess := range a.Hub.SessionsFor(owner) {
		sess.Send("mailbox.new", map[string]any{"envelope": view(*e)})
	}
	return nil, nil
}

func (a *App) mailboxKeysTake(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MailboxID string    `json:"mailbox_id"`
		Token     proto.B64 `json:"token"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	owner, err := a.checkDeposit(req.MailboxID, req.Token)
	if err != nil {
		return nil, err
	}
	if !depositLimit.allow("keys:" + req.MailboxID) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "try again soon", RetryMs: 5000}
	}
	keys, err := a.Store.TakePreKeys(owner)
	if err != nil {
		return nil, err
	}
	return map[string]any{"keys": keys, "card": json.RawMessage(orNull(a.Store.Card(owner)))}, nil
}

func orNull(b []byte) []byte {
	if len(b) == 0 {
		return []byte("null")
	}
	return b
}

// dmCardSet publishes the member's signed DM card (JSON object, made and signed by the client).
func (a *App) dmCardSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Card json.RawMessage `json:"card"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	if len(req.Card) < 2 || len(req.Card) > 16<<10 || req.Card[0] != '{' {
		return nil, proto.Err("bad_request", "card must be a JSON object up to 16 KB")
	}
	return nil, a.Store.SetCard(s.Key(), req.Card)
}

// dmCardGet returns my own stored DM card (devices merge themselves into it before publishing).
func (a *App) dmCardGet(s *hub.Session, d json.RawMessage) (any, error) {
	return map[string]any{"card": json.RawMessage(orNull(a.Store.Card(s.Key())))}, nil
}

// mailboxDeviceForget: a removed device no longer holds up envelope deletion and loses its pre-keys.
func (a *App) mailboxDeviceForget(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Device string `json:"device"`
	}
	if err := parse(d, &req); err != nil || req.Device == "" || len(req.Device) > 64 {
		return nil, proto.Err("bad_request", "device id needed")
	}
	a.Store.ForgetDevice(s.Key(), req.Device)
	return nil, nil
}

var requestLimit boxLimiter

// friendKeys: a member asks for another member's DM card and pre-keys to send a friend request
// (only when that member takes requests on this server).
func (a *App) friendKeys(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ To string `json:"to"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	to, err := tokenKey(req.To)
	if err != nil {
		return nil, err
	}
	if !a.Store.IsMember(to) || a.Store.RequestBox(to) == "" {
		return nil, proto.Err("no_requests", "this person doesn't take friend requests here")
	}
	if !requestLimit.allow("keys:" + string(s.Key())) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many requests, try again soon", RetryMs: 10000}
	}
	keys, err := a.Store.TakePreKeys(to)
	if err != nil {
		return nil, err
	}
	return map[string]any{"keys": keys, "card": json.RawMessage(orNull(a.Store.Card(to)))}, nil
}

// friendRequest delivers a sealed friend request to a member's request mailbox on this server.
func (a *App) friendRequest(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		To    string    `json:"to"`
		MsgID string    `json:"msg_id"`
		Body  proto.B64 `json:"body"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.dmOn(); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	to, err := tokenKey(req.To)
	if err != nil {
		return nil, err
	}
	box := ""
	if a.Store.IsMember(to) {
		box = a.Store.RequestBox(to)
	}
	if box == "" {
		return nil, proto.Err("no_requests", "this person doesn't take friend requests here")
	}
	if len(req.Body) == 0 || len(req.Body) > maxEnvelope || len(req.MsgID) == 0 || len(req.MsgID) > 64 {
		return nil, proto.Err("bad_request", "bad request envelope")
	}
	// At most 10 requests per sender per minute window, and the box's own limit.
	if !requestLimit.allow("req:"+string(s.Key())) || !depositLimit.allow(box) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many friend requests, try again later", RetryMs: 30000}
	}
	e, err := a.Store.Deposit(box, req.MsgID, req.Body, to, a.quota())
	if err == store.ErrDuplicate {
		return nil, nil
	}
	if err == store.ErrMailboxFull {
		return nil, proto.Err("mailbox_full", "their mailbox on this server is full")
	}
	if err != nil {
		return nil, err
	}
	for _, sess := range a.Hub.SessionsFor(to) {
		sess.Send("mailbox.new", map[string]any{"envelope": view(*e)})
	}
	return nil, nil
}

// ---- encrypted DM attachments (blobs) ----

// BlobDir holds the encrypted DM attachment files (data/dmblobs).
func (a *App) BlobDir() string { return filepath.Join(a.C().Server.DataDir, "dmblobs") }

func (a *App) blobPath(id string) string { return filepath.Join(a.BlobDir(), id) }

// validBlobID: our ids are 24 base64url characters; anything else never touches the disk.
func validBlobID(id string) bool {
	if len(id) != 24 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// PutBlob stores an encrypted attachment deposited with a mailbox token. body is read up to the limit.
func (a *App) PutBlob(mailboxID string, token []byte, body io.Reader) (string, int64, error) {
	owner, err := a.checkDeposit(mailboxID, token)
	if err != nil {
		return "", 0, err
	}
	if !depositLimit.allow("blob:" + mailboxID) {
		return "", 0, &proto.Error{Code: "rate_limited", Msg: "too many attachments to this mailbox, try again soon", RetryMs: 5000}
	}
	limit := int64(a.C().DM.BlobMaxMB) << 20
	if err := os.MkdirAll(a.BlobDir(), 0o700); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(a.BlobDir(), ".up-*")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(body, limit+1))
	tmp.Close()
	if err != nil {
		return "", 0, proto.Err("bad_request", "upload interrupted")
	}
	if n == 0 {
		return "", 0, proto.Err("empty_file", "the attachment arrived empty")
	}
	if n > limit {
		return "", 0, proto.Err("too_large", fmt.Sprintf("attachments are limited to %d MB on this server", a.C().DM.BlobMaxMB))
	}
	id, err := a.Store.AddBlob(mailboxID, owner, n, a.quota())
	if err == store.ErrMailboxFull {
		return "", 0, proto.Err("mailbox_full", "this person's mailbox on this server is full")
	}
	if err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmp.Name(), a.blobPath(id)); err != nil {
		a.Store.DeleteBlobs(owner, []string{id})
		return "", 0, err
	}
	return id, n, nil
}

// OpenBlob opens one of owner's attachments for download.
func (a *App) OpenBlob(owner []byte, id string) (*os.File, error) {
	if !validBlobID(id) || !a.Store.BlobOwned(owner, id) {
		return nil, os.ErrNotExist
	}
	return os.Open(a.blobPath(id))
}

// mailboxBlobDelete: the owner drops attachments it has downloaded.
func (a *App) mailboxBlobDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ IDs []string `json:"ids"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if len(req.IDs) > 100 {
		return nil, proto.Err("bad_request", "at most 100 at once")
	}
	for _, id := range a.Store.DeleteBlobs(s.Key(), req.IDs) {
		if validBlobID(id) {
			os.Remove(a.blobPath(id))
		}
	}
	return nil, nil
}

// PruneBlobs deletes attachments older than cutoff and files nobody records any more.
func (a *App) PruneBlobs(cutoffMs int64) int {
	gone := a.Store.PruneBlobs(cutoffMs)
	for _, id := range gone {
		if validBlobID(id) {
			os.Remove(a.blobPath(id))
		}
	}
	known := a.Store.BlobIDs()
	if ents, err := os.ReadDir(a.BlobDir()); err == nil {
		for _, e := range ents {
			if validBlobID(e.Name()) && !known[e.Name()] {
				os.Remove(a.blobPath(e.Name()))
			}
		}
	}
	return len(gone)
}
