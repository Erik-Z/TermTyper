// Package ports holds the domain types and the interfaces that the game and
// its backends share. It depends on nothing but the standard library.
package ports

// UserConfig is a player's persisted settings.
type UserConfig struct {
	Time        int    `json:"time" default:"30" validate:"min=1,max=1440"`
	Words       int    `json:"words" default:"30" validate:"min=1,max=500"`
	Punctuation bool   `json:"punctuation" default:"false"`
	Theme       string `json:"theme" default:"magenta"`
	Language    string `json:"language" default:"english"`

	CustomSettings map[string]interface{} `json:"custom_settings"`
}

// DefaultConfig is what a new account starts with.
var DefaultConfig = UserConfig{
	Time:     30,
	Words:    30,
	Language: "english",
}

// ApplicationUser is the identity the TUI shows and the stores key on.
type ApplicationUser struct {
	Id          int64
	Username    string
	DisplayName string
	Config      *UserConfig
}
