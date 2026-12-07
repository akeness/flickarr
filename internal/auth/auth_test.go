package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	h, err := HashPassword("flickarr-secret-123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword(h, "flickarr-secret-123") {
		t.Fatalf("expected valid password to verify")
	}
	if VerifyPassword(h, "wrong-password") {
		t.Fatalf("expected wrong password to fail")
	}
	if _, err := HashPassword("123"); err == nil {
		t.Fatalf("expected short password error")
	}
}
