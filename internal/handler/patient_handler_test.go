package handler_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/handler"
	"github.com/agnos-assignment/hospital-middleware/internal/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func samplePatient(hospitalID string) domain.Patient {
	dob := time.Date(1990, 5, 21, 0, 0, 0, 0, time.UTC)
	return domain.Patient{
		ID:          "patient-1",
		HospitalID:  hospitalID,
		HN:          "HN-000123",
		FirstNameEN: ptr("Somchai"),
		LastNameEN:  ptr("Jaidee"),
		NationalID:  ptr("1102003456789"),
		Gender:      ptr("M"),
		DateOfBirth: &dob,
	}
}

func ptr(s string) *string { return &s }

func TestSearchPatient_Success(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.patients.searchFn = func(f domain.PatientSearchFilter) ([]domain.Patient, error) {
			return []domain.Patient{samplePatient(f.HospitalID)}, nil
		}
	})

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
		map[string]any{"national_id": "1102003456789"},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeJSON[handler.SearchPatientResponse](t, rec)
	require.Equal(t, 1, body.Count)
	assert.Equal(t, "HN-000123", body.Data[0].PatientHN)
	require.NotNil(t, body.Data[0].DateOfBirth)
	assert.Equal(t, "1990-05-21", *body.Data[0].DateOfBirth, "dates are rendered as plain YYYY-MM-DD")
}

func TestSearchPatient_UsesHospitalFromTokenNotBody(t *testing.T) {
	// The heart of the isolation requirement: a staff member of hospital-1 who
	// asks for hospital-2's data must still be scoped to their own hospital.
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
		map[string]any{"national_id": "1102003456789", "hospital_id": "hospital-2", "hospital": "hospital-b"},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "hospital-1", env.patients.lastFilter.HospitalID)
}

func TestSearchPatient_ForwardsEveryCriterion(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search", map[string]any{
		"national_id":   "1102003456789",
		"passport_id":   "AA1234567",
		"first_name":    "somchai",
		"middle_name":   "x",
		"last_name":     "jaidee",
		"date_of_birth": "1990-05-21",
		"phone_number":  "0812345678",
		"email":         "somchai@example.com",
		"limit":         5,
		"offset":        10,
	}, map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := env.patients.lastFilter
	assert.Equal(t, "1102003456789", got.NationalID)
	assert.Equal(t, "AA1234567", got.PassportID)
	assert.Equal(t, "somchai", got.FirstName)
	assert.Equal(t, "x", got.MiddleName)
	assert.Equal(t, "jaidee", got.LastName)
	assert.Equal(t, "0812345678", got.PhoneNumber)
	assert.Equal(t, "somchai@example.com", got.Email)
	assert.Equal(t, 5, got.Limit)
	assert.Equal(t, 10, got.Offset)
	require.NotNil(t, got.DateOfBirth)
	assert.Equal(t, time.Date(1990, 5, 21, 0, 0, 0, 0, time.UTC), *got.DateOfBirth)
}

func TestSearchPatient_EmptyResultIsAnEmptyArray(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
		map[string]any{"last_name": "nobody"},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"count":0,"data":[]}`, rec.Body.String(), "data must never serialise as null")
}

func TestSearchPatient_RequiresAuthentication(t *testing.T) {
	env := newTestEnv(t)

	tests := map[string]map[string]string{
		"no header":      nil,
		"wrong scheme":   {"Authorization": "Basic dXNlcjpwYXNz"},
		"empty bearer":   {"Authorization": "Bearer "},
		"garbage token":  {"Authorization": "Bearer not-a-jwt"},
		"foreign secret": {"Authorization": "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdGFmZl9pZCI6IngifQ.bad"},
	}

	for name, headers := range tests {
		t.Run(name, func(t *testing.T) {
			rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
				map[string]any{"national_id": "1102003456789"}, headers)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Equal(t, httpx.CodeUnauthorized, decodeError(t, rec).Code)
			assert.Empty(t, env.patients.lastFilter.HospitalID, "the service must not be reached")
		})
	}
}

func TestSearchPatient_RejectsExpiredToken(t *testing.T) {
	env := newTestEnv(t)
	expired, _, err := tokenManagerWithNegativeTTL().Generate("staff-1", "hospital-1", "hospital-a", "nurse")
	require.NoError(t, err)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
		map[string]any{"national_id": "1102003456789"},
		map[string]string{"Authorization": "Bearer " + expired})

	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestSearchPatient_EmptyCriteria(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.patients.searchFn = func(domain.PatientSearchFilter) ([]domain.Patient, error) {
			return nil, domain.ErrEmptyCriteria
		}
	})

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search", map[string]any{},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, httpx.CodeEmptyCriterion, decodeError(t, rec).Code)
}

func TestSearchPatient_InvalidDateOfBirth(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search",
		map[string]any{"date_of_birth": "21 May 1990"},
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, httpx.CodeValidation, decodeError(t, rec).Code)
	assert.Empty(t, env.patients.lastFilter.HospitalID)
}

func TestSearchPatient_MalformedBody(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodPost, "/api/v1/patient/search", `{"national_id":`,
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, httpx.CodeValidation, decodeError(t, rec).Code)
}

func TestSyncPatientFromHIS_Success(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.patients.syncFn = func(hospitalID, identifier string) (*domain.Patient, error) {
			assert.Equal(t, "hospital-1", hospitalID)
			assert.Equal(t, "1102003456789", identifier)
			p := samplePatient(hospitalID)
			return &p, nil
		}
	})

	rec := env.do(t, http.MethodGet, "/api/v1/patient/search/1102003456789", nil,
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeJSON[handler.PatientResponse](t, rec)
	assert.Equal(t, "HN-000123", body.PatientHN)
	assert.Equal(t, "hospital-1", body.HospitalID)
}

func TestSyncPatientFromHIS_UpstreamFailures(t *testing.T) {
	tests := map[string]struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		"not found in HIS": {domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound},
		"HIS unavailable":  {domain.ErrUpstreamHIS, http.StatusBadGateway, httpx.CodeUpstream},
		"conflicting data": {domain.ErrAlreadyExists, http.StatusConflict, httpx.CodeConflict},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t, func(e *testEnv) {
				e.patients.syncFn = func(string, string) (*domain.Patient, error) { return nil, tc.err }
			})

			rec := env.do(t, http.MethodGet, "/api/v1/patient/search/1102003456789", nil,
				map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tc.wantCode, decodeError(t, rec).Code)
		})
	}
}

func TestSyncPatientFromHIS_RequiresAuthentication(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodGet, "/api/v1/patient/search/1102003456789", nil, nil)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Zero(t, env.patients.syncCalls)
}

func TestSyncPatientFromHIS_UnexpectedErrorIsNotLeaked(t *testing.T) {
	env := newTestEnv(t, func(e *testEnv) {
		e.patients.syncFn = func(string, string) (*domain.Patient, error) {
			return nil, assert.AnError
		}
	})

	rec := env.do(t, http.MethodGet, "/api/v1/patient/search/1102003456789", nil,
		map[string]string{"Authorization": env.authHeader(t, "hospital-1")})

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	body := decodeError(t, rec)
	assert.Equal(t, httpx.CodeInternal, body.Code)
	assert.Equal(t, "internal server error", body.Message)
	assert.NotContains(t, body.Message, assert.AnError.Error())
}
