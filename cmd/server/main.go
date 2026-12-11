package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/0xDive/TubePreview/internal/httpapi"
	"github.com/0xDive/TubePreview/internal/scan"
	"github.com/0xDive/TubePreview/internal/store"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	snow, err := strconv.ParseBool(env("TUBEPREVIEW_SNOW", "true"))
	if err != nil {
		return errors.New("TUBEPREVIEW_SNOW must be a boolean")
	}
	experimental, err := strconv.ParseBool(env("TUBEPREVIEW_EXPERIMENTAL", "false"))
	if err != nil {
		return errors.New("TUBEPREVIEW_EXPERIMENTAL must be a boolean")
	}
	workers, err := strconv.Atoi(env("TUBEPREVIEW_WORKERS", strconv.Itoa(scan.DefaultWorkers)))
	if err != nil || workers < 1 || workers > 100 {
		return errors.New("TUBEPREVIEW_WORKERS must be between 1 and 100")
	}
	queue, err := strconv.Atoi(env("TUBEPREVIEW_QUEUE", strconv.Itoa(scan.DefaultQueue)))
	if err != nil || queue < 1 || queue > 10000 {
		return errors.New("TUBEPREVIEW_QUEUE must be between 1 and 10000")
	}
	apiKey := os.Getenv("YOUTUBE_API_KEY")
	db, err := store.Open(env("TUBEPREVIEW_DATA_DIR", "./data"))
	if err != nil {
		return err
	}
	defer db.Close()
	service := scan.New(db, scan.Config{Experimental: experimental, APIKey: apiKey, Workers: workers, Queue: queue})
	defer service.Close()
	srv := &http.Server{
		Addr:              env("TUBEPREVIEW_ADDR", "127.0.0.1:8080"),
		Handler:           httpapi.New(service, db, http.Dir(env("TUBEPREVIEW_WEB_DIR", "./frontend/dist")), snow),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() {
		slog.Info("TubePreview listening", "address", srv.Addr, "experimental", experimental, "workers", workers, "queue", queue)
		done <- srv.ListenAndServe()
	}()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		service.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
