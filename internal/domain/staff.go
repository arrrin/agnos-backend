package domain

import "time"

// Staff is a hospital employee who can authenticate and search patients.
// PasswordHash never leaves the process: it is excluded from JSON on purpose.
type Staff struct {
	ID           string    `json:"id"`
	HospitalID   string    `json:"hospital_id"`
	HospitalCode string    `json:"hospital_code"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
