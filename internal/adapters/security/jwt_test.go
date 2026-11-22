package security

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"find-players/internal/domain"
)

const testSecret = "test-secret-0123456789abcdef0123456789"

func TestJWT_RoundTrip(t *testing.T) {
	j, err := NewJWTIssuer(testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := j.Issue("user-42")
	if err != nil {
		t.Fatal(err)
	}
	id, iat, err := j.Parse(tok)
	if err != nil || id != "user-42" {
		t.Fatalf("esperava user-42, veio %q, %v", id, err)
	}
	if time.Since(iat) > time.Minute || time.Until(iat) > time.Second {
		t.Errorf("data de emissão inesperada: %v", iat)
	}
}

func TestJWT_Expired(t *testing.T) {
	j, _ := NewJWTIssuer(testSecret, time.Hour)
	base := time.Now()
	j.now = func() time.Time { return base }
	tok, _ := j.Issue("user-1")

	j.now = func() time.Time { return base.Add(2 * time.Hour) }
	if _, _, err := j.Parse(tok); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("token expirado deveria ser rejeitado, veio %v", err)
	}
}

func TestJWT_WrongSecret(t *testing.T) {
	a, _ := NewJWTIssuer(testSecret, time.Hour)
	b, _ := NewJWTIssuer(testSecret+"-outro", time.Hour)
	tok, _ := a.Issue("user-1")
	if _, _, err := b.Parse(tok); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("assinatura inválida deveria ser rejeitada, veio %v", err)
	}
}

func TestJWT_RejectsNoneAlgorithm(t *testing.T) {
	j, _ := NewJWTIssuer(testSecret, time.Hour)
	claims := jwt.RegisteredClaims{
		Subject:   "user-1",
		Issuer:    jwtIssuer,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	tok, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, _, err := j.Parse(tok); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("alg=none deveria ser rejeitado, veio %v", err)
	}
}

func TestJWT_ShortSecret(t *testing.T) {
	if _, err := NewJWTIssuer("curto", time.Hour); err == nil {
		t.Fatal("segredo curto deveria ser rejeitado")
	}
}
