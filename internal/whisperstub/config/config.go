package config

import (
	"flag"
	"time"

	"github.com/caarlos0/env/v11"
)

const (
	defaultWhisperStubAddress  = "localhost:8080"
	defaultWhisperStubLanguage = "ru"
)

type WhisperStubConfig struct {
	Address  string        `env:"WHISPER_STUB_ADDR"`
	Delay    time.Duration `env:"WHISPER_STUB_DELAY"`
	Text     string        `env:"WHISPER_STUB_TEXT"`
	Language string        `env:"WHISPER_STUB_LANGUAGE"`
}

func ReadWhisperStubConfig() (WhisperStubConfig, error) {
	var config WhisperStubConfig

	flag.StringVar(&config.Address, "a", defaultWhisperStubAddress, "address and port to run whisper stub")
	flag.DurationVar(&config.Delay, "d", 0, "delay to simulate inference time (e.g. 500ms)")
	flag.StringVar(&config.Text, "t", "", "fixed transcript text to return")
	flag.StringVar(&config.Language, "l", defaultWhisperStubLanguage, "default language in responses")

	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return config, err
	}

	return config, nil
}
