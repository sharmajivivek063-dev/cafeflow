package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"cafeflow/internal/config"
	"cafeflow/internal/platform/mysql"
	"cafeflow/migrations"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("Could not apply database migrations", "error", err)
		os.Exit(1)
	}
	slog.Info("Database schema is up to date")
}

func run(ctx context.Context) error {
	if err := config.LoadLocalEnv(); err != nil {
		return err
	}
	db, err := mysql.Open(os.Getenv("DATABASE_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	// MySQL DDL implicitly commits. Serialize migration runs on the same database.
	db.SetMaxOpenConns(2)
	return migrations.Up(ctx, db)
}
