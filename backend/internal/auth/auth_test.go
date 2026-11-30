package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordAndJWTAndAPIKey(t *testing.T) {
	svc := NewService("super-secret-test-key-at-least-32-bytes", time.Hour, 4)

	hash, err := svc.HashPassword("Str0ngPass!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if !svc.CheckPassword("Str0ngPass!", hash) {
		t.Fatal("expected password check to succeed")
	}
	if svc.CheckPassword("wrong", hash) {
		t.Fatal("expected wrong password check to fail")
	}

	uid := uuid.New()
	tok, _, err := svc.GenerateToken(uid, "dev@kestrel.io", "admin")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	claims, err := svc.ParseToken(tok)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims.UserID != uid || claims.Role != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	raw, prefix, keyHash, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("generate api key: %v", err)
	}
	if !strings.HasPrefix(raw, "ksl_live_") || !strings.HasPrefix(raw, prefix) {
		t.Fatalf("unexpected api key format: %s", raw)
	}
	if HashAPIKey(raw) != keyHash {
		t.Fatal("api key hash mismatch")
	}
}
