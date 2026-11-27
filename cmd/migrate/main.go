package main

import (
	"context"
	"fmt"
	"os"

	"github.com/am-saksham/networkchat-v2/internal/config"
	"github.com/am-saksham/networkchat-v2/internal/store"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	fmt.Println("Running migrations...")
	s, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	if err := s.RunMigrations(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Migration failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ All migrations applied successfully")
}
