// Card-Market API 서버 진입점.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	demo, err := demoUserFromEnv()
	if err != nil {
		return err
	}
	dsn, err := db.DSNFromEnv()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	q := dbq.New(pool)
	var opt server.Options
	if demo {
		id, err := q.EnsureDemoUser(ctx)
		if err != nil {
			return fmt.Errorf("demo user: %w", err)
		}
		opt.UserID = &id
		slog.Warn("DEMO_USER=true: 로그인 없이 누구나 /me/* 를 바꿀 수 있습니다. 공개 배포에 쓰지 마십시오")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(pool, q, opt),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("http shutdown", "err", err)
	}
	slog.Info("shutdown complete")
	return nil
}

// demoUserFromEnv 는 DEMO_USER 설정이다 (#10 Q1). 잘못 쓴 값으로 열리거나 닫히지 않게 정해진 값만 받는다.
func demoUserFromEnv() (bool, error) {
	switch v := os.Getenv("DEMO_USER"); v {
	case "true":
		return true, nil
	case "", "false":
		return false, nil
	default:
		return false, fmt.Errorf("DEMO_USER: true 또는 false 여야 합니다 (%q)", v)
	}
}
