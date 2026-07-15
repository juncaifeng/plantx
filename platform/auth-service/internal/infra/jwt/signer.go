// Package jwt signs plantx-internal JWTs.
//
// auth-service uses it at login to convert a MaxKey opaque access token (which
// carries no claims portal can read) into a JWT whose claims portal/services
// consume directly. The signing key must match the JWKS exposed at
// /.well-known/jwks.json so that services validate the issued JWTs.
package jwt

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/plantx/kit/kit-go/auth"
)

// Signer signs plantx-internal JWTs with an RSA private key.
type Signer struct {
	key      *rsa.PrivateKey
	kid      string
	issuer   string
	audience string
}

// NewSigner parses an RSA private key PEM (PKCS1 or PKCS8).
func NewSigner(privateKeyPEM, kid, issuer, audience string) (*Signer, error) {
	block, _ := pem.Decode([]byte(privateKeyPEM))
	if block == nil {
		return nil, fmt.Errorf("invalid PEM block")
	}
	var rk *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		rk = k
	} else {
		anyKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		var ok bool
		rk, ok = anyKey.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("not an RSA private key")
		}
	}
	if kid == "" {
		kid = computeKid(&rk.PublicKey)
	}
	return &Signer{key: rk, kid: kid, issuer: issuer, audience: audience}, nil
}

// NewSignerFromFile loads an RSA private key PEM from a file path.
func NewSignerFromFile(keyPath, kid, issuer, audience string) (*Signer, error) {
	data, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read signing key %s: %w", keyPath, err)
	}
	return NewSigner(string(data), kid, issuer, audience)
}

func computeKid(pub *rsa.PublicKey) string {
	h := sha256.New()
	h.Write(pub.N.Bytes())
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))[:16]
}

// Sign issues a plantx-internal JWT carrying identity + permissions.
func (s *Signer) Sign(user auth.UserInfo, permissions []string, ttlSeconds int64) (string, error) {
	if s == nil || s.key == nil {
		return "", fmt.Errorf("signer not configured")
	}
	if ttlSeconds <= 0 {
		ttlSeconds = 3600
	}
	if permissions == nil {
		permissions = []string{}
	}
	roles := user.Roles
	if roles == nil {
		roles = []string{}
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":                user.ID,
		"iss":                s.issuer,
		"aud":                s.audience,
		"iat":                now.Unix(),
		"exp":                now.Add(time.Duration(ttlSeconds) * time.Second).Unix(),
		"preferred_username": user.Username,
		"email":              user.Email,
		"name":               user.DisplayName,
		"tenant_id":          user.TenantID,
		"roles":              roles,
		"permissions":        permissions,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	if s.kid != "" {
		tok.Header["kid"] = s.kid
	}
	return tok.SignedString(s.key)
}

// Kid returns the key ID used in JWT headers.
func (s *Signer) Kid() string {
	if s == nil {
		return ""
	}
	return s.kid
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

// JWKSHandler returns an HTTP handler that serves the public key in JWKS format
// at /.well-known/jwks.json, matching the format used by mock-auth and MaxKey.
func (s *Signer) JWKSHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := jwksResponse{
			Keys: []jwk{{
				Kty: "RSA",
				Use: "sig",
				Kid: s.kid,
				N:   base64.RawURLEncoding.EncodeToString(s.key.PublicKey.N.Bytes()),
				E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(s.key.PublicKey.E)).Bytes()),
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
}
