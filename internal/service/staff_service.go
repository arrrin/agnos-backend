// Package service holds the business rules. It depends on interfaces only, so
// every rule here is unit-testable without a database or a live HIS.
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// HospitalRepository resolves hospital codes to hospital rows.
type HospitalRepository interface {
	FindByCode(ctx context.Context, code string) (*domain.Hospital, error)
}

// StaffRepository persists and loads staff accounts.
type StaffRepository interface {
	Create(ctx context.Context, staff *domain.Staff) (*domain.Staff, error)
	FindByUsernameAndHospital(ctx context.Context, username, hospitalCode string) (*domain.Staff, error)
}

// TokenIssuer mints access tokens for authenticated staff.
type TokenIssuer interface {
	Generate(staffID, hospitalID, hospitalCode, username string) (string, time.Time, error)
}

// LoginResult is what a successful login hands back to the transport layer.
type LoginResult struct {
	Staff     *domain.Staff
	Token     string
	ExpiresAt time.Time
}

// StaffService implements staff registration and login.
type StaffService struct {
	hospitals  HospitalRepository
	staffs     StaffRepository
	tokens     TokenIssuer
	bcryptCost int
}

// NewStaffService wires the service. A zero bcryptCost falls back to the
// library default.
func NewStaffService(hospitals HospitalRepository, staffs StaffRepository, tokens TokenIssuer, bcryptCost int) *StaffService {
	if bcryptCost == 0 {
		bcryptCost = bcrypt.DefaultCost
	}
	return &StaffService{hospitals: hospitals, staffs: staffs, tokens: tokens, bcryptCost: bcryptCost}
}

// Create registers a new staff member in an existing hospital.
func (s *StaffService) Create(ctx context.Context, username, password, hospitalCode string) (*domain.Staff, error) {
	username = strings.TrimSpace(username)
	hospitalCode = strings.TrimSpace(hospitalCode)

	hospital, err := s.hospitals.FindByCode(ctx, hospitalCode)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("%w: hospital %q", domain.ErrNotFound, hospitalCode)
		}
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	created, err := s.staffs.Create(ctx, &domain.Staff{
		HospitalID:   hospital.ID,
		HospitalCode: hospital.Code,
		Username:     username,
		PasswordHash: string(hash),
	})
	if err != nil {
		return nil, err
	}
	created.HospitalCode = hospital.Code
	return created, nil
}

// Login verifies the credentials and returns an access token. Every failure
// mode collapses into domain.ErrInvalidCredentials so the response cannot be
// used to enumerate usernames or hospitals.
func (s *StaffService) Login(ctx context.Context, username, password, hospitalCode string) (*LoginResult, error) {
	staff, err := s.staffs.FindByUsernameAndHospital(ctx, strings.TrimSpace(username), strings.TrimSpace(hospitalCode))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(password))
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(staff.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	tokenString, expiresAt, err := s.tokens.Generate(staff.ID, staff.HospitalID, staff.HospitalCode, staff.Username)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return &LoginResult{Staff: staff, Token: tokenString, ExpiresAt: expiresAt}, nil
}

// dummyHash is a valid bcrypt hash of a random string, used only to equalise
// the timing of the "user not found" branch.
const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
