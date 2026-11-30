package api

import (
	"reflect"
	"testing"
)

func lp(variant int64, source, currency, date, amount, rate string) LatestPrice {
	p := LatestPrice{VariantID: variant, Source: source, Currency: currency, Date: day(date), Amount: dec(amount)}
	if rate != "" {
		p.FxRate = decPtr(rate)
	}
	return p
}

func TestPickUnitPrice(t *testing.T) {
	today := day("2026-11-25")
	tc := func(date string) LatestPrice { return lp(1, "tcgcsv", "USD", date, "1.00", "1000") }
	cm := lp(1, "tcgdex_cardmarket", "EUR", "2026-11-24", "2.00", "1500")
	noFx := lp(1, "tcgcsv", "USD", "2026-11-24", "1.00", "")
	for _, c := range []struct {
		name   string
		lang   string
		prices []LatestPrice
		want   string
	}{
		{"소스 우선순위", "en", []LatestPrice{cm, tc("2026-11-20")}, "tcgcsv"},
		{"30일째는 쓴다", "ja", []LatestPrice{tc("2026-10-26"), cm}, "tcgcsv"},
		{"31일이면 다음 소스", "en", []LatestPrice{tc("2026-10-25"), cm}, "tcgdex_cardmarket"},
		{"환율이 없으면 다음 소스", "en", []LatestPrice{noFx, cm}, "tcgdex_cardmarket"},
		{"모두 오래됨", "en", []LatestPrice{tc("2026-10-25")}, ""},
		{"환율 없음뿐", "en", []LatestPrice{noFx}, ""},
		{"다른 변형의 가격은 쓰지 않음", "en", []LatestPrice{lp(2, "tcgcsv", "USD", "2026-11-24", "9.00", "1000")}, ""},
		{"모르는 소스", "en", []LatestPrice{lp(1, "admin", "KRW", "2026-11-24", "9", "")}, ""},
		{"한글판", "ko", []LatestPrice{tc("2026-11-24")}, ""},
		{"가격 없음", "en", nil, ""},
	} {
		got := ""
		if p := PickUnitPrice(c.lang, 1, c.prices, today); p != nil {
			got = p.Source
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
}

// 화면에 보이는 금액의 합이 총액과 같도록, 단가를 원 단위로 반올림한 뒤 수량을 곱한다.
func TestValueRoundsUnitFirst(t *testing.T) {
	p := lp(1, "tcgcsv", "USD", "2026-11-24", "0.01", "1336.65") // 13.3665원 → 13원
	it := NewCollectionItem(7, CardSummary{}, "normal", "near_mint", 1000, &p, day("2026-11-24"))
	if deref(it.ValueKRW) != "13000" || deref(it.UnitPrice.KRW) != "13" {
		t.Errorf("value = %s, unit = %s", deref(it.ValueKRW), deref(it.UnitPrice.KRW))
	}
	if s := Valuate("7d", day("2026-11-18"), []Holding{{Quantity: 1000, Current: &p}}); s.TotalKRW != "13000" {
		t.Errorf("total = %s", s.TotalKRW)
	}
	if it := NewCollectionItem(7, CardSummary{}, "normal", "near_mint", 1, nil, day("2026-11-24")); it.UnitPrice != nil || it.ValueKRW != nil {
		t.Errorf("가격 없음 = %+v", it)
	}
}

func TestValuate(t *testing.T) {
	cur := lp(1, "tcgcsv", "USD", "2026-11-24", "1.23", "1336.65")               // 1644
	prev := lp(1, "tcgcsv", "USD", "2026-11-17", "1.00", "1330")                 // 1330
	cm := lp(2, "tcgdex_cardmarket", "EUR", "2026-11-24", "10.00", "1500")       // 15000
	cmPrev := lp(2, "tcgdex_cardmarket", "EUR", "2026-11-18", "12.00", "1490.5") // 17886
	stale := cur                                                                 // 갱신되지 않은 가격
	noFx := lp(1, "tcgcsv", "USD", "2026-11-17", "1.00", "")
	zero := lp(1, "tcgcsv", "USD", "2026-11-17", "0", "1330")
	on := day("2026-11-18")

	got := Valuate("7d", on, []Holding{
		{Quantity: 3, Current: &cur, Previous: &prev},  // 4932 ← 3990
		{Quantity: 2, Current: &cm, Previous: &cmPrev}, // 30000 ← 35772
		{Quantity: 1, Current: &cur},                   // 비교 단가 없음 1644
		{Quantity: 4, Current: &cur, Previous: &stale}, // 같은 기준일 6576
		{Quantity: 5, Current: &cur, Previous: &noFx},  // 비교 환율 없음 8220
		{Quantity: 6}, // 가격 없음
	})
	want := CollectionSummary{
		Period: "7d", CompareOn: "2026-11-18", ItemCount: 6, Quantity: 21, TotalKRW: "51372",
		Priced: Tally{5, 15}, Unpriced: Tally{1, 6}, Comparable: Tally{2, 5},
		ChangeKRW: strPtr("-4830"), ChangeRate: ptr(-0.121473), // (34932-39762)/39762
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v (%s %v)\nwant %+v", got, deref(got.ChangeKRW), *got.ChangeRate, want)
	}

	if s := Valuate("7d", on, nil); s.TotalKRW != "0" || s.ChangeKRW != nil || s.ChangeRate != nil || s.ItemCount != 0 {
		t.Errorf("빈 컬렉션 = %+v", s)
	}
	if s := Valuate("7d", on, []Holding{{Quantity: 1, Current: &cur, Previous: &zero}}); deref(s.ChangeKRW) != "1644" || s.ChangeRate != nil {
		t.Errorf("비교 총액 0 = %+v", s)
	}
}
