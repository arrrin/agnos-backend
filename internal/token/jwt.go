package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken is returned for any token that is malformed, expired or
// signed with the wrong key. The reason is deliberately not exposed to callers.
var ErrInvalidToken = errors.New("invalid or expired token")

// Claims is the JWT payload. Carrying the hospital in the token is what lets
// every downstream query scope itself without a second database round trip.
type Claims struct {
	StaffID      string `json:"staff_id"`
	HospitalID   string `json:"hospital_id"`
	HospitalCode string `json:"hospital_code"`
	Username     string `json:"username"`
	jwt.RegisteredClaims
}

// Manager issues and verifies HS256 access tokens.
type Manager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewManager builds a Manager. ttl must be positive.
func NewManager(secret string, ttl time.Duration) *Manager {
	return &Manager{secret: []byte(secret), ttl: ttl, now: time.Now}
}

// Generate signs a token for the given staff member and reports its expiry.
func (m *Manager) Generate(staffID, hospitalID, hospitalCode, username string) (string, time.Time, error) {
	issuedAt := m.now()
	expiresAt := issuedAt.Add(m.ttl)

	claims := Claims{
		StaffID:      staffID,
		HospitalID:   hospitalID,
		HospitalCode: hospitalCode,
		Username:     username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   staffID,
			Issuer:    "hospital-middleware",
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign token: %w", err)
	}
	return signed, expiresAt, nil
}

// Parse verifies the signature and expiry and returns the embedded claims.
func (m *Manager) Parse(raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %q", t.Header["alg"])
		}
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, ErrInvalidToken
	}
	if claims.StaffID == "" || claims.HospitalID == "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
