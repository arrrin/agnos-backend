package token_test

import (
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/token"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "test-secret-at-least-16-chars"

func TestManager_GenerateAndParse(t *testing.T) {
	manager := token.NewManager(testSecret, time.Hour)

	raw, expiresAt, err := manager.Generate("staff-1", "hospital-1", "hospital-a", "nurse")
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	assert.WithinDuration(t, time.Now().Add(time.Hour), expiresAt, 5*time.Second)

	claims, err := manager.Parse(raw)
	require.NoError(t, err)
	assert.Equal(t, "staff-1", claims.StaffID)
	assert.Equal(t, "hospital-1", claims.HospitalID)
	assert.Equal(t, "hospital-a", claims.HospitalCode)
	assert.Equal(t, "nurse", claims.Username)
	assert.Equal(t, "staff-1", claims.Subject)
}

func TestManager_Parse_RejectsWrongSecret(t *testing.T) {
	issuer := token.NewManager(testSecret, time.Hour)
	verifier := token.NewManager("a-completely-different-secret", time.Hour)

	raw, _, err := issuer.Generate("staff-1", "hospital-1", "hospital-a", "nurse")
	require.NoError(t, err)

	_, err = verifier.Parse(raw)
	assert.ErrorIs(t, err, token.ErrInvalidToken)
}

func TestManager_Parse_RejectsExpiredToken(t *testing.T) {
	// A negative TTL yields a token that expired before it was minted.
	manager := token.NewManager(testSecret, -time.Minute)

	raw, _, err := manager.Generate("staff-1", "hospital-1", "hospital-a", "nurse")
	require.NoError(t, err)

	_, err = token.NewManager(testSecret, time.Hour).Parse(raw)
	assert.ErrorIs(t, err, token.ErrInvalidToken)
}

func TestManager_Parse_RejectsGarbageAndEmpty(t *testing.T) {
	manager := token.NewManager(testSecret, time.Hour)

	for name, raw := range map[string]string{
		"empty":     "",
		"garbage":   "not-a-jwt",
		"truncated": "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := manager.Parse(raw)
			assert.ErrorIs(t, err, token.ErrInvalidToken)
		})
	}
}

func TestManager_Parse_RejectsUnsignedAlgNone(t *testing.T) {
	// "alg: none" is the classic JWT downgrade attack; the manager pins HS256.
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"staff_id":    "staff-1",
		"hospital_id": "hospital-1",
		"exp":         time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = token.NewManager(testSecret, time.Hour).Parse(unsigned)
	assert.ErrorIs(t, err, token.ErrInvalidToken)
}

func TestManager_Parse_RejectsTokenWithoutHospital(t *testing.T) {
	// A syntactically valid token that carries no tenant must not authorise
	// anything, since every query scopes itself by hospital.
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"staff_id": "staff-1",
		"exp":      time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSecret))
	require.NoError(t, err)

	_, err = token.NewManager(testSecret, time.Hour).Parse(raw)
	assert.ErrorIs(t, err, token.ErrInvalidToken)
}
