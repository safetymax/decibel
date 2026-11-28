package web

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"decibel/internal/app"
)

// GitHub webhooks: point a repository's webhook at /api/webhooks/{id}/{token}/github (the same
// path Discord uses). The URL's token is the secret; JSON or form-encoded payloads both work.
// Each event becomes one short message; events we don't describe are skipped (204).

type ghUser struct {
	Login string `json:"login"`
}
type ghRepo struct {
	FullName string `json:"full_name"`
	HTMLURL  string `json:"html_url"`
}
type ghEvent struct {
	Action     string `json:"action"`
	Ref        string `json:"ref"`
	Compare    string `json:"compare"`
	Repository ghRepo `json:"repository"`
	Sender     ghUser `json:"sender"`
	Commits    []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
		} `json:"author"`
	} `json:"commits"`
	Release *struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	} `json:"release"`
	Issue *struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
	} `json:"issue"`
	PullRequest *struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		Merged  bool   `json:"merged"`
	} `json:"pull_request"`
	Comment *struct {
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
	} `json:"comment"`
	RefType string `json:"ref_type"`
	Forkee  *struct {
		FullName string `json:"full_name"`
	} `json:"forkee"`
}

// githubPayload reads the event body (JSON, or form field "payload").
func githubPayload(contentType string, body []byte) ([]byte, bool) {
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
		v, err := url.ParseQuery(string(body))
		if err != nil || v.Get("payload") == "" {
			return nil, false
		}
		return []byte(v.Get("payload")), true
	}
	return body, json.Valid(body)
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// githubPost turns one GitHub event into a webhook post ("" content = nothing to say).
func githubPost(event string, raw []byte) *app.WebhookPost {
	var e ghEvent
	if json.Unmarshal(raw, &e) != nil {
		return nil
	}
	repo := e.Repository.FullName
	who := e.Sender.Login
	var lines []string
	switch event {
	case "push":
		if len(e.Commits) == 0 {
			return nil
		}
		branch := strings.TrimPrefix(e.Ref, "refs/heads/")
		lines = append(lines, fmt.Sprintf("**%s** pushed %d commit%s to `%s` in %s", who, len(e.Commits), plural(len(e.Commits)), branch, repo))
		for i, c := range e.Commits {
			if i == 5 {
				lines = append(lines, fmt.Sprintf("… and %d more", len(e.Commits)-5))
				break
			}
			first, _, _ := strings.Cut(c.Message, "\n")
			lines = append(lines, fmt.Sprintf("`%s` %s", c.ID[:min(7, len(c.ID))], clip(first, 100)))
		}
		if e.Compare != "" {
			lines = append(lines, e.Compare)
		}
	case "release":
		if e.Release == nil || (e.Action != "published" && e.Action != "released") {
			return nil
		}
		name := e.Release.Name
		if name == "" {
			name = e.Release.TagName
		}
		lines = append(lines, fmt.Sprintf("**New release in %s: %s**", repo, name), clip(e.Release.Body, 600), e.Release.HTMLURL)
	case "issues":
		if e.Issue == nil || (e.Action != "opened" && e.Action != "closed" && e.Action != "reopened") {
			return nil
		}
		lines = append(lines, fmt.Sprintf("**%s** %s issue #%d in %s: %s", who, e.Action, e.Issue.Number, repo, clip(e.Issue.Title, 150)), e.Issue.HTMLURL)
	case "issue_comment":
		if e.Issue == nil || e.Comment == nil || e.Action != "created" {
			return nil
		}
		lines = append(lines, fmt.Sprintf("**%s** commented on #%d in %s: %s", who, e.Issue.Number, repo, clip(e.Issue.Title, 120)), "> "+clip(strings.ReplaceAll(e.Comment.Body, "\n", " "), 300), e.Comment.HTMLURL)
	case "pull_request":
		if e.PullRequest == nil {
			return nil
		}
		act := e.Action
		if act == "closed" && e.PullRequest.Merged {
			act = "merged"
		}
		if act != "opened" && act != "closed" && act != "merged" && act != "reopened" {
			return nil
		}
		lines = append(lines, fmt.Sprintf("**%s** %s pull request #%d in %s: %s", who, act, e.PullRequest.Number, repo, clip(e.PullRequest.Title, 150)), e.PullRequest.HTMLURL)
	case "star", "watch":
		if e.Action != "created" && e.Action != "started" {
			return nil
		}
		lines = append(lines, fmt.Sprintf("**%s** starred %s", who, repo))
	case "fork":
		if e.Forkee == nil {
			return nil
		}
		lines = append(lines, fmt.Sprintf("**%s** forked %s to %s", who, repo, e.Forkee.FullName))
	case "create":
		lines = append(lines, fmt.Sprintf("**%s** created %s `%s` in %s", who, e.RefType, e.Ref, repo))
	default:
		return nil
	}
	// GitHub names (@someone) stay plain text: Decibel mentions are tokens, so nothing pings.
	return &app.WebhookPost{Username: "GitHub", Content: strings.Join(nonEmpty(lines), "\n")}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func nonEmpty(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
