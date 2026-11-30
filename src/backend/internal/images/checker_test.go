package images

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbtest"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/tcgdex"
)

// fakeServer 는 TCGdex API(/api/...)와 이미지 서버(/assets/...)를 함께 흉내 낸다.
type fakeServer struct {
	mu      sync.Mutex
	series  map[string]string // "lang/set" → 시리즈 ID. 없으면 404, 빈 값이면 시리즈 없음
	status  map[string]int    // 이미지 기본 주소 경로 "lang/serie/set/번호" → 응답 코드. 없으면 404
	setDown bool              // 세트 상세가 503
	heads   []string          // HEAD 를 받은 경로 (디코딩하지 않은 값)
	sets    int               // 세트 상세 호출 수
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := strings.CutPrefix(r.URL.EscapedPath(), "/assets/"); ok {
		if r.Method != http.MethodHead {
			http.Error(w, "HEAD only", http.StatusMethodNotAllowed)
			return
		}
		p = strings.TrimSuffix(p, "/low.webp")
		f.heads = append(f.heads, p)
		code, ok := f.status[p]
		if !ok {
			code = http.StatusNotFound
		}
		w.Header().Set("Content-Type", "image/webp")
		w.WriteHeader(code)
		return
	}
	f.sets++
	if f.setDown {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	lang, set, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/"), "/sets/")
	serie, ok := f.series[lang+"/"+set]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if serie == "" {
		_, _ = fmt.Fprintf(w, `{"id":%q}`, set)
		return
	}
	_, _ = fmt.Fprintf(w, `{"id":%q,"serie":{"id":%q}}`, set, serie)
}

func (f *fakeServer) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heads, f.sets = nil, 0
}

