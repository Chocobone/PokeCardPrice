-- 사용자·컬렉션 기본 쿼리. 인증(#9)과 컬렉션 API(#10)의 출발점이다.

-- name: CreateUser :one
INSERT INTO users (email, password_hash, display_name)
VALUES (@email, @password_hash, @display_name)
RETURNING *;

-- name: GetUserByEmail :one
-- 이메일은 대소문자를 구분하지 않는다 (users_email_key 인덱스 사용).
SELECT * FROM users WHERE lower(email) = lower(@email);

-- name: EnsureDemoUser :one
-- 로그인 없이 /me/* 를 쓰는 고정 사용자 (#10 Q1, DEMO_USER). 없으면 만들고 ID 를 준다.
-- 이메일은 쓰일 수 없는 도메인이고, 해시 자리의 '!' 는 어떤 비밀번호와도 맞지 않는다.
INSERT INTO users (email, password_hash, display_name)
VALUES ('demo@card-market.invalid', '!', '시연 사용자')
ON CONFLICT (lower(email)) DO UPDATE SET email = users.email
RETURNING id;

-- name: GetCardVariantID :one
SELECT id FROM card_variants WHERE card_id = @card_id AND variant = @variant;

-- name: AddCollectionItem :one
-- 같은 변형·상태 등급이 있으면 수량을 더한다 (#10 Q4). 더한 수량이 max_quantity 를 넘으면 바꾸지 않고 행이 없다.
-- xmax 가 0 이면 새로 넣은 행이다.
INSERT INTO collection_items (user_id, card_variant_id, condition, quantity)
VALUES (@user_id, @card_variant_id, @condition, @quantity)
ON CONFLICT (user_id, card_variant_id, condition) DO UPDATE
SET quantity = collection_items.quantity + EXCLUDED.quantity,
    updated_at = now()
WHERE collection_items.quantity + EXCLUDED.quantity <= @max_quantity::int
RETURNING id, condition, quantity, updated_at, (xmax = 0)::boolean AS inserted;

-- name: UpdateCollectionItem :one
-- NULL 인 값은 그대로 둔다. 남의 항목이면 행이 없다.
UPDATE collection_items i
SET quantity = coalesce(sqlc.narg(quantity), i.quantity),
    condition = coalesce(sqlc.narg(condition), i.condition),
    updated_at = now()
FROM card_variants v
WHERE i.id = @id AND i.user_id = @user_id AND v.id = i.card_variant_id
RETURNING i.id, v.card_id, v.variant, i.condition, i.quantity, i.updated_at;

-- name: DeleteCollectionItem :execrows
DELETE FROM collection_items WHERE id = @id AND user_id = @user_id;

-- name: CountCollectionItems :one
SELECT count(*) FROM collection_items WHERE user_id = @user_id;

-- name: ListCollectionPage :many
-- 보유 카드 목록 한 쪽과 카드 정보 (#10). 최근에 바꾼 순이다.
SELECT i.id, i.card_variant_id, i.condition, i.quantity, i.updated_at, v.variant,
       c.id AS card_id, c.language, c.tcgdex_id, c.name, c.local_id, c.has_ko_edition,
       c.image_url, c.found_image_url,
       s.tcgdex_id AS set_tcgdex_id, s.name AS set_name, p.name_ko AS species_name_ko
FROM collection_items i
JOIN card_variants v ON v.id = i.card_variant_id
JOIN cards c ON c.id = v.card_id
JOIN sets s ON s.id = c.set_id
LEFT JOIN pokemon_species p ON p.dex_id = c.dex_ids[1]
WHERE i.user_id = @user_id
ORDER BY i.updated_at DESC, i.id DESC
LIMIT @lim OFFSET @off;

-- name: ListCollectionForValue :many
-- 평가액 계산에 쓰는 보유 카드 전체 (#10).
SELECT i.card_variant_id, i.quantity, v.card_id, c.language
FROM collection_items i
JOIN card_variants v ON v.id = i.card_variant_id
JOIN cards c ON c.id = v.card_id
WHERE i.user_id = @user_id
ORDER BY i.id;

-- name: ListComparePrices :many
-- 변형 × 판매가 소스마다 from_date~to_date 의 가장 늦은 가격과 그 날의 직전 환율 (#10 기간 증감).
-- 조회 방식은 ListLatestPrices 와 같다.
SELECT v.id AS card_variant_id, src.code AS source, src.currency,
       ph.price_date, ph.price, f.rate_date AS fx_rate_date, f.rate AS fx_rate
FROM card_variants v
CROSS JOIN price_sources src
JOIN LATERAL (
  SELECT p2.price_date AS on_date FROM price_history p2
  WHERE p2.card_variant_id = v.id AND p2.source_id = src.id
    AND p2.price_date BETWEEN @from_date AND @to_date
  ORDER BY p2.price_date DESC
  LIMIT 1
) latest ON true
JOIN price_history ph ON ph.card_variant_id = v.id AND ph.source_id = src.id AND ph.price_date = latest.on_date
LEFT JOIN LATERAL (
  SELECT f2.rate_date AS on_date FROM fx_rates f2
  WHERE f2.base_currency = src.currency AND f2.quote_currency = 'KRW'
    AND f2.provider = @fx_provider AND f2.rate_date <= ph.price_date
  ORDER BY f2.rate_date DESC
  LIMIT 1
) fxd ON true
LEFT JOIN fx_rates f
  ON f.base_currency = src.currency AND f.quote_currency = 'KRW' AND f.provider = @fx_provider
 AND f.rate_date = fxd.on_date
WHERE v.id = ANY(@variant_ids::bigint[]) AND src.price_kind = 'sale'
ORDER BY v.id, src.id;

-- name: CreateUserTrade :one
INSERT INTO user_trades (user_id, card_variant_id, price_krw, trade_date, condition)
VALUES (@user_id, @card_variant_id, @price_krw, @trade_date, @condition)
RETURNING *;

-- name: UpdateUserTrade :one
-- NULL 인 값은 그대로 두고 검증 상태를 pending 으로 되돌린다 (#10). 남의 거래가면 행이 없다.
UPDATE user_trades t
SET price_krw = coalesce(sqlc.narg(price_krw), t.price_krw),
    trade_date = coalesce(sqlc.narg(trade_date), t.trade_date),
    condition = coalesce(sqlc.narg(condition), t.condition),
    verification_status = 'pending',
    updated_at = now()
FROM card_variants v
WHERE t.id = @id AND t.user_id = @user_id AND v.id = t.card_variant_id
RETURNING t.id, v.card_id, v.variant, t.price_krw, t.trade_date, t.condition, t.verification_status, t.created_at;

-- name: DeleteUserTrade :execrows
DELETE FROM user_trades WHERE id = @id AND user_id = @user_id;

-- name: CountUserTrades :one
SELECT count(*) FROM user_trades t
JOIN card_variants v ON v.id = t.card_variant_id
WHERE t.user_id = @user_id AND (sqlc.narg(card_id)::bigint IS NULL OR v.card_id = sqlc.narg(card_id));

-- name: ListUserTrades :many
-- 사용자 거래가 목록 한 쪽과 카드 정보 (#10). card_id 가 NULL 이면 모든 카드이다.
SELECT t.id, v.variant, t.price_krw, t.trade_date, t.condition, t.verification_status, t.created_at,
       c.id AS card_id, c.language, c.tcgdex_id, c.name, c.local_id, c.has_ko_edition,
       c.image_url, c.found_image_url,
       s.tcgdex_id AS set_tcgdex_id, s.name AS set_name, p.name_ko AS species_name_ko
FROM user_trades t
JOIN card_variants v ON v.id = t.card_variant_id
JOIN cards c ON c.id = v.card_id
JOIN sets s ON s.id = c.set_id
LEFT JOIN pokemon_species p ON p.dex_id = c.dex_ids[1]
WHERE t.user_id = @user_id AND (sqlc.narg(card_id)::bigint IS NULL OR v.card_id = sqlc.narg(card_id))
ORDER BY t.trade_date DESC, t.id DESC
LIMIT @lim OFFSET @off;
