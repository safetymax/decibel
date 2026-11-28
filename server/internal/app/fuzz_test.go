package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/ident"
)

// Link codes, webhook posts and account tokens come from outside: no input may crash the server.
func FuzzOutsideInput(f *testing.F) {
	f.Add("decibel-link://host:7700/?fp=AA&c=1&s=x", []byte(`{"content":"hi","embeds":[{"title":"t","fields":[{"name":"a","value":"b"}]}]}`), "db1-abc")
	f.Add("://", []byte(`{"embeds":[{}],"username":"\u0000"}`), "")
	f.Fuzz(func(t *testing.T, code string, hook []byte, tok string) {
		parseLinkCode(code)
		var p WebhookPost
		if json.Unmarshal(hook, &p) == nil {
			webhookBody(&p)
		}
		ident.ParseAccountToken(tok)
	})
}
