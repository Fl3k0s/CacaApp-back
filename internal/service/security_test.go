package service

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHasher_Argon2id(t *testing.T) {
	hasher := NewPasswordHasher(Argon2Params{
		Memory:      16 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})

	hash, err := hasher.Hash("SuperSecret123!")
	if err != nil {
		t.Fatalf("unexpected hash error: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}

	ok, err := hasher.Verify("SuperSecret123!", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, got ok=%v err=%v", ok, err)
	}

	ok, err = hasher.Verify("WrongPassword!", hash)
	if err != nil {
		t.Fatalf("unexpected verify error on wrong password: %v", err)
	}
	if ok {
		t.Fatalf("expected wrong password to fail verification")
	}
}

func TestTokenManager_AccessAndRefresh(t *testing.T) {
	tm := NewTokenManager("test-secret-key-at-least-32-bytes-long", 15*time.Minute, 30*24*time.Hour)
	userID := uuid.New()

	token, err := tm.GenerateAccessToken(userID, "alice")
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	parsedID, err := tm.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	if parsedID != userID {
		t.Fatalf("expected userID %s, got %s", userID, parsedID)
	}

	otherTM := NewTokenManager("different-secret-key-at-least-32-bytes", 15*time.Minute, 30*24*time.Hour)
	if _, err := otherTM.ParseAccessToken(token); err == nil {
		t.Fatalf("expected verification with wrong secret to fail")
	}

	raw, hash, exp, err := tm.GenerateRefreshToken()
	if err != nil {
		t.Fatalf("generate refresh token: %v", err)
	}
	if raw == "" || hash == "" || hash == raw {
		t.Fatalf("expected distinct non-empty raw token and SHA-256 hash")
	}
	if HashRefreshToken(raw) != hash {
		t.Fatalf("expected deterministic refresh token hash")
	}
	if time.Until(exp) < 29*24*time.Hour {
		t.Fatalf("expected ~30d expiry, got %v", exp)
	}
}

func TestSanitizeAndValidators(t *testing.T) {
	cleaned := SanitizeAnswer("  <b>Hola</b>   <script>alert(1)</script> mundo!\n\t\x00  ")
	if cleaned != "Hola alert(1) mundo!" {
		t.Fatalf("unexpected sanitized answer: %q", cleaned)
	}

	doubleEncoded := SanitizeAnswer("&lt;img src=x onerror=alert(1)&gt; limpio")
	if doubleEncoded != "limpio" {
		t.Fatalf("unexpected double-encoded sanitized answer: %q", doubleEncoded)
	}

	if email, ok := ValidateAndNormalizeEmail("  Alice@Example.COM "); !ok || email != "alice@example.com" {
		t.Fatalf("expected normalized valid email, got %q ok=%v", email, ok)
	}
	if _, ok := ValidateAndNormalizeEmail("not-an-email"); ok {
		t.Fatalf("expected invalid email to fail")
	}

	if u, ok := ValidateUsername("valid_user.01"); !ok || u != "valid_user.01" {
		t.Fatalf("expected valid username, got %q ok=%v", u, ok)
	}
	if _, ok := ValidateUsername("ab"); ok {
		t.Fatalf("expected short username to fail")
	}
	if _, ok := ValidateUsername("bad user!"); ok {
		t.Fatalf("expected username with spaces/symbols to fail")
	}
}

func TestComputeRatio(t *testing.T) {
	p, s := ComputeRatio(0, 0)
	if p != 0 || s != 0 {
		t.Fatalf("expected 0/0 for empty totals, got %.2f/%.2f", p, s)
	}

	p, s = ComputeRatio(2, 1)
	if p != 66.67 || s != 33.33 {
		t.Fatalf("expected 66.67/33.33, got %.2f/%.2f", p, s)
	}
}
