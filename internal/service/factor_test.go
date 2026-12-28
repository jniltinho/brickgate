package service

import (
	"encoding/base32"
	"testing"
	"time"
)

// The vectors of RFC 6238, with the last six of their eight digits.
func TestTOTP(t *testing.T) {
	key := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := totp(key, at/codeTime); got != want {
			t.Errorf("%d: %s, want %s", at, got, want)
		}
	}
	secret := base32.StdEncoding.EncodeToString(key)
	for late, ok := range map[int64]bool{-60: false, -30: true, 0: true, 30: true, 60: false} {
		if got := stepOf(secret, "005924", time.Unix(1234567890+late, 0)); (got != 0) != ok {
			t.Errorf("%d s later: %d", late, got)
		}
	}
	if stepOf("", "", time.Unix(0, 0)) != 0 || stepOf("", totp(nil, 100), time.Unix(3000, 0)) != 0 {
		t.Error("an account without a secret has no code")
	}
}
