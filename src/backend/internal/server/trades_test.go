package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/api"
)

func tradeBody(cardID int64, variant, price, date, condition string) string {
	return fmt.Sprintf(`{"cardId":%d,"variant":%q,"priceKrw":%q,"tradeDate":%q,"condition":%q}`, cardID, variant, price, date, condition)
}

func (e *meEnv) addTrade(t *testing.T, h http.Handler, card, price, date string) api.TradeEntry {
	t.Helper()
	return wantJSON[api.TradeEntry](t, send(h, "POST", "/me/trades", tradeBody(e.card(t, card), "normal", price, date, "near_mint")), http.StatusCreated)
}

func TestTradeAddUpdateDelete(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "SV4K-025")
	a := e.addTrade(t, e.me, "SV4K-025", "12000", "2026-11-25") // 오늘
	if a.ID < 1 || a.CardID != id || a.Variant != "normal" || a.PriceKRW != "12000" || a.TradeDate != "2026-11-25" ||
		a.Condition != "near_mint" || a.VerificationStatus != "pending" || a.CreatedAt == "" {
		t.Errorf("등록 = %+v", a)
	}
	// 같은 내용도 따로 등록된다 (거래마다 한 건).
	if b := e.addTrade(t, e.me, "SV4K-025", "12000", "2026-11-25"); b.ID == a.ID {
		t.Error("같은 거래가 합쳐짐")
	}

	path := fmt.Sprintf("/me/trades/%d", a.ID)
	for _, c := range []struct{ body, want string }{
		{`{"priceKrw":"15000"}`, "15000 2026-11-25 near_mint"},
		{`{"tradeDate":"2026-11-01"}`, "15000 2026-11-01 near_mint"},
		{`{"condition":"damaged"}`, "15000 2026-11-01 damaged"},
		{`{"priceKrw":"1","tradeDate":"1996-10-20","condition":"near_mint"}`, "1 1996-10-20 near_mint"},
	} {
		// 검증된 거래가도 값을 고치면 다시 pending 이다.
		mustExec(t, e.pool, `UPDATE user_trades SET verification_status = 'accepted'`)
		got := wantJSON[api.TradeEntry](t, send(e.me, "PATCH", path, c.body), 200)
		if s := got.PriceKRW + " " + got.TradeDate + " " + got.Condition; s != c.want || got.VerificationStatus != "pending" || got.CardID != id || got.Variant != "normal" {
			t.Errorf("%s → %+v, want %s", c.body, got, c.want)
		}
		// 고치지 않은 거래가는 그대로이다.
		if n := e.count(t, `SELECT count(*) FROM user_trades WHERE verification_status = 'accepted'`); n != 1 {
			t.Errorf("accepted %d건, want 1", n)
		}
	}

	if rec := send(e.me, "DELETE", path, ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("삭제 = %d %q", rec.Code, rec.Body.String())
	}
	wantErr(t, send(e.me, "DELETE", path, ""), 404, "not_found")
	if n := e.count(t, `SELECT count(*) FROM user_trades`); n != 1 {
		t.Errorf("남은 거래가 %d", n)
	}
	// 거래가는 시세에 들어가지 않는다 (#7).
	if n := e.count(t, `SELECT count(*) FROM price_history p JOIN price_sources s ON s.id = p.source_id WHERE s.code = 'user_aggregate'`); n != 0 {
		t.Errorf("시세 %d건", n)
	}
}

func TestTradeOtherUser(t *testing.T) {
	e := setupMe(t)
	a := e.addTrade(t, e.me, "sv03.5-025", "1000", "2026-11-01")
	path := fmt.Sprintf("/me/trades/%d", a.ID)
	wantErr(t, send(e.them, "PATCH", path, `{"priceKrw":"1"}`), 404, "not_found")
	wantErr(t, send(e.them, "DELETE", path, ""), 404, "not_found")
	if p := wantJSON[api.Page[api.UserTrade]](t, send(e.them, "GET", "/me/trades", ""), 200); p.Total != 0 || len(p.Items) != 0 {
		t.Errorf("다른 사용자 목록 = %+v", p)
	}
	if n := e.count(t, `SELECT price_krw::int FROM user_trades`); n != 1000 {
		t.Errorf("가격이 바뀜: %d", n)
	}
}

