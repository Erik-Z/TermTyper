package database

import (
	"github.com/go-playground/validator"
)

var (
	DefaultConfig = UserConfig{
		Time:     30,
		Words:    30,
		Language: "english",
	}
)

type UserConfig struct {
	Time        int    `json:"time" default:"30" validate:"min=1,max=1440"`
	Words       int    `json:"words" default:"30" validate:"min=1,max=500"`
	Punctuation bool   `json:"punctuation" default:"false"`
	Theme       string `json:"theme" default:"magenta"`
	Language    string `json:"language" default:"english"`

	CustomSettings map[string]interface{} `json:"custom_settings"`
}

func validateConfig(cfg UserConfig) error {
	validate := validator.New()
	return validate.Struct(cfg)
}
