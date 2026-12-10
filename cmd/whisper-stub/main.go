package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/SlawaBE/go-final-diploma/internal/whisperstub"
	"github.com/SlawaBE/go-final-diploma/internal/whisperstub/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Error running whisper stub: %v", err)
	}
}

func run() error {
	conf, err := config.ReadWhisperStubConfig()
	if err != nil {
		return fmt.Errorf("Error reading configuration: %w", err)
	}

	handler := whisperstub.NewHandler(whisperstub.Options{
		Text:     conf.Text,
		Delay:    conf.Delay,
		Language: conf.Language,
	})

	log.Printf("whisper stub listening on %s (delay: %s)", conf.Address, conf.Delay)
	if err := http.ListenAndServe(conf.Address, handler); err != nil {
		return fmt.Errorf("server error: %w", err)
	}
	return nil
}
