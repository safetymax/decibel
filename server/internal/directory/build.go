package directory

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Source is one line of a directory's server list: a server's invite link (decibel://host:port/?fp=...)
// or "https://host:port FINGERPRINT". The fingerprint pins which server must have signed the listing.
type Source struct {
	Base string // https://host:port (http:// only for local tests)
	FP   string
}

// ParseSource reads one line; ok=false for blank lines and # comments.
func ParseSource(line string) (Source, bool, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return Source{}, false, nil
	}
	f := strings.Fields(line)
	u, err := url.Parse(f[0])
	if err != nil || u.Host == "" {
		return Source{}, false, fmt.Errorf("%q: not a link", f[0])
	}
	s := Source{FP: u.Query().Get("fp")}
	switch u.Scheme {
	case "decibel", "https":
		s.Base = "https://" + u.Host
	case "http":
		s.Base = "http://" + u.Host
	default:
		return Source{}, false, fmt.Errorf("%q: use the server's decibel:// invite link", f[0])
	}
	if len(f) > 1 {
		s.FP = f[1]
	}
	if s.FP == "" {
		return Source{}, false, fmt.Errorf("%q: no fingerprint (paste the server's invite link, it has fp=...)", f[0])
	}
	return s, true, nil
}

func getJSON(ctx context.Context, url string, out any) error {
	c := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}}}
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "decibel-server")
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return errNotThere
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

var errNotThere = fmt.Errorf("not there (404)")

// Fetch gets and checks one server's listing. TLS isn't trusted for identity (servers may use
// self-signed certificates); the listing's signature and fingerprint are.
func Fetch(ctx context.Context, s Source) (Listing, error) {
	var l Listing
	if err := getJSON(ctx, s.Base+"/api/listing", &l); err != nil {
		if err == errNotThere {
			return Listing{}, fmt.Errorf("not listed (the owner hasn't turned on directory listing)")
		}
		return Listing{}, err
	}
	if err := Verify(l); err != nil {
		return Listing{}, err
	}
	if l.Fingerprint != s.FP {
		return Listing{}, fmt.Errorf("signed by another server (fingerprint %s, expected %s)", l.Fingerprint, s.FP)
	}
	return l, nil
}

// Build reads a server list and returns the directory plus one problem line per server left out.
func Build(ctx context.Context, name, about, by string, lines []string) (Directory, []string) {
	d := Directory{V: 1, Name: name, About: about, By: by, At: time.Now().UnixMilli(), Entries: []Listing{}}
	var problems []string
	seen := map[string]bool{}
	for _, line := range lines {
		s, ok, err := ParseSource(line)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if !ok || seen[s.FP] {
			continue
		}
		seen[s.FP] = true
		l, err := Fetch(ctx, s)
		if err != nil {
			problems = append(problems, s.Base+": "+err.Error())
			continue
		}
		d.Entries = append(d.Entries, l)
	}
	return d, problems
}
