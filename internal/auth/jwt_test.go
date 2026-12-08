package auth

import "testing"

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if !CheckPassword("secret123", hash) {
		t.Fatal("expected CheckPassword to succeed for matching password")
	}
	if CheckPassword("wrong", hash) {
		t.Fatal("expected CheckPassword to fail for wrong password")
	}
}

func TestGenerateAndParseToken(t *testing.T) {
	secret := "test-secret-key"
	token, err := GenerateToken(secret, 42, "Budi", "budi@sekolah.sch.id", "teacher")
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}

	claims, err := ParseToken(secret, token)
	if err != nil {
		t.Fatalf("ParseToken error: %v", err)
	}
	if claims.UserID != 42 || claims.Email != "budi@sekolah.sch.id" || claims.Role != "teacher" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := ParseToken("wrong-secret", token); err == nil {
		t.Fatal("expected ParseToken to fail with wrong secret")
	}
}
