package maxkey

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func genKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal pub: %v", err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func sign(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func TestAuthenticate_ValidToken(t *testing.T) {
	key, pub := genKey(t)
	a := New(Options{Issuer: "http://idp", Audience: "plantx-portal", PublicKeyPEM: pub})
	tok := sign(t, key, jwt.MapClaims{
		"sub": "u1", "iss": "http://idp", "aud": "plantx-portal",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	u, err := a.Authenticate(t.Context(), tok)
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
	if u.ID != "u1" {
		t.Fatalf("id=%s want u1", u.ID)
	}
}

func TestAuthenticate_MissingExpRejected(t *testing.T) {
	key, pub := genKey(t)
	a := New(Options{Issuer: "http://idp", PublicKeyPEM: pub})
	tok := sign(t, key, jwt.MapClaims{"sub": "u1", "iss": "http://idp"})
	if _, err := a.Authenticate(t.Context(), tok); err == nil {
		t.Fatal("expected error for missing exp")
	}
}

func TestAuthenticate_WrongAudienceRejected(t *testing.T) {
	key, pub := genKey(t)
	a := New(Options{Issuer: "http://idp", Audience: "plantx-portal", PublicKeyPEM: pub})
	tok := sign(t, key, jwt.MapClaims{
		"sub": "u1", "iss": "http://idp", "aud": "other-audience",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	if _, err := a.Authenticate(t.Context(), tok); err == nil {
		t.Fatal("expected error for wrong audience")
	}
}

func TestAuthenticate_WrongIssuerRejected(t *testing.T) {
	key, pub := genKey(t)
	a := New(Options{Issuer: "http://idp", Audience: "plantx-portal", PublicKeyPEM: pub})
	tok := sign(t, key, jwt.MapClaims{
		"sub": "u1", "iss": "http://other-issuer", "aud": "plantx-portal",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	if _, err := a.Authenticate(t.Context(), tok); err == nil {
		t.Fatal("expected error for wrong issuer")
	}
}

func TestAuthenticate_NoAudienceConfiguredSkipsAudienceCheck(t *testing.T) {
	key, pub := genKey(t)
	// Audience empty → must NOT enforce audience (back-compat with mock-auth).
	a := New(Options{Issuer: "http://idp", PublicKeyPEM: pub})
	tok := sign(t, key, jwt.MapClaims{
		"sub": "u1", "iss": "http://idp", "aud": "anything",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	if _, err := a.Authenticate(t.Context(), tok); err != nil {
		t.Fatalf("expected ok when audience not configured, got %v", err)
	}
}
