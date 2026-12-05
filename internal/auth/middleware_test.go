package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := NewTokenManager("mw-secret", time.Minute)

	driverTok, _ := tokens.Generate(7, RoleDriver)
	adminTok, _ := tokens.Generate(99, RoleAdmin)

	r := gin.New()
	r.GET("/me", RequireAuth(tokens), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"uid": UserID(c), "role": UserRole(c)})
	})
	r.GET("/admin", RequireAuth(tokens), RequireRole(RoleAdmin), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	tests := []struct {
		name   string
		path   string
		header string
		want   int
	}{
		{"no header", "/me", "", http.StatusUnauthorized},
		{"bad scheme", "/me", "Basic abc", http.StatusUnauthorized},
		{"bad token", "/me", "Bearer bad.token.val", http.StatusUnauthorized},
		{"valid driver", "/me", "Bearer " + driverTok, http.StatusOK},
		{"driver forbidden on admin", "/admin", "Bearer " + driverTok, http.StatusForbidden},
		{"admin allowed", "/admin", "Bearer " + adminTok, http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got status %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
