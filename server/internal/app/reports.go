package app

// Reports to moderators: any member can flag a message they can see; members with Manage messages
// get a queue (Server settings > Reports) and a live count. The reported text is copied as evidence.
// Moderators see who reported; the author does not. Nothing leaves this server.

import (
	"encoding/json"
	"strings"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

var reportReasons = map[string]bool{"spam": true, "harassment": true, "hate": true, "nsfw": true, "danger": true, "other": true}

const reportsPerHour = 10

func (a *App) registerReports() {
	h := a.Hub
	h.Register("report.create", a.reportCreate)
	h.Register("reports.list", a.reportsList)
	h.Register("report.resolve", a.reportResolve)
}

func (a *App) reportCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64  `json:"message_id"`
		Reason    string `json:"reason"`
		Note      string `json:"note"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !reportReasons[req.Reason] {
		return nil, proto.Err("bad_request", "pick a reason")
	}
	m, err := a.Store.Message(req.MessageID)
	if err != nil || m == nil {
		return nil, proto.Err("not_found", "that message is gone")
	}
	if a.Perms(s.Key(), m.ChannelID)&perm.VIEW == 0 {
		return nil, proto.Err("not_found", "that message is gone")
	}
	if m.Author == ident.AccountToken(s.Key()) {
		return nil, proto.Err("bad_request", "you can't report your own message")
	}
	if a.Store.HasOpenReport(m.ID, s.Key()) {
		return map[string]any{"already": true}, nil
	}
	if a.Store.ReportsSince(s.Key(), time.Now().Add(-time.Hour).UnixMilli()) >= reportsPerHour {
		return nil, proto.Err("rate_limited", "you sent a lot of reports this hour; the moderators will look at those first")
	}
	note := strings.TrimSpace(req.Note)
	if r := []rune(note); len(r) > 500 {
		note = string(r[:500])
	}
	name := m.Webhook
	if name == "" {
		name = a.Store.ProfileName(m.AuthorKey)
	}
	if _, err := a.Store.CreateReport(store.Report{MessageID: m.ID, ChannelID: m.ChannelID, AuthorName: name, Body: m.Body, Reason: req.Reason, Note: note}, s.Key(), m.AuthorKey); err != nil {
		return nil, err
	}
	a.pushReportCount()
	return map[string]any{}, nil
}

func (a *App) reportsList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Resolved bool `json:"resolved"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_MESSAGES); err != nil {
		return nil, err
	}
	rs, err := a.Store.Reports(!req.Resolved, 200)
	return map[string]any{"reports": rs, "open": a.Store.OpenReports()}, err
}

func (a *App) reportResolve(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64  `json:"message_id"`
		Outcome   string `json:"outcome"` // dismissed | removed | warned | timed_out | banned
		Note      string `json:"note"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_MESSAGES); err != nil {
		return nil, err
	}
	switch req.Outcome {
	case "dismissed", "removed", "warned", "timed_out", "banned":
	default:
		return nil, proto.Err("bad_request", "unknown outcome")
	}
	if r := []rune(req.Note); len(r) > 500 {
		req.Note = string(r[:500])
	}
	n, err := a.Store.ResolveReports(req.MessageID, s.Key(), req.Outcome, req.Note)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		a.Store.Audit(s.Key(), "report.resolve", req.Outcome, req.Note)
	}
	a.pushReportCount()
	return map[string]any{"resolved": n}, nil
}

// pushReportCount tells connected moderators how many messages wait for a look.
func (a *App) pushReportCount() {
	n := a.Store.OpenReports()
	for _, s := range a.Hub.Sessions() {
		if a.Perms(s.Key(), 0)&perm.MANAGE_MESSAGES != 0 {
			s.Send("reports.count", map[string]any{"open": n})
		}
	}
}
