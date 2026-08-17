package domain

import (
	"strings"
	"time"
)

// Gender mirrors the values the HIS exposes (M, F).
type Gender string

const (
	GenderMale   Gender = "M"
	GenderFemale Gender = "F"
)

// ValidGender reports whether g is one of the values accepted by the schema.
func ValidGender(g string) bool {
	switch Gender(strings.ToUpper(strings.TrimSpace(g))) {
	case GenderMale, GenderFemale:
		return true
	default:
		return false
	}
}

// Patient is the middleware's local projection of a patient record owned by a
// hospital. Optional columns are pointers so that "absent" and "empty string"
// stay distinguishable when syncing partial payloads from the HIS.
type Patient struct {
	ID           string     `json:"id"`
	HospitalID   string     `json:"hospital_id"`
	HN           string     `json:"patient_hn"`
	FirstNameTH  *string    `json:"first_name_th"`
	MiddleNameTH *string    `json:"middle_name_th"`
	LastNameTH   *string    `json:"last_name_th"`
	FirstNameEN  *string    `json:"first_name_en"`
	MiddleNameEN *string    `json:"middle_name_en"`
	LastNameEN   *string    `json:"last_name_en"`
	DateOfBirth  *time.Time `json:"date_of_birth"`
	NationalID   *string    `json:"national_id"`
	PassportID   *string    `json:"passport_id"`
	PhoneNumber  *string    `json:"phone_number"`
	Email        *string    `json:"email"`
	Gender       *string    `json:"gender"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// PatientSearchFilter carries the optional criteria of POST /patient/search.
// HospitalID is filled from the authenticated staff's token, never from the
// request body, so a staff member cannot reach another hospital's records.
type PatientSearchFilter struct {
	HospitalID  string
	NationalID  string
	PassportID  string
	FirstName   string
	MiddleName  string
	LastName    string
	DateOfBirth *time.Time
	PhoneNumber string
	Email       string
	Limit       int
	Offset      int
}

// IsEmpty reports whether the caller supplied no criteria at all. Searching
// without criteria would dump the hospital's whole patient list, so callers
// reject it.
func (f PatientSearchFilter) IsEmpty() bool {
	return f.NationalID == "" &&
		f.PassportID == "" &&
		f.FirstName == "" &&
		f.MiddleName == "" &&
		f.LastName == "" &&
		f.DateOfBirth == nil &&
		f.PhoneNumber == "" &&
		f.Email == ""
}
