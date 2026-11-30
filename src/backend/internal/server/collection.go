package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/api"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
)

// maxQuantity 는 보유 카드 한 항목의 최대 수량이다.
const maxQuantity = 9999

// pgUniqueViolation 은 유일 제약 위반 SQLSTATE 이다.
const pgUniqueViolation = "23505"

type collectionHandlers struct {
	q     *dbq.Queries
	cards *cardHandlers // 카드 요약·최신가
	now   func() time.Time
}

type addCollectionRequest struct {
	CardID    int64  `json:"cardId"`
	Variant   string `json:"variant"`
	Condition string `json:"condition"`
	Quantity  int32  `json:"quantity"`
}

type updateCollectionRequest struct {
	Condition *string `json:"condition"`
	Quantity  *int32  `json:"quantity"`
}

// add 는 POST /me/collection 이다. 같은 변형·상태 등급이 있으면 수량을 더한다 (#10 Q4).
func (h *collectionHandlers) add(c *echo.Context) error {
	var req addCollectionRequest
	if err := readJSON(c, &req); err != nil {
		return err
	}
	if err := checkCondition(req.Condition); err != nil {
		return err
	}
	if err := checkQuantity(req.Quantity); err != nil {
		return err
	}
	ctx := c.Request().Context()
	variantID, err := variantID(ctx, h.q, req.CardID, req.Variant)
	if err != nil {
		return err
	}
	row, err := h.q.AddCollectionItem(ctx, dbq.AddCollectionItemParams{
		UserID: currentUser(c), CardVariantID: variantID, Condition: req.Condition,
		Quantity: req.Quantity, MaxQuantity: maxQuantity,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return conflict("quantity_limit", fmt.Sprintf("한 항목의 수량은 %d장까지입니다", maxQuantity))
	}
	if err != nil {
		return fmt.Errorf("add collection item: %w", err)
	}
	status := http.StatusOK
	if row.Inserted {
		status = http.StatusCreated
	}
	return c.JSON(status, api.CollectionEntry{
		ID: row.ID, CardID: req.CardID, Variant: req.Variant, Condition: row.Condition,
		Quantity: row.Quantity, UpdatedAt: api.FormatTime(row.UpdatedAt),
	})
}

// update 는 PATCH /me/collection/{id} 이다. 보낸 값만 바꾼다.
func (h *collectionHandlers) update(c *echo.Context) error {
	id, err := parseItemID(c)
	if err != nil {
		return err
	}
	var req updateCollectionRequest
	if err := readJSON(c, &req); err != nil {
		return err
	}
	if req.Condition == nil && req.Quantity == nil {
		return invalidBody("바꿀 값(quantity, condition)을 하나 이상 보내야 합니다")
	}
	if req.Condition != nil {
		if err := checkCondition(*req.Condition); err != nil {
			return err
		}
	}
	if req.Quantity != nil {
		if err := checkQuantity(*req.Quantity); err != nil {
			return err
		}
	}
	row, err := h.q.UpdateCollectionItem(c.Request().Context(), dbq.UpdateCollectionItemParams{
		ID: id, UserID: currentUser(c), Condition: req.Condition, Quantity: req.Quantity,
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return notFound("보유 카드를 찾을 수 없습니다")
	case errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation:
		return conflict("conflict", "같은 카드·상태 등급의 항목이 이미 있습니다")
	case err != nil:
		return fmt.Errorf("update collection item: %w", err)
	}
	return c.JSON(http.StatusOK, api.CollectionEntry{
		ID: row.ID, CardID: row.CardID, Variant: row.Variant, Condition: row.Condition,
		Quantity: row.Quantity, UpdatedAt: api.FormatTime(row.UpdatedAt),
	})
}

// remove 는 DELETE /me/collection/{id} 이다.
func (h *collectionHandlers) remove(c *echo.Context) error {
	id, err := parseItemID(c)
	if err != nil {
		return err
	}
	n, err := h.q.DeleteCollectionItem(c.Request().Context(), dbq.DeleteCollectionItemParams{ID: id, UserID: currentUser(c)})
	if err != nil {
		return fmt.Errorf("delete collection item: %w", err)
	}
	if n == 0 {
		return notFound("보유 카드를 찾을 수 없습니다")
	}
	return c.NoContent(http.StatusNoContent)
}

// variantID 는 카드 ID 와 변형 이름으로 찾은 변형 ID 이다. 없으면 404 이다.
func variantID(ctx context.Context, q *dbq.Queries, cardID int64, variant string) (int64, error) {
	if cardID < 1 {
		return 0, invalidBody("cardId 는 양의 정수여야 합니다")
	}
	if !slices.Contains(api.VariantPriority, variant) {
		return 0, invalidBody("variant 값이 올바르지 않습니다")
	}
	id, err := q.GetCardVariantID(ctx, dbq.GetCardVariantIDParams{CardID: cardID, Variant: variant})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, notFound("카드 또는 변형을 찾을 수 없습니다")
	}
	if err != nil {
		return 0, fmt.Errorf("get card variant: %w", err)
	}
	return id, nil
}

func checkCondition(s string) error {
	if !slices.Contains(api.Conditions, s) {
		return invalidBody("condition 값이 올바르지 않습니다")
	}
	return nil
}

func checkQuantity(n int32) error {
	if n < 1 || n > maxQuantity {
		return invalidBody(fmt.Sprintf("수량은 1~%d 사이의 정수여야 합니다", maxQuantity))
	}
	return nil
}

// list 는 GET /me/collection 이다.
func (h *collectionHandlers) list(c *echo.Context) error {
	page, err := parseIntParam(c, "page", 1, 1, maxPage)
	if err != nil {
		return err
	}
	size, err := parseIntParam(c, "size", defaultSize, 1, maxSize)
	if err != nil {
		return err
	}
	ctx, user := c.Request().Context(), currentUser(c)
	total, err := h.q.CountCollectionItems(ctx, user)
	if err != nil {
		return fmt.Errorf("count collection: %w", err)
	}
	rows, err := h.q.ListCollectionPage(ctx, dbq.ListCollectionPageParams{
		UserID: user, Lim: int32(size), Off: int32((page - 1) * size),
	})
	if err != nil {
		return fmt.Errorf("list collection: %w", err)
	}
	cards := make([]summaryInput, len(rows))
	for i, r := range rows {
		cards[i] = summaryInput{
			ID: r.CardID, Language: r.Language, TcgdexID: r.TcgdexID, Name: r.Name, LocalID: r.LocalID,
			SetTcgdexID: r.SetTcgdexID, SetName: r.SetName, ImageURL: api.PickImageURL(r.ImageUrl, r.FoundImageUrl),
			HasKoEdition: r.HasKoEdition, SpeciesNameKo: r.SpeciesNameKo,
		}
	}
	prices, err := h.cards.latestPrices(ctx, cardIDs(cards))
	if err != nil {
		return err
	}
	summaries, err := h.cards.summariesWith(ctx, cards, prices)
	if err != nil {
		return err
	}
	items := make([]api.CollectionItem, len(rows))
	today := api.PeriodStart(h.now(), 0)
	for i, r := range rows {
		unit := api.PickUnitPrice(r.Language, r.CardVariantID, prices[r.CardID], today)
		items[i] = api.NewCollectionItem(r.ID, summaries[i], r.Variant, r.Condition, r.Quantity, unit, r.UpdatedAt)
	}
	return c.JSON(http.StatusOK, api.Page[api.CollectionItem]{Items: items, Page: page, Size: size, Total: total})
}

// summary 는 GET /me/collection/summary 이다.
func (h *collectionHandlers) summary(c *echo.Context) error {
	period := c.QueryParam("period")
	if period == "" {
		period = defaultPeriod
	}
	days, ok := api.PeriodDays[period]
	if !ok {
		return invalidParam("period 는 7d, 30d, 90d, 1y 중 하나여야 합니다")
	}
	ctx := c.Request().Context()
	rows, err := h.q.ListCollectionForValue(ctx, currentUser(c))
	if err != nil {
		return fmt.Errorf("list collection for value: %w", err)
	}
	today, compareOn := api.PeriodStart(h.now(), 0), api.PeriodStart(h.now(), days)
	ids := make([]int64, len(rows))
	variants := make([]int64, len(rows))
	for i, r := range rows {
		ids[i], variants[i] = r.CardID, r.CardVariantID
	}
	prices, err := h.cards.latestPrices(ctx, ids)
	if err != nil {
		return err
	}
	compare, err := h.comparePrices(ctx, variants, compareOn)
	if err != nil {
		return err
	}
	holdings := make([]api.Holding, len(rows))
	for i, r := range rows {
		hd := api.Holding{Quantity: r.Quantity, Current: api.PickUnitPrice(r.Language, r.CardVariantID, prices[r.CardID], today)}
		if hd.Current != nil {
			if p, ok := compare[compareKey{r.CardVariantID, hd.Current.Source}]; ok {
				hd.Previous = &p
			}
		}
		holdings[i] = hd
	}
	return c.JSON(http.StatusOK, api.Valuate(period, compareOn, holdings))
}

type compareKey struct {
	variantID int64
	source    string
}

// comparePrices 는 변형 × 소스의 비교 단가이다.
func (h *collectionHandlers) comparePrices(ctx context.Context, variants []int64, compareOn time.Time) (map[compareKey]api.LatestPrice, error) {
	rows, err := h.q.ListComparePrices(ctx, dbq.ListComparePricesParams{
		VariantIds: variants, FromDate: compareOn.AddDate(0, 0, -api.CompareWindowDays), ToDate: compareOn, FxProvider: api.FxProvider,
	})
	if err != nil {
		return nil, fmt.Errorf("list compare prices: %w", err)
	}
	m := make(map[compareKey]api.LatestPrice, len(rows))
	for _, r := range rows {
		m[compareKey{r.CardVariantID, r.Source}] = api.LatestPrice{
			VariantID: r.CardVariantID, Source: r.Source, Currency: r.Currency,
			Date: r.PriceDate, Amount: r.Price, FxDate: r.FxRateDate, FxRate: r.FxRate,
		}
	}
	return m, nil
}
