package domain

import "time"

// Hospital is a tenant of the middleware. Every staff member and every patient
// record belongs to exactly one hospital, which is what makes cross-hospital
// data isolation enforceable at the query level.
type Hospital struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	NameTH    string    `json:"name_th"`
	NameEN    string    `json:"name_en"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
