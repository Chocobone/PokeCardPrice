// Package images 는 TCGdex API 가 이미지 주소를 주지 않은 카드의 사진 파일이 이미지 서버에 있는지 확인한다 (#20).
//
// 주소를 {언어}/{시리즈}/{세트}/{번호} 로 조합해 HEAD 로 확인하고, 있으면 cards.found_image_url 에 저장한다.
// API 가 준 cards.image_url 은 건드리지 않는다. 조사 근거: mydocs/tech/missing_image_price.md
package images

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/db/dbq"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/tcgdex"
)

const (
	// recheckAfter 는 결과를 얻은 카드를 다시 확인하기까지의 기간이다.
	recheckAfter = 30 * 24 * time.Hour
	// recheckLimit 은 한 번에 다시 확인하는 카드 수이다.
	// 같은 날 확인한 카드가 한꺼번에 만료되어 시세 수집을 늦추지 않게 나눈다.
	recheckLimit = 1000
	// maxConsecutiveFailures 는 이만큼 연달아 실패하면 서버 장애로 보고 멈추는 횟수이다.
	maxConsecutiveFailures = 20
)

// languages 는 확인하는 언어이다. 한글판은 연결된 일본판 사진을 쓰므로 확인하지 않는다.
var languages = []string{"en", "ja"}

// ErrUnavailable 은 연달아 실패해 확인을 멈췄을 때 돌려준다. 그때까지의 결과는 저장되어 있다.
var ErrUnavailable = errors.New("images: 연속 실패로 중단")

// Options 는 확인 범위이다. 비우면 전체이다.
type Options struct {
	Languages []string
	SetIDs    []string // TCGdex 세트 ID
}

// Result 는 확인 결과 요약이다.
type Result struct {
	Cards       int // 확인 대상
	Found       int // 파일이 있음
	Missing     int // 파일이 없음 (404)
	Failed      int // 있고 없음을 알 수 없음. 다음 실행에서 다시 확인한다
	Excluded    int // 제외 목록의 카드 (확인하지 않고 없음으로 저장)
	Cleared     int // 제외 목록에 있어 저장된 주소를 비운 카드
	Skipped     int // 시리즈를 알 수 없는 세트의 카드. 다음 실행에서 다시 확인한다
	SetsSkipped int
	Duration    time.Duration
}

// LogValue 는 요약을 로그 속성으로 만든다.
func (r Result) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Int("cards", r.Cards), slog.Int("found", r.Found), slog.Int("missing", r.Missing),
		slog.Int("failed", r.Failed), slog.Int("excluded", r.Excluded), slog.Int("cleared", r.Cleared),
		slog.Int("skipped", r.Skipped), slog.Int("sets_skipped", r.SetsSkipped),
		slog.Duration("duration", r.Duration),
	)
}

// Checker 는 사진 확인 작업이다.
type Checker struct {
	pool *pgxpool.Pool
	api  *tcgdex.Client

	now          func() time.Time
	recheckLimit int
	excluded     []string // 제외할 카드 (imageKey)
}

// New 는 확인 작업을 만든다. api 는 다른 TCGdex 작업과 함께 써서 요청 간격을 공유한다.
func New(pool *pgxpool.Pool, api *tcgdex.Client) *Checker {
	return &Checker{pool: pool, api: api, now: time.Now, recheckLimit: recheckLimit, excluded: excludedKeys}
}

// Run 은 대상 카드를 차례로 확인하고, 결과를 카드마다 바로 저장한다.
func (c *Checker) Run(ctx context.Context, opt Options) (Result, error) {
	start := time.Now()
	var res Result
	err := c.run(ctx, opt, &res)
	res.Duration = time.Since(start).Round(time.Millisecond)
	return res, err
}

