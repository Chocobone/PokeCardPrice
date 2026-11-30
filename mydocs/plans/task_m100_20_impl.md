# Task #20: 전체 카드 목록 화면 — 구현 계획서

> **폐기** (2026-11-30): 요청을 잘못 해석한 계획이다. `task_m100_20_v2.md`가 대신한다.

수행 계획서: `mydocs/plans/task_m100_20.md` (2026-11-30 승인, Q1~Q6 모두 제안)

## 공통 규칙

- `src/backend`(카드·세트 조회), `src/frontend`, 문서만 바꾼다. 수집기·DB 스키마·`Docker/`·의존성은 바꾸지 않는다. 인덱스 등 마이그레이션이 필요해지면 먼저 작업지시자에게 묻는다.
- **수동 수집이 끝날 때까지 backend를 재시작하지 않는다.** 수집이 backend 컨테이너 안에서 돌기 때문이다. 코드 작성·`sqlc generate`·`go test`는 재시작 없이 할 수 있으므로 먼저 하고, 실제 서버 확인은 수집 종료 후에 한다.
- 계약 문서(`api_contract.md`)와 `src/frontend/src/api/types.ts`는 같은 커밋에서 고친다.
- 없는 이미지·시세는 기존 표시(대체 이미지, "시세 없음")를 그대로 쓴다.

## API 설계

### `GET /cards` (변경)

| 매개변수 | 값 | 기본 | 비고 |
|----------|----|------|------|
| `q` | 1~100자 | 없음 | **없으면 전체 목록**. 있는데 비었으면 지금처럼 `400 invalid_query` |
| `set` | `sets.id` (양의 정수) | 없음 | **전체 목록에서만** 쓴다. `q`와 함께 오면 `400 invalid_param`. 없는 세트는 빈 목록 |
| `lang`·`page`·`size` | 지금과 같음 | 지금과 같음 | |

- 응답 `Page<CardSummary>` 그대로. `q`가 있을 때의 동작·정렬은 바꾸지 않는다.
- 정렬: 세트 발매일 최신순(없으면 뒤) → 세트 ID → **번호 숫자순**(`2` → `10`, 숫자가 아닌 번호는 뒤) → 카드 ID. 검색은 번호를 글자순으로 정렬하지만, 목록은 한 세트를 이어서 보므로 숫자순으로 한다. (Q4의 "번호"를 구체화한 것)
- 마지막 기준이 카드 ID라 쪽을 넘겨도 순서가 고정된다.

### `GET /sets` (신규)

| 매개변수 | 값 | 기본 |
|----------|----|------|
| `lang` | `en`·`ja`·`ko` | 전체 |

```ts
interface SetSummary {
  id: number                  // sets.id
  language: Language
  tcgdexId: string
  name: string
  releaseDate: string | null
  logoUrl: string | null
  cards: number               // 저장된 카드 수. TCGdex cardCount 와 다를 수 있다
}
// 응답: { "items": SetSummary[] }
```

- 카드가 1장 이상인 세트만, 발매일 최신순(없으면 뒤) → 세트 ID. `cards`의 합계는 저장된 카드 수와 같다.

### 쿼리

- `ListCards`: 먼저 필터·정렬로 ID 한 쪽을 고르고, 그 ID에만 세트·종 이름을 붙인다. 건수는 `CountCards`로 따로 센다.
- `ListSets`: `cards`를 `set_id`로 묶어 세고 `sets`와 결합한다.
- 예비 측정(개발 DB 37,307장, 수집 중): 종 이름·건수를 함께 구하면 첫 쪽 정렬 21ms, 마지막 쪽 101ms(디스크 정렬 발생). 세트 목록 6ms. ID를 먼저 고르면 마지막 쪽이 얼마나 줄어드는지 1단계에서 실제 쿼리로 다시 잰다. **마지막 쪽이 200ms를 넘으면 구현을 멈추고 보고한다.**

## 1단계: 백엔드 API

### 구현

