package admin

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Community directories: listing this server (opt-in, owner only to turn on/off).
func (p *Panel) directoryStatus(w http.ResponseWriter, r *http.Request, s session) {
	c := p.A.C()
	d := c.Directory
	out := map[string]any{"listed": d.Listed, "about": d.About, "tags": d.Tags, "lang": d.Lang, "owner": p.owner(s), "name": c.Server.Name}
	if l := p.A.Listing(); l != nil {
		out["listing"] = l
		out["link"] = l.Link
	} else if d.Listed {
		out["problem"] = "The listing's invite is gone. Save once to make a new one."
	}
	writeJSON(w, 200, out)
}

func (p *Panel) directorySet(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Listed *bool     `json:"listed"`
		About  *string   `json:"about"`
		Tags   *[]string `json:"tags"`
		Lang   *string   `json:"lang"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	patch := map[string]any{}
	if req.Listed != nil {
		patch["listed"] = *req.Listed
	}
	if req.About != nil {
		patch["about"] = strings.TrimSpace(*req.About)
	}
	if req.Tags != nil {
		tags := []any{}
		for _, t := range *req.Tags {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
		patch["tags"] = tags
	}
	if req.Lang != nil {
		patch["lang"] = strings.ToLower(strings.TrimSpace(*req.Lang))
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), map[string]any{"directory": patch}, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// Shared ban lists: which other servers' lists this server follows (and how).
func (p *Panel) banFollows(w http.ResponseWriter, r *http.Request, s session) {
	fs, err := p.A.Store.BanFollows()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	type row struct {
		ID        int64  `json:"id"`
		Address   string `json:"address"`
		Name      string `json:"name"`
		Mode      string `json:"mode"`
		Count     int    `json:"count"`
		FetchedAt int64  `json:"fetched_at"`
		Error     string `json:"error"`
	}
	rows := []row{}
	for _, f := range fs {
		rows = append(rows, row{f.ID, f.Address, f.Name, f.Mode, len(f.Entries), f.FetchedAt, f.Error})
	}
	shared, _ := p.A.Store.SharedBans()
	writeJSON(w, 200, map[string]any{"follows": rows, "shared": len(shared), "link": p.A.InviteLinkNoCode()})
}

func (p *Panel) banFollowSet(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Action string `json:"action"` // add | mode | remove | refresh | accept
		Link   string `json:"link"`
		ID     int64  `json:"id"`
		Mode   string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	var err error
	switch req.Action {
	case "add":
		_, err = p.A.FollowBanList(strings.TrimSpace(req.Link), req.Mode)
	case "mode":
		if req.Mode != "notify" && req.Mode != "block" {
			jsonErr(w, 400, "unknown mode")
			return
		}
		err = p.A.Store.SetBanFollowMode(req.ID, req.Mode)
	case "remove":
		err = p.A.Store.DeleteBanFollow(req.ID)
	case "refresh":
		p.A.RefreshBanFollows(r.Context())
	case "accept":
		p.A.AcceptBanList(r.Context(), req.ID)
	default:
		jsonErr(w, 400, "unknown action")
		return
	}
	if err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	p.A.Store.Audit(p.actor(s), "banlist."+req.Action, req.Link, req.Mode)
	writeJSON(w, 200, map[string]any{"ok": true})
}
