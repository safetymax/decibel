package app

import (
	"context"
	"crypto/ed25519"

	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"decibel/internal/directory"
	"decibel/internal/ident"
	"decibel/internal/store"
)

// Shared ban lists (spec docs/superpowers/specs/2026-11-27-community-part2-design.md §2).
// Publishing: moderators tick "share" when banning; /api/banlist serves those, signed by the server key.
// Following: the host adds another server by its invite link (address + fingerprint, pinned). Lists
// are fetched hourly; a changed key stops the follow (never silent). Matches: "block" refuses the
// join, "notify" (default) lets them in and tells moderators through the reports queue. People who
// are already members are never removed automatically.

// BanList is this server's published list.
func (a *App) BanList() directory.BanList {
	bans, _ := a.Store.SharedBans()
	l := directory.BanList{Name: a.C().Server.Name, At: time.Now().UnixMilli()}
	for _, b := range bans {
		l.Entries = append(l.Entries, directory.BanEntry{Token: b.Token, Reason: b.Reason, At: b.At})
	}
	return directory.SignBanList(a.Key, l)
}

var errBadMode = errors.New(`mode is "notify" or "block"`)

// FollowBanList starts following a server's shared bans: link = its invite link (decibel://host:port/?fp=...).
func (a *App) FollowBanList(link, mode string) (int64, error) {
	if mode == "" {
		mode = "notify"
	}
	if mode != "notify" && mode != "block" {
		return 0, errBadMode
	}
	src, ok, err := directory.ParseSource(link)
	if err != nil || !ok {
		if err == nil {
			err = errors.New("paste the other server's invite link")
		}
		return 0, err
	}
	if src.FP == a.FP {
		return 0, errors.New("that is this server")
	}
	id, err := a.Store.AddBanFollow(src.Base, src.FP, mode)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return 0, errors.New("already following that server")
		}
		return 0, err
	}
	go a.RefreshBanFollows(context.Background())
	return id, nil
}

var banFetching atomic.Bool

// RefreshBanFollows fetches every followed list (hourly, and after a follow is added).
func (a *App) RefreshBanFollows(ctx context.Context) {
	if !banFetching.CompareAndSwap(false, true) {
		return
	}
	defer banFetching.Store(false)
	fs, err := a.Store.BanFollows()
	if err != nil {
		return
	}
	for _, f := range fs {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		l, err := directory.FetchBanList(c, f.Address, f.FP)
		cancel()
		if err != nil {
			msg, drop := err.Error(), false
			if errors.Is(err, directory.ErrKeyChanged) {
				msg, drop = "Stopped: this address now answers with another server's key. Follow it again only if its owner confirms the change.", true
			}
			if msg != f.Error {
				log.Printf("ban list %s: %s", f.Address, msg)
			}
			a.Store.UpdateBanFollow(f.ID, "", nil, msg, drop)
			continue
		}
		es := make([]store.BanEntry, 0, len(l.Entries))
		for _, e := range l.Entries {
			if _, err := ident.ParseAccountToken(e.Token); err == nil {
				es = append(es, store.BanEntry{Token: e.Token, Reason: trimRunes(e.Reason, 300), At: e.At})
			}
		}
		if added := newBanTokens(f.Entries, es); f.FetchedAt > 0 && added > 0 && !a.banGrowthOK(f, added) {
			msg := fmt.Sprintf("Paused: this list named %d new people today, more than the %d a day it may add by itself. The bans it had before still count. Look at the new names and press Accept to use them.", a.banGrowthToday(f.ID)+added, BanGrowthPerDay)
			if msg != f.Error {
				log.Printf("ban list %s paused (+%d today)", f.Address, added)
			}
			a.Store.UpdateBanFollow(f.ID, "", nil, msg, false)
			who := f.Name
			if who == "" {
				who = f.Address
			}
			a.SetOwnerNotice(fmt.Sprintf("banlist:%d", f.ID), "warn", "The ban list of "+who+" suddenly grew a lot, so it is paused. Check it on the Ban lists page.", "banlists")
			continue
		}
		a.Store.UpdateBanFollow(f.ID, trimRunes(l.Name, 64), es, "", false)
		a.SetOwnerNotice(fmt.Sprintf("banlist:%d", f.ID), "", "", "")
	}
	a.noticeSharedBanMembers()
}

// BanGrowthPerDay: a followed list may add this many people a day by itself; more pauses it until the
// owner accepts (a taken-over or careless server can't lock many people out at once).
const BanGrowthPerDay = 50

