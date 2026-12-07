package config

import (
	"flag"

	"github.com/caarlos0/env/v11"
)

const (
	defaultServerAddress    = "localhost:8080"
	defaultDatabaseURI      = ""
	defaultJWTSecret        = ""
	defaultLogLevel         = "info"
	deafultLocalStoragePath = "storage"
)

type Config struct {
	ServerAddress    string `env:"SERVER_ADDRESS"`
	DatabaseURI      string `env:"DATABASE_URI"`
	JWTSecret        string `env:"JWT_SECRET"`
	LogLevel         string `env:"LOG_LEVEL"`
	LocalStoragePath string `env:"LOCAL_STORAGE_PATH"`
}

func ReadConfig() (Config, error) {
	var config Config

	flag.StringVar(&config.ServerAddress, "a", defaultServerAddress, "address and port to run server")
	flag.StringVar(&config.DatabaseURI, "d", defaultDatabaseURI, "database url")
	flag.StringVar(&config.JWTSecret, "j", defaultJWTSecret, "jwt secret for authorization, random when not set")
	flag.StringVar(&config.LogLevel, "l", defaultLogLevel, "log level")
	flag.StringVar(&config.LocalStoragePath, "s", deafultLocalStoragePath, "local storage path for audio")

	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return config, err
	}

	return config, nil
}
