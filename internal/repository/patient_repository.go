package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
)

// patientColumns is shared by every SELECT so the scan order stays in sync.
const patientColumns = `
	id, hospital_id, patient_hn,
	first_name_th, middle_name_th, last_name_th,
	first_name_en, middle_name_en, last_name_en,
	date_of_birth, national_id, passport_id,
	phone_number, email, gender,
	created_at, updated_at`

// PatientRepository persists and queries the local patient projection.
type PatientRepository struct {
	db *sql.DB
}

// NewPatientRepository wires the repository to a connection pool.
func NewPatientRepository(db *sql.DB) *PatientRepository {
	return &PatientRepository{db: db}
}

// Search returns the patients of one hospital that match every supplied
// criterion. The hospital filter is not optional: it is always the first
// predicate, which is what enforces cross-hospital isolation.
func (r *PatientRepository) Search(ctx context.Context, f domain.PatientSearchFilter) ([]domain.Patient, error) {
	var (
		conds = []string{"hospital_id = $1"}
		args  = []any{f.HospitalID}
	)

	// exact adds a case-sensitive equality predicate.
	exact := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		conds = append(conds, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	// insensitive adds a lower-cased equality predicate.
	insensitive := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, strings.ToLower(value))
		conds = append(conds, fmt.Sprintf("lower(%s) = $%d", column, len(args)))
	}
	// nameLike matches a partial name against both the Thai and English columns,
	// because callers rarely know which language a record was entered in.
	nameLike := func(thColumn, enColumn, value string) {
		if value == "" {
			return
		}
		args = append(args, "%"+escapeLike(strings.ToLower(value))+"%")
		conds = append(conds, fmt.Sprintf(
			"(lower(%s) LIKE $%d ESCAPE '\\' OR lower(%s) LIKE $%d ESCAPE '\\')",
			thColumn, len(args), enColumn, len(args)))
	}

	exact("national_id", f.NationalID)
	exact("passport_id", f.PassportID)
	exact("phone_number", f.PhoneNumber)
	insensitive("email", f.Email)
	nameLike("first_name_th", "first_name_en", f.FirstName)
	nameLike("middle_name_th", "middle_name_en", f.MiddleName)
	nameLike("last_name_th", "last_name_en", f.LastName)

	if f.DateOfBirth != nil {
		args = append(args, *f.DateOfBirth)
		conds = append(conds, fmt.Sprintf("date_of_birth = $%d", len(args)))
	}

	args = append(args, f.Limit)
	limitPlaceholder := len(args)
	args = append(args, f.Offset)
	offsetPlaceholder := len(args)

	query := fmt.Sprintf(
		`SELECT %s FROM patients WHERE %s ORDER BY created_at DESC, id LIMIT $%d OFFSET $%d`,
		patientColumns, strings.Join(conds, " AND "), limitPlaceholder, offsetPlaceholder)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search patients: %w", err)
	}
	defer rows.Close()

	patients := make([]domain.Patient, 0)
	for rows.Next() {
		p, err := scanPatient(rows)
		if err != nil {
			return nil, err
		}
		patients = append(patients, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate patients: %w", err)
	}
	return patients, nil
}

// Upsert stores a patient synced from the HIS. (hospital_id, patient_hn) is the
// record's natural key, so re-syncing the same patient refreshes it in place.
func (r *PatientRepository) Upsert(ctx context.Context, p *domain.Patient) (*domain.Patient, error) {
	query := fmt.Sprintf(`
		INSERT INTO patients (
			hospital_id, patient_hn,
			first_name_th, middle_name_th, last_name_th,
			first_name_en, middle_name_en, last_name_en,
			date_of_birth, national_id, passport_id,
			phone_number, email, gender
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (hospital_id, patient_hn) DO UPDATE SET
			first_name_th  = EXCLUDED.first_name_th,
			middle_name_th = EXCLUDED.middle_name_th,
			last_name_th   = EXCLUDED.last_name_th,
			first_name_en  = EXCLUDED.first_name_en,
			middle_name_en = EXCLUDED.middle_name_en,
			last_name_en   = EXCLUDED.last_name_en,
			date_of_birth  = EXCLUDED.date_of_birth,
			national_id    = EXCLUDED.national_id,
			passport_id    = EXCLUDED.passport_id,
			phone_number   = EXCLUDED.phone_number,
			email          = EXCLUDED.email,
			gender         = EXCLUDED.gender,
			updated_at     = now()
		RETURNING %s`, patientColumns)

	row := r.db.QueryRowContext(ctx, query,
		p.HospitalID, p.HN,
		p.FirstNameTH, p.MiddleNameTH, p.LastNameTH,
		p.FirstNameEN, p.MiddleNameEN, p.LastNameEN,
		p.DateOfBirth, p.NationalID, p.PassportID,
		p.PhoneNumber, p.Email, p.Gender,
	)

	saved, err := scanPatient(row)
	if isUniqueViolation(err) {
		// The same national_id or passport_id already belongs to a different HN
		// in this hospital, which means the HIS sent conflicting records.
		return nil, domain.ErrAlreadyExists
	}
	if err != nil {
		return nil, fmt.Errorf("upsert patient: %w", err)
	}
	return saved, nil
}

// FindByIdentifier looks a patient up inside one hospital by national or
// passport id, which is how the middleware answers from cache after a sync.
func (r *PatientRepository) FindByIdentifier(ctx context.Context, hospitalID, identifier string) (*domain.Patient, error) {
	query := fmt.Sprintf(
		`SELECT %s FROM patients WHERE hospital_id = $1 AND (national_id = $2 OR passport_id = $2) LIMIT 1`,
		patientColumns)

	p, err := scanPatient(r.db.QueryRowContext(ctx, query, hospitalID, identifier))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find patient by identifier: %w", err)
	}
	return p, nil
}

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanPatient(s rowScanner) (*domain.Patient, error) {
	var p domain.Patient
	err := s.Scan(
		&p.ID, &p.HospitalID, &p.HN,
		&p.FirstNameTH, &p.MiddleNameTH, &p.LastNameTH,
		&p.FirstNameEN, &p.MiddleNameEN, &p.LastNameEN,
		&p.DateOfBirth, &p.NationalID, &p.PassportID,
		&p.PhoneNumber, &p.Email, &p.Gender,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// escapeLike neutralises the LIKE wildcards so a user searching for "50%" does
// not accidentally match everything.
func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}
