package main

import "testing"

func TestDemoUserFromEnv(t *testing.T) {
	for v, want := range map[string]bool{"": false, "false": false, "true": true} {
		t.Setenv("DEMO_USER", v)
		if got, err := demoUserFromEnv(); err != nil || got != want {
			t.Errorf("%q = %v, %v, want %v", v, got, err, want)
		}
	}
	for _, v := range []string{"1", "TRUE", "yes", " true"} {
		t.Setenv("DEMO_USER", v)
		if got, err := demoUserFromEnv(); err == nil || got {
			t.Errorf("%q = %v, %v, want 오류", v, got, err)
		}
	}
}
