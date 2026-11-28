package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/portmap"
)

func TestServerReachRequest(t *testing.T) {
	e := newEnv(t)
	e.app.PortMap = portmap.Static(portmap.Status{Err: "upnp: no router", Updated: nowForTest()})
	r, er := e.owner.Request("server.reach", nil)
	if er != nil {
		t.Fatal(er)
	}
	var rep struct {
		Verdict string   `json:"verdict"`
		Fix     []string `json:"fix"`
	}
	json.Unmarshal(r, &rep)
	if rep.Verdict != "no" || len(rep.Fix) == 0 {
		t.Fatalf("report %s", r)
	}
	m := e.join(7)
	if _, er := m.Request("server.reach", nil); er == nil || er.Code != "forbidden" {
		t.Fatalf("members without MANAGE_SERVER must not run the check: %v", er)
	}
}
