package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/hisclient"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hisPayload() *hisclient.PatientPayload {
	return &hisclient.PatientPayload{
		FirstNameTH: "สมชาย",
		LastNameTH:  "ใจดี",
		FirstNameEN: "Somchai",
		LastNameEN:  "Jaidee",
		DateOfBirth: "1990-05-21",
		PatientHN:   "HN-000123",
		NationalID:  "1102003456789",
		PhoneNumber: "0812345678",
		Email:       "somchai@example.com",
		Gender:      "M",
	}
}

func TestPatientService_Search_ScopesToStaffHospital(t *testing.T) {
	repo := &fakePatientRepo{searchFn: func(f domain.PatientSearchFilter) ([]domain.Patient, error) {
		return []domain.Patient{{ID: "patient-1", HospitalID: f.HospitalID}}, nil
	}}
	svc := service.NewPatientService(repo, &fakeHISClient{})

	got, err := svc.Search(context.Background(), domain.PatientSearchFilter{
		HospitalID: "hospital-1",
		NationalID: "1102003456789",
	})
	require.NoError(t, err)

	assert.Len(t, got, 1)
	assert.Equal(t, "hospital-1", repo.lastFilter.HospitalID)
	assert.Equal(t, 20, repo.lastFilter.Limit, "an unset limit should fall back to the default page size")
}

func TestPatientService_Search_RejectsEmptyCriteria(t *testing.T) {
	repo := &fakePatientRepo{}
	svc := service.NewPatientService(repo, &fakeHISClient{})

	_, err := svc.Search(context.Background(), domain.PatientSearchFilter{HospitalID: "hospital-1"})

	assert.ErrorIs(t, err, domain.ErrEmptyCriteria)
	assert.Equal(t, "", repo.lastFilter.HospitalID, "the repository must not be queried at all")
}

func TestPatientService_Search_RejectsMissingHospital(t *testing.T) {
	svc := service.NewPatientService(&fakePatientRepo{}, &fakeHISClient{})

	_, err := svc.Search(context.Background(), domain.PatientSearchFilter{NationalID: "1102003456789"})

	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestPatientService_Search_CapsLimit(t *testing.T) {
	repo := &fakePatientRepo{}
	svc := service.NewPatientService(repo, &fakeHISClient{})

	_, err := svc.Search(context.Background(), domain.PatientSearchFilter{
		HospitalID: "hospital-1", LastName: "jaidee", Limit: 5000, Offset: -3,
	})
	require.NoError(t, err)

	assert.Equal(t, 100, repo.lastFilter.Limit)
	assert.Equal(t, 0, repo.lastFilter.Offset)
}

func TestPatientService_SyncFromHIS_StoresRecord(t *testing.T) {
	repo := &fakePatientRepo{}
	his := &fakeHISClient{payload: hisPayload()}
	svc := service.NewPatientService(repo, his)

	saved, err := svc.SyncFromHIS(context.Background(), "hospital-1", "1102003456789")
	require.NoError(t, err)

	assert.Equal(t, "patient-1", saved.ID)
	assert.Equal(t, "hospital-1", repo.upserted.HospitalID)
	assert.Equal(t, "HN-000123", repo.upserted.HN)
	assert.Equal(t, "Somchai", *repo.upserted.FirstNameEN)
	assert.Equal(t, "M", *repo.upserted.Gender)
	require.NotNil(t, repo.upserted.DateOfBirth)
	assert.Equal(t, time.Date(1990, 5, 21, 0, 0, 0, 0, time.UTC), *repo.upserted.DateOfBirth)
	// Absent optional fields become NULL rather than empty strings.
	assert.Nil(t, repo.upserted.PassportID)
	assert.Nil(t, repo.upserted.MiddleNameEN)
}

func TestPatientService_SyncFromHIS_NotFound(t *testing.T) {
	repo := &fakePatientRepo{}
	svc := service.NewPatientService(repo, &fakeHISClient{err: domain.ErrNotFound})

	_, err := svc.SyncFromHIS(context.Background(), "hospital-1", "0000000000000")

	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Nil(t, repo.upserted)
}

func TestPatientService_SyncFromHIS_FallsBackToCacheWhenHISIsDown(t *testing.T) {
	cached := &domain.Patient{ID: "patient-cached", HospitalID: "hospital-1", HN: "HN-000123"}
	repo := &fakePatientRepo{findFn: func(hospitalID, identifier string) (*domain.Patient, error) {
		assert.Equal(t, "hospital-1", hospitalID)
		assert.Equal(t, "1102003456789", identifier)
		return cached, nil
	}}
	svc := service.NewPatientService(repo, &fakeHISClient{err: domain.ErrUpstreamHIS})

	got, err := svc.SyncFromHIS(context.Background(), "hospital-1", "1102003456789")
	require.NoError(t, err)

	assert.Equal(t, "patient-cached", got.ID)
}

func TestPatientService_SyncFromHIS_UpstreamDownAndNoCache(t *testing.T) {
	svc := service.NewPatientService(&fakePatientRepo{}, &fakeHISClient{err: domain.ErrUpstreamHIS})

	_, err := svc.SyncFromHIS(context.Background(), "hospital-1", "1102003456789")

	assert.ErrorIs(t, err, domain.ErrUpstreamHIS)
}

func TestPatientService_SyncFromHIS_RejectsBadUpstreamData(t *testing.T) {
	tests := map[string]func(*hisclient.PatientPayload){
		"unsupported gender": func(p *hisclient.PatientPayload) { p.Gender = "X" },
		"unparseable dob":    func(p *hisclient.PatientPayload) { p.DateOfBirth = "21 May 1990" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			payload := hisPayload()
			mutate(payload)
			repo := &fakePatientRepo{}
			svc := service.NewPatientService(repo, &fakeHISClient{payload: payload})

			_, err := svc.SyncFromHIS(context.Background(), "hospital-1", "1102003456789")

			assert.ErrorIs(t, err, domain.ErrUpstreamHIS)
			assert.Nil(t, repo.upserted, "an invalid record must not be persisted")
		})
	}
}

func TestPatientService_SyncFromHIS_RequiresHospitalAndIdentifier(t *testing.T) {
	his := &fakeHISClient{payload: hisPayload()}
	svc := service.NewPatientService(&fakePatientRepo{}, his)

	_, err := svc.SyncFromHIS(context.Background(), "", "1102003456789")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	_, err = svc.SyncFromHIS(context.Background(), "hospital-1", "   ")
	assert.ErrorIs(t, err, domain.ErrNotFound)

	assert.Zero(t, his.calls, "the HIS must not be called for invalid input")
}

func TestParseDate(t *testing.T) {
	expected := time.Date(1990, 5, 21, 0, 0, 0, 0, time.UTC)

	for _, raw := range []string{"1990-05-21", "1990-05-21T00:00:00Z", "1990-05-21T08:30:00", "21/05/1990"} {
		got, err := service.ParseDate(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, expected, got, raw)
	}

	_, err := service.ParseDate("not-a-date")
	assert.Error(t, err)
}
