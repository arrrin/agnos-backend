package domain_test

import (
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestPatientSearchFilter_IsEmpty(t *testing.T) {
	// The hospital is set from the token on every request, so a filter that
	// carries only a hospital still counts as empty.
	assert.True(t, domain.PatientSearchFilter{HospitalID: "hospital-1"}.IsEmpty())

	dob := time.Now()
	nonEmpty := map[string]domain.PatientSearchFilter{
		"national id":   {NationalID: "1102003456789"},
		"passport id":   {PassportID: "AA1234567"},
		"first name":    {FirstName: "somchai"},
		"middle name":   {MiddleName: "x"},
		"last name":     {LastName: "jaidee"},
		"date of birth": {DateOfBirth: &dob},
		"phone":         {PhoneNumber: "0812345678"},
		"email":         {Email: "a@b.c"},
	}
	for name, filter := range nonEmpty {
		t.Run(name, func(t *testing.T) {
			assert.False(t, filter.IsEmpty())
		})
	}
}

func TestValidGender(t *testing.T) {
	for _, valid := range []string{"M", "F", "m", " f "} {
		assert.True(t, domain.ValidGender(valid), valid)
	}
	for _, invalid := range []string{"", "X", "male", "MF"} {
		assert.False(t, domain.ValidGender(invalid), invalid)
	}
}
