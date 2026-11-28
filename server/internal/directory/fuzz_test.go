package directory

import (
	"encoding/json"
	"testing"
)

func FuzzDirectoryInput(f *testing.F) {
	f.Add("https://friends.example.org:7700 56475AA75463474C0285DF5DBF2BCAB7", []byte(`{"v":1,"name":"x","fingerprint":"AA","sig":"x"}`))
	f.Add("decibel://host:1/?fp=ZZ", []byte(`{"entries":[{"token":"db1-x"}]}`))
	f.Fuzz(func(t *testing.T, line string, doc []byte) {
		ParseSource(line)
		var l Listing
		if json.Unmarshal(doc, &l) == nil {
			if Verify(l) == nil {
				t.Fatal("a fuzzed listing verified")
			}
		}
		var b BanList
		if json.Unmarshal(doc, &b) == nil {
			VerifyBanList(b, "56475AA75463474C0285DF5DBF2BCAB7")
		}
	})
}
