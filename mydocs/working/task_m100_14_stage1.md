# Task #14: 내 컬렉션 화면 — 1단계 완료 보고서

구현 계획서: `mydocs/plans/task_m100_14_impl.md`

## 1. 한 일

| 파일 (`src/frontend/src/`) | 내용 |
|------|------|
| `api/client.ts` | 공통 `request`로 정리, `apiSend`(POST·PATCH·DELETE, 204), `isUncertain` |
| `api/collection.ts` (신규) | 목록·요약·추가·수정·삭제 함수 |
| `api/types.ts` | 요청 타입 `CollectionParams`, `NewCollectionItem`, `CollectionPatch` |
| `api/mock/collection.ts` (신규), `api/mock/handlers.ts` | 메모리 컬렉션 30종, `?mock=off`·`unpriced` |
| `stores/collection.ts` (신규) | 제공 여부, 목록, 기간별 요약, 변경 |
| `components/layout/AppHeader.vue`, `App.vue`, `router/index.ts` | "내 컬렉션" 메뉴, 확인 요청, `/collection` |
| `views/CollectionView.vue` (신규) | 임시 화면 (2단계에서 만든다) |

### 계획과 다른 점

- 목업에 `?mock=unpriced`(가격 없는 카드만 보유)를 더했다. 2단계의 "평가할 가격 없음"을 확인하는 데 쓴다.
- 응답 본문을 읽다가 끊기거나 시간이 지난 경우도 연결 오류(`network`·`timeout`)로 바꿨다. 전에는 "알 수 없는 오류"로 보였다. 모든 조회에 적용되는 동작 변경이다.

## 2. 검증

| 항목 | 결과 |
|------|------|
| `typecheck`·`lint`·`build` | 통과 |
| 운영 빌드의 목업 | 없음. **처음에는 들어갔고 고쳤다** (3절) |
| 실제 API: 메뉴, 확인 요청 | 메뉴 보임. 홈 → 컬렉션 → 뒤로 가기 동안 확인 요청 1회 |
| 확인 요청이 500·연결 끊김 | 메뉴 보임 |
| 확인 요청이 404, 목업 `?mock=off` | 메뉴 숨음, `/collection`은 "이 서버에서는 컬렉션을 쓸 수 없습니다" |
| 목업 변경 | 추가·합산·한도 409·수량 400·변형 404·수정·삭제·다시 삭제 404 |
| 목업 요약 | 일부만 비교(24종 중 20종), 증감률만 없음(90일), 증감 없음(1년) |
| 기존 화면 | 홈·검색·상세가 정상이고, 검색·상세 화면을 열 때 늘어난 요청은 확인 요청 1회뿐 |
| 320·360·640·768·1280px 헤더 | 가로 넘침 없음 |
| 브라우저 오류 | 0건 |

개발 DB는 조회만 했다. 목업 확인용 서버(5174)는 종료했다.

## 3. 발견하고 고친 문제

`cards.ts`의 `USE_MOCK`을 가져와 썼더니 운영 빌드에 목업 코드(18.7KB)가 들어갔다. 다른 모듈에서 가져온 상수로는 목업 코드가 빠지지 않았다. `collection.ts`에서 환경 변수를 직접 확인하도록 고쳤고, 빌드 결과에 목업 문자열이 없는 것을 확인했다.

## 4. 확인하지 못한 것

- 실제 서버로 보내는 POST·PATCH·DELETE (3단계에서 가로챈 응답으로, 4단계에서 실제 API로 확인)
