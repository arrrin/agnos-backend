package service_test

import (
	"context"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/hisclient"
)

// The fakes below are hand-written on purpose: each one is a few lines, and a
// plain struct with function fields makes each test state exactly the behaviour
// it depends on.

type fakeHospitalRepo struct {
	hospitals map[string]*domain.Hospital
	err       error
}

func (f *fakeHospitalRepo) FindByCode(_ context.Context, code string) (*domain.Hospital, error) {
	if f.err != nil {
		return nil, f.err
	}
	if h, ok := f.hospitals[code]; ok {
		return h, nil
	}
	return nil, domain.ErrNotFound
}

type fakeStaffRepo struct {
	created  *domain.Staff
	createFn func(*domain.Staff) (*domain.Staff, error)
	findFn   func(username, hospitalCode string) (*domain.Staff, error)
}

func (f *fakeStaffRepo) Create(_ context.Context, staff *domain.Staff) (*domain.Staff, error) {
	f.created = staff
	if f.createFn != nil {
		return f.createFn(staff)
	}
	saved := *staff
	saved.ID = "staff-1"
	saved.CreatedAt = time.Unix(0, 0).UTC()
	return &saved, nil
}

func (f *fakeStaffRepo) FindByUsernameAndHospital(_ context.Context, username, hospitalCode string) (*domain.Staff, error) {
	if f.findFn != nil {
		return f.findFn(username, hospitalCode)
	}
	return nil, domain.ErrNotFound
}

type fakeTokenIssuer struct {
	token string
	err   error
	gotID string
}

func (f *fakeTokenIssuer) Generate(staffID, _, _, _ string) (string, time.Time, error) {
	f.gotID = staffID
	if f.err != nil {
		return "", time.Time{}, f.err
	}
	return f.token, time.Unix(0, 0).UTC().Add(time.Hour), nil
}

type fakePatientRepo struct {
	searchFn   func(domain.PatientSearchFilter) ([]domain.Patient, error)
	upsertFn   func(*domain.Patient) (*domain.Patient, error)
	findFn     func(hospitalID, identifier string) (*domain.Patient, error)
	lastFilter domain.PatientSearchFilter
	upserted   *domain.Patient
}

func (f *fakePatientRepo) Search(_ context.Context, filter domain.PatientSearchFilter) ([]domain.Patient, error) {
	f.lastFilter = filter
	if f.searchFn != nil {
		return f.searchFn(filter)
	}
	return []domain.Patient{}, nil
}

func (f *fakePatientRepo) Upsert(_ context.Context, patient *domain.Patient) (*domain.Patient, error) {
	f.upserted = patient
	if f.upsertFn != nil {
		return f.upsertFn(patient)
	}
	saved := *patient
	saved.ID = "patient-1"
	return &saved, nil
}

func (f *fakePatientRepo) FindByIdentifier(_ context.Context, hospitalID, identifier string) (*domain.Patient, error) {
	if f.findFn != nil {
		return f.findFn(hospitalID, identifier)
	}
	return nil, domain.ErrNotFound
}

type fakeHISClient struct {
	payload *hisclient.PatientPayload
	err     error
	calls   int
}

func (f *fakeHISClient) SearchPatient(_ context.Context, _ string) (*hisclient.PatientPayload, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.payload, nil
}
