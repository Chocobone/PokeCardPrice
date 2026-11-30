package api

import "time"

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

// FormatTime 은 시각을 KST RFC 3339 로 쓴다.
func FormatTime(t time.Time) string { return t.In(kst).Format(time.RFC3339) }
