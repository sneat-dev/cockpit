package dbo4cockpit_test

import (
	"strings"
	"testing"

	"github.com/sneat-dev/cockpit/backend/dbo4cockpit"
)

func TestSavedRepositoryNormalize(t *testing.T) {
	t.Parallel()
	valid := dbo4cockpit.SavedRepository{Host: " GitHub.com", Org: "Sneat-Dev ", Repo: " My_Repo.go"}
	want := dbo4cockpit.SavedRepository{Host: "github.com", Org: "sneat-dev", Repo: "my_repo.go"}
	if got, ok := valid.Normalize(); !ok || got != want {
		t.Fatalf("got %+v, %v", got, ok)
	}
	for name, change := range map[string]func(*dbo4cockpit.SavedRepository){
		"host":         func(r *dbo4cockpit.SavedRepository) { r.Host = "gitlab.com" },
		"org edge":     func(r *dbo4cockpit.SavedRepository) { r.Org = "-org" },
		"org length":   func(r *dbo4cockpit.SavedRepository) { r.Org = strings.Repeat("a", 40) },
		"repo empty":   func(r *dbo4cockpit.SavedRepository) { r.Repo = "" },
		"repo dot":     func(r *dbo4cockpit.SavedRepository) { r.Repo = "." },
		"repo dot dot": func(r *dbo4cockpit.SavedRepository) { r.Repo = ".." },
		"repo slash":   func(r *dbo4cockpit.SavedRepository) { r.Repo = "a/b" },
	} {
		ref := valid
		change(&ref)
		if got, ok := ref.Normalize(); ok {
			t.Errorf("%s: accepted %+v", name, got)
		}
	}
}

func TestThemePreferenceValid(t *testing.T) {
	t.Parallel()
	for theme, want := range map[string]bool{"system": true, "light": true, "dark": true, "": false, "Dark": false} {
		if got := (dbo4cockpit.ThemePreference{Theme: theme}).Valid(); got != want {
			t.Errorf("%q: got %v, want %v", theme, got, want)
		}
	}
}
