// Package middleware holds the cross-cutting HTTP concerns: authentication,
// panic recovery and request correlation.
package middleware

import (
	"net/http"
	"strings"

	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/token"
	"github.com/gin-gonic/gin"
)

// contextClaimsKey is the gin context key under which the verified claims live.
const contextClaimsKey = "auth.claims"

// TokenParser verifies a raw bearer token.
type TokenParser interface {
	Parse(raw string) (*token.Claims, error)
}

// Auth rejects requests without a valid bearer token and stashes the verified
// claims on the context. Downstream handlers read the hospital from there and
// never from the request body, which is what keeps hospitals isolated.
func Auth(parser TokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		raw, ok := bearerToken(header)
		if !ok {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "missing or malformed Authorization header")
			return
		}

		claims, err := parser.Parse(raw)
		if err != nil {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid or expired token")
			return
		}

		c.Set(contextClaimsKey, claims)
		c.Next()
	}
}

// bearerToken extracts the credential from an "Authorization: Bearer x" header.
func bearerToken(header string) (string, bool) {
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	raw := strings.TrimSpace(header[len(prefix):])
	return raw, raw != ""
}

// ClaimsFrom returns the authenticated staff's claims. It reports false when
// the route was not protected by Auth.
func ClaimsFrom(c *gin.Context) (*token.Claims, bool) {
	value, exists := c.Get(contextClaimsKey)
	if !exists {
		return nil, false
	}
	claims, ok := value.(*token.Claims)
	return claims, ok
}
