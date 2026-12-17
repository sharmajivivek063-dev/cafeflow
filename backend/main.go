package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cafeflow/internal/auth"
	"cafeflow/internal/catalog"
	"cafeflow/internal/config"
	"cafeflow/internal/httpapi"
	"cafeflow/internal/orders"
	"cafeflow/internal/platform/mysql"
	"github.com/gin-gonic/gin"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("CafeFlow could not run", "error", err)
		os.Exit(1)
	}
}
func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := mysql.Open(cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	a, err := auth.New(auth.SQLRepository{DB: db}, time.Now)
	if err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	ordering := orders.New(orders.SQLRepository{DB: db}, time.Now)
	router, err := httpapi.New(httpapi.Config{Origins: cfg.Origins, Proxies: cfg.Proxies, Secure: cfg.Secure}, a,
		catalog.New(catalog.SQLRepository{DB: db}), ordering, db.PingContext, log)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.Address, Handler: router, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 12 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	done := make(chan error, 1)
	expiryCtx, stopExpiry := context.WithCancel(ctx)
	expiryDone := make(chan struct{})
	go func() {
		defer close(expiryDone)
		expireOrders(expiryCtx, ordering, log)
	}()
	defer func() {
		stopExpiry()
		<-expiryDone
	}()
	go func() { done <- server.ListenAndServe() }()
	log.Info("Starting the CafeFlow API", "address", cfg.Address)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
	}
	return nil
}

func expireOrders(ctx context.Context, ordering *orders.Service, log *slog.Logger) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		expiryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := ordering.Expire(expiryCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Error("could not expire pending orders", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
