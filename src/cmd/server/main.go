package main

import (
	"fmt"
	"log"
	"net/http"
	"src/internal/config"
)

//--------------------------------------------------------------------------------------|

func main() {
	cfg, err := config.Setup()
	if err != nil {
		log.Fatalf("Failed to setup: %v", err)
	}
	defer cfg.Close()

	log.Printf("Server running at http://localhost:%d", cfg.Port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", cfg.Port), nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

//TODO Graceful shutdown
//YAGNI & KISS read and apply (не перебаршивай с архитектурой)
