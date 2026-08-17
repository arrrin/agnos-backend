package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/agnos-assignment/hospital-middleware/internal/domain"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// bcryptTestCost keeps hashing fast; production uses the library default.
const bcryptTestCost = bcrypt.MinCost

func hospitalA() *domain.Hospital {
	return &domain.Hospital{ID: "hospital-1", Code: "hospital-a", NameEN: "Hospital A"}
}

func TestStaffService_Create_Success(t *testing.T) {
	hospitals := &fakeHospitalRepo{hospitals: map[string]*domain.Hospital{"hospital-a": hospitalA()}}
	staffs := &fakeStaffRepo{}
	svc := service.NewStaffService(hospitals, staffs, &fakeTokenIssuer{}, bcryptTestCost)

	created, err := svc.Create(context.Background(), "  nurse.somchai  ", "Str0ngPassw0rd", " hospital-a ")
	require.NoError(t, err)

	assert.Equal(t, "staff-1", created.ID)
	assert.Equal(t, "nurse.somchai", created.Username, "username should be trimmed")
	assert.Equal(t, "hospital-1", created.HospitalID)
	assert.Equal(t, "hospital-a", created.HospitalCode)

	// The plaintext password must never reach the repository.
	assert.NotEqual(t, "Str0ngPassw0rd", staffs.created.PasswordHash)
	assert.NoError(t, bcrypt.CompareHashAndPassword(
		[]byte(staffs.created.PasswordHash), []byte("Str0ngPassw0rd")))
}

func TestStaffService_Create_UnknownHospital(t *testing.T) {
	svc := service.NewStaffService(&fakeHospitalRepo{}, &fakeStaffRepo{}, &fakeTokenIssuer{}, bcryptTestCost)

	_, err := svc.Create(context.Background(), "nurse", "Str0ngPassw0rd", "hospital-z")

	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Contains(t, err.Error(), "hospital-z")
}

func TestStaffService_Create_DuplicateUsername(t *testing.T) {
	hospitals := &fakeHospitalRepo{hospitals: map[string]*domain.Hospital{"hospital-a": hospitalA()}}
	staffs := &fakeStaffRepo{createFn: func(*domain.Staff) (*domain.Staff, error) {
		return nil, domain.ErrAlreadyExists
	}}
	svc := service.NewStaffService(hospitals, staffs, &fakeTokenIssuer{}, bcryptTestCost)

	_, err := svc.Create(context.Background(), "nurse", "Str0ngPassw0rd", "hospital-a")

	assert.ErrorIs(t, err, domain.ErrAlreadyExists)
}

func TestStaffService_Login_Success(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Str0ngPassw0rd"), bcryptTestCost)
	require.NoError(t, err)

	staffs := &fakeStaffRepo{findFn: func(username, hospitalCode string) (*domain.Staff, error) {
		assert.Equal(t, "nurse", username)
		assert.Equal(t, "hospital-a", hospitalCode)
		return &domain.Staff{
			ID: "staff-1", HospitalID: "hospital-1", HospitalCode: "hospital-a",
			Username: "nurse", PasswordHash: string(hash),
		}, nil
	}}
	issuer := &fakeTokenIssuer{token: "signed-token"}
	svc := service.NewStaffService(&fakeHospitalRepo{}, staffs, issuer, bcryptTestCost)

	result, err := svc.Login(context.Background(), "nurse", "Str0ngPassw0rd", "hospital-a")
	require.NoError(t, err)

	assert.Equal(t, "signed-token", result.Token)
	assert.Equal(t, "staff-1", issuer.gotID)
	assert.Equal(t, "hospital-1", result.Staff.HospitalID)
}

func TestStaffService_Login_WrongPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcryptTestCost)
	require.NoError(t, err)

	staffs := &fakeStaffRepo{findFn: func(string, string) (*domain.Staff, error) {
		return &domain.Staff{ID: "staff-1", HospitalID: "hospital-1", PasswordHash: string(hash)}, nil
	}}
	svc := service.NewStaffService(&fakeHospitalRepo{}, staffs, &fakeTokenIssuer{}, bcryptTestCost)

	_, err = svc.Login(context.Background(), "nurse", "wrong-password", "hospital-a")

	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestStaffService_Login_UnknownUserOrHospital(t *testing.T) {
	// A staff member of hospital-a must not be able to log in against
	// hospital-b, and the error must be indistinguishable from a wrong password.
	staffs := &fakeStaffRepo{findFn: func(string, string) (*domain.Staff, error) {
		return nil, domain.ErrNotFound
	}}
	svc := service.NewStaffService(&fakeHospitalRepo{}, staffs, &fakeTokenIssuer{}, bcryptTestCost)

	_, err := svc.Login(context.Background(), "nurse", "Str0ngPassw0rd", "hospital-b")

	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestStaffService_Login_RepositoryFailurePropagates(t *testing.T) {
	boom := errors.New("connection refused")
	staffs := &fakeStaffRepo{findFn: func(string, string) (*domain.Staff, error) {
		return nil, boom
	}}
	svc := service.NewStaffService(&fakeHospitalRepo{}, staffs, &fakeTokenIssuer{}, bcryptTestCost)

	_, err := svc.Login(context.Background(), "nurse", "pw", "hospital-a")

	assert.ErrorIs(t, err, boom)
	assert.NotErrorIs(t, err, domain.ErrInvalidCredentials,
		"an infrastructure failure must not be reported as bad credentials")
}
