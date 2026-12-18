package main

import (
	"fmt"
	"log"

	"github.com/SlawaBE/go-final-diploma/internal/config"
	"github.com/SlawaBE/go-final-diploma/internal/server"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Error running server: %v", err)
	}
}

func run() error {
	conf, err := config.ReadConfig()
	if err != nil {
		return fmt.Errorf("Error reading configuration: %w", err)
	}

	app := server.NewApp(conf)
	return app.Run(conf)
}
