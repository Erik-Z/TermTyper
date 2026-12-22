package database

import (
	"github.com/go-playground/validator"
	"termtyper/internal/ports"
)

func validateConfig(cfg ports.UserConfig) error {
	validate := validator.New()
	return validate.Struct(cfg)
}
