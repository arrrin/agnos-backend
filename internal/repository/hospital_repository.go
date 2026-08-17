// Package repository contains the Postgres implementations of the storage
// interfaces declared by the service layer.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

// pgUniqueViolation is the SQLSTATE Postgres raises for a duplicate key.
const pgUniqueViolation = "23505"

// isUniqueViolation reports whether err came from a UNIQUE constraint.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

// HospitalRepository reads the hospital registry.
type HospitalRepository struct {
	db *sql.DB
}

// NewHospitalRepository wires the repository to a connection pool.
func NewHospitalRepository(db *sql.DB) *HospitalRepository {
	return &HospitalRepository{db: db}
}

// FindByCode returns the hospital with the given code, or domain.ErrNotFound.
func (r *HospitalRepository) FindByCode(ctx context.Context, code string) (*domain.Hospital, error) {
	const query = `
		SELECT id, code, name_th, name_en, created_at, updated_at
		FROM hospitals
		WHERE code = $1`

	var h domain.Hospital
	err := r.db.QueryRowContext(ctx, query, code).
		Scan(&h.ID, &h.Code, &h.NameTH, &h.NameEN, &h.CreatedAt, &h.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find hospital by code: %w", err)
	}
	return &h, nil
}
