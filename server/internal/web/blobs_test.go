package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"decibel/internal/hub/hubtest"
	"decibel/internal/proto"
)

func openBox(t *testing.T, e *env) (id string, tok []byte) {
	tok = bytes.Repeat([]byte{7}, 32)
	h := sha256.Sum256(tok)
	r, er := e.owner.Request("mailbox.open", map[string]any{"kind": "friend", "token_hash": proto.B64(h[:])})
	if er != nil {
		t.Fatal(er)
	}
	var out struct{ ID string }
	json.Unmarshal(r, &out)
	return out.ID, tok
}

func blobPut(t *testing.T, e *env, box string, tok []byte, body []byte) (int, map[string]any) {
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/mailbox/blob", bytes.NewReader(body))
	req.Header.Set("Authorization", "Mailbox "+box+":"+base64.RawURLEncoding.EncodeToString(tok))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func blobGet(t *testing.T, e *env, token, id string) (int, []byte) {
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/mailbox/blob/"+id, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func TestBlobDepositFetchDelete(t *testing.T) {
	e := newEnv(t)
	box, tok := openBox(t, e)
	data := bytes.Repeat([]byte("sealed"), 1000)
	st, out := blobPut(t, e, box, tok, data)
	if st != 200 || out["size"].(float64) != float64(len(data)) {
		t.Fatalf("put %d %v", st, out)
	}
	id := out["id"].(string)
	if st, b := blobGet(t, e, e.token, id); st != 200 || !bytes.Equal(b, data) {
		t.Fatalf("get %d len %d", st, len(b))
	}
	// Wrong token, empty body, unknown id, path tricks.
	if st, out := blobPut(t, e, box, bytes.Repeat([]byte{8}, 32), data); st != 401 || out["code"] != "refused" {
		t.Fatalf("wrong token %d %v", st, out)
	}
	if st, out := blobPut(t, e, box, tok, nil); st != 400 || out["code"] != "empty_file" {
		t.Fatalf("empty %d %v", st, out)
	}
	if st, _ := blobGet(t, e, e.token, "..%2F..%2Fd.db"); st != 404 {
		t.Fatalf("path trick %d", st)
	}
	// The owner's quota counts blobs.
	var q struct{ StoredBytes int64 `json:"stored_bytes"` }
	json.Unmarshal(mustReq(t, e, "mailbox.list"), &q)
	if q.StoredBytes != int64(len(data)) {
		t.Fatalf("stored %d", q.StoredBytes)
	}
	// Delete: gone from disk and from the API.
	mustReq(t, e, "mailbox.blob.delete", map[string]any{"ids": []string{id}})
	if st, _ := blobGet(t, e, e.token, id); st != 404 {
		t.Fatalf("after delete %d", st)
	}
	if _, err := os.Stat(filepath.Join(e.app.BlobDir(), id)); !os.IsNotExist(err) {
		t.Fatal("file still on disk")
	}
}

func TestBlobOnlyOwnerCanFetch(t *testing.T) {
	e := newEnv(t)
	box, tok := openBox(t, e)
	_, out := blobPut(t, e, box, tok, []byte("secret-ish"))
	inv := mustReq(t, e, "invite.create", map[string]any{})
	var iv struct{ Code string }
	json.Unmarshal(inv, &iv)
	other, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(9), &proto.Join{Invite: iv.Code, AcceptRules: true})
	if er != nil {
		t.Fatal(er)
	}
	var w struct{ SessionToken string `json:"session_token"` }
	json.Unmarshal(other.Welcome, &w)
	if st, _ := blobGet(t, e, w.SessionToken, out["id"].(string)); st != 404 {
		t.Fatalf("stranger got %d", st)
	}
	if st, _ := blobGet(t, e, "nope", out["id"].(string)); st != 401 {
		t.Fatalf("no session got %d", st)
	}
}

func TestBlobLimits(t *testing.T) {
	e := newEnv(t)
	box, tok := openBox(t, e)
	e.app.C().DM.BlobMaxMB = 1
	if st, out := blobPut(t, e, box, tok, make([]byte, 1<<20+1)); st != 413 || out["code"] != "too_large" {
		t.Fatalf("too large %d %v", st, out)
	}
	e.app.C().DM.QuotaMBPerOwner = 1
	blobPut(t, e, box, tok, make([]byte, 700<<10))
	if st, out := blobPut(t, e, box, tok, make([]byte, 700<<10)); st != 507 || out["code"] != "mailbox_full" {
		t.Fatalf("quota %d %v", st, out)
	}
}

func TestBlobPruneSweepsOldAndOrphans(t *testing.T) {
	e := newEnv(t)
	box, tok := openBox(t, e)
	_, out := blobPut(t, e, box, tok, []byte("old"))
	orphan := filepath.Join(e.app.BlobDir(), "AAAAAAAAAAAAAAAAAAAAAAAA")
	os.WriteFile(orphan, []byte("x"), 0o600)
	if n := e.app.PruneBlobs(1 << 62); n != 1 {
		t.Fatalf("pruned %d", n)
	}
	for _, p := range []string{filepath.Join(e.app.BlobDir(), out["id"].(string)), orphan} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still there", p)
		}
	}
}

func mustReq(t *testing.T, e *env, typ string, d ...any) json.RawMessage {
	t.Helper()
	var body any = map[string]any{}
	if len(d) > 0 {
		body = d[0]
	}
	r, er := e.owner.Request(typ, body)
	if er != nil {
		t.Fatalf("%s: %v", typ, er)
	}
	return r
}
