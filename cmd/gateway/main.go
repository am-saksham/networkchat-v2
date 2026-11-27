package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/config"
	"github.com/am-saksham/networkchat-v2/internal/gateway"
	"github.com/am-saksham/networkchat-v2/internal/queue"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/valkey-io/valkey-go"
)

func main() {
	log.Logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}).
		With().Timestamp().Logger()

	cfg := config.Load()
	jwtMgr := auth.NewJWTManager(cfg.JWTSecret)
	hub := gateway.NewHub(jwtMgr)
	defer hub.Close()

	if cfg.ValkeyURL != "" {
		vc, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{cfg.ValkeyURL}})
		if err != nil {
			log.Warn().Err(err).Msg("valkey unavailable; running in single-node mode")
		} else {
			defer vc.Close()
			hub.EnableValkey(cfg.GatewayID, vc)
			log.Info().Str("valkey", cfg.ValkeyURL).Str("gateway_id", cfg.GatewayID).Msg("Valkey fan-out & presence enabled")
		}
	}

	if cfg.NATSURL != "" {
		nc, js, err := queue.Connect(context.Background(), cfg.NATSURL)
		if err != nil {
			log.Warn().Err(err).Msg("NATS unavailable; messages will not be persisted")
		} else {
			defer nc.Close()
			hub.EnableNATS(queue.NewProducer(js))
			log.Info().Str("nats", cfg.NATSURL).Msg("NATS JetStream producer enabled")
		}
	}

	if cfg.DatabaseURL != "" {
		db, err := store.New(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Warn().Err(err).Msg("postgres unavailable; room password checks disabled")
		} else {
			defer db.Close()
			hub.EnableRoomStore(db.Rooms)
			log.Info().Msg("PostgreSQL room authorization enabled")
		}
	}

	handler := gateway.NewHandler(hub, jwtMgr)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.GatewayPort),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info().Int("port", cfg.GatewayPort).Msg("Gateway listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("gateway error")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down gateway...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("graceful shutdown failed")
	}
}
