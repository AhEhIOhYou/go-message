package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL         string
	HTTPAddr            string
	JWTSecret           string
	AttachmentsDir      string
	AttachmentsBackend  string
	S3Endpoint          string
	S3Bucket            string
	S3PathStyle         bool
	SecureSessionCookie bool
	AMQPURL             string
	PushPublicKey       string
	PushPrivateKey      string
	PushSubscriber      string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	config := Config{
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		HTTPAddr:           os.Getenv("HTTP_ADDR"),
		JWTSecret:          os.Getenv("JWT_SECRET"),
		AttachmentsDir:     os.Getenv("ATTACHMENTS_DIR"),
		AttachmentsBackend: os.Getenv("ATTACHMENTS_BACKEND"),
		S3Endpoint:         os.Getenv("S3_ENDPOINT"),
		S3Bucket:           os.Getenv("S3_BUCKET"),
		AMQPURL:            os.Getenv("AMQP_URL"),
		PushPublicKey:      os.Getenv("PUSH_PUBLIC_KEY"),
		PushPrivateKey:     os.Getenv("PUSH_PRIVATE_KEY"),
		PushSubscriber:     os.Getenv("PUSH_SUBSCRIBER"),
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
	if config.AttachmentsBackend == "" {
		config.AttachmentsBackend = "disk"
	}
	switch config.AttachmentsBackend {
	case "disk":
	case "s3":
		if config.S3Bucket == "" {
			return Config{}, errors.New("S3_BUCKET is required for S3 attachments")
		}
	default:
		return Config{}, errors.New("ATTACHMENTS_BACKEND must be disk or s3")
	}
	for name, target := range map[string]*bool{
		"S3_PATH_STYLE":         &config.S3PathStyle,
		"SESSION_COOKIE_SECURE": &config.SecureSessionCookie,
	} {
		if value := os.Getenv(name); value != "" {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return Config{}, fmt.Errorf("invalid %s: %w", name, err)
			}
			*target = parsed
		}
	}

	return config, nil
}
