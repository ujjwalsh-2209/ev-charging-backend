package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

const (
	ctxUserID = "userID"
	ctxRole   = "role"
)

func RequireAuth(tokens *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "missing or malformed Authorization header")
			return
		}
		claims, err := tokens.Verify(strings.TrimSpace(parts[1]))
		if err != nil {
			httpx.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
			return
		}
		c.Set(ctxUserID, claims.UserID)
		c.Set(ctxRole, claims.Role)
		c.Next()
	}
}

func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		if _, ok := allowed[c.GetString(ctxRole)]; !ok {
			httpx.Error(c, http.StatusForbidden, "FORBIDDEN", "you do not have access to this resource")
			return
		}
		c.Next()
	}
}

// UserID returns the authenticated user's ID; valid only behind RequireAuth.
func UserID(c *gin.Context) int64 {
	return c.GetInt64(ctxUserID)
}

// UserRole returns the authenticated user's role; valid only behind RequireAuth.
func UserRole(c *gin.Context) string {
	return c.GetString(ctxRole)
}
