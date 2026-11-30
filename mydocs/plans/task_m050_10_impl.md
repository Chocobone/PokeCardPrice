# Task #10: 내 컬렉션 API — 구현 계획서

수행 계획서: `mydocs/plans/task_m050_10.md` (2026-11-30 승인, Q1~Q8 제안대로 결정)

## 공통 규칙

### 파일 구성

| 위치 | 역할 |
|------|------|
| `internal/server/me.go` (신규) | `/me` 그룹, 현재 사용자 미들웨어, 교차 출처 방어, 본문 읽기 |
| `internal/server/collection.go`, `trades.go` (신규) | 핸들러 |
| `internal/api/collection.go` (신규) | 응답 타입, 평가·증감 계산 (DB·HTTP와 무관한 순수 함수) |
| `internal/db/queries/users.sql` | 쿼리 (기존 `UpsertCollectionItem`·`ListCollectionItems`는 쓰는 코드가 없어 바꾼다) |
| `cmd/server/main.go`, `Docker/docker-compose.yml`, `.env.example` | `DEMO_USER` |

- 마이그레이션은 없다. 개발 DB에는 4단계 확인과 고정 사용자 1행 외에 쓰지 않는다.
- `GET` 응답을 포함한 기존 라우트와 쿼리는 바꾸지 않는다.

### 현재 사용자 (Q1)

- `DEMO_USER=true`일 때만 backend가 시작할 때 고정 사용자를 만들고(있으면 그대로) `/me/*`를 등록한다. 값이 `true`·`false`·빈 값이 아니면 시작을 멈춘다. 켜면 경고 로그를 남긴다.
- 고정 사용자: `demo@card-market.invalid`(쓰일 수 없는 도메인), 비밀번호 해시 자리에는 어떤 비밀번호와도 맞지 않는 `!`.
- 미들웨어가 사용자 ID를 요청에 넣고 핸들러는 그것만 쓴다. #9를 하면 이 미들웨어를 바꾼다.
- compose는 `DEMO_USER: ${DEMO_USER:-}`로 넘기고 `.env.example`은 비워 둔다. **개발 PC의 `.env`는 4단계에서 작업지시자 승인 후 바꾼다.**

### 요청 규칙

- 카드는 `cardId` + `variant`(이름)로 지정한다. 변형 ID는 지금 API 응답에 없고, 카드 상세가 변형 이름을 준다.
- 변경 요청: `Content-Type: application/json`만(아니면 415), 본문 16KB 이하(넘으면 413), 모르는 필드·뒤따르는 값은 400.
- 교차 출처 요청은 403 (`http.CrossOriginProtection`).
- 사용자 행의 조회·수정·삭제는 항상 `user_id` 조건을 함께 쓴다. 없거나 남의 것이면 404.

### 오류 코드 (추가)

| HTTP | `code` | 상황 |
|------|--------|------|
| 400 | `invalid_body` | 본문 형식·값이 잘못됨 |
| 403 | `forbidden_origin` | 다른 사이트에서 보낸 변경 요청 |
| 404 | `not_found` | 항목·카드·변형이 없음, `DEMO_USER`가 꺼짐 |
| 409 | `conflict` | 상태 변경 결과가 기존 항목과 겹침 |
| 409 | `quantity_limit` | 더한 수량이 9,999를 넘음 |
| 413 / 415 | `invalid_body` | 본문이 큼 / JSON 아님 |

### 평가 규칙 (Q2·Q3·Q6)

1. **단가**: 그 변형의 소스별 최신가 중 (a) 기준일이 오늘(KST)부터 30일 이내이고 (b) 원화로 환산되는 것을 소스 우선순위로 고른다. 앞 소스가 조건에 맞지 않으면 다음 소스를 본다. 없으면 `null`.
2. **금액** = 원 단위로 반올림한 단가 × 수량. 총액은 금액의 합이다(화면에 보이는 값의 합과 같다).
3. **한글판**은 #7 전까지 `null`.
4. **비교 단가**: 비교일 = 오늘 − 기간 일수. 같은 변형·같은 소스에서 비교일 이하, 비교일 − 7일 이상인 가장 늦은 가격을 그 가격의 기준일 환율로 환산.
5. **비교할 수 없는 항목**: 비교 단가가 없거나, 현재 단가의 기준일이 비교 단가의 기준일과 같은 경우(가격이 갱신되지 않아 증감 0으로 보이는 것을 막는다). 증감 계산의 양쪽에서 뺀다.
6. **증감률** = 증감액 ÷ 비교 총액. 비교할 항목이 없거나 비교 총액이 0이면 `null`.

### 테스트

- DB 테스트는 `dbtest.Pool(t, "server")`, 시각은 고정값. 각 단계 끝에 `go vet`·`go build`·`go test ./...`·`gofmt`.

---

## 1단계: 현재 사용자와 보유 카드 변경

### 구현

- `server.New(db, q, server.Options{UserID *uuid.UUID})`. `nil`이면 `/me/*`를 등록하지 않는다. 호출부(`main.go`, 테스트)를 함께 고친다.
- 쿼리: `EnsureDemoUser`, `GetCardVariantID(card_id, variant)`, `AddCollectionItem`(upsert로 더하기, 9,999를 넘으면 0행), `UpdateCollectionItem`(수량·상태, 소유자 조건), `DeleteCollectionItem`

```
POST   /me/collection       {cardId, variant, condition, quantity}  → 201 항목(새로 만듦) / 200(더함)
PATCH  /me/collection/{id}  {quantity?, condition?}  둘 중 하나 이상  → 200 항목
DELETE /me/collection/{id}                                          → 204
```

