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

	// Configure HTTPS server
	httpsAddr := fmt.Sprintf(":%d", cfg.Port)
	httpAddr := fmt.Sprintf(":%d", 8080) // HTTP redirect server

	tlsConfig := config.ConfigureTLS()

	httpsServer := &http.Server{
		Addr:         httpsAddr,
		Handler:      handler,
		TLSConfig:    tlsConfig,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// HTTP redirect server
	httpServer := &http.Server{
		Addr:         httpAddr,
		Handler:      config.RedirectToHTTPS(cfg.Port),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}

	// Graceful shutdown handler
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()

		log.Println("[server] shutting down...")

		if err := httpsServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("[error] HTTPS server shutdown: %v", err)
		}

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("[error] HTTP server shutdown: %v", err)
		}

		log.Println("[server] server shutdown gracefully")
	}()

	// Start HTTP redirect server
	go func() {
		log.Printf("[server] HTTP redirect server running at http://localhost%s", httpAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[error] HTTP server failed: %v", err)
		}
	}()

	// Start HTTPS server
	log.Printf("[server] HTTPS server running at https://localhost%s", httpsAddr)
	if err := httpsServer.ListenAndServeTLS(cfg.CertFile, cfg.KeyFile); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[fatal] HTTPS server failed: %v", err)
	}
}
