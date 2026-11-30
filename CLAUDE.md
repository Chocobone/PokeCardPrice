# CLAUDE.md

이 파일은 클로드 코드가 이 저장소에서 작업할 때 참고하는 지시서이다.

## 프로젝트 개요

<!-- TODO: 프로젝트 목표와 기술 스택을 여기에 기술한다 -->
**목표**: [프로젝트 목표]
- 포켓몬 카드의 실시간 가격 모니터링 웹 어플리케이션
- 각 카드의 가격 정보를 여러 플랫폼에서 가져와 비교할 수 있는 사이트
- 과거의 시세와 현재의 가격을 시계열 분석으로 한눈에 비교 가능하도록 구성

**기술 스택**: [사용 언어/프레임워크]
- frontend: Vite + Vue 
- backend: go
- DB : PostgreSQL

## 클로드 코드 사용 시 주의사항

이 프로젝트는 **하이퍼-워터폴(Hyper-Waterfall)** 방법론을 적용한다.
클로드 코드의 기본 동작(빠른 실행, 자율 수정)과 충돌이 발생할 수 있으므로 반드시 숙지한다.

**핵심 규칙:**
- 소스 수정 전 반드시 작업지시자 승인 요청
- 이슈 → 브랜치 → 할일 → 계획서 → 구현 순서 절대 생략 금지
- 각 단계 완료 후 승인 없이 다음 단계 진행 금지
- 이슈 클로즈는 작업지시자 승인 후에만 수행

상세 방법론: `mydocs/manual/hyper_waterfall.md`

---

## 문서 생성 규칙

모든 문서는 **한국어**로 작성한다.

### 폴더 구조 (`mydocs/` 하위)

| 폴더 | 용도 |
|------|------|
| `orders/` | 오늘 할일 (`yyyymmdd.md`만 허용) |
| `plans/` | 수행 계획서, 구현 계획서 |
| `plans/archives/` | 완료된 계획서 보관 |
| `working/` | 단계별 완료 보고서 (`_stage{N}.md`) |
| `report/` | 최종 결과보고서 (`_report.md`) + 기타 장기 보관 보고서 |
| `feedback/` | 작업지시자 피드백, 코드 리뷰 의견 |
| `tech/` | 기술 조사·분석 |
| `manual/` | 매뉴얼, 가이드 |
| `troubleshootings/` | 트러블슈팅 |

### 파일명 규칙

| 문서 | 형식 | 예시 |
|------|------|------|
| 오늘 할일 | `yyyymmdd.md` | `20260427.md` |
| 수행 계획서 | `task_{milestone}_{번호}.md` | `task_m100_1.md` |
| 구현 계획서 | `task_{milestone}_{번호}_impl.md` | `task_m100_1_impl.md` |
| 단계별 완료 보고서 | `task_{milestone}_{번호}_stage{N}.md` | `task_m100_1_stage1.md` |
| 최종 결과보고서 | `task_{milestone}_{번호}_report.md` | `task_m100_1_report.md` |

**규칙:**
- `task_` 접두어 필수
- 마일스톤은 `m{숫자}` 형식 (예: `m100`, `m200`)
- 후속 수정은 `_v2`, `_v3` 접미어 사용

### 폴더 역할 (엄격 준수)

- `plans/` — 계획서만. `_stage{N}`, `_report`는 여기 두지 않는다.
- `working/` — 단계별 보고서(`_stage{N}.md`)만. 최종 보고서는 여기 두지 않는다.
- `report/` — **최종 보고서(`_report.md`)는 반드시 이 폴더**.

---

## 빌드 및 실행

개발 환경은 컨테이너로 관리한다. 호스트에는 Docker만 있으면 되고, `go`·`npm`은 컨테이너 안에서 실행한다.
아래 명령은 모두 `Docker/` 폴더에서 실행한다.