- 수량은 1~9,999. 0으로 바꾸는 것은 400(삭제는 DELETE).

### 검증

- 입력 오류 표, 없는 카드·변형, 남의 행(사용자 2명) 404, 합산·한도·상태 겹침 409
- 동시에 20번 추가하면 수량이 정확히 합산됨
- `DEMO_USER` 꺼짐이면 `/me/*` 404, 잘못된 값이면 시작 실패, 켜고 두 번 시작해도 사용자 1명
- `Sec-Fetch-Site: cross-site`·다른 `Origin`은 403이고 DB가 바뀌지 않음, `same-origin`은 통과

---

## 2단계: 보유 카드 목록과 평가

### 구현

```
GET /me/collection?page=1&size=24                → Page<CollectionItem>
GET /me/collection/summary?period=7d|30d|90d|1y  → CollectionSummary (기본 30d)

interface CollectionItem {
  id: number
  card: CardSummary
  variant: string
  condition: Condition
  quantity: number
  unitPrice: Price | null     // 1번 규칙의 단가 (소스 통화 금액과 원화)
  valueKrw: string | null     // 단가(원) × 수량
  updatedAt: string
}

interface CollectionSummary {
  period: Period
  compareOn: string           // 비교일
  itemCount: number           // 항목 수
  quantity: number            // 수량 합
  totalKrw: string            // 평가된 항목의 합. 없으면 "0"
  priced:     { items: number; quantity: number }
  unpriced:   { items: number; quantity: number }  // 단가가 없어 빠진 것
  comparable: { items: number; quantity: number }  // 증감에 쓴 것
  changeKrw: string | null
  changeRate: number | null
}
```

- 목록 정렬: 최근에 바꾼 순(`updated_at` 내림차순, `id` 내림차순).
- 쿼리: `ListCollectionPage`(카드 정보 포함), `ListCollectionForValue`(변형·수량), `ListLatestPrices` 재사용, `ListComparePrices`(변형 × 소스의 비교 구간 최신가와 환율)
- `cardHandlers.summaries`·`images`를 재사용한다.

### 검증

- 순수 함수 단위 테스트: 규칙 1~6마다
- USD·EUR이 섞인 표본을 손으로 계산한 값과 대조, 한글판, 31일 지난 가격, 환율 없음, 앞 소스가 오래되어 다음 소스를 쓰는 경우, 같은 기준일 비교, 빈 컬렉션

---

## 3단계: 사용자 거래가

### 구현

```
GET    /me/trades?cardId=&page=1&size=24  → Page<UserTrade>   (거래일·id 내림차순)
POST   /me/trades       {cardId, variant, priceKrw: "12000", tradeDate, condition}  → 201
PATCH  /me/trades/{id}  {priceKrw?, tradeDate?, condition?}  하나 이상 → 200, 검증 상태는 pending으로
DELETE /me/trades/{id}                                              → 204
```

- `UserTrade`: `id`, `card`, `variant`, `priceKrw`, `tradeDate`, `condition`, `verificationStatus`, `createdAt`
- 가격은 계약의 금액 규칙대로 문자열 정수(1~1,000,000,000). 거래일은 1996-10-20부터 오늘(KST)까지.
- 변경할 수 있는 것은 위 세 값뿐이다. 카드를 잘못 골랐으면 지우고 다시 등록한다.
- 거래가는 평가액·시세에 쓰지 않는다(#7).

### 검증

- 입력 경계값(0원, 10억 1원, 소수, 내일, 1996-10-19, 없는 날짜), 남의 행, 수정하면 `accepted`였던 것도 `pending`, 다른 카드·변형으로 바꿀 수 없음

---

## 4단계: 계약, 통합 확인, 측정, 문서

### 구현

- `api_contract.md`, `src/frontend/src/api/types.ts`: 타입·오류 코드 (화면·클라이언트 함수는 #14)
- `CLAUDE.md`(API 목록, `DEMO_USER`), `db_schema.md`(쿼리 이름), `.env.example`

### 실행 (작업지시자 승인 후)

1. 개발 PC `.env`에 `DEMO_USER=true`, backend만 재시작 (collector는 건드리지 않음)
2. 5173 프록시로 브라우저에서 추가 → 목록 → 요약 → 수정 → 거래가 → 삭제. `Sec-Fetch-Site` 정상 통과 확인
3. 항목 1,000개로 목록·요약 응답 시간 측정 (테스트 DB), 카드 검색 시간 전후 비교 (기준: 20% 이내)
4. 확인에 쓴 보유 카드·거래가 삭제 (고정 사용자 1행은 남긴다)

### 검증

- `npm run typecheck`·`lint`·`build`, 전체 Go 검사
- 응답·로그에 고정 사용자의 이메일·해시가 나오지 않음

---

## 위험

| 위험 | 대응 |
|------|------|
| 로그인이 없어 접속자 누구나 변경 가능 | 기본값 꺼짐, 시작할 때 경고 로그, 문서에 배포 금지 조건. #16에 넘긴다 |
| 포트 8080이 같은 네트워크에 열려 있음 | 브라우저 밖의 직접 호출은 교차 출처 방어로 막을 수 없다. 문서에 적는다 |
| 변형 삭제로 사용자 데이터 오류 | 저장소의 쿼리를 확인했다. 수집기에 카드·변형을 지우는 쿼리는 없다(`card_links`·`external_ids`·`price_history`만). #17에서 세트를 지우면 해당하므로 #17에 넘긴다 |
| 이력이 6일치뿐 | 7일 외의 실제 증감은 확인하지 못한다. 테스트 데이터로 검증한다 |

## 예상 단계: 4단계
