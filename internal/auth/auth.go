package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	DefaultAdminUser = "admin"
	DefaultAdminPass = "flickarr"
	pbkdf2Iterations = 210000
	pbkdf2KeyLen     = 32
)

type User struct {
	ID                 int64  `json:"id"`
	Username           string `json:"username"`
	DisplayName        string `json:"displayName"`
	Role               string `json:"role"` // admin | member
	AutoApprove        bool   `json:"autoApprove"`
	MustChangePassword bool   `json:"mustChangePassword"`
	CreatedAt          int64  `json:"createdAt"`
	LastLoginAt        int64  `json:"lastLoginAt,omitempty"`
}

type AuthSettings struct {
	TrustProxyHeader bool   `json:"trustProxyHeader"`
	ProxyHeaderName  string `json:"proxyHeaderName"`
	APIKey           string `json:"apiKey"`
}

func DefaultAuthSettings() AuthSettings {
	return AuthSettings{
		TrustProxyHeader: false,
		ProxyHeaderName:  "Cf-Access-Authenticated-User-Email",
		APIKey:           RandomToken(20),
	}
}

func RandomToken(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func HashPassword(plain string) (string, error) {
	if len(plain) < 4 {
		return "", fmt.Errorf("password must be at least 4 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, plain, salt, pbkdf2Iterations, pbkdf2KeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$sha256$%d$%s$%s", pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

func VerifyPassword(stored, plain string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 5 || parts[0] != "pbkdf2" || parts[1] != "sha256" {
		return false
	}
	iters, err := strconv.Atoi(parts[2])
	if err != nil || iters < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[3])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := hex.DecodeString(parts[4])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, plain, salt, iters, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
