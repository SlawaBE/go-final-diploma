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
)

type Config struct {
	ServerAddress    string `env:"SERVER_ADDRESS"`
	DatabaseURI      string `env:"DATABASE_URI"`
	JWTSecret        string `env:"JWT_SECRET"`
	LogLevel         string `env:"LOG_LEVEL"`
	LocalStoragePath string `env:"LOCAL_STORAGE_PATH"`
	WorkersCount     int    `env:"WORKERS_COUNT"`
	QueueSize        int    `env:"WORKERS_QUEUE_SIZE"`
	WhisperURL       string `env:"WHISPER_URL"`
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
	flag.StringVar(&config.WhisperURL, "whisper-url", "", "whisper server url with scheme (http://host:port); stub transcriber is used when empty")

	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return config, err
	}

	if config.WhisperURL != "" {
		parsed, err := url.Parse(config.WhisperURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return config, fmt.Errorf("invalid whisper url %q: expected absolute http(s) url with scheme", config.WhisperURL)
		}
	}

	if config.WorkersCount <= 0 {
		config.WorkersCount = defaultWorkersCount
	}

	if config.QueueSize <= 0 {
		config.QueueSize = defaultQueueSize
	}

	return config, nil
}
