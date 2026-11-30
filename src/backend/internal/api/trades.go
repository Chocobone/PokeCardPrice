package api

// TradeFields 는 사용자 거래가의 값이다. 금액은 원 단위 문자열이다.
type TradeFields struct {
	PriceKRW           string `json:"priceKrw"`
	TradeDate          string `json:"tradeDate"`
	Condition          string `json:"condition"`
	VerificationStatus string `json:"verificationStatus"`
	CreatedAt          string `json:"createdAt"`
}

// TradeEntry 는 거래가를 등록·수정한 결과이다. 카드 정보는 목록(GET)에서 준다.
type TradeEntry struct {
	ID      int64  `json:"id"`
	CardID  int64  `json:"cardId"`
	Variant string `json:"variant"`
	TradeFields
}

// UserTrade 는 거래가 목록의 항목이다.
type UserTrade struct {
	ID      int64       `json:"id"`
	Card    CardSummary `json:"card"`
	Variant string      `json:"variant"`
	TradeFields
}
