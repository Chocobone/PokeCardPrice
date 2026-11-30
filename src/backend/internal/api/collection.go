package api

import (
	"time"

	"github.com/shopspring/decimal"
)

const (
	// MaxPriceAgeDays 는 평가에 쓰는 가격의 최대 나이(일)이다 (#10 Q6).
	MaxPriceAgeDays = 30
	// CompareWindowDays 는 비교일부터 거슬러 가격을 찾는 기간(일)이다 (#10 Q3).
	CompareWindowDays = 7
)

// Conditions 는 상태 등급이다 (TCGplayer 기준 5단계, 좋은 순).
var Conditions = []string{"near_mint", "lightly_played", "moderately_played", "heavily_played", "damaged"}

// CollectionEntry 는 보유 카드를 추가·수정한 결과이다. 카드 정보와 가격은 목록(GET)에서 준다.
type CollectionEntry struct {
	ID        int64  `json:"id"`
	CardID    int64  `json:"cardId"`
	Variant   string `json:"variant"`
	Condition string `json:"condition"`
	Quantity  int32  `json:"quantity"`
	UpdatedAt string `json:"updatedAt"`
}

// CollectionItem 은 보유 카드 목록의 항목이다. UnitPrice 는 보유한 변형의 단가이고 Card.Price(대표가)와 다를 수 있다.
type CollectionItem struct {
	ID        int64       `json:"id"`
	Card      CardSummary `json:"card"`
	Variant   string      `json:"variant"`
	Condition string      `json:"condition"`
	Quantity  int32       `json:"quantity"`
	UnitPrice *Price      `json:"unitPrice"`
	ValueKRW  *string     `json:"valueKrw"`
	UpdatedAt string      `json:"updatedAt"`
}

// Tally 는 항목 수와 수량 합이다.
type Tally struct {
	Items    int   `json:"items"`
	Quantity int64 `json:"quantity"`
}

func (t *Tally) add(quantity int32) {
	t.Items++
	t.Quantity += int64(quantity)
}

// CollectionSummary 는 GET /me/collection/summary 응답이다.
type CollectionSummary struct {
	Period     string   `json:"period"`
	CompareOn  string   `json:"compareOn"`
	ItemCount  int      `json:"itemCount"`
	Quantity   int64    `json:"quantity"`
	TotalKRW   string   `json:"totalKrw"`
	Priced     Tally    `json:"priced"`
	Unpriced   Tally    `json:"unpriced"`
	Comparable Tally    `json:"comparable"`
	ChangeKRW  *string  `json:"changeKrw"`
	ChangeRate *float64 `json:"changeRate"`
}

// Holding 은 평가할 보유 항목이다. Previous 는 Current 와 같은 변형·소스의 비교 단가이다.
type Holding struct {
	Quantity int32
	Current  *LatestPrice
	Previous *LatestPrice
}

// FormatTime 은 시각을 KST RFC 3339 로 쓴다.
func FormatTime(t time.Time) string { return t.In(kst).Format(time.RFC3339) }

// PickUnitPrice 는 변형의 평가 단가를 고른다 (#10 Q2·Q6). today 는 오늘(KST) 날짜이다.
// 오래되지 않고 원화로 환산되는 가격 중 소스 우선순위가 높은 것이다. 한글판은 nil 이다 (#7).
func PickUnitPrice(language string, variantID int64, prices []LatestPrice, today time.Time) *LatestPrice {
	if language == "ko" {
		return nil
	}
	oldest := today.AddDate(0, 0, -MaxPriceAgeDays)
	var best *LatestPrice
	for i := range prices {
		lp := &prices[i]
		if lp.VariantID != variantID || SourceRank(lp.Source) == len(SourcePriority) || lp.Date.Before(oldest) || unitKRW(lp) == nil {
			continue
		}
		if best == nil || SourceRank(lp.Source) < SourceRank(best.Source) {
			best = lp
		}
	}
	return best
}

// unitKRW 는 원 단위로 반올림한 단가이다. 환율이 없으면 nil 이다.
func unitKRW(lp *LatestPrice) *decimal.Decimal {
	s := ToKRW(lp.Amount, lp.Currency, lp.FxRate)
	if s == nil {
		return nil
	}
	d := decimal.RequireFromString(*s)
	return &d
}

// valueKRW 는 원 단위 단가 × 수량이다.
func valueKRW(lp *LatestPrice, quantity int32) decimal.Decimal {
	return unitKRW(lp).Mul(decimal.NewFromInt32(quantity))
}

// NewCollectionItem 은 목록 항목을 만든다. unit 이 nil 이면 가격이 없다.
func NewCollectionItem(id int64, card CardSummary, variant, condition string, quantity int32, unit *LatestPrice, updatedAt time.Time) CollectionItem {
	it := CollectionItem{
		ID: id, Card: card, Variant: variant, Condition: condition, Quantity: quantity, UpdatedAt: FormatTime(updatedAt),
	}
	if unit != nil {
		p := NewPrice(*unit)
		v := valueKRW(unit, quantity).StringFixed(0)
		it.UnitPrice, it.ValueKRW = &p, &v
	}
	return it
}

// Valuate 는 총 평가액과 기간 증감을 계산한다 (#10 Q3).
// 비교 단가가 없거나 가격이 갱신되지 않은(현재와 비교의 기준일이 같은) 항목은 증감의 양쪽에서 뺀다.
func Valuate(period string, compareOn time.Time, holdings []Holding) CollectionSummary {
	s := CollectionSummary{Period: period, CompareOn: FormatDate(compareOn), ItemCount: len(holdings)}
	var total, cur, prev decimal.Decimal
	for _, h := range holdings {
		s.Quantity += int64(h.Quantity)
		if h.Current == nil {
			s.Unpriced.add(h.Quantity)
			continue
		}
		s.Priced.add(h.Quantity)
		v := valueKRW(h.Current, h.Quantity)
		total = total.Add(v)
		if h.Previous == nil || !h.Previous.Date.Before(h.Current.Date) || unitKRW(h.Previous) == nil {
			continue
		}
		s.Comparable.add(h.Quantity)
		cur = cur.Add(v)
		prev = prev.Add(valueKRW(h.Previous, h.Quantity))
	}
	s.TotalKRW = total.StringFixed(0)
	if s.Comparable.Items > 0 {
		d := cur.Sub(prev).StringFixed(0)
		s.ChangeKRW = &d
		if !prev.IsZero() {
			r := ChangeRate(prev, cur)
			s.ChangeRate = &r
		}
	}
	return s
}
