// Package httpx contains the shared HTTP response envelope and the mapping
// from domain errors to status codes, so handlers stay free of that logic.
package httpx

import (
	"errors"
	"net/http"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/token"
	"github.com/gin-gonic/gin"
)

// ErrorResponse is the body returned for every non-2xx response.
type ErrorResponse struct {
	// Code is a stable, machine-readable identifier for the failure.
	Code string `json:"code" example:"invalid_credentials"`
	// Message is a human-readable explanation.
	Message string `json:"message" example:"invalid username, password or hospital"`
}

// Error codes returned by the API.
const (
	CodeValidation     = "validation_error"
	CodeUnauthorized   = "unauthorized"
	CodeForbidden      = "forbidden"
	CodeNotFound       = "not_found"
	CodeConflict       = "conflict"
	CodeUpstream       = "upstream_unavailable"
	CodeInternal       = "internal_error"
	CodeInvalidCreds   = "invalid_credentials"
	CodeEmptyCriterion = "empty_search_criteria"
)

// Fail writes an explicit error response and aborts the handler chain.
func Fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{Code: code, Message: message})
}

// FailFromError maps a domain error onto the right status code. Unrecognised
// errors become a 500 with a generic message, so internals never leak.
func FailFromError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		Fail(c, http.StatusUnauthorized, CodeInvalidCreds, domain.ErrInvalidCredentials.Error())
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, token.ErrInvalidToken):
		Fail(c, http.StatusUnauthorized, CodeUnauthorized, "authentication is required")
	case errors.Is(err, domain.ErrEmptyCriteria):
		Fail(c, http.StatusBadRequest, CodeEmptyCriterion, domain.ErrEmptyCriteria.Error())
	case errors.Is(err, domain.ErrNotFound):
		Fail(c, http.StatusNotFound, CodeNotFound, err.Error())
	case errors.Is(err, domain.ErrAlreadyExists):
		Fail(c, http.StatusConflict, CodeConflict, err.Error())
	case errors.Is(err, domain.ErrUpstreamHIS):
		Fail(c, http.StatusBadGateway, CodeUpstream, domain.ErrUpstreamHIS.Error())
	default:
		Fail(c, http.StatusInternalServerError, CodeInternal, "internal server error")
	}
}
