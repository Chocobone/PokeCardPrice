package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/api"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
)

// meEnv 는 두 사용자의 서버이다. 같은 DB 를 쓰고 현재 사용자만 다르다.
type meEnv struct {
	pool     *pgxpool.Pool
	me, them http.Handler
	userID   uuid.UUID
	off      http.Handler // DEMO_USER 를 끈 서버
}

func setupMe(t *testing.T) *meEnv {
	t.Helper()
	off, pool := testServerPool(t)
	q := dbq.New(pool)
	ctx := context.Background()
	mine, err := q.EnsureDemoUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other, err := q.CreateUser(ctx, dbq.CreateUserParams{Email: "other@example.com", PasswordHash: "!", DisplayName: "other"})
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return testNow }
	return &meEnv{
		pool: pool, userID: mine, off: off,
		me:   newRouter(pool, q, Options{UserID: &mine}, now),
		them: newRouter(pool, q, Options{UserID: &other.ID}, now),
	}
}

// card 는 카드 ID 이다.
func (e *meEnv) card(t *testing.T, tcgdexID string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM cards WHERE tcgdex_id = $1`, tcgdexID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *meEnv) count(t *testing.T, sql string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// send 는 JSON 본문으로 요청한다.
func send(h http.Handler, method, path, body string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// wantErr 는 계약 오류의 상태와 코드를 확인한다.
func wantErr(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body errorBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != status || body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("응답 = %d %s, want %d %s", rec.Code, rec.Body.String(), status, code)
	}
}

func wantJSON[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("응답 = %d %s, want %d", rec.Code, rec.Body.String(), status)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func addBody(cardID int64, variant, condition string, quantity int) string {
	return fmt.Sprintf(`{"cardId":%d,"variant":%q,"condition":%q,"quantity":%d}`, cardID, variant, condition, quantity)
}

func TestCollectionAddUpdateDelete(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "sv03.5-025")
	a := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 2)), http.StatusCreated)
	if a.ID < 1 || a.CardID != id || a.Variant != "normal" || a.Condition != "near_mint" || a.Quantity != 2 || a.UpdatedAt == "" {
		t.Errorf("추가 = %+v", a)
	}
	// 같은 변형·상태는 더하고, 다른 상태·변형은 새 항목이다.
	b := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 3)), http.StatusOK)
	if b.ID != a.ID || b.Quantity != 5 {
		t.Errorf("합산 = %+v", b)
	}
	lp := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "lightly_played", 1)), http.StatusCreated)
	wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "reverse_holofoil", "near_mint", 1)), http.StatusCreated)
	// 한글판도 등록할 수 있다 (Q5).
	wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(e.card(t, "SV4K-025"), "normal", "damaged", 1)), http.StatusCreated)

	path := fmt.Sprintf("/me/collection/%d", lp.ID)
	if got := wantJSON[api.CollectionEntry](t, send(e.me, "PATCH", path, `{"quantity":7}`), 200); got.Quantity != 7 || got.Condition != "lightly_played" || got.CardID != id || got.Variant != "normal" {
		t.Errorf("수량 수정 = %+v", got)
	}
	if got := wantJSON[api.CollectionEntry](t, send(e.me, "PATCH", path, `{"condition":"damaged"}`), 200); got.Quantity != 7 || got.Condition != "damaged" {
		t.Errorf("상태 수정 = %+v", got)
	}
	// 바꾼 상태가 기존 항목과 겹치면 바꾸지 않는다.
	wantErr(t, send(e.me, "PATCH", path, `{"condition":"near_mint","quantity":1}`), http.StatusConflict, "conflict")
	if n := e.count(t, `SELECT quantity FROM collection_items WHERE condition = 'damaged' AND quantity = 7`); n != 7 {
		t.Errorf("겹침 뒤 수량 = %d", n)
	}

	rec := send(e.me, "DELETE", path, "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("삭제 = %d %q", rec.Code, rec.Body.String())
	}
	wantErr(t, send(e.me, "DELETE", path, ""), 404, "not_found")
	if n := e.count(t, `SELECT count(*) FROM collection_items`); n != 3 {
		t.Errorf("남은 항목 %d, want 3", n)
	}
}

func TestCollectionQuantityLimit(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "sv03.5-025")
	wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 9998)), 201)
	wantErr(t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 2)), 409, "quantity_limit")
	if got := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 1)), 200); got.Quantity != 9999 {
		t.Errorf("수량 = %d", got.Quantity)
	}
}

func TestCollectionOtherUser(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "sv03.5-025")
	a := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 2)), 201)
	path := fmt.Sprintf("/me/collection/%d", a.ID)
	wantErr(t, send(e.them, "PATCH", path, `{"quantity":9}`), 404, "not_found")
	wantErr(t, send(e.them, "DELETE", path, ""), 404, "not_found")
	// 같은 카드를 추가해도 남의 항목에 더해지지 않는다.
	b := wantJSON[api.CollectionEntry](t, send(e.them, "POST", "/me/collection", addBody(id, "normal", "near_mint", 1)), 201)
	if b.ID == a.ID || b.Quantity != 1 {
		t.Errorf("다른 사용자 추가 = %+v", b)
	}
	if n := e.count(t, fmt.Sprintf(`SELECT quantity FROM collection_items WHERE id = %d`, a.ID)); n != 2 {
		t.Errorf("수량이 바뀜: %d", n)
	}
}

func TestCollectionValidation(t *testing.T) {
	e := setupMe(t)
	id := e.card(t, "sv03.5-025")
	a := wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", addBody(id, "normal", "near_mint", 1)), 201)
	item := fmt.Sprintf("/me/collection/%d", a.ID)
	good := addBody(id, "normal", "damaged", 1)
	for _, c := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"수량 0", "POST", "/me/collection", addBody(id, "normal", "near_mint", 0), 400, "invalid_body"},
		{"수량 음수", "POST", "/me/collection", addBody(id, "normal", "near_mint", -1), 400, "invalid_body"},
		{"수량 초과", "POST", "/me/collection", addBody(id, "normal", "near_mint", 10000), 400, "invalid_body"},
		{"수량 소수", "POST", "/me/collection", strings.Replace(good, `"quantity":1`, `"quantity":1.5`, 1), 400, "invalid_body"},
		{"수량 문자열", "POST", "/me/collection", strings.Replace(good, `"quantity":1`, `"quantity":"1"`, 1), 400, "invalid_body"},
		{"수량 없음", "POST", "/me/collection", strings.Replace(good, `,"quantity":1`, ``, 1), 400, "invalid_body"},
		{"상태 등급", "POST", "/me/collection", addBody(id, "normal", "mint", 1), 400, "invalid_body"},
		{"변형 값", "POST", "/me/collection", addBody(id, "x\u0000", "near_mint", 1), 400, "invalid_body"},
		{"카드 ID 0", "POST", "/me/collection", addBody(0, "normal", "near_mint", 1), 400, "invalid_body"},
		{"없는 카드", "POST", "/me/collection", addBody(999999, "normal", "near_mint", 1), 404, "not_found"},
		{"카드에 없는 변형", "POST", "/me/collection", addBody(id, "unlimited", "near_mint", 1), 404, "not_found"},
		{"모르는 필드", "POST", "/me/collection", strings.Replace(good, "{", `{"userId":"x",`, 1), 400, "invalid_body"},
		{"뒤따르는 값", "POST", "/me/collection", good + "{}", 400, "invalid_body"},
		{"뒤따르는 문자", "POST", "/me/collection", good + "x", 400, "invalid_body"},
		{"깨진 JSON", "POST", "/me/collection", "{", 400, "invalid_body"},
		{"빈 본문", "POST", "/me/collection", "", 400, "invalid_body"},
		{"배열", "POST", "/me/collection", "[]", 400, "invalid_body"},
		{"큰 본문", "POST", "/me/collection", good + strings.Repeat(" ", maxBodyBytes), 413, "invalid_body"},
		{"바꿀 값 없음", "PATCH", item, "{}", 400, "invalid_body"},
		{"null 만", "PATCH", item, `{"quantity":null}`, 400, "invalid_body"},
		{"수정 수량 0", "PATCH", item, `{"quantity":0}`, 400, "invalid_body"},
		{"수정 상태", "PATCH", item, `{"condition":""}`, 400, "invalid_body"},
		{"없는 항목", "PATCH", "/me/collection/999999", `{"quantity":1}`, 404, "not_found"},
		{"항목 ID", "PATCH", "/me/collection/x", `{"quantity":1}`, 400, "invalid_param"},
		{"항목 ID 0", "DELETE", "/me/collection/0", "", 400, "invalid_param"},
		{"허용하지 않는 메서드", "PUT", item, `{"quantity":1}`, 405, "method_not_allowed"},
	} {
		t.Run(c.name, func(t *testing.T) { wantErr(t, send(e.me, c.method, c.path, c.body), c.status, c.code) })
	}
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		wantErr(t, send(e.me, "POST", "/me/collection", good, "Content-Type", ct), 415, "invalid_body")
	}
	if n := e.count(t, `SELECT count(*) FROM collection_items`); n != 1 {
		t.Errorf("항목 %d개, want 1", n)
	}
	wantJSON[api.CollectionEntry](t, send(e.me, "POST", "/me/collection", good, "Content-Type", "application/json; charset=utf-8"), 201)
}

func TestCollectionConcurrentAdd(t *testing.T) {
	e := setupMe(t)
	body := addBody(e.card(t, "sv03.5-025"), "normal", "near_mint", 3)
	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Go(func() { codes[i] = send(e.me, "POST", "/me/collection", body).Code })
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Errorf("응답 %d", c)
		}
	}
	if created != 1 {
		t.Errorf("201 응답 %d개, want 1", created)
	}
	if n := e.count(t, `SELECT sum(quantity)::int FROM collection_items`); n != 60 {
		t.Errorf("수량 합 %d, want 60", n)
	}
}

func TestMeCrossOrigin(t *testing.T) {
	e := setupMe(t)
	body := addBody(e.card(t, "sv03.5-025"), "normal", "near_mint", 1)
	for _, h := range [][]string{
		{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://evil.example"}, {"Origin", "null"},
	} {
		wantErr(t, send(e.me, "POST", "/me/collection", body, h...), 403, "forbidden_origin")
	}
	if n := e.count(t, `SELECT count(*) FROM collection_items`); n != 0 {
		t.Errorf("거절한 요청이 저장됨: %d", n)
	}
	// 프록시가 Host 를 바꿔도 Sec-Fetch-Site 가 있으면 통과한다.
	for _, h := range [][]string{
		{"Sec-Fetch-Site", "same-origin", "Origin", "http://localhost:5173"}, {"Sec-Fetch-Site", "none"}, {},
	} {
		if rec := send(e.me, "POST", "/me/collection", body, h...); rec.Code >= 300 {
			t.Errorf("%v = %d %s", h, rec.Code, rec.Body.String())
		}
	}
}

func TestMeDisabled(t *testing.T) {
	e := setupMe(t)
	body := addBody(e.card(t, "sv03.5-025"), "normal", "near_mint", 1)
	wantErr(t, send(e.off, "POST", "/me/collection", body), 404, "not_found")
	wantErr(t, send(e.off, "DELETE", "/me/collection/1", ""), 404, "not_found")
	if rec := send(e.off, "GET", "/healthz", ""); rec.Code != 200 {
		t.Errorf("healthz = %d", rec.Code)
	}
}

func TestEnsureDemoUser(t *testing.T) {
	e := setupMe(t)
	again, err := dbq.New(e.pool).EnsureDemoUser(context.Background())
	if err != nil || again != e.userID {
		t.Errorf("두 번째 = %v, %v, want %v", again, err, e.userID)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE email = 'demo@card-market.invalid' AND password_hash = '!' AND role = 'user'`); n != 1 {
		t.Errorf("고정 사용자 %d명", n)
	}
}
