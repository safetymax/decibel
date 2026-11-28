package apps

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"sync"
)

// Official apps ship inside the server binary, so every host has them without installing anything
// (Watch Together, ...). Their sources live in internal/apps/official/<id>/; each carries a copy of the app
// SDK (apps/sdk/decibel-app.js, kept identical by TestOfficialSDKCopies).
//
//go:embed all:official
var officialFS embed.FS

var (
	officialOnce sync.Once
	official     []*Manifest
)

// Official lists the apps built into the server.
func Official() []*Manifest {
	officialOnce.Do(func() {
		ents, _ := fs.ReadDir(officialFS, "official")
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			sub, err := fs.Sub(officialFS, "official/"+e.Name())
			if err != nil {
				continue
			}
			b, err := fs.ReadFile(sub, "manifest.json")
			if err != nil {
				continue
			}
			var m Manifest
			if json.Unmarshal(b, &m) != nil || m.check() != nil || m.ID != e.Name() {
				continue
			}
			m.Official = true
			m.files = http.FS(sub)
			official = append(official, &m)
		}
	})
	return official
}
