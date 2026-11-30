package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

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
	q *dbq.Queries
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
