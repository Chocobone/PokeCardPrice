# Task #20: 사진·가격 누락 보완 — 1단계 완료 보고서

구현 계획서: `mydocs/plans/task_m100_20_v2_impl.md` (2026-11-30 승인)

## 1. 한 일

TCGdex API가 주소를 주지 않은 en·ja 카드의 사진 파일을 확인하는 작업을 만들었다. 코드와 자동 테스트까지이며, **개발 DB에 적용하거나 실제 서버에 요청하지 않았다.**

| 파일 | 내용 |
|------|------|
| `migrations/00006_card_images.sql` (신규) | `cards.found_image_url`, `cards.image_checked_at` |
| `internal/db/queries/catalog.sql` | `ListCardsForImageCheck`, `SetCardImageCheck` 추가. `UpsertCard`·`UpdateCardBrief`는 세트·번호가 바뀌면 확인 결과를 비움 (`internal/db/dbq` 생성 코드 포함) |
| `internal/tcgdex/client.go` | `ImageURL`, `HasImage`(HEAD), `WithAssetsURL`. 재시도·JSON 해석을 함수로 나눔 |
| `internal/images/checker.go` (신규) | 대상 조회, 시리즈 확인, HEAD, 저장, 요약 |
| `cmd/collector/images.go` (신규), `main.go` | 카탈로그 → 사진 확인 → 시세 순서, `IMAGES_PROBE` |
| `Docker/docker-compose.yml` | collector에 `IMAGES_PROBE` 전달 |
| 테스트 | `internal/images/checker_test.go`·`cmd/collector/images_test.go` (신규), `internal/tcgdex/client_test.go` 추가 |

## 2. 동작

- 대상: en·ja, `image_url` 없음, 처음 확인하거나 30일이 지난 카드. 처음 확인은 전부, 재확인은 오래된 것부터 한 번에 1,000장.
- 200 + 이미지 형식이면 주소 저장, 404이면 비움. 그 밖에는 기록하지 않고 다음 실행에서 다시 확인한다.
- 429·5xx·네트워크 오류만 재시도한다(기존 API 호출과 같은 규칙). 요청 간격 250ms를 API 호출과 공유한다.
- 연속 20회 실패하면 멈춘다. 그때까지의 결과는 남고, 시세 수집은 이어서 한다.
- 시리즈를 알 수 없는 세트(404·시리즈 없음)는 건너뛴다.

## 3. 계획과 다른 점

| 항목 | 계획 | 실제 |
|------|------|------|
| `IMAGES_PROBE` 전달 | collector·backend | collector만. 기존 `CATALOG_*`·`PRICES_*`도 collector에만 있고, backend에서 수동 실행할 때는 `exec -e`로 넘긴다 |
| 번호 변경 시 비움 | 번호 | `UpsertCard`는 세트가 바뀌어도 비움 (주소에 세트가 들어가므로) |
| 저장 조건 | 없음 | 확인하는 동안 번호나 API 주소가 바뀐 카드에는 저장하지 않음 |
| 세트 상세의 연속 실패 | 없음 | 사진 확인 실패와 함께 센다 |

## 4. 검증

| 항목 | 결과 |
|------|------|
| `go vet ./...`, `go build ./...`, `go test ./...` | 통과 |
| `gofmt` (변경한 패키지, 줄바꿈 제외) | 차이 없음 |
| 마이그레이션 up → 0까지 down → up (테스트 DB) | 통과 |
| 개발 DB 마이그레이션 버전 | 5 (적용되지 않음). `cards`에 새 열 없음 |
| `docker compose config` | `IMAGES_PROBE: ""` |

테스트로 확인한 것: 200·404·403·503·이미지 아닌 200, 재시도, 결과가 있는 카드는 다시 묻지 않음, 30일과 한도, 새 카드 우선, 파일이 없어지거나 새로 생긴 경우, 특수 문자 번호(`%3F`), 카탈로그 갱신(`UpdateCardBrief`·`UpsertCard`) 뒤 유지, 번호 변경 시 비움, API 주소가 생기면 제외, 연속 실패 중단과 그 전 결과 유지, 세트 조회 연속 실패, 범위 제한, 취소, `updated_at` 유지.

## 5. 확인하지 못한 것

- **실제 TCGdex 서버에서의 동작과 소요 시간**: 수동 수집이 진행 중이라 요청을 보내지 않았다. 4단계에서 확인한다.
- **특수 문자 번호 2장**(`exu`의 `!`, `%3F`): 이미지 서버의 실제 경로 형식을 모른다. 저장된 번호를 그대로 경로 인코딩하며(`%3F` → `%253F`), 파일이 없으면 "없음"이 된다.
- **대상 조회 쿼리의 개발 DB 시간**: 열이 없어 재지 못했다. 하루 한 번 실행되는 쿼리이다.
- `collect-daily` 안의 실행 순서는 코드로만 확인했다(자동 테스트 없음).

## 6. 참고

- 사진 확인이 연속 실패로 멈추면 `collect-daily`는 오류로 끝난다(시세 수집은 실행됨). `-once`에서는 종료 코드가 1이다.
- 소스가 컨테이너에 연결되어 있어, 컨테이너가 다시 시작되면 마이그레이션과 사진 확인 코드가 적용된다.
- 문서(`catalog_collector.md`, `db_schema.md`, `CLAUDE.md` 등)는 4단계에서 고친다.
