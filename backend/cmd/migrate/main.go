package main

import (
	"context"
	"fmt"
	"os"

	"orafo/internal/data"
)

func main() {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}
	dir := os.Getenv("ORAFO_MIGRATIONS_DIR")
	if dir == "" {
		dir = "migrations"
	}
	store, err := data.Open(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "PostgreSQL unavailable")
		os.Exit(1)
	}
	defer store.Pool.Close()
	if err = store.Migrate(ctx, dir); err != nil {
		fmt.Fprintln(os.Stderr, "migration failed:", err)
		os.Exit(1)
	}
	head, err := store.MigrationHead(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "migration head unavailable:", err)
		os.Exit(1)
	}
	fmt.Println("schema migrated to", head)
}
