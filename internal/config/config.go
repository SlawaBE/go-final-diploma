package config

import (
	"flag"
	"fmt"
	"net/url"

	"github.com/caarlos0/env/v11"
)

const (
	defaultServerAddress    = "localhost:8080"
	defaultDatabaseURI      = ""
	defaultJWTSecret        = ""
	defaultLogLevel         = "info"
	deafultLocalStoragePath = "storage"
	defaultWorkersCount     = 2
	defaultQueueSize        = 16
	defaultMaxUploadBytes   = 100 << 20
)

type Config struct {
	ServerAddress    string `env:"SERVER_ADDRESS"`
	DatabaseURI      string `env:"DATABASE_URI"`
	JWTSecret        string `env:"JWT_SECRET"`
	LogLevel         string `env:"LOG_LEVEL"`
	LocalStoragePath string `env:"LOCAL_STORAGE_PATH"`
	WorkersCount     int    `env:"WORKERS_COUNT"`
	QueueSize        int    `env:"WORKERS_QUEUE_SIZE"`
	MaxUploadBytes   int64  `env:"MAX_UPLOAD_BYTES"`
	WhisperURL       string `env:"WHISPER_URL"`
	OllamaURL        string `env:"OLLAMA_URL"`
	OllamaModel      string `env:"OLLAMA_MODEL"`
}

func ReadConfig() (Config, error) {
	var config Config

	flag.StringVar(&config.ServerAddress, "a", defaultServerAddress, "address and port to run server")
	flag.StringVar(&config.DatabaseURI, "d", defaultDatabaseURI, "database url")
	flag.StringVar(&config.JWTSecret, "j", defaultJWTSecret, "jwt secret for authorization, random when not set")
	flag.StringVar(&config.LogLevel, "l", defaultLogLevel, "log level")
	flag.StringVar(&config.LocalStoragePath, "s", deafultLocalStoragePath, "local storage path for audio")
	flag.IntVar(&config.WorkersCount, "w", defaultWorkersCount, "workers count per processing pool")
	flag.IntVar(&config.QueueSize, "q", defaultQueueSize, "processing queue size")
	flag.Int64Var(&config.MaxUploadBytes, "m", defaultMaxUploadBytes, "max size of uploaded audio in bytes, 0 disables the limit")
	flag.StringVar(&config.WhisperURL, "whisper-url", "", "whisper server url with scheme (http://host:port); stub transcriber is used when empty")
	flag.StringVar(&config.OllamaURL, "ollama-url", "", "ollama server url with scheme (http://host:port); stub summarizer is used when empty")
	flag.StringVar(&config.OllamaModel, "ollama-model", "", "ollama model name, required when ollama url is set")

	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return config, err
	}

	if config.WhisperURL != "" {
		if err := validateHTTPURL("whisper", config.WhisperURL); err != nil {
			return config, err
		}
	}

	if config.OllamaURL != "" {
		if err := validateHTTPURL("ollama", config.OllamaURL); err != nil {
			return config, err
		}
		if config.OllamaModel == "" {
			return config, fmt.Errorf("ollama model is required when ollama url is set")
		}
	}

	if config.WorkersCount <= 0 {
		config.WorkersCount = defaultWorkersCount
	}

	if config.QueueSize <= 0 {
		config.QueueSize = defaultQueueSize
	}

	if config.MaxUploadBytes < 0 {
		config.MaxUploadBytes = defaultMaxUploadBytes
	}

	return config, nil
}

// validateHTTPURL проверяет, что raw — абсолютный http(s) url с хостом.
// name используется в тексте ошибки для идентификации параметра.
func validateHTTPURL(name, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("invalid %s url %q: expected absolute http(s) url with scheme", name, raw)
	}
	return nil
}
