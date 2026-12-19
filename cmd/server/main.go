package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"alcovia-tools/internal/api"
	"alcovia-tools/internal/store"
	"alcovia-tools/internal/tools"
)

func createServer(st *store.Store) *http.Server {
	mux := http.NewServeMux()
	registry := tools.NewRegistry()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		log.Println("server is up")
		fmt.Fprintf(w, "ok")
	})
	mux.HandleFunc("/tools", api.CatalogHandler(registry))
	mux.HandleFunc("/reset", api.ResetHandler(st))
	mux.Handle("/tools/", api.NewDispatcher(st))

	return &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}
}

func runServer(ctx context.Context, server *http.Server, shutdownTimeout time.Duration) error {
	serverErr := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		return err
	case <-stop:
		log.Println("shutdown signal received")
	case <-ctx.Done():
		log.Println("context cancelled")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		shutdownTimeout,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		if closeErr := server.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}

	log.Println("server exited gracefully")
	return nil
}

func main() {
	st, err := store.New(
		envOr("ALCOVIA_DATA_DIR", "data"),
		envOr("ALCOVIA_ACTIONS_LOG", "actions_log.jsonl"),
	)
	if err != nil {
		log.Fatalf("load data: %v", err)
	}

	server := createServer(st)
	if err := runServer(context.Background(), server, 30*time.Second); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
