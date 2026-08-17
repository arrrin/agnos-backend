package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// requestIDHeader is echoed back so a client can correlate a failure with logs.
const requestIDHeader = "X-Request-ID"

// RequestID assigns every request a correlation id, honouring one supplied by
// nginx or the caller.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(requestIDHeader)
		if id == "" {
			id = uuid.NewString()
		}
		c.Set("request_id", id)
		c.Writer.Header().Set(requestIDHeader, id)
		c.Next()
	}
}

// Logger emits one structured line per request.
func Logger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		log.Info("http_request",
			slog.String("request_id", c.GetString("request_id")),
			slog.String("method", c.Request.Method),
			slog.String("path", c.FullPath()),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("latency", time.Since(start)),
			slog.String("client_ip", c.ClientIP()),
		)
	}
}

// Recovery converts a panic into a 500 JSON response instead of a dropped
// connection, and logs the cause.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Error("panic_recovered",
					slog.String("request_id", c.GetString("request_id")),
					slog.Any("panic", recovered),
				)
				httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternal, "internal server error")
			}
		}()
		c.Next()
	}
}
