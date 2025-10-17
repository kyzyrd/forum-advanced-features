package main

import (
	"log"

	"src/internal/config"
)

//--------------------------------------------------------------------------------------|
// Entry point for the server
//--------------------------------------------------------------------------------------|

func main() {
	cfg, err := config.Setup()
	if err != nil {
		log.Fatalf("Failed to setup application: %v", err)
	}
	defer cfg.Close()

	config.StartServer(cfg)
}
