package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
)

// StaffRepository persists hospital staff accounts.
type StaffRepository struct {
	db *sql.DB
}

// NewStaffRepository wires the repository to a connection pool.
func NewStaffRepository(db *sql.DB) *StaffRepository {
	return &StaffRepository{db: db}
}

// Create inserts a staff account. It returns domain.ErrAlreadyExists when the
// username is already taken inside that hospital.
func (r *StaffRepository) Create(ctx context.Context, staff *domain.Staff) (*domain.Staff, error) {
	const query = `
		INSERT INTO staffs (hospital_id, username, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at`

	created := *staff
	err := r.db.QueryRowContext(ctx, query, staff.HospitalID, staff.Username, staff.PasswordHash).
		Scan(&created.ID, &created.CreatedAt, &created.UpdatedAt)
	if isUniqueViolation(err) {
		return nil, domain.ErrAlreadyExists
	}
	if err != nil {
		return nil, fmt.Errorf("insert staff: %w", err)
	}
	return &created, nil
}

// FindByUsernameAndHospital loads the account used for login. The hospital code
// is part of the lookup because usernames are only unique within a hospital.
func (r *StaffRepository) FindByUsernameAndHospital(ctx context.Context, username, hospitalCode string) (*domain.Staff, error) {
	const query = `
		SELECT s.id, s.hospital_id, h.code, s.username, s.password_hash, s.created_at, s.updated_at
		FROM staffs s
		JOIN hospitals h ON h.id = s.hospital_id
		WHERE s.username = $1 AND h.code = $2`

	var s domain.Staff
	err := r.db.QueryRowContext(ctx, query, username, hospitalCode).Scan(
		&s.ID, &s.HospitalID, &s.HospitalCode, &s.Username, &s.PasswordHash, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find staff: %w", err)
	}
	return &s, nil
}
