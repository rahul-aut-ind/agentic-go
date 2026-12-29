package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	GeneralModelName  string
	ImageGenModelName string
	APIKey            string
}

func NewConfig() *Config {
	_ = godotenv.Load()
	return &Config{
		GeneralModelName:  os.Getenv("GENERAL_MODEL_NAME"),
		ImageGenModelName: os.Getenv("IMAGE_GEN_MODEL_NAME"),
		APIKey:            os.Getenv("API_KEY"),
	}
}
