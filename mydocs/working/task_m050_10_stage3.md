# Task #10: 내 컬렉션 API — 3단계 완료 보고서

구현 계획서: `mydocs/plans/task_m050_10_impl.md`

## 1. 한 일

사용자 거래가의 목록·등록·수정·삭제(`/me/trades`)를 만들었다. 실행 중인 backend와 `.env`는 바꾸지 않았다.

| 파일 | 내용 |
|------|------|
| `internal/api/trades.go` (신규) | 응답 타입 `UserTrade`(목록), `TradeEntry`(등록·수정 결과) |
| `internal/server/trades.go` (신규) | `list`, `add`, `update`, `remove`, 가격·거래일 확인 |
| `internal/server/me.go` | `parseOptionalID` (`cardId` 거르기) |
| `internal/server/server.go` | 라우트 4개 |
| `internal/db/queries/users.sql` | `UpdateUserTrade`, `DeleteUserTrade`, `CountUserTrades`, `ListUserTrades` |
| `internal/server/trades_test.go` (신규) | 핸들러 테스트 |

- 등록·수정 응답(`TradeEntry`)은 카드 요약 대신 `cardId`를 준다. 1단계의 보유 카드 추가·수정과 같은 방식이고, 카드 요약은 목록에서 준다.
- 같은 내용의 거래가를 두 번 등록하면 두 건이 된다. 보유 카드처럼 합치지 않는다.
- 거래가는 `price_history`에 넣지 않고 평가액에도 쓰지 않는다 (#7).

## 2. 검증

| 항목 | 결과 |
|------|------|
| `go vet`·`go build`·`go test ./...`, `gofmt` | 통과, 차이 없음 |
| 등록·수정·삭제 | 보낸 값만 바뀜. `accepted`로 바꿔 둔 거래가도 수정하면 `pending`이 되고 다른 거래가는 그대로임 |
| 가격 16가지 잘못된 값 (0, 음수, 10억 초과, 소수, 지수, 앞자리 0, 쉼표, 전각 숫자 등) | 등록·수정 모두 400 |
| 거래일 9가지 잘못된 값 (내일, 1996-10-19, 없는 날짜, 다른 형식 등) | 등록·수정 모두 400 |
| 경계값 (1원, 10억 원, 1996-10-20, 오늘) | 받음 |
| 카드·변형·검증 상태를 바꾸려는 요청 | 400 |
| 없는 카드·변형·거래가 | 404 |
| 다른 사용자의 거래가 | 목록에 없고 수정·삭제는 404 |
| 다른 사이트에서 온 변경 요청, `DEMO_USER` 꺼짐 | 403, 404 |
| 목록 | 거래일·id 내림차순, 쪽 넘김, `cardId` 거르기, 범위를 넘은 쪽 |
| 규칙을 일부러 깨뜨림 5가지 (수정·삭제·목록의 소유자 조건, `pending` 되돌림, 미래 거래일) | 모두 테스트가 실패함 (의도대로) |

## 3. 확인하지 못한 것

- 실제 서버·5173을 거친 호출과 응답 시간 (4단계)
