package encryption

import (
	"crypto/md5"
	"fmt"
	"testing"
)

func TestHashPasswordAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == "correct horse battery staple" {
		t.Fatal("HashPassword() returned plaintext")
	}

	valid, needsUpgrade := VerifyPassword(hash, "correct horse battery staple")
	if !valid || needsUpgrade {
		t.Fatalf("VerifyPassword() = (%v, %v), want (true, false)", valid, needsUpgrade)
	}
	valid, _ = VerifyPassword(hash, "wrong password")
	if valid {
		t.Fatal("VerifyPassword() accepted an incorrect password")
	}
}

func TestVerifyLegacyMD5RequestsUpgrade(t *testing.T) {
	password := "legacy-password"
	legacy := fmt.Sprintf("%x", md5.Sum([]byte(password)))
	valid, needsUpgrade := VerifyPassword(legacy, password)
	if !valid || !needsUpgrade {
		t.Fatalf("VerifyPassword() = (%v, %v), want (true, true)", valid, needsUpgrade)
	}
}
