package main

import (
	"net/url"
	"testing"
	"time"
)

func TestLoopbackHTTP(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want bool
	}{{"http://127.0.0.1:18120", true}, {"http://localhost:18120", true}, {"http://example.com", false}, {"https://usage.micutu.com", false}} {
		parsed, _ := url.Parse(test.raw)
		if got := loopbackHTTP(parsed); got != test.want {
			t.Errorf("%s = %v", test.raw, got)
		}
	}
}

func TestDurationEnv(t *testing.T) {
	t.Setenv("TEST_INTERVAL", "30")
	if got := durationEnv("TEST_INTERVAL", time.Minute); got != 30*time.Second {
		t.Fatal(got)
	}
}
