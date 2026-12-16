package share

import (
	"strings"
	"testing"
	"time"
)

func TestSharePasswordHashAndVerify(t *testing.T) {
	const password = "Sales-2026!"

	first, err := hashSharePassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashSharePassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("password hashes must use distinct salts")
	}
	if strings.Contains(first, password) {
		t.Fatal("password hash must not contain the plaintext password")
	}
	if !verifySharePassword(first, password) {
		t.Fatal("correct password did not verify")
	}
	if verifySharePassword(first, "wrong-password") {
		t.Fatal("incorrect password verified")
	}
	for _, malformed := range []string{
		"",
		"plain-text",
		"pbkdf2-sha256$bad$c2FsdA$a2V5",
		"pbkdf2-sha256$9999999$c2FsdA$a2V5",
		"other$310000$c2FsdA$a2V5",
	} {
		if verifySharePassword(malformed, password) {
			t.Fatalf("malformed hash %q verified", malformed)
		}
	}
}

func TestValidateSharePassword(t *testing.T) {
	for _, invalid := range []string{"", "      ", "12345", strings.Repeat("密", maxPasswordRunes+1)} {
		if err := validateSharePassword(invalid); err == nil {
			t.Fatalf("validateSharePassword(%q) succeeded", invalid)
		}
	}
	for _, valid := range []string{"123456", " Sales 2026! ", strings.Repeat("密", maxPasswordRunes)} {
		if err := validateSharePassword(valid); err != nil {
			t.Fatalf("validateSharePassword(%q) = %v", valid, err)
		}
	}
}

func TestResolveSharePasswordPreservesExistingHash(t *testing.T) {
	existing, err := hashSharePassword("existing-pass")
	if err != nil {
		t.Fatal(err)
	}
	resolved, changed, err := resolveSharePassword(true, "", existing)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != existing || changed {
		t.Fatalf("blank update changed existing hash: changed=%v", changed)
	}
	resolved, changed, err = resolveSharePassword(false, "", existing)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != "" || !changed {
		t.Fatalf("disabling password = %q, changed=%v", resolved, changed)
	}
}

func TestRateLimiterUsesConfiguredLimit(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := newRateLimiterWithLimit(2)
	limiter.now = func() time.Time { return now }
	if !limiter.allow("client") || !limiter.allow("client") {
		t.Fatal("attempts within configured limit were rejected")
	}
	if limiter.allow("client") {
		t.Fatal("attempt beyond configured limit was allowed")
	}
	now = now.Add(rateWindow)
	if !limiter.allow("client") {
		t.Fatal("attempt after rate window was rejected")
	}
}
