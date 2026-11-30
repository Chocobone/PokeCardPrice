package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Chocobone/PokeCardPrice/src/backend/internal/images"
	"github.com/Chocobone/PokeCardPrice/src/backend/internal/tcgdex"
)

// imagesConfig 는 사진 확인(#20) 설정이다.
//
//   - IMAGES_PROBE: false 이면 사진 확인을 하지 않는다. 기본 true
//   - 언어·세트 범위는 카탈로그와 같은 CATALOG_LANGUAGES·CATALOG_SETS 를 쓴다
type imagesConfig struct {
	opt      images.Options
	disabled bool
}

func imagesConfigFromEnv(cat catalogConfig) (imagesConfig, error) {
	cfg := imagesConfig{opt: images.Options{Languages: cat.opt.Languages, SetIDs: cat.opt.SetIDs}}
	if v := os.Getenv("IMAGES_PROBE"); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			return cfg, fmt.Errorf("IMAGES_PROBE: %w", err)
		}
		cfg.disabled = !on
	}
	return cfg, nil
}

// checkImages 는 사진 확인을 한 번 실행하고 결과를 로그로 남긴다.
func checkImages(ctx context.Context, pool *pgxpool.Pool, td *tcgdex.Client, cfg imagesConfig) error {
	if cfg.disabled {
		slog.Info("images: disabled (IMAGES_PROBE=false)")
		return nil
	}
	slog.Info("images: start", "languages", cfg.opt.Languages, "sets", cfg.opt.SetIDs)
	res, err := images.New(pool, td).Run(ctx, cfg.opt)
	if err != nil {
		slog.Error("images: stopped", "result", res, "err", err)
		return fmt.Errorf("사진 확인: %w", err)
	}
	slog.Info("images: done", "result", res)
	return nil
}
