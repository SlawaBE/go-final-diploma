package config

import (
	"flag"
	"time"

	"github.com/caarlos0/env/v11"
)

const (
	defaultOllamaStubAddress = "localhost:11434"
	defaultOllamaStubModel   = "stub-model"
)

type OllamaStubConfig struct {
	Address string        `env:"OLLAMA_STUB_ADDR"`
	Delay   time.Duration `env:"OLLAMA_STUB_DELAY"`
	Text    string        `env:"OLLAMA_STUB_TEXT"`
	Model   string        `env:"OLLAMA_STUB_MODEL"`
}

func ReadOllamaStubConfig() (OllamaStubConfig, error) {
	var config OllamaStubConfig

	flag.StringVar(&config.Address, "a", defaultOllamaStubAddress, "address and port to run ollama stub")
	flag.DurationVar(&config.Delay, "d", 0, "delay to simulate inference time (e.g. 500ms)")
	flag.StringVar(&config.Text, "t", "", "fixed summary text to return")
	flag.StringVar(&config.Model, "m", defaultOllamaStubModel, "model name echoed in responses")

	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return config, err
	}

	return config, nil
}
