package server

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/api"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
)

var (
	// tradePricePattern 은 거래가 형식이다. 앞자리 0·부호·소수·지수 표기는 받지 않는다.
	tradePricePattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	maxTradePrice     = decimal.NewFromInt(1_000_000_000)
	// minTradeDate 는 포켓몬 카드가 처음 발매된 날이다 (#10 Q7).
	minTradeDate = time.Date(1996, 10, 20, 0, 0, 0, 0, time.UTC)
)

type tradeHandlers struct {
	q     *dbq.Queries
	cards *cardHandlers
	now   func() time.Time
}

type addTradeRequest struct {
	CardID    int64  `json:"cardId"`
	Variant   string `json:"variant"`
	PriceKRW  string `json:"priceKrw"`
	TradeDate string `json:"tradeDate"`
	Condition string `json:"condition"`
}

type updateTradeRequest struct {
	PriceKRW  *string `json:"priceKrw"`
	TradeDate *string `json:"tradeDate"`
	Condition *string `json:"condition"`
}

// add 는 POST /me/trades 이다. 검증 상태는 pending 으로 시작한다 (집계·검증은 #7).
func (h *tradeHandlers) add(c *echo.Context) error {
	var req addTradeRequest
	if err := readJSON(c, &req); err != nil {
		return err
	}
	price, err := parseTradePrice(req.PriceKRW)
	if err != nil {
		return err
	}
	date, err := h.parseTradeDate(req.TradeDate)
	if err != nil {
		return err
	}
	if err := checkCondition(req.Condition); err != nil {
		return err
	}
	ctx := c.Request().Context()
	vid, err := variantID(ctx, h.q, req.CardID, req.Variant)
	if err != nil {
		return err
	}
	t, err := h.q.CreateUserTrade(ctx, dbq.CreateUserTradeParams{
		UserID: currentUser(c), CardVariantID: vid, PriceKrw: price, TradeDate: date, Condition: req.Condition,
	})
	if err != nil {
		return fmt.Errorf("create trade: %w", err)
	}
	return c.JSON(http.StatusCreated, api.TradeEntry{
		ID: t.ID, CardID: req.CardID, Variant: req.Variant, TradeFields: tradeFields(t.PriceKrw, t.TradeDate, t.Condition, t.VerificationStatus, t.CreatedAt),
	})
}

// update 는 PATCH /me/trades/{id} 이다. 보낸 값만 바꾸고 검증 상태를 pending 으로 되돌린다.
func (h *tradeHandlers) update(c *echo.Context) error {
	id, err := parseItemID(c)
	if err != nil {
		return err
	}
	var req updateTradeRequest
	if err := readJSON(c, &req); err != nil {
		return err
	}
	if req.PriceKRW == nil && req.TradeDate == nil && req.Condition == nil {
		return invalidBody("바꿀 값(priceKrw, tradeDate, condition)을 하나 이상 보내야 합니다")
	}
	p := dbq.UpdateUserTradeParams{ID: id, UserID: currentUser(c), Condition: req.Condition}
	if req.PriceKRW != nil {
		v, err := parseTradePrice(*req.PriceKRW)
		if err != nil {
			return err
		}
		p.PriceKrw = &v
	}
	if req.TradeDate != nil {
		v, err := h.parseTradeDate(*req.TradeDate)
		if err != nil {
			return err
		}
		p.TradeDate = &v
	}
	if req.Condition != nil {
		if err := checkCondition(*req.Condition); err != nil {
			return err
		}
	}
	t, err := h.q.UpdateUserTrade(c.Request().Context(), p)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound("거래가를 찾을 수 없습니다")
	}
	if err != nil {
		return fmt.Errorf("update trade: %w", err)
	}
	return c.JSON(http.StatusOK, api.TradeEntry{
		ID: t.ID, CardID: t.CardID, Variant: t.Variant, TradeFields: tradeFields(t.PriceKrw, t.TradeDate, t.Condition, t.VerificationStatus, t.CreatedAt),
	})
}

