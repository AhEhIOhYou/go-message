package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL    string
	HTTPAddr       string
	JWTSecret      string
	AttachmentsDir string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	config := Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		HTTPAddr:       os.Getenv("HTTP_ADDR"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AttachmentsDir: os.Getenv("ATTACHMENTS_DIR"),
	}

	if config.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	if config.HTTPAddr == "" {
		config.HTTPAddr = ":8071"
	}

	if config.AttachmentsDir == "" {
		config.AttachmentsDir = "tmp/attachments"
	}

	return config, nil
}
