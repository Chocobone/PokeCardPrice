// Package server 는 HTTP 라우팅과 핸들러를 구성한다.
// 응답 형식은 mydocs/tech/api_contract.md 를 따른다.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
)

// Pinger 는 /healthz 가 확인하는 DB 상태이다. *pgxpool.Pool 이 만족한다.
type Pinger interface {
	Ping(ctx context.Context) error
}

// New 는 API 라우터를 반환한다. 카드 API 는 읽기만 하고, /me/* 는 opt.UserID 가 있을 때만 등록한다.
func New(db Pinger, q *dbq.Queries, opt Options) http.Handler {
	return newRouter(db, q, opt, time.Now)
}

// newRouter 는 New 와 같고, 시세 기간 계산에 쓸 현재 시각을 바꿀 수 있다 (테스트용).
func newRouter(db Pinger, q *dbq.Queries, opt Options, now func() time.Time) http.Handler {
	e := echo.New()
	e.HTTPErrorHandler = errorHandler
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	e.GET("/healthz", healthz(db))

	h := &cardHandlers{q: q, now: now}
	e.GET("/cards", h.search)
	e.GET("/cards/:id", h.detail)
	e.GET("/cards/:id/prices", h.prices)
	e.GET("/rankings/movers", h.movers)

	if opt.UserID != nil {
		// 그룹에 미들웨어를 걸면 허용하지 않는 메서드가 405 가 아니라 404 가 되어, 라우트마다 건다.
		me := []echo.MiddlewareFunc{rejectCrossOrigin(), fixedUser(*opt.UserID)}
		ch := &collectionHandlers{q: q, cards: h, now: now}
		e.GET("/me/collection", ch.list, me...)
		e.GET("/me/collection/summary", ch.summary, me...)
		e.POST("/me/collection", ch.add, me...)
		e.PATCH("/me/collection/:id", ch.update, me...)
		e.DELETE("/me/collection/:id", ch.remove, me...)
		th := &tradeHandlers{q: q, cards: h, now: now}
		e.GET("/me/trades", th.list, me...)
		e.POST("/me/trades", th.add, me...)
		e.PATCH("/me/trades/:id", th.update, me...)
		e.DELETE("/me/trades/:id", th.remove, me...)
	}
	return e
}

// healthz 는 서버와 DB 상태를 응답한다. DB 확인에 실패하면 503 을 반환한다.
func healthz(db Pinger) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			slog.Warn("healthz: db ping failed", "err", err)
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "degraded", "db": "error"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok", "db": "ok"})
	}
}
