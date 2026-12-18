package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/SlawaBE/go-final-diploma/internal/ollamastub"
	"github.com/SlawaBE/go-final-diploma/internal/ollamastub/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Error running ollama stub: %v", err)
	}
}

func run() error {
	conf, err := config.ReadOllamaStubConfig()
	if err != nil {
		return fmt.Errorf("Error reading configuration: %w", err)
	}

	handler := ollamastub.NewHandler(ollamastub.Options{
		Summary: conf.Text,
		Delay:   conf.Delay,
		Model:   conf.Model,
	})

	log.Printf("ollama stub listening on %s (delay: %s)", conf.Address, conf.Delay)
	if err := http.ListenAndServe(conf.Address, handler); err != nil {
		return fmt.Errorf("server error: %w", err)
	}
	return nil
}
