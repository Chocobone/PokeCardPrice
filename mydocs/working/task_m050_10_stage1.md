# Task #10: 내 컬렉션 API — 1단계 완료 보고서

구현 계획서: `mydocs/plans/task_m050_10_impl.md`

## 1. 한 일

고정 사용자(`DEMO_USER`), 교차 출처 방어, 보유 카드 추가·수정·삭제를 만들었다. 실행 중인 backend는 재시작하지 않았고 `.env`도 바꾸지 않았다.

| 파일 | 내용 |
|------|------|
| `internal/server/me.go` (신규) | `Options`, 현재 사용자 미들웨어, 교차 출처 방어, JSON 본문 읽기 |
| `internal/server/collection.go` (신규) | `POST`·`PATCH`·`DELETE /me/collection` |
| `internal/api/collection.go` (신규) | 상태 등급, `CollectionEntry` |
| `internal/db/queries/users.sql` | `EnsureDemoUser`, `GetCardVariantID`, `AddCollectionItem`(기존 `UpsertCollectionItem`을 대체), `UpdateCollectionItem`, `DeleteCollectionItem` |
| `internal/server/server.go`, `cmd/server/main.go` | `server.New(db, q, opt)`, `DEMO_USER` 읽기와 경고 로그 |
| `Docker/docker-compose.yml`, `.env.example` | `DEMO_USER` (기본 꺼짐) |
| 테스트 | `collection_test.go`, `cmd/server/main_test.go` (신규), 기존 호출부 수정 |

## 2. 계획과 다른 점

| 항목 | 계획 | 실제 |
|------|------|------|
| 라우트 | `/me` 그룹에 미들웨어 | 라우트마다 건다. 그룹에 걸면 허용하지 않는 메서드가 계약(405)과 달리 404가 된다 |
| 추가·수정 응답 | 항목 | `CollectionEntry`(`id`·`cardId`·`variant`·`condition`·`quantity`·`updatedAt`). 카드 정보와 가격은 2단계의 목록에서 준다 |
| 변형 값 검사 | 없으면 404 | 변형 7종이 아닌 값은 400, 7종이지만 그 카드에 없으면 404 |

## 3. 검증

| 항목 | 결과 |
|------|------|
| `go vet`·`go build`·`go test ./...`, `gofmt` | 통과, 차이 없음 |
| 입력 오류 26가지 + `Content-Type` 3가지 | 계약 오류로 응답, 저장된 행 없음 |
| 합산, 한도 9,999, 상태 겹침 409 | 통과 |
| 다른 사용자의 항목 수정·삭제 | 404, 값 그대로 |
| 동시에 20번 추가 | 수량 60, 새로 만든 응답은 1개 |
| 교차 출처 (`Sec-Fetch-Site` cross-site·same-site, 다른 `Origin`, `null`) | 403, 저장된 행 없음 |
| `DEMO_USER` 꺼짐 | `/me/*` 404. `1`·`TRUE`·`yes` 등은 시작 오류 |
| 보호 코드를 빼고 실행 (교차 출처, 수정·삭제의 소유자 조건) | 세 경우 모두 테스트가 실패함 (의도대로) |

## 4. 확인하지 못한 것

- 실제 브라우저와 5173 프록시를 거친 호출 (4단계). 프록시가 `Host`를 바꾸는 경우는 `Sec-Fetch-Site: same-origin`을 보내는 테스트로만 확인했다.
- `DEMO_USER=true`로 실제 서버를 시작하는 것 (4단계). 값 읽기와 사용자 생성은 테스트했다.
- 경쟁 상태 검사(`go test -race`)는 컨테이너에 cgo가 없어 실행하지 못했다.

## 5. 참고

- 소스가 컨테이너에 연결되어 있어 backend가 다시 시작되면 이 코드로 돈다. `DEMO_USER`가 비어 있으므로 `/me/*`는 열리지 않는다.
- `Sec-Fetch-Site`·`Origin`이 없는 요청(브라우저 밖 도구)은 통과한다(표준 동작). 로그인이 없으므로 이 요청을 구분할 방법은 없다.
