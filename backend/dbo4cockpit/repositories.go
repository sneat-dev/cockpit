package dbo4cockpit

import (
	"regexp"
	"strings"
)

const MaxSavedRepositories = 100

// SavedRepository identifies a repository without retaining credentials or provider metadata.
type SavedRepository struct {
	Host string `firestore:"host" json:"host"`
	Org  string `firestore:"org" json:"org"`
	Repo string `firestore:"repo" json:"repo"`
}

var validGitHubOwner = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,37}[a-z0-9])?$`)
var validGitHubRepository = regexp.MustCompile(`^[a-z0-9._-]{1,100}$`)

func (r SavedRepository) Normalize() (SavedRepository, bool) {
	r.Host = strings.ToLower(strings.TrimSpace(r.Host))
	r.Org = strings.ToLower(strings.TrimSpace(r.Org))
	r.Repo = strings.ToLower(strings.TrimSpace(r.Repo))
	return r, r.Host == "github.com" && validGitHubOwner.MatchString(r.Org) &&
		validGitHubRepository.MatchString(r.Repo) && r.Repo != "." && r.Repo != ".."
}

type SavedRepositories struct {
	Version      int64             `firestore:"version" json:"version"`
	Repositories []SavedRepository `firestore:"repositories" json:"repositories"`
}
