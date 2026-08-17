package handler_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/handler"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateStaff_Success(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/staff/create", map[string]string{
		"username": "nurse.somchai",
		"password": "Str0ngPassw0rd",
		"hospital": "hospital-a",
	}, nil)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	body := decodeJSON[handler.StaffResponse](t, rec)
	assert.Equal(t, "staff-1", body.ID)
	assert.Equal(t, "nurse.somchai", body.Username)
	assert.Equal(t, "hospital-a", body.Hospital)
	assert.NotContains(t, rec.Body.String(), "password", "the response must not echo credentials")
}

func TestCreateStaff_ValidationErrors(t *testing.T) {
	tests := map[string]any{
		"missing username": map[string]string{"password": "Str0ngPassw0rd", "hospital": "hospital-a"},
		"missing hospital": map[string]string{"username": "nurse", "password": "Str0ngPassw0rd"},
		"short password":   map[string]string{"username": "nurse", "password": "short", "hospital": "hospital-a"},
		"short username":   map[string]string{"username": "ab", "password": "Str0ngPassw0rd", "hospital": "hospital-a"},
		"malformed json":   `{"username":`,
	}

	env := newTestEnv(t)
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			rec := env.do(t, http.MethodPost, "/api/v1/staff/create", body, nil)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, httpx.CodeValidation, decodeError(t, rec).Code)
		})
	}
}

func TestCreateStaff_UnknownHospital(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.staff.createFn = func(string, string, string) (*domain.Staff, error) {
			return nil, domain.ErrNotFound
		}
	})

	rec := env.do(t, http.MethodPost, "/api/v1/staff/create", map[string]string{
		"username": "nurse", "password": "Str0ngPassw0rd", "hospital": "hospital-z",
	}, nil)

	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, httpx.CodeNotFound, decodeError(t, rec).Code)
}

func TestCreateStaff_DuplicateUsername(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.staff.createFn = func(string, string, string) (*domain.Staff, error) {
			return nil, domain.ErrAlreadyExists
		}
	})

	rec := env.do(t, http.MethodPost, "/api/v1/staff/create", map[string]string{
		"username": "nurse", "password": "Str0ngPassw0rd", "hospital": "hospital-a",
	}, nil)

	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, httpx.CodeConflict, decodeError(t, rec).Code)
}

func TestLogin_Success(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/staff/login", map[string]string{
		"username": "nurse.somchai", "password": "Str0ngPassw0rd", "hospital": "hospital-a",
	}, nil)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeJSON[handler.LoginResponse](t, rec)
	assert.Equal(t, "signed-token", body.AccessToken)
	assert.Equal(t, "Bearer", body.TokenType)
	assert.Equal(t, "hospital-a", body.Staff.Hospital)
	assert.False(t, body.ExpiresAt.IsZero())
}

func TestLogin_InvalidCredentials(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.staff.loginFn = func(string, string, string) (*service.LoginResult, error) {
			return nil, domain.ErrInvalidCredentials
		}
	})

	rec := env.do(t, http.MethodPost, "/api/v1/staff/login", map[string]string{
		"username": "nurse", "password": "wrong", "hospital": "hospital-a",
	}, nil)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, httpx.CodeInvalidCreds, decodeError(t, rec).Code)
}

func TestLogin_MissingFields(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/staff/login", map[string]string{"username": "nurse"}, nil)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, httpx.CodeValidation, decodeError(t, rec).Code)
}

// The assignment names the routes without a version prefix, so both mounts must
// behave identically.
func TestUnversionedRouteAliases(t *testing.T) {
	env := newTestEnv(t)

	login := env.do(t, http.MethodPost, "/staff/login", map[string]string{
		"username": "nurse", "password": "Str0ngPassw0rd", "hospital": "hospital-a",
	}, nil)
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())

	search := env.do(t, http.MethodPost, "/patient/search",
		map[string]any{"national_id": "1102003456789"},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})
	require.Equal(t, http.StatusOK, search.Code, search.Body.String())
	assert.Equal(t, "hospital-1", env.patients.lastFilter.HospitalID)

	// The alias must be protected by the same middleware.
	unauthorized := env.do(t, http.MethodPost, "/patient/search",
		map[string]any{"national_id": "1102003456789"}, nil)
	assert.Equal(t, http.StatusUnauthorized, unauthorized.Code)
}

// The root-mounted aliases put a wildcard route (/patient/search/:id) into the
// same tree as the static /docs and probe routes. This asserts they coexist.
func TestDocsAndRootAliasesCoexist(t *testing.T) {
	env := newTestEnv(t)

	for _, path := range []string{"/docs/", "/docs/openapi.yaml", "/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			rec := env.do(t, http.MethodGet, path, nil, nil)
			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}

func TestUnknownRouteReturnsJSON(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodGet, "/api/v1/nope", nil, nil)

	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, httpx.CodeNotFound, decodeError(t, rec).Code)
}

func TestHealthEndpoints(t *testing.T) {
	env := newTestEnv(t)

	live := env.do(t, http.MethodGet, "/healthz", nil, nil)
	assert.Equal(t, http.StatusOK, live.Code)

	ready := env.do(t, http.MethodGet, "/readyz", nil, nil)
	assert.Equal(t, http.StatusOK, ready.Code)
	assert.Equal(t, "ok", decodeJSON[handler.HealthResponse](t, ready).Database)
}

func TestReadyz_ReportsDegradedWhenDatabaseIsDown(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.pinger = stubPinger{err: errors.New("connection refused")}
	})

	rec := env.do(t, http.MethodGet, "/readyz", nil, nil)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "degraded", decodeJSON[handler.HealthResponse](t, rec).Status)
}
