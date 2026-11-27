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

	"github.com/am-saksham/networkchat-v2/internal/api"
	"github.com/am-saksham/networkchat-v2/internal/auth"
	"github.com/am-saksham/networkchat-v2/internal/config"
	"github.com/am-saksham/networkchat-v2/internal/lounge"
	"github.com/am-saksham/networkchat-v2/internal/presence"
	"github.com/am-saksham/networkchat-v2/internal/queue"
	"github.com/am-saksham/networkchat-v2/internal/ratelimit"
	"github.com/am-saksham/networkchat-v2/internal/store"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/valkey-io/valkey-go"
)

func main() {
	log.Logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}).
		With().Timestamp().Logger()

	cfg := config.Load()
	ctx := context.Background()

	db, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to connect to database")
	}
	defer db.Close()

	if err := db.RunMigrations(ctx); err != nil {
		log.Fatal().Err(err).Msg("failed to run migrations")
	}
	if err := db.Rooms.EnsureGlobalRoom(ctx); err != nil {
		log.Fatal().Err(err).Msg("failed to ensure Global room")
	}
	topicSlugs := make([]string, 0, len(lounge.DefaultTopics))
	for _, t := range lounge.DefaultTopics {
		topicSlugs = append(topicSlugs, t.Slug)
	}
	if err := db.Rooms.EnsureLounges(ctx, topicSlugs, lounge.ShardCapacity); err != nil {
		log.Fatal().Err(err).Msg("failed to ensure Vibe Lounges")
	}
	if err := db.Users.PromoteByUsernames(ctx, cfg.AdminUsernames); err != nil {
		log.Warn().Err(err).Msg("failed to promote configured admin usernames")
	}

	var tracker *presence.Tracker
	var limiter *ratelimit.Limiter
	var loungeStore *lounge.Store
	var syncNotifier *api.SyncNotifier
	if cfg.ValkeyURL != "" {
		vc, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{cfg.ValkeyURL}})
		if err != nil {
			log.Warn().Err(err).Msg("valkey connection failed; presence endpoint will return empty")
		} else {
			defer vc.Close()
			tracker = presence.NewTracker(vc)
			limiter = ratelimit.NewLimiter(vc)
			loungeStore = lounge.NewStore(vc)
			syncNotifier = api.NewSyncNotifier(vc)
			log.Info().Str("valkey", cfg.ValkeyURL).Msg("connected to Valkey")
		}
	}

	if cfg.NATSURL != "" {
		nc, js, err := queue.Connect(ctx, cfg.NATSURL)
		if err != nil {
			log.Warn().Err(err).Msg("NATS unavailable; message persistence consumer disabled")
		} else {
			defer nc.Close()
			consumer := queue.NewConsumer(js, db.Messages, db.Rooms)
			if err := consumer.Start(ctx); err != nil {
				log.Error().Err(err).Msg("failed to start NATS consumer")
			} else {
				defer consumer.Stop()
			}
		}
	}

	// Background room lifecycle sweeper: prune 24h empty rooms & archive 90d idle rooms.
	sweeperCtx, stopSweeper := context.WithCancel(ctx)
	defer stopSweeper()
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-sweeperCtx.Done():
				return
			case <-ticker.C:
				archived, deleted, err := db.Rooms.ArchiveInactive(sweeperCtx, 90*24*time.Hour, 24*time.Hour)
				if err != nil {
					log.Warn().Err(err).Msg("room lifecycle sweep failed")
				} else if archived > 0 || deleted > 0 {
					log.Info().Int64("archived", archived).Int64("deleted_empty", deleted).Msg("room lifecycle sweep completed")
				}
				if purged, err := db.Messages.PurgeExpiredMessages(sweeperCtx, 30*24*time.Hour, 24*time.Hour); err != nil {
					log.Warn().Err(err).Msg("message retention sweep failed")
				} else if purged > 0 {
					log.Info().Int64("purged_messages", purged).Msg("expired messages purged")
				}
				if expiredTables, err := db.Rooms.PurgeExpiredTables(sweeperCtx); err != nil {
					log.Warn().Err(err).Msg("table expiration sweep failed")
				} else if expiredTables > 0 {
					log.Info().Int64("expired_tables", expiredTables).Msg("expired tables purged")
				}
			}
		}
	}()

	jwtMgr := auth.NewJWTManager(cfg.JWTSecret)
	router := api.NewRouter(db, jwtMgr, tracker, limiter, loungeStore, syncNotifier)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.APIPort),
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info().Int("port", cfg.APIPort).Msg("API server starting")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("server error")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("graceful shutdown failed")
	}
}
