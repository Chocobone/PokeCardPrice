-- 카드 사진 확인 결과 (#20). TCGdex API 가 주소를 주지 않지만 이미지 서버에 파일이 있는 카드의 주소를 따로 보관한다.
-- image_url 은 카탈로그 갱신이 API 값으로 다시 쓰므로 여기에 넣지 않는다.

-- +goose Up
ALTER TABLE cards
  ADD COLUMN found_image_url  text,
  ADD COLUMN image_checked_at timestamptz;
COMMENT ON COLUMN cards.found_image_url IS '직접 확인해 찾은 이미지 기본 주소 (확장자 없음). image_url 이 없을 때만 쓴다';
COMMENT ON COLUMN cards.image_checked_at IS '사진 확인 결과(있음·없음)를 마지막으로 얻은 시각. 확인에 실패하면 바꾸지 않는다';

-- +goose Down
ALTER TABLE cards
  DROP COLUMN image_checked_at,
  DROP COLUMN found_image_url;
