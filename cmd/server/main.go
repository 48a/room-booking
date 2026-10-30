package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"room-booking/internal/api"
	"room-booking/internal/config"
	"room-booking/internal/migrate"
	"room-booking/internal/repository"
	"room-booking/internal/service"
	"room-booking/internal/telemetry"

	"github.com/rs/zerolog"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Logger()
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("configuration error")
	}
	applicationContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err = migrate.Up(cfg.DatabaseURL); err != nil {
		log.Fatal().Err(err).Msg("migrations failed")
	}
	log.Info().Msg("migrations applied")

	store, err := repository.New(applicationContext, cfg.DatabaseURL, repository.Options{
		MaxConnections: cfg.Database.MaxConnections,
		ConnectTimeout: cfg.Database.ConnectTimeout,
		QueryTimeout:   cfg.Database.QueryTimeout,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("database connection failed")
	}
	log.Info().Msg("database connected")
	defer store.Close()
	metrics := telemetry.New()
	go metrics.CollectRooms(applicationContext, store, log)
	router := api.NewRouter(service.New(store, metrics), log, metrics)
	server := api.NewServer(cfg.Port, router)
	serverErrors := make(chan error, 1)
	go func() {
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			serverErrors <- serveErr
		}
	}()
	log.Info().Str("port", cfg.Port).Msg("server started")

	select {
	case <-applicationContext.Done():
	case serveErr := <-serverErrors:
		log.Fatal().Err(serveErr).Msg("server failed")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("shutdown failed")
	}
	log.Info().Msg("server stopped")
}
