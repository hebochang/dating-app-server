package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

func TestAccessTokenBoundaries(t *testing.T) {
	key := []byte(strings.Repeat("a", 40))
	verifier := Verifier{Secret: key, Issuer: "99xiangqin", Audience: "dating-app"}
	for _, test := range []struct {
		name, audience string
		expiry         *jwt.NumericDate
		allowed        bool
	}{
		{"valid", "dating-app", jwt.NewNumericDate(time.Now().Add(time.Minute)), true},
		{"admin-audience", "dating-admin", jwt.NewNumericDate(time.Now().Add(time.Minute)), false},
		{"expired", "dating-app", jwt.NewNumericDate(time.Now().Add(-time.Minute)), false},
		{"missing-expiry", "dating-app", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := Claims{RegisteredClaims: jwt.RegisteredClaims{Issuer: "99xiangqin", Subject: "demo-user", Audience: jwt.ClaimStrings{test.audience}, ExpiresAt: test.expiry}}
			raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			_, err = verifier.Verify(raw)
			if (err == nil) != test.allowed {
				t.Fatalf("allowed=%v, error=%v", test.allowed, err)
			}
		})
	}
}
