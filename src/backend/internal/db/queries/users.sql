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

-- name: ListCollectionItems :many
SELECT * FROM collection_items WHERE user_id = @user_id ORDER BY id;

-- name: CreateUserTrade :one
INSERT INTO user_trades (user_id, card_variant_id, price_krw, trade_date, condition)
VALUES (@user_id, @card_variant_id, @price_krw, @trade_date, @condition)
RETURNING *;
