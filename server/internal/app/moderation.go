package app

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
)

func (a *App) registerModeration() {
	h := a.Hub
	h.Register("mod.kick", a.modAction("kick", perm.KICK))
	h.Register("mod.ban", a.modAction("ban", perm.BAN))
	h.Register("mod.timeout", a.modAction("timeout", perm.TIMEOUT))
	h.Register("mod.unban", a.modUnban)
	h.Register("mod.purge", a.modPurge)
	h.Register("server.raid", a.serverRaid)
	h.Register("audit.list", a.auditList)
	h.Register("bans.list", a.bansList)
}

func (a *App) modAction(action string, bit uint64) hub.HandlerFunc {
	return func(s *hub.Session, d json.RawMessage) (any, error) {
		var req struct {
			Token   string `json:"token"`
			Reason  string `json:"reason"`
			Seconds int64  `json:"seconds"`
			Share   bool   `json:"share"` // ban: publish it in this server's shared ban list
		}
		if err := parse(d, &req); err != nil {
			return nil, err
		}
		target, err := tokenKey(req.Token)
		if err != nil {
			return nil, err
		}
		if err := a.need(s.Key(), 0, bit); err != nil {
			return nil, err
		}
		if !a.outranks(s.Key(), target) {
			return nil, proto.Err("forbidden", "you can't moderate someone with an equal or higher role")
		}
		if len(req.Reason) > 500 {
			req.Reason = req.Reason[:500]
		}
		detail := req.Reason
		switch action {
		case "kick":
			if err := a.Store.RemoveMember(target); err != nil {
				return nil, err
			}
			a.disconnect(target, "kicked")
		case "ban":
			if err := a.Store.Ban(target, req.Reason, s.Key()); err != nil {
				return nil, err
			}
			if req.Share {
				a.Store.SetBanShared(target, true)
				detail += " (shared)"
			}
			a.disconnect(target, "banned")
		case "timeout":
			if req.Seconds < 0 || req.Seconds > 28*24*3600 {
				return nil, proto.Err("bad_request", "timeout must be 0..28 days")
			}
			until := int64(0)
			if req.Seconds > 0 {
				until = time.Now().Add(time.Duration(req.Seconds) * time.Second).UnixMilli()
				a.voiceKick(target, "timeout")
			}
			if err := a.Store.SetTimeout(target, until); err != nil {
				return nil, err
			}
			detail = fmt.Sprintf("%ds %s", req.Seconds, req.Reason)
			if m, _ := a.Store.Member(target); m != nil {
				a.Hub.BroadcastAll("members.update", map[string]any{"member": a.memberView(*m)})
			}
		}
		a.Store.Audit(s.Key(), action, req.Token, detail)
		return nil, nil
	}
}

func (a *App) disconnect(target ed25519.PublicKey, why string) {
	a.voiceKick(target, why)
	a.Hub.BroadcastAll("members.update", map[string]any{"removed": ident.AccountToken(target), "reason": why})
	for _, sess := range a.Hub.SessionsFor(target) {
		sess.Close(hub.CloseKicked, why)
	}
}

func (a *App) modUnban(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ Token string `json:"token"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	target, err := tokenKey(req.Token)
	if err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.BAN); err != nil {
		return nil, err
	}
	if err := a.Store.Unban(target); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "unban", req.Token, "")
	return nil, nil
}

func (a *App) modPurge(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		Token     string `json:"token"`
		Count     int    `json:"count"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), req.ChannelID, perm.MANAGE_MESSAGES); err != nil {
		return nil, err
	}
	if req.Count < 1 || req.Count > 100 {
		return nil, proto.Err("bad_request", "count must be 1..100")
	}
	var author []byte
	if req.Token != "" {
		k, err := tokenKey(req.Token)
		if err != nil {
			return nil, err
		}
		author = k
	}
	ids, err := a.Store.Purge(req.ChannelID, author, req.Count)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		a.Hub.Broadcast(req.ChannelID, "msg.deleted", map[string]any{"id": id, "channel_id": req.ChannelID})
	}
	a.Store.Audit(s.Key(), "purge", req.Token, fmt.Sprintf("%d messages in channel %d", len(ids), req.ChannelID))
	return map[string]any{"deleted": len(ids)}, nil
}

func (a *App) serverRaid(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ On bool `json:"on"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	v := ""
	if req.On {
		v = "1"
	}
	a.Store.SetMeta("raid", v)
	a.Store.Audit(s.Key(), "raid", "", fmt.Sprint(req.On))
	a.Hub.BroadcastAll("server.update", map[string]any{"raid": req.On})
	return nil, nil
}

func (a *App) auditList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ Before int64 `json:"before"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !a.C().Label.ModLogPublic {
		if err := a.need(s.Key(), 0, perm.VIEW_AUDIT); err != nil {
			return nil, err
		}
	}
	es, err := a.Store.AuditList(req.Before, 100)
	return map[string]any{"entries": es}, err
}

func (a *App) bansList(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.BAN); err != nil {
		return nil, err
	}
	b, err := a.Store.Bans()
	return map[string]any{"bans": b}, err
}