```bash
# 최초 1회: 환경 변수 파일 생성 후 POSTGRES_PASSWORD 변경
cp .env.example .env

# 실행 (db → backend·collector → frontend 순으로 기동)
docker compose up -d --build
docker compose ps                     # db healthy, backend·collector·frontend Up 확인
# 백엔드 http://localhost:8080/healthz (DB 상태 포함, DB 장애 시 503), 프론트엔드 http://localhost:5173

# 소스 변경 반영
docker compose restart backend        # Go 소스 변경 시 (자동 재시작 없음)
docker compose restart collector      # 수집기 코드 변경 시
                                      # 프론트엔드는 Vite HMR로 자동 반영

# 빌드
docker compose exec backend go build ./...
docker compose exec frontend npm run build

# 테스트
docker compose exec backend go vet ./...
docker compose exec backend go test ./...           # DB 테스트는 TEST_DATABASE_URL(${POSTGRES_DB}_test)에서 실행, 없으면 자동 생성
docker compose exec -e TEST_DATABASE_URL= backend go test ./...   # DB 테스트 건너뛰기

# 마이그레이션 (backend·collector는 시작 시 자동으로 up 실행)
docker compose exec backend go run ./cmd/migrate          # 상태 확인 (status)
docker compose exec backend go run ./cmd/migrate down     # 마지막 1개 되돌리기
docker compose exec backend go run ./cmd/migrate up       # 적용

# 수집기 (매일 05:30 KST collect-daily: 카탈로그 갱신 → 사진 확인 → 해외 시세 수집(환율·TCGCSV·Cardmarket, 약 2시간 30분). 매월 1일은 카탈로그 카드 상세까지 전체 갱신)
docker compose logs -f collector                          # 로그
docker compose exec backend go run ./cmd/collector -once  # 수집 작업 즉시 1회 실행 (빈 DB 첫 적재는 약 6시간, 새 카드가 없는 날은 카탈로그 약 2분 + 시세 약 2시간 30분)
COLLECTOR_INTERVAL=30s docker compose up -d collector     # 짧은 간격으로 반복 실행 (개발용)
# 카탈로그 범위 (개발용, 비우면 전체): CATALOG_LANGUAGES=en,ja / CATALOG_SETS=sv03.5,SV5K / CATALOG_FULL=true(매번 전체 갱신)
# 사진 확인 끄기 (개발용): IMAGES_PROBE=false (확인 규칙·제외 목록은 mydocs/tech/catalog_collector.md "사진 확인")
# 시세 범위 (개발용): 언어·세트는 CATALOG_* 를 함께 쓴다 / PRICES_SOURCES=fx,tcgcsv,tcgdex_cardmarket (none 이면 끔) / PRICES_TCGCSV_GROUPS=23237 (TCGCSV 영어판 그룹 ID)
docker compose exec -e CATALOG_LANGUAGES=en -e CATALOG_SETS=sv03.5 -e PRICES_TCGCSV_GROUPS=23237 backend go run ./cmd/collector -once
# 별도 장비에서 수집기만 실행: 저장소 루트에서 scripts/collector.sh setup|start|once -d|status (mydocs/manual/collector_remote.md)

# sqlc 코드 생성 (internal/db/queries/*.sql → internal/db/dbq)
docker compose exec backend go tool sqlc generate

# 의존성 추가
docker compose exec backend go get <모듈>
docker compose exec frontend npm install <패키지>

# 중지
docker compose down                   # 데이터 유지
docker compose down -v                # 볼륨 삭제 (DB 초기화)
```

