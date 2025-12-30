package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"src/internal/config"
	"syscall"
	"time"
)

//--------------------------------------------------------------------------------------|

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	cfg, handler, err := config.Setup()
	if err != nil {
		log.Fatalf("Failed to setup: %v", err)
	}
	defer cfg.Close()

	addr := fmt.Sprintf(":%d", cfg.Port)
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}
	go func() {
		<-ctx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("[error] server shutdown: %v", err)
		} else {
			log.Printf("[server] server shutdown gracefully")
		}
	}()

	log.Printf("[server] running at http://localhost:%d", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[fatal] server failed: %v", err)
	}
}
