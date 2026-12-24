package ports

type UserConfig struct {
	Time        int    `json:"time" default:"30" validate:"min=1,max=1440"`
	Words       int    `json:"words" default:"30" validate:"min=1,max=500"`
	Punctuation bool   `json:"punctuation" default:"false"`
	Theme       string `json:"theme" default:"magenta"`
	Language    string `json:"language" default:"english"`
	Difficulty  string `json:"difficulty" default:"normal"`

	CustomSettings map[string]interface{} `json:"custom_settings"`
}

var DefaultConfig = UserConfig{
	Time:       30,
	Words:      30,
	Language:   "english",
	Difficulty: "normal",
}

type ApplicationUser struct {
	Id          int64
	Username    string
	DisplayName string
	Config      *UserConfig
}
