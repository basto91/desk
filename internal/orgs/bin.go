package orgs

import (
	"errors"
	"io/fs"

	"github.com/BurntSushi/toml"
)

// Bin is settings.toml's [bin]: how long desk's bin (internal/bin) keeps
// what it removed before deleting it for good.
type Bin struct {
	Days *int `toml:"days,omitempty"` // nil: binDays; 0 or less: kept until deleted by hand
}

// binDays is how long the bin keeps things when settings.toml doesn't say.
const binDays = 30

// BinDays is how many days the bin keeps an item; 0 keeps it until the
// user deletes it.
func BinDays() int {
	if d := loadSettings().Bin.Days; d != nil {
		return max(*d, 0)
	}
	return binDays
}

// BinDaysRead is BinDays, or why settings.toml doesn't read: what deletes
// for good doesn't go by a default it guessed.
func BinDaysRead() (int, error) {
	var s settings
	if _, err := toml.DecodeFile(SettingsFile(), &s); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if s.Bin.Days != nil {
		return max(*s.Bin.Days, 0), nil
	}
	return binDays, nil
}

// SaveBinDays keeps [bin] days as n, the rest as it is.
func SaveBinDays(n int) error {
	s := loadSettings()
	n = max(n, 0)
	s.Bin.Days = &n
	return saveSettings(s)
}
