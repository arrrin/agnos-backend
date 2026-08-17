package hisclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/hisclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validBody = `{
	"first_name_th": "สมชาย",
	"middle_name_th": "",
	"last_name_th": "ใจดี",
	"first_name_en": "Somchai",
	"middle_name_en": "",
	"last_name_en": "Jaidee",
	"date_of_birth": "1990-05-21",
	"patient_hn": "HN-000123",
	"national_id": "1102003456789",
	"passport_id": "",
	"phone_number": "0812345678",
	"email": "somchai@example.com",
	"gender": "M"
}`

func TestHospitalAClient_SearchPatient_Success(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		assert.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(validBody))
	}))
	defer server.Close()

	client := hisclient.NewHospitalAClient(server.URL, 2*time.Second)

	payload, err := client.SearchPatient(context.Background(), "1102003456789")
	require.NoError(t, err)

	assert.Equal(t, "/patient/search/1102003456789", gotPath)
	assert.Equal(t, "HN-000123", payload.PatientHN)
	assert.Equal(t, "Somchai", payload.FirstNameEN)
	assert.Equal(t, "M", payload.Gender)
}

func TestHospitalAClient_SearchPatient_EscapesIdentifier(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = w.Write([]byte(validBody))
	}))
	defer server.Close()

	client := hisclient.NewHospitalAClient(server.URL, 2*time.Second)

	_, err := client.SearchPatient(context.Background(), "AA 12/34")
	require.NoError(t, err)
	assert.Equal(t, "/patient/search/AA%2012%2F34", gotPath)
}

func TestHospitalAClient_SearchPatient_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	_, err := hisclient.NewHospitalAClient(server.URL, 2*time.Second).
		SearchPatient(context.Background(), "0000000000000")

	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestHospitalAClient_SearchPatient_UpstreamErrors(t *testing.T) {
	tests := map[string]http.HandlerFunc{
		"server error": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		},
		"malformed json": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"patient_hn":`))
		},
	}

	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()

			_, err := hisclient.NewHospitalAClient(server.URL, 2*time.Second).
				SearchPatient(context.Background(), "1102003456789")

			assert.ErrorIs(t, err, domain.ErrUpstreamHIS)
		})
	}
}

func TestHospitalAClient_SearchPatient_EmptyHNIsTreatedAsMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"patient_hn": "  ", "national_id": "1102003456789"}`))
	}))
	defer server.Close()

	_, err := hisclient.NewHospitalAClient(server.URL, 2*time.Second).
		SearchPatient(context.Background(), "1102003456789")

	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestHospitalAClient_SearchPatient_RejectsEmptyIdentifier(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the HIS must not be called for an empty identifier")
	}))
	defer server.Close()

	_, err := hisclient.NewHospitalAClient(server.URL, 2*time.Second).
		SearchPatient(context.Background(), "  ")

	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestHospitalAClient_SearchPatient_HonoursTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(validBody))
	}))
	defer server.Close()

	_, err := hisclient.NewHospitalAClient(server.URL, 20*time.Millisecond).
		SearchPatient(context.Background(), "1102003456789")

	assert.ErrorIs(t, err, domain.ErrUpstreamHIS)
}
