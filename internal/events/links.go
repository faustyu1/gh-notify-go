package events

import (
	"net/url"
	"strings"

	"github.com/faustyu/gh-notify-go/internal/events/render"
)

type repository struct {
	FullName string `json:"full_name"`
	HTMLURL  string `json:"html_url"`
}

func (r repository) link() string {
	return render.Link(r.HTMLURL, r.FullName)
}

// profileURL keeps links on the repository's instance, including installs
// served under a path prefix.
func (r repository) profileURL(username string) string {
	base, ok := strings.CutSuffix(strings.TrimRight(r.HTMLURL, "/"), "/"+r.FullName)
	if !ok || base == "" || username == "" {
		return ""
	}
	return base + "/" + url.PathEscape(username)
}

type account struct {
	Login   string `json:"login"`
	HTMLURL string `json:"html_url"`
}

func (a account) link(repo repository) string {
	if a.HTMLURL == "" {
		return render.Link(repo.profileURL(a.Login), a.Login)
	}
	return render.Link(a.HTMLURL, a.Login)
}
