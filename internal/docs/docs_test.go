package docs_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agnos-assignment/hospital-middleware/internal/docs"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newDocsRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	docs.Register(router)
	return router
}

func get(t *testing.T, router *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestSwaggerUIIsServed(t *testing.T) {
	rec := get(t, newDocsRouter(), "/docs/")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, rec.Body.String(), "swagger-ui")
	assert.Contains(t, rec.Body.String(), "./openapi.yaml")
}

func TestDocsRedirectsToTrailingSlash(t *testing.T) {
	rec := get(t, newDocsRouter(), "/docs")

	require.Equal(t, http.StatusMovedPermanently, rec.Code)
	assert.Equal(t, "/docs/", rec.Header().Get("Location"))
}

func TestOpenAPISpecIsServed(t *testing.T) {
	rec := get(t, newDocsRouter(), "/docs/openapi.yaml")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "yaml")
	assert.Equal(t, string(docs.Spec()), rec.Body.String())
}

// TestSpecDocumentsEveryRoute is a cheap guard against the spec drifting away
// from the implementation: every path the router exposes must appear in it.
func TestSpecDocumentsEveryRoute(t *testing.T) {
	spec := string(docs.Spec())

	assert.True(t, strings.HasPrefix(spec, "openapi: 3.0"), "spec must declare its OpenAPI version first")

	for _, path := range []string{
		"/staff/create:",
		"/staff/login:",
		"/patient/search:",
		"/patient/search/{id}:",
		"/healthz:",
		"/readyz:",
	} {
		assert.Contains(t, spec, path, "route %s is not documented", path)
	}
}
