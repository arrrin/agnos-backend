package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/handler"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/agnos-assignment/hospital-middleware/internal/token"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

// --- stubs -------------------------------------------------------------------

type stubStaffUseCase struct {
	createFn func(username, password, hospital string) (*domain.Staff, error)
	loginFn  func(username, password, hospital string) (*service.LoginResult, error)
}

func (s *stubStaffUseCase) Create(_ context.Context, username, password, hospital string) (*domain.Staff, error) {
	if s.createFn == nil {
		return &domain.Staff{ID: "staff-1", Username: username, HospitalCode: hospital}, nil
	}
	return s.createFn(username, password, hospital)
}

func (s *stubStaffUseCase) Login(_ context.Context, username, password, hospital string) (*service.LoginResult, error) {
	if s.loginFn == nil {
		return &service.LoginResult{
			Staff:     &domain.Staff{ID: "staff-1", Username: username, HospitalCode: hospital},
			Token:     "signed-token",
			ExpiresAt: time.Now().Add(time.Hour),
		}, nil
	}
	return s.loginFn(username, password, hospital)
}

type stubPatientUseCase struct {
	searchFn   func(domain.PatientSearchFilter) ([]domain.Patient, error)
	syncFn     func(hospitalID, identifier string) (*domain.Patient, error)
	lastFilter domain.PatientSearchFilter
	syncCalls  int
}

func (s *stubPatientUseCase) Search(_ context.Context, filter domain.PatientSearchFilter) ([]domain.Patient, error) {
	s.lastFilter = filter
	if s.searchFn == nil {
		return []domain.Patient{}, nil
	}
	return s.searchFn(filter)
}

func (s *stubPatientUseCase) SyncFromHIS(_ context.Context, hospitalID, identifier string) (*domain.Patient, error) {
	s.syncCalls++
	if s.syncFn == nil {
		return &domain.Patient{ID: "patient-1", HospitalID: hospitalID, HN: "HN-000123"}, nil
	}
	return s.syncFn(hospitalID, identifier)
}

type stubPinger struct{ err error }

func (s stubPinger) PingContext(context.Context) error { return s.err }

// --- helpers -----------------------------------------------------------------

const testSecret = "test-secret-at-least-16-chars"

type testEnv struct {
	router   *gin.Engine
	staff    *stubStaffUseCase
	patients *stubPatientUseCase
	tokens   *token.Manager
	pinger   stubPinger
}

func newTestEnv(t *testing.T, opts ...func(*testEnv)) *testEnv {
	t.Helper()

	env := &testEnv{
		staff:    &stubStaffUseCase{},
		patients: &stubPatientUseCase{},
		tokens:   token.NewManager(testSecret, time.Hour),
	}
	for _, opt := range opts {
		opt(env)
	}

	env.router = handler.NewRouter(handler.RouterDeps{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		TokenParser: env.tokens,
		Staff:       handler.NewStaffHandler(env.staff),
		Patient:     handler.NewPatientHandler(env.patients),
		Health:      handler.NewHealthHandler(env.pinger),
	})
	return env
}

// authHeader mints a valid bearer token for a staff member of hospitalID.
func (e *testEnv) authHeader(t *testing.T, hospitalID string) string {
	t.Helper()
	raw, _, err := e.tokens.Generate("staff-1", hospitalID, "hospital-a", "nurse")
	require.NoError(t, err)
	return "Bearer " + raw
}

// tokenManagerWithNegativeTTL mints tokens that are already expired, which is
// how the auth tests exercise the expiry branch without sleeping.
func tokenManagerWithNegativeTTL() *token.Manager {
	return token.NewManager(testSecret, -time.Minute)
}

// do issues a request against the router and returns the recorder.
func (e *testEnv) do(t *testing.T, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	switch v := body.(type) {
	case nil:
		reader = nil
	case string:
		reader = bytes.NewBufferString(v)
	default:
		encoded, err := json.Marshal(v)
		require.NoError(t, err)
		reader = bytes.NewBuffer(encoded)
	}

	req := httptest.NewRequest(method, path, reader)
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

// decodeError reads the standard error envelope out of a response.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) httpx.ErrorResponse {
	t.Helper()
	var body httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "response was: %s", rec.Body.String())
	return body
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "response was: %s", rec.Body.String())
	return body
}
