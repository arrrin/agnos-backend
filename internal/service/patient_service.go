package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/hisclient"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100
)

// PatientRepository is the storage the patient service depends on.
type PatientRepository interface {
	Search(ctx context.Context, filter domain.PatientSearchFilter) ([]domain.Patient, error)
	Upsert(ctx context.Context, patient *domain.Patient) (*domain.Patient, error)
	FindByIdentifier(ctx context.Context, hospitalID, identifier string) (*domain.Patient, error)
}

// PatientService implements patient search and HIS synchronisation.
type PatientService struct {
	patients PatientRepository
	his      hisclient.Client
}

// NewPatientService wires the service.
func NewPatientService(patients PatientRepository, his hisclient.Client) *PatientService {
	return &PatientService{patients: patients, his: his}
}

// Search returns the patients of the staff member's own hospital that match the
// criteria. It rejects an empty filter rather than returning every patient.
func (s *PatientService) Search(ctx context.Context, filter domain.PatientSearchFilter) ([]domain.Patient, error) {
	if filter.HospitalID == "" {
		return nil, domain.ErrUnauthorized
	}
	if filter.IsEmpty() {
		return nil, domain.ErrEmptyCriteria
	}

	if filter.Limit <= 0 {
		filter.Limit = defaultSearchLimit
	}
	if filter.Limit > maxSearchLimit {
		filter.Limit = maxSearchLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return s.patients.Search(ctx, filter)
}

// SyncFromHIS fetches a patient from the hospital's HIS by national or passport
// id and stores the result under the staff member's hospital. This is the
// middleware half of the assignment: the HIS stays the source of truth, we keep
// a queryable local projection of it.
func (s *PatientService) SyncFromHIS(ctx context.Context, hospitalID, identifier string) (*domain.Patient, error) {
	if hospitalID == "" {
		return nil, domain.ErrUnauthorized
	}
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return nil, domain.ErrNotFound
	}

	payload, err := s.his.SearchPatient(ctx, identifier)
	if err != nil {
		// The HIS being down should not hide a copy we already synced earlier.
		if errors.Is(err, domain.ErrUpstreamHIS) {
			if cached, cacheErr := s.patients.FindByIdentifier(ctx, hospitalID, identifier); cacheErr == nil {
				return cached, nil
			}
		}
		return nil, err
	}

	patient, err := mapHISPayload(hospitalID, payload)
	if err != nil {
		return nil, err
	}
	return s.patients.Upsert(ctx, patient)
}

// mapHISPayload converts an upstream record into the local patient model,
// normalising empty strings to NULL so partial records stay searchable.
func mapHISPayload(hospitalID string, p *hisclient.PatientPayload) (*domain.Patient, error) {
	patient := &domain.Patient{
		HospitalID:   hospitalID,
		HN:           strings.TrimSpace(p.PatientHN),
		FirstNameTH:  optional(p.FirstNameTH),
		MiddleNameTH: optional(p.MiddleNameTH),
		LastNameTH:   optional(p.LastNameTH),
		FirstNameEN:  optional(p.FirstNameEN),
		MiddleNameEN: optional(p.MiddleNameEN),
		LastNameEN:   optional(p.LastNameEN),
		NationalID:   optional(p.NationalID),
		PassportID:   optional(p.PassportID),
		PhoneNumber:  optional(p.PhoneNumber),
		Email:        optional(p.Email),
	}

	if gender := strings.ToUpper(strings.TrimSpace(p.Gender)); gender != "" {
		if !domain.ValidGender(gender) {
			return nil, fmt.Errorf("%w: unsupported gender %q", domain.ErrUpstreamHIS, p.Gender)
		}
		patient.Gender = &gender
	}

	if dob := strings.TrimSpace(p.DateOfBirth); dob != "" {
		parsed, err := ParseDate(dob)
		if err != nil {
			return nil, fmt.Errorf("%w: date_of_birth %q: %v", domain.ErrUpstreamHIS, p.DateOfBirth, err)
		}
		patient.DateOfBirth = &parsed
	}
	return patient, nil
}

// dateLayouts are the shapes a date_of_birth may arrive in. The HIS documents
// a plain date, but full timestamps show up in practice.
var dateLayouts = []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05", "02/01/2006"}

// ParseDate parses a date string in any of the supported layouts and returns it
// truncated to midnight UTC.
func ParseDate(value string) (time.Time, error) {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognised date format")
}

// optional turns an empty string into a NULL column value.
func optional(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
