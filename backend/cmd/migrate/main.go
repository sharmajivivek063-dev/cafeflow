package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"cafeflow/internal/platform/mysql"
	"cafeflow/migrations"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}

func run(ctx context.Context) error {
	db, err := mysql.Open(os.Getenv("DATABASE_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	// MySQL DDL implicitly commits. Serialize migration runs on the same database.
	db.SetMaxOpenConns(2)
	return migrations.Up(ctx, db)
}
