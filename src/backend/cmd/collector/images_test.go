package main

import (
	"slices"
	"testing"
)

func TestImagesConfigFromEnv(t *testing.T) {
	cat := catalogConfig{}
	cat.opt.Languages = []string{"ja"}
	cat.opt.SetIDs = []string{"SV4K"}
	for _, tc := range []struct {
		env      string
		disabled bool
		wantErr  bool
	}{
		{"", false, false},
		{"true", false, false},
		{"false", true, false},
		{"none", false, true},
	} {
		t.Setenv("IMAGES_PROBE", tc.env)
		cfg, err := imagesConfigFromEnv(cat)
		if (err != nil) != tc.wantErr || cfg.disabled != tc.disabled {
			t.Errorf("IMAGES_PROBE=%q: cfg=%+v err=%v", tc.env, cfg, err)
		}
		if !slices.Equal(cfg.opt.Languages, []string{"ja"}) || !slices.Equal(cfg.opt.SetIDs, []string{"SV4K"}) {
			t.Errorf("IMAGES_PROBE=%q: 범위 = %+v", tc.env, cfg.opt)
		}
	}
}
