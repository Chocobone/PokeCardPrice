package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

// maxBodyBytes 는 변경 요청 본문의 최대 크기이다.
const maxBodyBytes = 16 << 10

// userIDKey 는 현재 사용자 ID 를 담는 요청 컨텍스트 키이다.
const userIDKey = "userID"

// Options 는 서버 설정이다.
type Options struct {
	// UserID 는 /me/* 를 쓰는 고정 사용자이다 (#10 Q1, DEMO_USER). nil 이면 /me/* 를 등록하지 않는다.
	// 로그인이 없으므로 켜면 서버에 접속할 수 있는 누구나 이 사용자의 자료를 바꿀 수 있다.
	UserID *uuid.UUID
}

// fixedUser 는 모든 요청의 현재 사용자를 id 로 정하는 미들웨어이다. 인증(#9)을 만들면 이것을 바꾼다.
func fixedUser(id uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(userIDKey, id)
			return next(c)
		}
	}
}

// currentUser 는 미들웨어가 정한 사용자 ID 이다. /me 그룹 밖에서 부르면 안 된다.
func currentUser(c *echo.Context) uuid.UUID {
	return c.Get(userIDKey).(uuid.UUID)
}

// rejectCrossOrigin 은 다른 사이트의 화면이 보낸 변경 요청을 막는다.
// 로그인이 없어 쿠키와 관계없이 요청이 통하므로 필요하다. 브라우저 밖의 직접 호출은 막지 못한다.
func rejectCrossOrigin() echo.MiddlewareFunc {
	p := http.NewCrossOriginProtection()
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if err := p.Check(c.Request()); err != nil {
				return &apiError{Status: http.StatusForbidden, Code: "forbidden_origin", Message: "다른 사이트에서 보낸 요청은 처리하지 않습니다"}
			}
			return next(c)
		}
	}
}

func invalidBody(msg string) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: "invalid_body", Message: msg}
}

func conflict(code, msg string) *apiError {
	return &apiError{Status: http.StatusConflict, Code: code, Message: msg}
}

// readJSON 은 JSON 본문을 v 로 읽는다. 모르는 필드와 뒤따르는 값은 오류이다.
func readJSON(c *echo.Context, v any) error {
	req := c.Request()
	if mt, _, err := mime.ParseMediaType(req.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return &apiError{Status: http.StatusUnsupportedMediaType, Code: "invalid_body", Message: "요청 본문은 JSON 이어야 합니다"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Response(), req.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, err = dec.Token(); errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = errors.New("뒤따르는 값")
		}
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return &apiError{Status: http.StatusRequestEntityTooLarge, Code: "invalid_body", Message: "요청 본문이 너무 큽니다"}
	}
	return invalidBody("요청 본문의 형식이 올바르지 않습니다")
}

// parseItemID 는 경로의 항목 ID(양의 정수)이다.
func parseItemID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, invalidParam("ID 는 양의 정수여야 합니다")
	}
	return id, nil
}

// parseOptionalID 는 쿼리의 ID(양의 정수)이다. 비어 있으면 nil 이다.
func parseOptionalID(c *echo.Context, name string) (*int64, error) {
	s := c.QueryParam(name)
	if s == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return nil, invalidParam(name + " 는 양의 정수여야 합니다")
	}
	return &id, nil
}
