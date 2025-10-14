package main

import (
	"log"

	"src/internal/config"
)

//--------------------------------------------------------------------------------------|
// main is the entry point of the application. It initializes the configuration,
// database, templates, and services, then starts the HTTP server.
//--------------------------------------------------------------------------------------|

func main() {
	cfg, err := config.Setup()
	if err != nil {
		log.Fatalf("Failed to setup application: %v", err)
	}
	defer cfg.Close()

	config.StartServer(cfg.Mux, cfg.Port)
}
