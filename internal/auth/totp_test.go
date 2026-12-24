package auth

import (
	"testing"
	"time"
)

// Vectors from RFC 6238 appendix B, truncated to six digits.
func TestTOTPMatchesRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := totpAt(secret, unix/totpPeriod); got != want {
			t.Errorf("code at %d is %s, want %s", unix, got, want)
		}
	}
}

func TestTOTPDriftWindow(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1234567890, 0)
	for offset, want := range map[int]bool{-60: false, -30: true, 0: true, 30: true, 60: false} {
		code := totpAt(secret, now.Add(time.Duration(offset)*time.Second).Unix()/totpPeriod)
		if _, ok := matchTOTP(secret, code, now); ok != want {
			t.Errorf("offset %ds accepted=%v, want %v", offset, ok, want)
		}
	}
}