func newBanTokens(old, cur []store.BanEntry) int {
	had := make(map[string]bool, len(old))
	for _, e := range old {
		had[e.Token] = true
	}
	n := 0
	for _, e := range cur {
		if !had[e.Token] {
			n++
		}
	}
	return n
}

func growthKey(id int64) string { return fmt.Sprintf("banlist_growth:%d", id) }

// banGrowthToday: how many people the list added today (UTC day), from meta "<day> <n>".
func (a *App) banGrowthToday(id int64) int {
	var day string
	var n int
	fmt.Sscanf(a.Store.Meta(growthKey(id)), "%s %d", &day, &n)
	if day != time.Now().UTC().Format("2006-01-02") {
		return 0
	}
	return n
}

// banGrowthOK counts the additions and says whether they may be used (within the day's budget, or
// accepted by the owner with AcceptBanList).
func (a *App) banGrowthOK(f store.BanFollow, added int) bool {
	today := a.banGrowthToday(f.ID)
	accepted := a.Store.Meta(fmt.Sprintf("banlist_accept:%d", f.ID)) == "1"
	if !accepted && today+added > BanGrowthPerDay {
		return false
	}
	a.Store.SetMeta(fmt.Sprintf("banlist_accept:%d", f.ID), "")
	if accepted {
		today, added = 0, 0
	}
	a.Store.SetMeta(growthKey(f.ID), fmt.Sprintf("%s %d", time.Now().UTC().Format("2006-01-02"), today+added))
	return true
}

// AcceptBanList: the owner looked at a paused list; its next check uses all its entries.
func (a *App) AcceptBanList(ctx context.Context, id int64) {
	a.Store.SetMeta(fmt.Sprintf("banlist_accept:%d", id), "1")
	a.RefreshBanFollows(ctx)
}

func trimRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// sharedBanMatches: followed lists that name this account.
func (a *App) sharedBanMatches(token string) []struct {
	F store.BanFollow
	E store.BanEntry
} {
	fs, _ := a.Store.BanFollows()
	var out []struct {
		F store.BanFollow
		E store.BanEntry
	}
	for _, f := range fs {
		if f.Error != "" && len(f.Entries) == 0 {
			continue
		}
		for _, e := range f.Entries {
			if e.Token == token {
				out = append(out, struct {
					F store.BanFollow
					E store.BanEntry
				}{f, e})
			}
		}
	}
	return out
}

// sharedBanCheck (Guard.SharedBan): blocks the join when a "block" list names them; "notify" lists
// let them in and tell moderators once they're a member.
func (a *App) sharedBanCheck(pub ed25519.PublicKey) string {
	tok := ident.AccountToken(pub)
	ms := a.sharedBanMatches(tok)
	notify := false
	for _, m := range ms {
		if m.F.Mode == "block" {
			who := m.F.Name
			if who == "" {
				who = m.F.Address
			}
			log.Printf("join refused: %s is on the followed ban list of %s", tok[:12], who)
			return "this server doesn't accept this account (it was banned on a server whose ban list this server follows)"
		}
		notify = true
	}
	if notify {
		go func() {
			time.Sleep(2 * time.Second) // the join finishes first
			a.noticeSharedBanMembers()
		}()
	}
	return ""
}

// noticeSharedBanMembers tells moderators (reports queue, once per list and person) about members
// that a followed list names.
func (a *App) noticeSharedBanMembers() {
	fs, _ := a.Store.BanFollows()
	made := false
	for _, f := range fs {
		for _, e := range f.Entries {
			pub, err := ident.ParseAccountToken(e.Token)
			if err != nil || !a.Store.IsMember(pub) {
				continue
			}
			if !a.Store.MarkBanSeen(f.ID, e.Token) {
				continue
			}
			from := f.Name
			if from == "" {
				from = f.Address
			}
			body := fmt.Sprintf("Banned on %s", from)
			if e.Reason != "" {
				body += ": " + e.Reason
			}
			r := store.Report{MessageID: -time.Now().UnixMicro(), AuthorName: a.Store.ProfileName(pub), Body: body, Reason: "shared_ban", Note: "From the shared ban list of " + from + ". Nothing was done automatically; decide here."}
			if _, err := a.Store.CreateReport(r, a.Key.Public().(ed25519.PublicKey), pub); err == nil {
				made = true
			}
		}
	}
	if made {
		a.pushReportCount()
	}
}

func (a *App) startBanFollows() {
	go func() {
		time.Sleep(20 * time.Second)
		for {
			a.RefreshBanFollows(context.Background())
			time.Sleep(time.Hour)
		}
	}()
}
