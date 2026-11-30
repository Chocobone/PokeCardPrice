package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/api"
)

// cardImages 는 카드 하나의 사진을 네 API(검색·상세·연결 카드·순위)에서 모두 읽는다.
// 순위에는 한글판만 나오도록 고정 데이터를 준비했으므로 다른 카드는 순위를 건너뛴다.
func cardImages(t *testing.T, h http.Handler, id int64, tcgdexID, lang, linkedFrom string) map[string]string {
	t.Helper()
	out := map[string]string{}
	put := func(name string, url *string, fromJa bool) {
		v := ""
		if url != nil {
			v = *url
		}
		if fromJa {
			v += " (ja)"
		}
		out[name] = v
	}
	var page api.Page[api.CardSummary]
	if rec := do(t, h, http.MethodGet, "/cards?"+q("피카츄")+"&size=60&lang="+lang, &page); rec.Code != http.StatusOK {
		t.Fatalf("search = %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range page.Items {
		if c.TcgdexID == tcgdexID {
			put("search", c.ImageURL, c.ImageFromJa)
		}
	}
	d := getDetail(t, h, id)
	put("detail", d.ImageURL, d.ImageFromJa)
	if linkedFrom != "" {
		for _, l := range getDetail(t, h, cardID(t, h, q("피카츄")+"&size=60", linkedFrom)).Linked {
			if l.TcgdexID == tcgdexID {
				put("linked", l.ImageURL, l.ImageFromJa)
			}
		}
	}
	if lang == "ko" {
		for _, m := range getMovers(t, h, "period=7d&direction=up").Items {
			if m.Card.TcgdexID == tcgdexID {
				put("movers", m.Card.ImageURL, m.Card.ImageFromJa)
			}
		}
	}
	return out
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCardImageSelection(t *testing.T) {
	h, pool := testServerPool(t)
	mustExec(t, pool, moversSQL)
	// 한글판이 순위에 나오게 비교일 가격을 낮춘다.
	mustExec(t, pool, `UPDATE price_history ph SET price = 5 FROM card_variants v, cards c
		WHERE ph.card_variant_id = v.id AND v.card_id = c.id AND c.tcgdex_id = 'SV4K-025' AND ph.price_date = '2026-11-16'`)
	koID := cardID(t, h, q("피카츄")+"&lang=ko", "SV4K-025")
	jaID := cardID(t, h, q("피카츄")+"&lang=ja", "SV2a-025")

	check := func(step string, got map[string]string, want string, apis ...string) {
		t.Helper()
		for _, name := range apis {
			if v, ok := got[name]; !ok || v != want {
				t.Errorf("%s: %s = %q (있음 %v), want %q", step, name, v, ok, want)
			}
		}
	}
	// 사진 값은 NULL 이면 '' 로 준다.
	set := func(id int64, apiURL, found string) {
		t.Helper()
		mustExec(t, pool, `UPDATE cards SET image_url = nullif($2, ''), found_image_url = nullif($3, '') WHERE id = $1`, id, apiURL, found)
	}
	cases := []struct {
		step                           string
		koAPI, koFound, jaAPI, jaFound string
		wantKo, wantJa                 string
	}{
		{"둘 다 없음", "", "", "", "", "", ""},
		{"일본판 확인한 주소", "", "", "", "jaF", "jaF (ja)", "jaF"},
		{"일본판 API 주소 우선", "", "", "jaA", "jaF", "jaA (ja)", "jaA"},
		{"한글판 확인한 주소 우선", "", "koF", "jaA", "jaF", "koF", "jaA"},
		{"한글판 API 주소 우선", "koA", "koF", "jaA", "jaF", "koA", "jaA"},
		{"일본판은 한글판 사진을 쓰지 않음", "koA", "koF", "", "", "koA", ""},
	}
	for _, c := range cases {
		set(koID, c.koAPI, c.koFound)
		set(jaID, c.jaAPI, c.jaFound)
		check(c.step, cardImages(t, h, koID, "SV4K-025", "ko", "SV2a-025"), c.wantKo, "search", "detail", "linked", "movers")
		check(c.step, cardImages(t, h, jaID, "SV2a-025", "ja", "SV4K-025"), c.wantJa, "search", "detail", "linked")
	}

	// 연결이 없는 한글판은 일본판 사진을 쓰지 않는다.
	set(koID, "", "")
	set(jaID, "jaA", "")
	mustExec(t, pool, `DELETE FROM card_links`)
	check("연결 없음", cardImages(t, h, koID, "SV4K-025", "ko", ""), "", "search", "detail", "movers")

	// 영어판도 확인한 주소를 쓰고, 일본판 표시는 항상 거짓이다.
	enID := cardID(t, h, q("피카츄")+"&lang=en", "base1-58")
	set(enID, "", "enF")
	check("영어판", cardImages(t, h, enID, "base1-58", "en", ""), "enF", "search", "detail")
}