- Git Bash에서 컨테이너 안의 절대 경로(`/app` 등)를 인자로 넘길 때는 `MSYS_NO_PATHCONV=1`을 앞에 붙인다.
- 프론트엔드는 `/api/*`로 호출하고, Vite 프록시가 `/api`를 떼어 백엔드로 넘긴다(`/api/healthz` → `/healthz`).
- 프론트엔드 구조·규칙(TypeScript, 라우터·Pinia, API 목업 `VITE_API_MOCK`, 기본 `false`)은 `mydocs/tech/frontend_structure.md`, API 계약은 `mydocs/tech/api_contract.md`. 정적 검사는 `docker compose exec frontend npm run typecheck`·`npm run lint`.
- 카드 API(#8): `GET /cards`(검색), `GET /cards/{id}`(상세), `GET /cards/{id}/prices?period=7d|30d|90d|1y`(추이), `GET /rankings/movers?period=7d|30d&direction=up|down`(순위). 핸들러는 `internal/server`, 응답 타입·대표가·원화 환산·요약 규칙은 `internal/api`, 쿼리는 `internal/db/queries/cards.sql`. 오류는 `{"error": {"code", "message"}}`.
- 내 컬렉션 API(#10): `/me/collection`(목록·추가·수정·삭제), `/me/collection/summary?period=7d|30d|90d|1y`(총 평가액·증감), `/me/trades`(사용자 거래가). 로그인이 없어 `.env`의 `DEMO_USER=true`일 때만 고정 사용자 1명으로 열린다(기본 꺼짐, **공개 배포 금지**). 값을 바꾸면 `docker compose up -d --no-deps backend`로 다시 만든다(`restart`로는 반영되지 않음). 핸들러는 `internal/server/{me,collection,trades}.go`, 평가 규칙은 `internal/api/collection.go`, 쿼리는 `internal/db/queries/users.sql`.
- 백엔드 기술: Echo v5, sqlc + pgx v5, goose(마이그레이션, `src/backend/migrations/`), gocron v2(수집 일정). 선정 근거는 `mydocs/tech/backend_stack.md`.
- DB 스키마 설계와 근거는 `mydocs/tech/db_schema.md`. 금액은 `shopspring/decimal`, NULL 허용 컬럼은 포인터로 생성된다(`sqlc.yaml`). 쿼리를 바꾸면 `go tool sqlc generate` 후 생성 코드(`internal/db/dbq`)도 함께 커밋한다.
- 카탈로그 수집기(`internal/tcgdex`, `internal/catalog`)의 호출 규칙·한글판 연결 규칙·변형 매핑은 `mydocs/tech/catalog_collector.md`. 포켓몬 종 이름은 `internal/species`에 내장(PokeAPI, 라이선스 `LICENSE.pokeapi.md`).
- 해외 시세 수집기(`internal/prices`, `internal/tcgcsv`, `internal/fx`, `internal/httpx`)의 상품 ↔ 변형 연결 규칙·Cardmarket 배분 규칙·실행 순서는 `mydocs/tech/price_collector.md`. 가격은 소스 통화로 저장하고 원화는 `ListPriceHistoryKRW`(직전 환율)로 조회할 때 환산한다.
- DB 테스트는 테스트 DB의 `public` 스키마를 매번 비운다. DB 테스트가 있는 패키지는 `dbtest.Pool(t, "<패키지명>")`으로 패키지별 테스트 DB를 쓴다(`go test ./...` 동시 실행 대비). `TEST_DATABASE_URL`을 개발 DB로 지정하면 테스트가 실패하도록 막아 두었다.

---

## 워크플로우

### 브랜치 관리

| 브랜치 | 용도 |
|--------|------|
| `main` | 최종 릴리즈 |
| `devel` | 개발 통합 |
| `local/devel` | devel의 로컬 작업 브랜치 |
| `local/task{num}` | 타스크별 작업 |

### Git 워크플로우

```
local/task{N} ──커밋──커밋──┐
                             ├─→ local/devel merge
                             ├─→ devel merge + push
                             └─→ main PR (릴리즈 시점)
```

- 타스크 브랜치: `local/task{이슈번호}` (예: `local/task1`)
- `local/devel`, `local/task` 브랜치는 원격 push 금지 (로컬 유지)
- `devel`만 push

### 타스크 번호 관리

- GitHub Issues를 타스크 번호로 사용
- 마일스톤 표기: `M{버전}` (예: M100=v1.0.0)
- 커밋 메시지: `Task #N: 내용`

### 타스크 진행 절차

1. GitHub Issue에 타스크 등록
2. `local/task{이슈번호}` 브랜치 생성
3. 수행 계획서 작성 → **승인 요청**
4. 구현 계획서 작성 (최소 3단계, 최대 6단계) → **승인 요청**
5. 단계별 구현 진행
6. 각 단계 완료 후 단계별 완료보고서 작성 → **승인 요청**
7. **단계별 완료보고서는 해당 단계 소스 커밋과 함께 타스크 브랜치에서 커밋**
8. 모든 단계 완료 시 최종 결과보고서 작성 → **승인 요청**
9. **최종 결과보고서와 오늘할일 갱신도 타스크 브랜치에서 커밋. merge 전 `git status`로 미커밋 파일 없는지 확인**
10. 최종 결과보고서 작성 후 오늘할일 해당 타스크 상태 갱신

### 작업 규칙

- 작업 시작과 종료는 작업지시자가 결정한다. 클로드가 임의로 작업 종료를 제안하거나 시간을 한정하지 않는다.
