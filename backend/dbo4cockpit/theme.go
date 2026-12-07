package dbo4cockpit

// ThemePreference contains the account's Cockpit display choice. A missing
// document lets the browser use its local preference until the user chooses.
type ThemePreference struct {
	Theme string `firestore:"theme" json:"theme,omitempty"`
}

func (p ThemePreference) Valid() bool {
	return p.Theme == "system" || p.Theme == "light" || p.Theme == "dark"
}