type env struct {
	ctx  context.Context
	pool *pgxpool.Pool
	srv  *fakeServer
	url  string // 이미지 서버 주소
	c    *Checker
	now  time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t, "images")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	f := &fakeServer{series: map[string]string{}, status: map[string]int{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	client := tcgdex.New(tcgdex.WithBaseURL(srv.URL+"/api"), tcgdex.WithAssetsURL(srv.URL+"/assets"),
		tcgdex.WithMinInterval(0), tcgdex.WithRetry(1, time.Millisecond))
	e := &env{ctx: ctx, pool: pool, srv: f, url: srv.URL + "/assets", c: New(pool, client),
		now: time.Date(2026, 11, 30, 5, 0, 0, 0, time.UTC)}
	e.c.now = func() time.Time { return e.now }
	return e
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

// addSet 은 세트와 카드(번호 = nums, 카드 ID = "세트-번호")를 넣는다. 이미지 주소는 없다.
func (e *env) addSet(t *testing.T, lang, set string, nums ...string) {
	t.Helper()
	e.exec(t, `INSERT INTO sets (language, tcgdex_id, name) VALUES ($1, $2, $2)`, lang, set)
	for _, n := range nums {
		e.exec(t, `INSERT INTO cards (set_id, language, tcgdex_id, local_id, name)
			SELECT id, language, tcgdex_id || '-' || $3, $3, 'x' FROM sets WHERE language = $1 AND tcgdex_id = $2`, lang, set, n)
	}
}

func (e *env) run(t *testing.T, opt Options) Result {
	t.Helper()
	res, err := e.c.Run(e.ctx, opt)
	if err != nil {
		t.Fatalf("Run: %v (%+v)", err, res)
	}
	return res
}

// state 는 카드의 (찾은 주소, 확인 여부)이다.
func (e *env) state(t *testing.T, lang, id string) (found string, checked bool) {
	t.Helper()
	if err := e.pool.QueryRow(e.ctx, `SELECT coalesce(found_image_url, ''), image_checked_at IS NOT NULL
		FROM cards WHERE language = $1 AND tcgdex_id = $2`, lang, id).Scan(&found, &checked); err != nil {
		t.Fatal(err)
	}
	return found, checked
}

func (e *env) wantState(t *testing.T, lang, id, found string, checked bool) {
	t.Helper()
	if f, c := e.state(t, lang, id); f != found || c != checked {
		t.Errorf("%s/%s = (%q, %v), want (%q, %v)", lang, id, f, c, found, checked)
	}
}

func TestRunStoresFoundAndMissing(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "SV4K", "001", "002", "003")
	e.addSet(t, "en", "exu", "%3F")
	e.addSet(t, "ko", "SV4K", "001")
	e.exec(t, `UPDATE cards SET image_url = 'https://api/003' WHERE tcgdex_id = 'SV4K-003'`)
	e.exec(t, `UPDATE cards SET updated_at = '2026-01-01'`)
	e.srv.series = map[string]string{"ja/SV4K": "SV", "en/exu": "ex"}
	e.srv.status = map[string]int{"ja/SV/SV4K/001": 200, "en/ex/exu/%253F": 200}

	res := e.run(t, Options{})
	if res.Cards != 3 || res.Found != 2 || res.Missing != 1 || res.Failed != 0 || res.Skipped != 0 {
		t.Errorf("result = %+v", res)
	}
	e.wantState(t, "ja", "SV4K-001", e.url+"/ja/SV/SV4K/001", true)
	e.wantState(t, "ja", "SV4K-002", "", true)
	e.wantState(t, "ja", "SV4K-003", "", false) // API 주소가 있으면 확인하지 않는다
	e.wantState(t, "en", "exu-%3F", e.url+"/en/ex/exu/%253F", true)
	e.wantState(t, "ko", "SV4K-001", "", false)
	if e.srv.sets != 2 {
		t.Errorf("세트 상세 호출 %d회, want 2회 (세트마다 한 번)", e.srv.sets)
	}
	var touched int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM cards WHERE updated_at <> '2026-01-01'`).Scan(&touched); err != nil || touched != 0 {
		t.Errorf("updated_at 이 바뀐 카드 %d장, err=%v", touched, err)
	}

	// 결과를 얻은 카드는 다시 묻지 않는다.
	e.srv.reset()
	if res := e.run(t, Options{}); res.Cards != 0 || len(e.srv.heads) != 0 || e.srv.sets != 0 {
		t.Errorf("두 번째 실행 = %+v, heads %v, sets %d", res, e.srv.heads, e.srv.sets)
	}
}

func TestUnknownResponsesAreNotRecorded(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1", "2", "3")
	e.srv.series = map[string]string{"ja/S1": "S"}
	e.srv.status = map[string]int{"ja/S/S1/1": 503, "ja/S/S1/2": 403, "ja/S/S1/3": 200}
	res := e.run(t, Options{})
	if res.Failed != 2 || res.Found != 1 || res.Missing != 0 {
		t.Errorf("result = %+v", res)
	}
	e.wantState(t, "ja", "S1-1", "", false)
	e.wantState(t, "ja", "S1-2", "", false)
	e.wantState(t, "ja", "S1-3", e.url+"/ja/S/S1/3", true)
	// 503 은 한 번 더 시도하고(재시도 1회), 403 은 재시도하지 않는다.
	if got := strings.Join(e.srv.heads, " "); got != "ja/S/S1/1 ja/S/S1/1 ja/S/S1/2 ja/S/S1/3" {
		t.Errorf("heads = %s", got)
	}

	// 다음 실행에서 이어서 확인한다.
	e.srv.status["ja/S/S1/1"] = 200
	if res := e.run(t, Options{}); res.Cards != 2 || res.Found != 1 || res.Failed != 1 {
		t.Errorf("두 번째 실행 = %+v", res)
	}
}

func TestSetsWithoutSerieAreSkipped(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "GONE", "1", "2")
	e.addSet(t, "ja", "NOSERIE", "1")
	e.srv.series = map[string]string{"ja/NOSERIE": ""}
	res := e.run(t, Options{})
	if res.Skipped != 3 || res.SetsSkipped != 2 || len(e.srv.heads) != 0 {
		t.Errorf("result = %+v, heads %v", res, e.srv.heads)
	}
	e.wantState(t, "ja", "GONE-1", "", false)
}

func TestConsecutiveFailuresStop(t *testing.T) {
	e := setup(t)
	var nums []string
	for i := range maxConsecutiveFailures + 5 {
		n := fmt.Sprintf("%02d", i)
		nums = append(nums, n)
		e.srv.status["ja/S/S1/"+n] = 403
	}
	e.addSet(t, "ja", "S1", nums...)
	e.srv.series = map[string]string{"ja/S1": "S"}
	e.srv.status["ja/S/S1/03"] = 200 // 성공하면 연속 횟수가 처음부터 다시 시작된다

	res, err := e.c.Run(e.ctx, Options{})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if res.Failed != 3+maxConsecutiveFailures || res.Found != 1 {
		t.Errorf("result = %+v", res)
	}
	e.wantState(t, "ja", "S1-03", e.url+"/ja/S/S1/03", true) // 중단 전 결과는 남는다
}

func TestSetFailuresStop(t *testing.T) {
	e := setup(t)
	for i := range maxConsecutiveFailures + 5 {
		e.addSet(t, "ja", fmt.Sprintf("S%02d", i), "1")
	}
	e.srv.setDown = true
	res, err := e.c.Run(e.ctx, Options{})
	if !errors.Is(err, ErrUnavailable) || res.SetsSkipped != maxConsecutiveFailures {
		t.Errorf("err = %v, result = %+v", err, res)
	}
}

func TestRecheckAfterThirtyDaysWithLimit(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1", "2", "3", "4")
	e.srv.series = map[string]string{"ja/S1": "S"}
	e.srv.status = map[string]int{"ja/S/S1/1": 200, "ja/S/S1/2": 200}
	e.run(t, Options{})

	e.now = e.now.Add(30*24*time.Hour - time.Minute)
	if res := e.run(t, Options{}); res.Cards != 0 {
		t.Errorf("30일 전인데 다시 확인함: %+v", res)
	}

	// 만료된 카드는 오래된 것부터 한도만큼, 새 카드는 한도와 관계없이 먼저 확인한다.
	e.now = e.now.Add(2 * time.Minute)
	e.exec(t, `UPDATE cards SET image_checked_at = image_checked_at - interval '1 day' WHERE local_id IN ('2', '3')`)
	e.addSet(t, "ja", "S2", "1", "2", "3")
	e.srv.series["ja/S2"] = "S"
	e.srv.status = map[string]int{"ja/S/S1/3": 200}
	e.srv.reset()
	e.c.recheckLimit = 2
	if res := e.run(t, Options{}); res.Cards != 5 || res.Found != 1 || res.Missing != 4 {
		t.Errorf("result = %+v", res)
	}
	if got := strings.Join(e.srv.heads, " "); got != "ja/S/S2/1 ja/S/S2/2 ja/S/S2/3 ja/S/S1/2 ja/S/S1/3" {
		t.Errorf("heads = %s", got)
	}
	e.wantState(t, "ja", "S1-2", "", true)                 // 파일이 없어지면 주소를 비운다
	e.wantState(t, "ja", "S1-3", e.url+"/ja/S/S1/3", true) // 새로 생기면 채운다
	e.wantState(t, "ja", "S1-1", e.url+"/ja/S/S1/1", true) // 한도 밖은 그대로
}

func TestScope(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1")
	e.addSet(t, "ja", "S2", "1")
	e.addSet(t, "en", "S1", "1")
	e.srv.series = map[string]string{"ja/S1": "S", "ja/S2": "S", "en/S1": "S"}
	if res := e.run(t, Options{Languages: []string{"ko"}}); res.Cards != 0 {
		t.Errorf("ko = %+v", res)
	}
	if res := e.run(t, Options{Languages: []string{"ja", "ko"}, SetIDs: []string{"S1"}}); res.Cards != 1 {
		t.Errorf("ja S1 = %+v", res)
	}
	if got := strings.Join(e.srv.heads, " "); got != "ja/S/S1/1" {
		t.Errorf("heads = %s", got)
	}
}

// 카탈로그 갱신이 찾은 사진을 지우지 않고, 번호가 바뀌면 비우는지 확인한다.
func TestCatalogRefreshKeepsFoundImage(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1", "2")
	e.srv.series = map[string]string{"ja/S1": "S"}
	e.srv.status = map[string]int{"ja/S/S1/1": 200, "ja/S/S1/2": 200}
	e.run(t, Options{})
	want1, want2 := e.url+"/ja/S/S1/1", e.url+"/ja/S/S1/2"

	q := dbq.New(e.pool)
	var setID int64
	if err := e.pool.QueryRow(e.ctx, `SELECT id FROM sets`).Scan(&setID); err != nil {
		t.Fatal(err)
	}
	brief := func(id, num string, img *string) {
		t.Helper()
		if _, err := q.UpdateCardBrief(e.ctx, dbq.UpdateCardBriefParams{
			Language: "ja", TcgdexID: id, LocalID: num, Name: "새 이름", ImageUrl: img,
		}); err != nil {
			t.Fatal(err)
		}
	}
	upsert := func(id, num string) {
		t.Helper()
		if _, err := q.UpsertCard(e.ctx, dbq.UpsertCardParams{
			SetID: setID, Language: "ja", TcgdexID: id, LocalID: num, Name: "새 이름",
		}); err != nil {
			t.Fatal(err)
		}
	}

	brief("S1-1", "1", nil)
	upsert("S1-2", "2")
	e.wantState(t, "ja", "S1-1", want1, true)
	e.wantState(t, "ja", "S1-2", want2, true)

	brief("S1-1", "11", nil)
	upsert("S1-2", "12")
	e.wantState(t, "ja", "S1-1", "", false)
	e.wantState(t, "ja", "S1-2", "", false)

	// API 가 주소를 주면 확인 대상에서 빠진다.
	img := "https://api/1"
	brief("S1-1", "11", &img)
	if res := e.run(t, Options{}); res.Cards != 1 {
		t.Errorf("result = %+v", res)
	}
}

// 확인하는 동안 번호나 API 주소가 바뀐 카드에는 결과를 저장하지 않는다.
func TestSetCardImageCheckGuards(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1")
	var id int64
	if err := e.pool.QueryRow(e.ctx, `SELECT id FROM cards`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	q := dbq.New(e.pool)
	u := "x"
	p := dbq.SetCardImageCheckParams{ID: id, LocalID: "2", FoundImageUrl: &u, CheckedAt: e.now}
	if n, err := q.SetCardImageCheck(e.ctx, p); err != nil || n != 0 {
		t.Errorf("번호 다름: n=%d err=%v", n, err)
	}
	e.exec(t, `UPDATE cards SET image_url = 'api'`)
	p.LocalID = "1"
	if n, err := q.SetCardImageCheck(e.ctx, p); err != nil || n != 0 {
		t.Errorf("API 주소 있음: n=%d err=%v", n, err)
	}
}

func TestCanceledContext(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "S1", "1")
	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	if _, err := e.c.Run(ctx, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestExcludedKeys(t *testing.T) {
	if len(excludedKeys) != 37 {
		t.Fatalf("제외 카드 %d장, want 37", len(excludedKeys))
	}
	for key, want := range map[string]bool{
		"ja/M1S/056": false, "ja/M1S/057": true, "ja/M1S/092": true, "ja/M1S/093": false,
		"ja/M4/102": false, "ja/M4/103": true, "ja/M4/104": false, "ja/M4/117": false, "en/M4/103": false,
	} {
		if got := slices.Contains(excludedKeys, key); got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

// 제외 목록의 카드는 새로 확인하지 않고, 이미 저장된 주소는 비우며, 다시 확인할 때도 되살아나지 않는다.
func TestExcludedImages(t *testing.T) {
	e := setup(t)
	e.addSet(t, "ja", "M4", "102", "103")
	e.addSet(t, "en", "M4", "103") // 언어가 다르면 제외하지 않는다
	e.srv.series = map[string]string{"ja/M4": "M", "en/M4": "M"}
	e.srv.status = map[string]int{"ja/M/M4/102": 200, "ja/M/M4/103": 200, "en/M/M4/103": 200}
	check := func(step string, got, want Result) {
		t.Helper()
		got.Duration = 0
		if got != want {
			t.Errorf("%s = %+v, want %+v", step, got, want)
		}
		e.wantState(t, "ja", "M4-102", e.url+"/ja/M/M4/102", true)
		e.wantState(t, "ja", "M4-103", "", true)
		e.wantState(t, "en", "M4-103", e.url+"/en/M/M4/103", true)
		if slices.Contains(e.srv.heads, "ja/M/M4/103") {
			t.Errorf("%s: 제외한 카드를 확인함", step)
		}
	}
	check("새 카드", e.run(t, Options{}), Result{Cards: 3, Found: 2, Excluded: 1})

	// 목록에 넣기 전에 저장된 주소. 범위가 달라도 비우고, API 주소와 updated_at 은 그대로 둔다.
	e.exec(t, `UPDATE cards SET updated_at = '2026-01-01', found_image_url = 'old', image_url = 'api' WHERE language = 'ja' AND local_id = '103'`)
	check("저장된 주소", e.run(t, Options{Languages: []string{"en"}}), Result{Cleared: 1})
	var kept bool
	if err := e.pool.QueryRow(e.ctx, `SELECT image_url = 'api' AND updated_at = '2026-01-01' FROM cards
		WHERE language = 'ja' AND local_id = '103'`).Scan(&kept); err != nil || !kept {
		t.Errorf("API 주소·updated_at 이 바뀜 (err=%v)", err)
	}
	e.exec(t, `UPDATE cards SET image_url = NULL`)

	e.now = e.now.Add(recheckAfter + time.Minute)
	check("30일 뒤", e.run(t, Options{}), Result{Cards: 3, Found: 2, Excluded: 1})
}
