package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Role string
const (
	Operator Role = "operator"
	ComplianceReviewer Role = "compliance_reviewer"
	MissionController Role = "mission_controller"
)

type User struct { ID, Username, PasswordHash string; Role Role; Active bool }
type Session struct { ID, UserID, TokenHash string; Role Role; ExpiresAt time.Time; RevokedAt *time.Time; CreatedAt time.Time }

func HashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

func VerifyPassword(encoded, password, salt string) bool {
	expected := HashPassword(password, salt)
	return subtle.ConstantTimeCompare([]byte(encoded), []byte(expected)) == 1
}

func NewToken() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil { return "", "", platform.Wrap(platform.ErrUnavailable, "auth.token", "session", "", "random source unavailable", err) }
	token := base64.RawURLEncoding.EncodeToString(bytes)
	return token, TokenDigest(token), nil
}

func TokenDigest(token string) string { sum := sha256.Sum256([]byte(token)); return hex.EncodeToString(sum[:]) }

func (s Session) Validate(token string, now time.Time) error {
	if s.RevokedAt != nil { return platform.Wrap(platform.ErrUnauthorized, "auth.validate", "session", s.ID, "session revoked", nil) }
	if !now.Before(s.ExpiresAt) { return platform.Wrap(platform.ErrExpired, "auth.validate", "session", s.ID, "session expired", nil) }
	if subtle.ConstantTimeCompare([]byte(s.TokenHash), []byte(TokenDigest(strings.TrimSpace(token)))) != 1 { return platform.Wrap(platform.ErrUnauthorized, "auth.validate", "session", s.ID, "token mismatch", nil) }
	return nil
}

func Authorize(role Role, allowed ...Role) error {
	for _, candidate := range allowed { if role == candidate { return nil } }
	return platform.Wrap(platform.ErrForbidden, "auth.authorize", "role", string(role), "operation is not permitted", nil)
}