| 파일 | 내용 |
|------|------|
| `internal/db/queries/cards.sql` | `ListCards`, `CountCards`, `ListSets` 추가 → `go tool sqlc generate` (`internal/db/dbq` 생성 코드 포함) |
| `internal/server/cards.go` | `q`가 없으면 목록으로 분기, `set` 검사 |
| `internal/server/sets.go` (신규), `server.go` | `GET /sets` |
| `internal/api/types.go` | `SetSummary`, 응답 타입 |
| `internal/server/*_test.go` | 전체 목록·언어·세트 필터, 숫자순, 쪽 넘김 중복·누락 없음, 마지막 쪽 초과, 빈 `q` 400, `q`+`set` 400, 없는 세트, 세트 목록(빈 세트 제외, 합계) |
| `mydocs/tech/api_contract.md`, `src/frontend/src/api/types.ts` | 계약 반영 |

### 검증

- `go vet ./...`, `go test ./...` (기존 검색 테스트 포함)
- 새 쿼리의 실제 측정값 기록 (첫 쪽·마지막 쪽·언어·세트 필터)
- **수집 종료 후** backend 재시작 → 8080에서 `/cards`, `/sets` 확인
- `mydocs/working/task_m100_20_stage1.md` → 승인

## 2단계: 프론트엔드 화면

### 구현

| 파일 | 내용 |
|------|------|
| `router/index.ts` | `/cards` (`name: 'cards'`, 제목 "전체 카드"). `/cards/:id`는 그대로 |
| `api/cards.ts` | `listCards`, `listSets` (목업 분기 포함) |
| `stores/cardList.ts`, `stores/sets.ts` (신규) | 목록(요청 취소, 같은 질의 재요청 안 함), 세트 목록 보관 |
| `views/CardListView.vue` (신규) | 전체 장수, 언어 버튼, 세트 선택, `CardGrid`, `PageNav`, 로딩·오류·빈 상태. URL(`lang`·`set`·`page`)이 기준 |
| `components/cards/SetFilter.vue` (신규) | 세트 선택(`<select>`, 이름과 장수). 언어를 고르면 그 언어의 세트만 |
| `components/layout/AppHeader.vue` | "전체 카드" 링크 |
| `views/HomeView.vue` | 전체 장수와 "전체 카드 보기" 링크. 장수를 못 받으면 링크만 |
| `api/mock/handlers.ts` | `listCards`, `listSets` |

- 언어를 바꾸면 세트와 쪽을 초기화하고, 세트를 바꾸면 쪽을 초기화한다.
- 잘못된 값(`page=abc`, 모르는 `lang`·`set`)은 고친 주소로 바꾼다. 결과보다 큰 쪽은 마지막 쪽으로 보낸다(검색 화면과 같은 방식).

### 검증

- `npm run typecheck`·`lint`·`build`, 운영 빌드에 목업 코드 없음
- 목업으로 먼저 확인하고, 실제 API(5173)는 1단계의 재시작 이후 확인
- `mydocs/working/task_m100_20_stage2.md` → 승인

## 3단계: 전체 검증과 문서

### 구현·확인

- **빠짐없음 검증**: 수집이 끝난 DB에서 `/cards`를 `size=60`으로 끝까지 넘겨, 받은 ID가 중복 없이 `cards` 행 수와 같은지 확인. 언어별·세트별 합계도 DB와 비교한다. 확인 중 수집기가 카드를 추가하지 않는 시간에 한다.
- 화면(헤드리스 Chromium): 첫 쪽·마지막 쪽, 언어·세트 필터, 새로고침·뒤로 가기, 상세 이동 후 되돌아오기, 360·768·1280px × 밝음·어두움, 가로 스크롤·콘솔 오류
- 이미지·시세가 없는 카드가 섞인 쪽(한글판, 일본판) 표시 확인
- 문서: `frontend_structure.md`, `api_contract.md` 보완, `CLAUDE.md`의 카드 API 설명 한 줄 (`GET /cards`의 `q` 선택, `GET /sets`)

### 검증

- 위 확인 결과를 `mydocs/working/task_m100_20_stage3.md`에 기록 → 승인
- 최종 결과보고서 `mydocs/report/task_m100_20_report.md`, 오늘할일 갱신 → 승인

## 위험

| 위험 | 대응 |
|------|------|
| 수집이 예상보다 늦게 끝남 | 재시작이 필요한 확인만 뒤로 미루고, 1·2단계 코드와 자동 테스트를 먼저 진행 |
| 12-01 05:30 전체 갱신 (약 6시간) | collector 컨테이너에서 돈다. 그 시간에는 빠짐없음 검증을 하지 않는다 |
| 이미지 요청이 많은 쪽 | 쪽당 24장으로 검색 화면과 같다 |

## 예상 단계: 3단계