func TestTradeValidation(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "sv03.5-025")
	a := e.addTrade(t, e.me, "sv03.5-025", "1000", "2026-11-01")
	item := fmt.Sprintf("/me/trades/%d", a.ID)
	body := func(price, date string) string { return tradeBody(id, "normal", price, date, "near_mint") }
	ok := body("1000", "2026-11-01")

	for _, price := range []string{"", "0", "-1", "1000000001", "9999999999", "10000000000", "1.5", "1000.00", "1e3", "+5", " 5", "5 ", "05", "1,000", "천원", "１０"} {
		wantErr(t, send(e.me, "POST", "/me/trades", body(price, "2026-11-01")), 400, "invalid_body")
		wantErr(t, send(e.me, "PATCH", item, fmt.Sprintf(`{"priceKrw":%q}`, price)), 400, "invalid_body")
	}
	for _, date := range []string{"", "2026-11-26", "1996-10-19", "2026-02-30", "2026-11-1", "2026/11/01", "20261101", "2026-11-01T00:00:00Z", "0001-01-01"} {
		wantErr(t, send(e.me, "POST", "/me/trades", body("1000", date)), 400, "invalid_body")
		wantErr(t, send(e.me, "PATCH", item, fmt.Sprintf(`{"tradeDate":%q}`, date)), 400, "invalid_body")
	}
	for _, c := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"가격이 숫자", "POST", "/me/trades", strings.Replace(ok, `"1000"`, `1000`, 1), 400, "invalid_body"},
		{"상태 등급", "POST", "/me/trades", strings.Replace(ok, "near_mint", "mint", 1), 400, "invalid_body"},
		{"검증 상태를 직접 지정", "POST", "/me/trades", strings.Replace(ok, "{", `{"verificationStatus":"accepted",`, 1), 400, "invalid_body"},
		{"없는 카드", "POST", "/me/trades", strings.Replace(ok, fmt.Sprintf(`"cardId":%d`, id), `"cardId":999999`, 1), 404, "not_found"},
		{"없는 변형", "POST", "/me/trades", strings.Replace(ok, `"normal"`, `"unlimited"`, 1), 404, "not_found"},
		{"바꿀 값 없음", "PATCH", item, `{}`, 400, "invalid_body"},
		{"수정 상태", "PATCH", item, `{"condition":"x"}`, 400, "invalid_body"},
		{"카드는 바꿀 수 없음", "PATCH", item, fmt.Sprintf(`{"cardId":%d}`, id), 400, "invalid_body"},
		{"변형은 바꿀 수 없음", "PATCH", item, `{"variant":"reverse_holofoil"}`, 400, "invalid_body"},
		{"검증 상태는 바꿀 수 없음", "PATCH", item, `{"verificationStatus":"accepted"}`, 400, "invalid_body"},
		{"없는 거래가", "PATCH", "/me/trades/999999", `{"priceKrw":"1"}`, 404, "not_found"},
		{"거래가 ID", "DELETE", "/me/trades/x", "", 400, "invalid_param"},
		{"카드 거르기 값", "GET", "/me/trades?cardId=x", "", 400, "invalid_param"},
		{"카드 거르기 0", "GET", "/me/trades?cardId=0", "", 400, "invalid_param"},
		{"쪽", "GET", "/me/trades?size=61", "", 400, "invalid_param"},
		{"허용하지 않는 메서드", "PUT", item, `{}`, 405, "method_not_allowed"},
	} {
		t.Run(c.name, func(t *testing.T) { wantErr(t, send(e.me, c.method, c.path, c.body), c.status, c.code) })
	}
	wantErr(t, send(e.me, "POST", "/me/trades", ok, "Sec-Fetch-Site", "cross-site"), 403, "forbidden_origin")
	wantErr(t, send(e.me, "PATCH", item, `{"priceKrw":"1"}`, "Sec-Fetch-Site", "cross-site"), 403, "forbidden_origin")
	wantErr(t, send(e.me, "DELETE", item, "", "Sec-Fetch-Site", "cross-site"), 403, "forbidden_origin")
	wantErr(t, send(e.off, "POST", "/me/trades", ok), 404, "not_found")
	wantErr(t, send(e.off, "GET", "/me/trades", ""), 404, "not_found")
	if n := e.count(t, `SELECT count(*) FROM user_trades WHERE price_krw = 1000 AND trade_date = '2026-11-01'`); n != 1 || e.count(t, `SELECT count(*) FROM user_trades`) != 1 {
		t.Error("거절한 요청이 저장됨")
	}
	e.addTrade(t, e.me, "sv03.5-025", "1000000000", "1996-10-20") // 경계값
}

func TestTradeList(t *testing.T) {
	e := setupMe(t)
	e.addTrade(t, e.me, "sv03.5-025", "1000", "2026-11-01")
	e.addTrade(t, e.me, "SV4K-025", "2000", "2026-11-20")
	e.addTrade(t, e.me, "sv03.5-025", "3000", "2026-11-20") // 같은 날이면 나중에 등록한 것이 먼저
	e.addTrade(t, e.them, "sv03.5-025", "9000", "2026-11-21")

	list := func(query string) (string, int64) {
		t.Helper()
		p := wantJSON[api.Page[api.UserTrade]](t, send(e.me, "GET", "/me/trades"+query, ""), 200)
		var out []string
		for _, it := range p.Items {
			out = append(out, it.Card.TcgdexID+"="+it.PriceKRW)
		}
		return strings.Join(out, " "), p.Total
	}
	card := e.card(t, "sv03.5-025")
	for _, c := range []struct {
		query, want string
		total       int64
	}{
		{"", "sv03.5-025=3000 SV4K-025=2000 sv03.5-025=1000", 3},
		{"?page=2&size=2", "sv03.5-025=1000", 3},
		{fmt.Sprintf("?cardId=%d", card), "sv03.5-025=3000 sv03.5-025=1000", 2},
		{"?cardId=999999", "", 0},
		{"?page=9", "", 3},
	} {
		if got, total := list(c.query); got != c.want || total != c.total {
			t.Errorf("%q = %q (%d), want %q (%d)", c.query, got, total, c.want, c.total)
		}
	}
	// 응답 필드 이름
	var raw struct{ Items []map[string]any }
	if err := json.Unmarshal(send(e.me, "GET", "/me/trades", "").Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"id", "card", "variant", "priceKrw", "tradeDate", "condition", "verificationStatus", "createdAt"} {
		if _, ok := raw.Items[0][k]; !ok {
			t.Errorf("필드 %s 없음: %v", k, raw.Items[0])
		}
	}
	if len(raw.Items[0]) != 8 {
		t.Errorf("필드 %d개: %v", len(raw.Items[0]), raw.Items[0])
	}
}
