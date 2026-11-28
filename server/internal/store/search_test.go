package store

import (
	"path/filepath"
	"testing"
)

func TestSearchAndPins(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, b := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), []byte("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	c1, _ := s.CreateChannel(Channel{Kind: "text", Name: "one"})
	c2, _ := s.CreateChannel(Channel{Kind: "text", Name: "two"})
	m1, _ := s.CreateMessage(c1, a, "The creeper blew up my house", nil, nil)
	s.CreateMessage(c1, b, "Crème brûlée recipe https://example.com", nil, nil)
	s.CreateMessage(c2, a, "secret creeper farm", nil, nil)
	m4, _ := s.CreateMessage(c1, b, "file here", nil, []Attachment{{Hash: "h", Name: "x.png", Mime: "image/png", Size: 3}})

	got, err := s.Search(SearchQuery{Text: "creep", Channels: []int64{c1}})
	if err != nil || len(got) != 1 || got[0].ID != m1.ID {
		t.Fatalf("prefix search in one channel: %v %v", got, err)
	}
	if got, _ := s.Search(SearchQuery{Text: "creme", Channels: []int64{c1, c2}}); len(got) != 1 {
		t.Fatal("diacritics not folded")
	}
	if got, _ := s.Search(SearchQuery{Text: `"); DROP TABLE messages; --`, Channels: []int64{c1}}); got == nil {
		t.Fatal("hostile query broke search")
	}
	if got, _ := s.Search(SearchQuery{Channels: []int64{c1}, HasFile: true}); len(got) != 1 || got[0].ID != m4.ID {
		t.Fatal("has:file")
	}
	if got, _ := s.Search(SearchQuery{Channels: []int64{c1}, HasLink: true}); len(got) != 1 {
		t.Fatal("has:link")
	}
	if got, _ := s.Search(SearchQuery{Text: "creeper", Channels: []int64{c1, c2}, Author: a}); len(got) != 2 {
		t.Fatal("author filter")
	}
	s.EditMessage(m1.ID, "the zombie did it")
	if got, _ := s.Search(SearchQuery{Text: "creeper", Channels: []int64{c1}}); len(got) != 0 {
		t.Fatal("edited text still indexed")
	}
	s.DeleteMessage(m4.ID)
	if got, _ := s.Search(SearchQuery{Text: "file", Channels: []int64{c1}}); len(got) != 0 {
		t.Fatal("deleted message found")
	}

	m1b, _ := s.Message(m1.ID)
	if ok, _ := s.Pin(m1b, a, true, 1); !ok || !s.IsPinned(m1.ID) {
		t.Fatal("pin failed")
	}
	m2, _ := s.CreateMessage(c1, a, "another", nil, nil)
	if ok, _ := s.Pin(m2, a, true, 1); ok {
		t.Fatal("pin limit not enforced")
	}
	if ps, _ := s.Pins(c1); len(ps) != 1 {
		t.Fatal("pins list")
	}
	s.Pin(m1b, a, false, 1)
	if s.IsPinned(m1.ID) {
		t.Fatal("unpin failed")
	}
}
