package orgs

// Updates is settings.toml's [updates]: whether desk asks GitHub for a
// newer release (macOS only for now). Check is a pointer so a file without
// it, an older desk's too, keeps the check on.
type Updates struct {
	Check *bool `toml:"check,omitempty"`
}

// UpdateCheck is whether desk checks for a newer release: on unless the
// settings say check = false.
func UpdateCheck() bool {
	c := loadSettings().Updates.Check
	return c == nil || *c
}

// SaveUpdateCheck keeps on as [updates] check, the rest as it is; on, the
// default, is left out of the file.
func SaveUpdateCheck(on bool) error {
	s := loadSettings()
	s.Updates.Check = nil
	if !on {
		s.Updates.Check = &on
	}
	return saveSettings(s)
}
