package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config — настройки приложения (env).
type Config struct {
	OpenAIKey      string
	GPTModel       string
	Address        string
	DatabaseURL    string
	BusinessConfig BusinessConfig
}

// Load читает .env и заполняет Config; при отсутствии OPENAI_API_KEY завершает программу.
func Load() Config {
	_ = godotenv.Load()

	cfg := Config{
		OpenAIKey:   os.Getenv("OPENAI_API_KEY"),
		GPTModel:    os.Getenv("GPT_MODEL"),
		Address:     os.Getenv("ADDRESS"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.GPTModel == "" {
		cfg.GPTModel = "gpt-4o-mini"
	}
	if cfg.Address == "" {
		cfg.Address = ":8080"
	}
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = "postgres://postgres:postgres@localhost:5432/products?sslmode=disable"
	}
	if cfg.OpenAIKey == "" {
		log.Fatal("OPENAI_API_KEY is required in .env")
	}
	
	// Загружаем бизнес-конфигурацию
	cfg.BusinessConfig = LoadBusinessConfig()
	
	return cfg
}