// remove 는 DELETE /me/trades/{id} 이다.
func (h *tradeHandlers) remove(c *echo.Context) error {
	id, err := parseItemID(c)
	if err != nil {
		return err
	}
	n, err := h.q.DeleteUserTrade(c.Request().Context(), dbq.DeleteUserTradeParams{ID: id, UserID: currentUser(c)})
	if err != nil {
		return fmt.Errorf("delete trade: %w", err)
	}
	if n == 0 {
		return notFound("거래가를 찾을 수 없습니다")
	}
	return c.NoContent(http.StatusNoContent)
}

// list 는 GET /me/trades 이다. cardId 를 주면 그 카드의 거래가만 준다.
func (h *tradeHandlers) list(c *echo.Context) error {
	page, err := parseIntParam(c, "page", 1, 1, maxPage)
	if err != nil {
		return err
	}
	size, err := parseIntParam(c, "size", defaultSize, 1, maxSize)
	if err != nil {
		return err
	}
	cardID, err := parseOptionalID(c, "cardId")
	if err != nil {
		return err
	}
	ctx, user := c.Request().Context(), currentUser(c)
	total, err := h.q.CountUserTrades(ctx, dbq.CountUserTradesParams{UserID: user, CardID: cardID})
	if err != nil {
		return fmt.Errorf("count trades: %w", err)
	}
	rows, err := h.q.ListUserTrades(ctx, dbq.ListUserTradesParams{
		UserID: user, CardID: cardID, Lim: int32(size), Off: int32((page - 1) * size),
	})
	if err != nil {
		return fmt.Errorf("list trades: %w", err)
	}
	cards := make([]summaryInput, len(rows))
	for i, r := range rows {
		cards[i] = summaryInput{
			ID: r.CardID, Language: r.Language, TcgdexID: r.TcgdexID, Name: r.Name, LocalID: r.LocalID,
			SetTcgdexID: r.SetTcgdexID, SetName: r.SetName, ImageURL: api.PickImageURL(r.ImageUrl, r.FoundImageUrl),
			HasKoEdition: r.HasKoEdition, SpeciesNameKo: r.SpeciesNameKo,
		}
	}
	summaries, err := h.cards.summaries(ctx, cards)
	if err != nil {
		return err
	}
	items := make([]api.UserTrade, len(rows))
	for i, r := range rows {
		items[i] = api.UserTrade{
			ID: r.ID, Card: summaries[i], Variant: r.Variant,
			TradeFields: tradeFields(r.PriceKrw, r.TradeDate, r.Condition, r.VerificationStatus, r.CreatedAt),
		}
	}
	return c.JSON(http.StatusOK, api.Page[api.UserTrade]{Items: items, Page: page, Size: size, Total: total})
}

func tradeFields(price decimal.Decimal, date time.Time, condition, status string, created time.Time) api.TradeFields {
	return api.TradeFields{
		PriceKRW: price.StringFixed(0), TradeDate: api.FormatDate(date), Condition: condition,
		VerificationStatus: status, CreatedAt: api.FormatTime(created),
	}
}

func parseTradePrice(s string) (decimal.Decimal, error) {
	if tradePricePattern.MatchString(s) {
		if d := decimal.RequireFromString(s); d.LessThanOrEqual(maxTradePrice) {
			return d, nil
		}
	}
	return decimal.Decimal{}, invalidBody("거래가는 1원~10억 원 사이의 정수여야 합니다")
}

// parseTradeDate 는 거래일(YYYY-MM-DD)이다. 오늘(KST)까지만 받는다.
func (h *tradeHandlers) parseTradeDate(s string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return d, invalidBody("거래일은 YYYY-MM-DD 형식의 날짜여야 합니다")
	}
	if d.Before(minTradeDate) || d.After(api.PeriodStart(h.now(), 0)) {
		return d, invalidBody("거래일은 1996-10-20부터 오늘까지여야 합니다")
	}
	return d, nil
}
