package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokenRoundTrip(t *testing.T) {
	tm := NewTokenManager("test-secret", time.Minute)
	tok, err := tm.Generate(42, RoleDriver)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tm.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 42 || claims.Role != RoleDriver {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestTokenRejected(t *testing.T) {
	good := NewTokenManager("secret-a", time.Minute)

	algNoneToken, _ := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{
		UserID: 1,
		Role:   RoleAdmin,
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	tests := []struct {
		name  string
		token func() string
	}{
		{"expired", func() string { tok, _ := NewTokenManager("secret-a", -time.Minute).Generate(1, RoleDriver); return tok }},
		{"wrong secret", func() string { tok, _ := NewTokenManager("secret-b", time.Minute).Generate(1, RoleDriver); return tok }},
		{"none alg", func() string { return algNoneToken }},
		{"garbage", func() string { return "not.a.token" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := good.Verify(tt.token()); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