func (c *Checker) run(ctx context.Context, opt Options, res *Result) error {
	langs := languages
	if len(opt.Languages) > 0 {
		langs = nil
		for _, l := range languages {
			if slices.Contains(opt.Languages, l) {
				langs = append(langs, l)
			}
		}
		if len(langs) == 0 {
			return nil
		}
	}
	setIDs := opt.SetIDs
	if setIDs == nil {
		setIDs = []string{} // nil 은 NULL 로 전달되어 cardinality 조건이 거짓이 된다
	}
	q := dbq.New(c.pool)
	// 제외 목록이 늘면 이미 저장된 주소도 비운다. 범위를 좁혀 실행해도 목록 전체에 적용한다.
	cleared, err := q.ClearExcludedImages(ctx, c.excluded)
	if err != nil {
		return fmt.Errorf("제외 목록: %w", err)
	}
	res.Cleared = int(cleared)
	cards, err := q.ListCardsForImageCheck(ctx, dbq.ListCardsForImageCheckParams{
		Languages: langs, SetIds: setIDs,
		RecheckBefore: c.now().Add(-recheckAfter), RecheckLimit: int32(c.recheckLimit),
	})
	if err != nil {
		return fmt.Errorf("확인 대상: %w", err)
	}
	res.Cards = len(cards)

	failures := 0 // 연속 실패 횟수
	fail := func(cause error) error {
		failures++
		if failures >= maxConsecutiveFailures {
			return fmt.Errorf("%w (%d회): %w", ErrUnavailable, failures, cause)
		}
		return nil
	}

	type setKey struct{ lang, id string }
	series := map[setKey]string{} // 시리즈 ID. 알 수 없으면 빈 문자열
	for _, cd := range cards {
		if slices.Contains(c.excluded, imageKey(cd.Language, cd.SetTcgdexID, cd.LocalID)) {
			if _, err := q.SetCardImageCheck(ctx, dbq.SetCardImageCheckParams{
				ID: cd.ID, LocalID: cd.LocalID, CheckedAt: c.now(),
			}); err != nil {
				return fmt.Errorf("카드 %s 저장: %w", cd.TcgdexID, err)
			}
			res.Excluded++
			continue
		}
		key := setKey{cd.Language, cd.SetTcgdexID}
		serie, ok := series[key]
		if !ok {
			var transient bool
			serie, transient, err = c.serie(ctx, key.lang, key.id)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			series[key] = serie
			if err != nil {
				slog.Warn("images: set skipped", "lang", key.lang, "set", key.id, "err", err)
				res.SetsSkipped++
			}
			if transient {
				if err := fail(err); err != nil {
					return err
				}
			} else {
				failures = 0
			}
		}
		if serie == "" {
			res.Skipped++
			continue
		}

		u := c.api.ImageURL(cd.Language, serie, cd.SetTcgdexID, cd.LocalID)
		found, err := c.api.HasImage(ctx, u)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			slog.Warn("images: check failed", "lang", cd.Language, "card", cd.TcgdexID, "err", err)
			res.Failed++
			if err := fail(err); err != nil {
				return err
			}
			continue
		}
		failures = 0

		var foundURL *string
		if found {
			foundURL = &u
			res.Found++
		} else {
			res.Missing++
		}
		if _, err := q.SetCardImageCheck(ctx, dbq.SetCardImageCheckParams{
			ID: cd.ID, LocalID: cd.LocalID, FoundImageUrl: foundURL, CheckedAt: c.now(),
		}); err != nil {
			return fmt.Errorf("카드 %s 저장: %w", cd.TcgdexID, err)
		}
	}
	return nil
}

// serie 는 세트의 시리즈 ID 이다. 이미지 주소에 필요하지만 DB 에 없어 세트 상세에서 얻는다.
// transient 는 다시 하면 될 수 있는 실패(404·시리즈 없음이 아닌 것)인지 알려 준다.
func (c *Checker) serie(ctx context.Context, lang, setID string) (id string, transient bool, err error) {
	set, err := c.api.GetSet(ctx, lang, setID)
	if err != nil {
		return "", !errors.Is(err, tcgdex.ErrNotFound), err
	}
	if set.Serie == nil || set.Serie.ID == "" {
		return "", false, errors.New("시리즈 없음")
	}
	return set.Serie.ID, false, nil
}
